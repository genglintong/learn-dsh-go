import { toolDetails, type ToolCall, type ToolResult } from './tools.js';
import { retrievalHint, SpillStore } from './spill-store.js';
import type { ImageStore, UserContentBlock as Block, TextBlock } from './attachments.js';
import {
  requestImageDimensions,
  requestImageText,
  visionImageTokens,
  type RequestImagePolicy,
} from './request-image.js';

const text = (value: string): TextBlock => ({ type: 'text', text: value });
const textPrice = (value: string) => 4 + Math.ceil(value.length / 4);
const gap = '\n\n[...]\n\n';
type Atom = { block: Block; cost: number; formatted: string };

function price(b: Block, images: ImageStore, official: boolean, policy?: RequestImagePolicy): Atom | undefined {
  if (b.type === 'text') return { block: b, formatted: b.text, cost: textPrice(b.text) };
  if (!official) return;
  const ref = b.attachment;
  const target = policy ? requestImageDimensions(ref, policy.pixelBudget) : ref;
  const path = images.displayRequestPath(ref, images.displayRoot());
  if (!path) return;
  return {
    block: b,
    cost:
      textPrice(requestImageText(ref, !!policy, false, path, target)) + (policy ? visionImageTokens(target) : 0),
    formatted:
      '\n[Image: ' +
      JSON.stringify(path) +
      '; ' +
      ref.mediaType +
      '; ' +
      ref.width +
      'x' +
      ref.height +
      '. Use read_image to view it.]\n',
  };
}

function fit(value: string, budget: number, right: boolean) {
  const length = Math.min(value.length, Math.max(0, (budget - 4) * 4));
  let edge = right ? value.length - length : length;
  if (/[\ud800-\udbff]/.test(value.charAt(edge - 1)) && /[\udc00-\udfff]/.test(value.charAt(edge)))
    edge += right ? 1 : -1;
  return right ? value.slice(edge) : value.slice(0, edge);
}

function notice(bytes: number, count: number, path: string) {
  return (
    '(Omitted ' +
    bytes +
    ' bytes.' +
    (count ? ' Omitted ' + count + ' images.' : '') +
    ' Full formatted result stored at: ' +
    path +
    '. ' +
    retrievalHint +
    ')'
  );
}

// Use separate allowances for head and tail. If both halves end up in one
// text block, the second pass may see only the part left by the first.
function retain(content: Atom[], cap: number, path: string): Block[] | undefined {
  let bytes = 0,
    count = 0;
  for (const { block } of content) {
    if (block.type === 'text') bytes += Buffer.byteLength(block.text);
    else count++;
  }
  const worst = notice(bytes, count, path);
  if (textPrice(worst) > cap) return;
  const room = Math.max(0, cap - textPrice(gap) - textPrice('\n\n' + worst));
  let left = 0,
    right = content.length - 1,
    offset = 0;
  const pick = (end: boolean, limit: number) => {
    const chosen: Block[] = [];
    while (left <= right) {
      const atom = content[end ? right : left];
      let { block, cost } = atom;
      if (end && right === left && offset && block.type === 'text') {
        block = text(block.text.slice(offset));
        cost = textPrice(block.text);
      }
      if (cost > limit) {
        if (block.type === 'text') {
          const fragment = fit(block.text, limit, end);
          if (!end) offset = fragment.length;
          if (fragment) {
            chosen.push(text(fragment));
            bytes -= Buffer.byteLength(fragment);
          }
        }
        break;
      }
      limit -= cost;
      chosen.push(block);
      if (block.type === 'text') bytes -= Buffer.byteLength(block.text);
      else count--;
      if (end) right--;
      else left++;
    }
    return end ? chosen.reverse() : chosen;
  };
  const head = pick(false, Math.ceil(room / 2)),
    tail = pick(true, Math.floor(room / 2));
  const footer = notice(bytes, count, path);
  if (!head.length && !tail.length) return [text(footer)];
  const merged: Block[] = [];
  for (const part of [...head, text(gap), ...tail, text('\n\n' + footer)]) {
    const prev = merged.at(-1);
    if (part.type === 'text' && prev?.type === 'text') prev.text += part.text;
    else merged.push(part.type === 'text' ? text(part.text) : part);
  }
  return merged;
}

// Called only after the post-tool hook has accepted the result.
export async function formatTool(
  store: SpillStore,
  owner: string,
  call: ToolCall,
  original: ToolResult,
  images: ImageStore,
  official: boolean,
  policy?: RequestImagePolicy
): Promise<ToolResult> {
  const details = original[toolDetails],
    page = details?.page;
  let content = original.text;
  if (page) {
    const saved = await store.save(owner, page.name, page.full());
    if (saved) content = page.withLocator(saved.locator, retrievalHint);
  }
  const result: ToolResult = { ...original, text: content };
  if (page) {
    result[toolDetails] = { ...details };
    delete result[toolDetails]?.page;
  }
  const cap = store.config.tokens;
  if (cap === undefined || call.function.name === 'read') return result;
  const atoms: Atom[] = [];
  let cost = 0;
  for (const b of details?.blocks ?? [text(content)]) {
    const atom = price(b, images, official, policy);
    if (!atom) return result;
    atoms.push(atom);
    cost += atom.cost;
  }
  if (cost <= cap) return result;
  const saved = await store.save(owner, call.function.name + '.txt', atoms.map((a) => a.formatted).join(''));
  if (!saved) return result;
  const kept = retain(atoms, cap, saved.locator);
  if (!kept) return result;
  result.text = kept.length === 1 && kept[0].type === 'text' ? kept[0].text : '';
  if (details?.blocks) result[toolDetails] = { ...result[toolDetails], blocks: kept };
  return result;
}
