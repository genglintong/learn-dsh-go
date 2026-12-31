import { usingMessages } from './account-provider.js';
import { Failure } from './errors.js';
import { offloadedImages } from './image-offload.js';
import type { ImageStore, TextBlock } from './attachments.js';
import { requestImageDimensions, requestImageText, visionImageTokens, type RequestImagePolicy } from './request-image.js';
import { compactionMaxTokens } from './messages.js';
import type { Message } from './runtime.js';
import { contextMessage, readUser, userModelMessage, type UserMessage } from './sdk-recover.js';
import { object, rowEvents, type Fields, type SDKEvent, type SDKEventRow, type SDKReplacement } from './sdk-timeline.js';
import { readSDKAssistant, readSDKToolResult, writeAssistantBlocks } from './sdk-tools.js';
import { projectImageOffload } from './sdk-image-offload.js';
import { verifyToolPrune } from './sdk-prune.js';
import { projectSystem, type SystemState } from './sdk-system-prompt.js';
import { readDeveloper } from './sdk-tool-history.js';
import { validateStoredUsage } from './token-usage.js';
import { contentBlockTokens, surfaceMessageTokens } from './sdk-surface-tokens.js';

export const compactInstruction = 'You are now acting as a compaction engine. Condense the conversation above into a checkpoint another model can continue from. Use concise bullets under these headings in order: Primary Request and Intent, Key Technical Concepts, Files and Code, Errors and Fixes, Pending Jobs, Current Work, Next Step, Critical Context. Preserve exact requirements, paths, identifiers and errors. Reconcile earlier checkpoints with recent messages. Return only the checkpoint.';
const checkpointPreamble = 'This is an automatically generated checkpoint condensing an earlier span of the conversation to free up context. Treat the captured context as established background and build on it without restating it. Continue the task directly from the messages that follow, without acknowledging this checkpoint.\n\n<compacted-summary>';
export const compactBusy = 'Compaction is unavailable because this process has an active compaction, or the agent is not idle.';
export const compactFailed = 'Compaction could not produce a useful summary. The attempt is recorded in the session log.';

export type CommandOutcome = { kind: 'success' | 'error'; text: string; sourceEventSeq?: number };
export type SurfaceNode = { catalog?: Extract<UserMessage['source'], {kind:'skill-catalog'}>; instructions?: Extract<UserMessage['source'], {kind:'agent-instructions'}>; seq: number; afterRevision: number; message: Message; structuralTokens: number; toolResult?: Fields };
export type CompactLifetime = { compactionId: string } &
  ({ sourceCommandId: string; turn: null } | { sourceCommandId?: never; turn: number });

export const hasCompactionReplacement = (rows: SDKEventRow[]) => rows.some(row =>
  row.event.type === 'compaction/summary' || row.event.type === 'compaction/prune');
export const hasCompactionEvents = (rows: SDKEventRow[]) => rows.some(row => row.event.type.startsWith('compaction/'));

const corrupt = (): never => { throw new Failure('session_corrupt'); };

function nodeFor(event: SDKEvent, afterRevision: number): { node: SurfaceNode; user?: UserMessage } {
  let message: Message;
  let user: UserMessage | undefined;
  if (event.type === 'user/message') {
    user = readUser(event.data);
    message = user.source.kind === 'plugin-reference' || user.source.kind === 'todo-reminder' || user.source.kind === 'repeat-tool-reminder' || user.source.kind === 'skill-catalog' || user.source.kind === 'skill-invocation' || user.source.kind === 'agent-instructions' || user.source.kind === 'working-directory' || user.source.kind === 'runtime-context' || user.source.kind==='time-context'
      ? contextMessage(user) : userModelMessage(user);
  } else if (event.type === 'assistant/message') message = readSDKAssistant(event.data);
  else if (event.type === 'tool/result') message = readSDKToolResult(event.data);
  else return corrupt();
  return { node: { seq: event.seq, afterRevision, message, structuralTokens: surfaceMessageTokens(event),
    ...(user?.source.kind === 'skill-catalog' ? {catalog:user.source} : {}),
    ...(user?.source.kind === 'agent-instructions' ? {instructions:user.source} : {}),
    ...(event.type === 'tool/result' ? { toolResult: event.data } : {}) }, user };
}

