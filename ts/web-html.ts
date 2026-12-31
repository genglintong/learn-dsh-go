import Turndown from 'turndown';
import { gfm } from '@joplin/turndown-plugin-gfm';
const omitted = '[HTML content omitted: unable to convert safely.]';
const voids = new Set('area base br col embed hr img input link meta param source track wbr'.split(' '));
const excluded = new Set('SCRIPT STYLE NOSCRIPT TEMPLATE IFRAME OBJECT EMBED'.split(' '));

function hidden(node: HTMLElement) {
  if (
    excluded.has(node.nodeName) ||
    node.hasAttribute('hidden') ||
    node.getAttribute('aria-hidden')?.toLowerCase() === 'true'
  )
    return true;
  if (node.nodeName === 'INPUT' && node.getAttribute('type')?.toLowerCase() === 'hidden') return true;
  for (const rule of (node.getAttribute('style') || '').toLowerCase().split(';')) {
    const [name, raw] = rule.split(':', 2);
    const value = raw?.trim().replace(/\s*!important\s*$/, '');
    if (
      (name.trim() === 'display' && value === 'none') ||
      (name.trim() === 'visibility' && (value === 'hidden' || value === 'collapse'))
    )
      return true;
  }
  return false;
}

// Bound nesting before invoking the recursive Markdown renderer.
function tooDeep(input: string) {
  const stack: string[] = [];
  const tag = /<(\/?)([a-zA-Z0-9-]+)(?=[\s/>])/g;
  const lower = input.toLowerCase();
  for (;;) {
    const match = tag.exec(input);
    if (!match) return false;
    let quote = '',
      i = tag.lastIndex;
    for (; i < input.length; i++) {
      const c = input.charAt(i);
      if (quote) {
        if (c === quote) quote = '';
        continue;
      }
      if (c === '>') break;
      if (c === "'" || c === '"') quote = c;
    }
    tag.lastIndex = i + 1;
    const name = match[2]!.toLowerCase();
    if (match[1]) {
      const last = stack.lastIndexOf(name);
      if (last >= 0) stack.length = last;
    } else if (!voids.has(name) && input.charAt(i - 1) !== '/') {
      stack.push(name);
      if (stack.length > 512) return true;
      if (['script', 'style', 'noscript'].includes(name)) {
        const end = lower.indexOf('</' + name, tag.lastIndex);
        if (end < 0) return false;
        tag.lastIndex = end;
      }
    }
  }
}
function cell(s: string, first: boolean) {
  const value = s.trim().replace(/\n\r?/g, '<br>').replace(/\|+/g, '\\|').padEnd(3, ' ');
  return (first ? '| ' : ' ') + value + ' |';
}
const markdown = new Turndown({ headingStyle: 'atx', codeBlockStyle: 'fenced', bulletListMarker: '-' }).use(gfm);
markdown.addRule('cell', {
  filter: ['th', 'td'],
  replacement(content, node) {
    return cell(content, node.parentNode?.firstChild === node);
  },
});
markdown.addRule('row', {
  filter: 'tr',
  replacement(content, node) {
    const row = node as HTMLTableRowElement;
    const parent = row.parentElement;
    const table = parent?.parentElement as HTMLTableElement | undefined;
    const cells = Array.from(row.cells);
    const heading =
      (parent?.nodeName === 'THEAD' || table?.rows?.[0] === row) && cells.every((x) => x.nodeName === 'TH');
    const border = cells
      .map((item, i) => {
        const align = (item.getAttribute('align') || item.style.textAlign || '').toLowerCase();
        return cell(
          align === 'left' ? ':---' : align === 'right' ? '---:' : align === 'center' ? ':---:' : '---',
          i === 0
        );
      })
      .join('');
    return '\n' + content + (heading ? '\n' + border : '');
  },
});
markdown.addRule('visibility', { filter: hidden, replacement: () => '' });
export function convert(content: string) {
  try {
    return tooDeep(content) ? omitted : markdown.turndown(content);
  } catch {
    return omitted;
  }
}
