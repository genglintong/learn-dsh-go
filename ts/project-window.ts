// A text window is an SDK presentation value. The model receives its
// line-numbered rendering, never a second copy of the metadata.
export type ReadWindow = { path: string; offset: number; lines: { number: number; text: string }[]; totalLines: number; lang?: string };
export type ReadLimits = { readLimit: number; readMaxLineLength: number; readMaxBytes: number; readStreamMinSize: number };
export class FileError extends Error {
  constructor(readonly code: string, message: string) { super(message); }
}

const languages = new Map(`ts tsx mts:ts cts:ts js jsx mjs:js cjs:js sh bash:sh zsh:sh fish
json jsonc:json jsonl:json ndjson:json ipynb:json csv py pyw:py pyi:py rb rake:rb gemspec:rb
go rs java c h:c cc:cpp cpp cxx:cpp hh:cpp hpp:cpp hxx:cpp cs
kt:kotlin kts:kotlin swift php yaml yml:yaml toml ini conf:ini cfg:ini properties:ini env
log diff patch:diff http md markdown:md mdx rst tex sty:tex cls:tex bib
adoc html htm:html xhtml:html css scss less sql xml xsd:xml xsl:xml xslt:xml
plist:xml svg:xml lua bat cmd:bat ps1 psm1:ps1 psd1:ps1 r jl dart scala
clj cljs:clj edn:clj erl hrl:erl ex exs:ex hs fs fsi:fs fsx:fs vb
pl pm:pl v sv svh:sv graphql gql:graphql proto tf tfvars hcl nix
vue svelte makefile:make mk:make cmake gradle groovy`.split(/\s+/).map(pair => {
  const [ext, language = ext] = pair.split(':');
  return [ext, language] as const;
}));

export const envelope = (path: string, text: string) =>
  '<path>' + path + '</path>\n<type>file</type>\n<content>\n' + text + '\n</content>';

// Decode across read boundaries. Continue through the tail for both the
// exact line count and text validation even when no more output can fit.
export async function readWindow(path: string, chunks: AsyncIterable<Buffer>, offset: number, limit: number, caps: ReadLimits) {
  const lines: ReadWindow['lines'] = [];
  const decoder = new TextDecoder('utf-8', { fatal: true });
  let total = 0, used = 0, sampled = 0, capped = false;
  let partial = '', unterminated = false;
  const want = () => !capped && total + 1 >= offset && lines.length < limit;
  function flush() {
    if (want()) {
      let text = partial.endsWith('\r') ? partial.slice(0, -1) : partial;
      if (text.length > caps.readMaxLineLength) {
        text = Buffer.from(text.slice(0, caps.readMaxLineLength)).toString() + '... (line truncated to ' + caps.readMaxLineLength + ' chars)';
      }
      const size = Buffer.byteLength(text) + (lines.length ? 1 : 0);
      if (used + size > caps.readMaxBytes) capped = true;
      else {
        lines.push({ number: total + 1, text });
        used += size;
      }
    }
    total++;
    partial = '';
    unterminated = false;
  }
  function consume(s: string) {
    for (let start = 0; start < s.length;) {
      const next = s.indexOf('\n', start);
      const end = next === -1 ? s.length : next;
      if (want()) {
        const room = caps.readMaxLineLength + 2 - partial.length;
        if (room > 0) partial += s.slice(start, Math.min(end, start + room));
      }
      if (next === -1) { unterminated = true; break; }
      flush();
      start = next + 1;
    }
  }
  try {
    for await (const part of chunks) {
      if (sampled < 8192 && part.subarray(0, 8192 - sampled).includes(0)) {
        throw new FileError('FS_NOT_TEXT', 'cannot read "' + path + '": binary file');
      }
      sampled += part.length;
      consume(decoder.decode(part, { stream: true }));
    }
    consume(decoder.decode());
  } catch (error) {
    if (error instanceof TypeError) throw new FileError('FS_NOT_TEXT', 'cannot read "' + path + '": invalid UTF-8 text');
    throw error;
  }
  if (unterminated) flush();
  if (offset > total && !(offset === 1 && total === 0)) {
    throw new FileError('FS_NOT_FOUND', 'offset ' + offset + ' is out of range for "' + path + '" (' + total + ' lines)');
  }
  const end = offset + lines.length - 1;
  const next = ' Use offset=' + (end + 1) + ' to continue.)';
  const footer = capped ? '(Output capped. Showing lines ' + offset + '-' + end + '.' + next :
    end < total ? '(Showing lines ' + offset + '-' + end + ' of ' + total + '.' + next : '(End of file - total ' + total + ' lines)';
  const lang = languages.get(/\.([^./\\]+)$/.exec(path)?.[1].toLowerCase() ?? '');
  const meta: ReadWindow = { path, offset, lines, totalLines: total, ...(lang ? { lang } : {}) };
  const body = lines.map(line => line.number + ': ' + line.text).join('\n');
  return { text: envelope(path, body ? body + '\n\n' + footer : footer), meta };
}