export function buildSDKSurface(rows: SDKEventRow[]) {
  let publishedCatalog = false;
  const nodes: SurfaceNode[] = [];
  const system: SystemState = { recorded: false, sections: {} };
  let openCompaction: { id: string; command?: string; turn: number | null; seq: number } | undefined;
  let previous: SDKEvent | undefined;
  let answeredRoute: { provider: string; model: string } | undefined;
  let afterRevision = 0;
  for (const row of rows) {
    if (row.afterRevision !== undefined) afterRevision = row.afterRevision;
    if (row.event.type === 'compaction/summary' &&
        (row.user || row.beforeUser?.length || row.afterUser?.length !== 2 ||
         row.afterUser[0].type !== 'user/message' || !object(row.afterUser[0].surfaceOp) ||
         row.afterUser[1].type !== 'compaction/end')) return corrupt();
    if (row.event.type === 'compaction/prune' &&
        (row.user || row.beforeUser?.length || row.afterUser?.length !== 1 ||
         row.afterUser[0].type !== 'tool/result' || !object(row.afterUser[0].surfaceOp))) return corrupt();
    for (const event of rowEvents(row)) {
      if (event.nativeOpaque) continue;
      const { type, data, surfaceOp } = event;
      if (type === 'compaction/prune' && event !== row.event) return corrupt();
      if (type === 'system/message') {
        projectSystem(nodes, system, event, afterRevision);
        previous = event;
        continue;
      }
      if (type === 'developer/message') {
        nodes.push({ seq: event.seq, afterRevision, message: readDeveloper(event).message, structuralTokens: surfaceMessageTokens(event) });
        previous = event;
        continue;
      }
      if (type === 'compaction/summary') {
        validateStoredUsage(data.usage);
        system.rebuild = true;
      }
      if (type === 'image/offload') projectImageOffload(nodes, event);
      if (type === 'session/end-seed') openCompaction = undefined;
      if (type === 'compaction/start' || type === 'compaction/end') {
        const { compactionId, sourceCommandId, turn } = data;
        if (typeof compactionId !== 'string' || !compactionId ||
            turn !== null && (typeof turn !== 'number' || !Number.isSafeInteger(turn) || turn < 1)) return corrupt();
        const command = typeof sourceCommandId === 'string' ? sourceCommandId : undefined;
        if (turn === null ? !command : sourceCommandId !== undefined) return corrupt();
        if (type === 'compaction/start' && openCompaction === undefined) {
          openCompaction = { id: compactionId, command, turn, seq: event.seq };
        } else if (type === 'compaction/end' && openCompaction?.id === compactionId &&
                   openCompaction.command === sourceCommandId && openCompaction.turn === turn) openCompaction = undefined;
        else return corrupt();
      }
      if (!surfaceOp && (type === 'user/message' || type === 'assistant/message' || type === 'tool/result')) return corrupt();
      if (surfaceOp) {
        const { node, user } = nodeFor(event, afterRevision);
        if (node.catalog) publishedCatalog = true;
        if (type === 'assistant/message' && object(data.message) && object(data.message.source)) {
          const { provider, model } = data.message.source;
          if (typeof provider === 'string' && typeof model === 'string') answeredRoute = { provider, model };
        }
        if (surfaceOp === 'append') {
          if (user?.source.kind === 'compact-checkpoint') return corrupt();
          nodes.push(node);
        } else if (type === 'tool/result' && previous?.type === 'compaction/prune') {
          const position = nodes.findIndex(item => item.seq === surfaceOp.startSeq);
          const old = nodes[position];
          if (!old?.toolResult) return corrupt();
          verifyToolPrune(previous, event, old.toolResult, old.seq, [old.structuralTokens, messageTokens(old.message)]);
          node.afterRevision = old.afterRevision;
          node.message[offloadedImages] = old.message[offloadedImages];
          nodes[position] = node;
        } else {
          if (previous?.type !== 'compaction/summary' || user?.source.kind !== 'compact-checkpoint') return corrupt();
          const { compactionId, sourceCommandId, shadowedSeqs, summary } = previous.data;
          const start = compactionStart(nodes);
          if (!openCompaction || compactionId !== openCompaction.id || sourceCommandId !== openCompaction.command || user.source.compactionId !== compactionId ||
              user.source.sourceCommandId !== sourceCommandId || !Array.isArray(shadowedSeqs) ||
              !shadowedSeqs.length || shadowedSeqs.length >= nodes.length - start ||
              surfaceOp.startSeq !== shadowedSeqs[0] || surfaceOp.endSeq !== shadowedSeqs.at(-1) ||
              shadowedSeqs.some((seq, i) => seq !== nodes[start + i].seq)) return corrupt();
          const references = [openCompaction.seq, previous.seq, ...shadowedSeqs];
          const texts = user.content.filter(block => block.type === 'text');
          if (event.sourceEventSeqs?.length !== references.length || event.sourceEventSeqs.some((seq, i) => seq !== references[i]) ||
              !Array.isArray(summary) || !summary.length || user.content.length !== summary.length + 2 ||
              texts.length !== user.content.length || texts[0].text !== checkpointPreamble || texts.at(-1)?.text !== '</compacted-summary>' ||
              summary.some((block, i) => !object(block) || block.type !== 'text' || block.text !== texts[i + 1].text)) return corrupt();
          node.afterRevision = nodes[start].afterRevision;
          nodes.splice(start, shadowedSeqs.length, node);
        }
      }
      previous = event;
    }
  }
  return { nodes, openCompaction, answeredRoute, system, publishedCatalog };
}

export const compactionStart = (nodes: readonly SurfaceNode[]) => nodes[0]?.message.role === 'system' ? 1 : 0;

export function compactCut(nodes: SurfaceNode[], retainTokens = 0, price = (node: SurfaceNode) => node.structuralTokens): number {
  let tail = nodes.length;
  let retained = 0;
  while (tail > 0) {
    retained += price(nodes[--tail]);
    if (retained >= retainTokens) break;
  }
  const pending = new Set<string>();
  let cut = 0;
  for (let index = compactionStart(nodes); index < tail; index++) {
    const { message } = nodes[index];
    for (const call of message.tool_calls ?? []) pending.add(call.id);
    if (message.role === 'tool' && message.tool_call_id) pending.delete(message.tool_call_id);
    if (!pending.size && index + 1 < nodes.length) cut = index + 1;
  }
  return cut;
}

const textTokens = (text: string) => Math.ceil(text.length / 4);

export function requestTokenEstimator(provider: string, images: ImageStore, policy: RequestImagePolicy | undefined) {
  if (!usingMessages(provider)) return (node: SurfaceNode) => node.structuralTokens;
  const vision = policy !== undefined;
  const imageRoot = images.displayRoot();
  return ({ message, structuralTokens }: SurfaceNode) => {
    let tokens = structuralTokens;
    let ordinal = 0;
    for (const block of message.user_content_blocks ?? message.tool_content_blocks ?? []) {
      if (block.type !== 'image') continue;
      const ref = block.attachment;
      const omitted = message[offloadedImages]?.includes(ordinal++) ?? false;
      const target = vision && !omitted ? requestImageDimensions(ref, policy.pixelBudget) : ref;
      const path = vision ? images.displayRequestPath(ref, imageRoot) : '';
      const text = requestImageText(ref, vision, omitted, path, target);
      tokens += 4 + textTokens(text) + (vision && !omitted ? visionImageTokens(target) : 0) - contentBlockTokens(block);
    }
    return tokens;
  };
}

// Retain the price recorded by older tool-prune events.
function messageTokens(message: Message): number {
  if (message.role === 'system') {
    const text = (message.user_text_blocks ?? [message.content]).map(block => block.trim()).filter(Boolean).join('\n\n');
    return text ? 4 + textTokens(text) : 0;
  }
  let tokens = 4;
  const content = message.user_content_blocks ?? message.tool_content_blocks;
  if (content?.length) {
    for (const block of content) {
      const text = block.type === 'text' ? block.text : JSON.stringify(block).replace(/[<>&\u2028\u2029]/g, character =>
        '\\u' + character.charCodeAt(0).toString(16).padStart(4, '0'));
      tokens += 4 + textTokens(text);
    }
  } else if (message.user_text_blocks?.length) {
    for (const text of message.user_text_blocks) tokens += 4 + textTokens(text);
  } else if (message.assistant_blocks?.length) {
    for (const block of message.assistant_blocks) {
      if (block.type !== 'tool_use') tokens += 4 + textTokens(block.text);
    }
  } else if (!message.tool_calls?.length || message.content) {
    tokens += 4 + textTokens(message.content);
  }
  for (const call of message.tool_calls ?? []) {
    tokens += 4 + textTokens(call.function.name) + textTokens(call.function.arguments);
  }
  return tokens;
}

export function prepareCheckpoint(
  prefix: SurfaceNode[], routeTokens: number, answer: Message, life: CompactLifetime, id: string, provider: string, model: string,
): { data: Fields; checkpoint: UserMessage; replacement: SDKReplacement; seqs: number[]; tokens: number } {
  if (answer.maxTokensReached) throw new Failure('summarization truncated at the token cap (incomplete checkpoint)');
  const rawOutput = writeAssistantBlocks(answer);
  const summary = rawOutput.filter((block): block is TextBlock => block.type === 'text');
  if (!answer.content.trim() || !summary.length) throw new Failure('empty_summary');
  const checkpoint: UserMessage = {
    id, role: 'user',
    content: [{ type: 'text', text: checkpointPreamble }, ...summary, { type: 'text', text: '</compacted-summary>' }],
    source: { kind: 'compact-checkpoint', compactionId: life.compactionId,
      ...(life.turn === null ? { sourceCommandId: life.sourceCommandId } : {}) },
  };
  const tokens = prefix.reduce((sum, node) => sum + node.structuralTokens, 0);
  if (messageTokens(userModelMessage(checkpoint)) >= routeTokens) throw new Failure('summary_not_smaller');
  const seqs = prefix.map(node => node.seq);
  const start = seqs[0], end = seqs[seqs.length - 1];
  const data = {
    compactionId: life.compactionId, ...(life.turn === null ? { sourceCommandId: life.sourceCommandId } : {}),
    summary, rawOutput, llmStreamCall: true, shadowedRange: { start, end },
    shadowedSeqs: seqs, shadowedTokenCount: tokens, provider, model, maxTokens: compactionMaxTokens,
    ...(answer.usage ? { usage: answer.usage } : {}),
  };
  return { data, checkpoint, replacement: { op: 'replace', startSeq: start, endSeq: end }, seqs, tokens };
}
