// The fixed text is part of the model-facing protocol. See THIRD_PARTY.md.
export interface Rule {
  scope: string;
  path: string;
  action: 'set' | 'replace' | 'remove';
  digest?: string;
}
export interface Document extends Rule {
  dir: string;
  body: string;
}
const standard =
  'The following workspace instructions may be relevant to your work. Use them as guidance when applicable. More specific instructions take precedence over broader ones. They do not override system, developer, or direct user instructions.';
const reset = 'This complete workspace instruction baseline replaces all earlier workspace instruction baselines. ';
const shorter = 'Workspace instructions were omitted or truncated to fit the configured byte budget.';
const guidance =
  ' Use them as guidance when relevant; more specific instructions take precedence. They do not override system, developer, or direct user instructions.';
const bytes = (s: string) => Buffer.byteLength(s);
const escaped = (s: string) => s.replaceAll('</system-reminder>', '<\\/system-reminder>');
const global = (d: Document) => d.dir === 'user-global' || d.dir === 'agents-global';
function heading(d: Document, delta: boolean) {
  if (!delta) return 'Instructions from: ' + d.path + '\n\n';
  if (d.action === 'remove')
    return (
      'Instructions removed: ' + d.path + '\n\nThe previously loaded instructions from this file no longer apply.'
    );
  if (d.action === 'replace')
    return (
      'Updated instructions from: ' +
      d.path +
      '\n\nThis file changed after it was loaded. Use the following content instead of the previously loaded instructions from this file.\n\n'
    );
  const applies = global(d)
    ? 'These user-global instructions apply to all work.'
    : 'These instructions apply to work under \x60' + d.dir + '\x60.';
  return 'Additional instructions from: ' + d.path + '\n\n' + applies + guidance + '\n\n';
}
type Part = { doc: Document; text: string };
type Budget = { intro: string; dropped: Document[]; clipped: Map<Document, number>; parts: Part[] };
function marker(state: Budget, cap: number) {
  const notices: string[] = [];
  if (state.dropped.length) notices.push('omitted ' + state.dropped.map((d) => d.path).join(', '));
  if (state.clipped.size)
    notices.push(
      'truncated ' +
        [...state.clipped].map(([d, n]) => d.path + ' from ' + bytes(d.body) + ' to ' + n + ' bytes').join(', ')
    );
  return notices.length ? 'Workspace instruction budget ' + cap + ' bytes: ' + notices.join('; ') : '';
}
function prefix(data: Buffer, n: number): string {
  while (n > 0 && n < data.length && (data[n] & 192) === 128) n--;
  return data.toString('utf8', 0, n);
}
function frame(view: Budget, cap: number, delta: boolean) {
  const lines = [marker(view, cap), view.intro, ...view.parts.map((part) => heading(part.doc, delta) + part.text)];
  return '<system-reminder>\n' + escaped(lines.filter(Boolean).join('\n\n')) + '\n</system-reminder>';
}
type Fitted = Budget & { text: string };
function fit(files: Document[], cap: number, delta: boolean, intro: string): Fitted {
  const view: Budget = {
    intro,
    dropped: [],
    clipped: new Map(),
    parts: files.map((doc) => ({ doc, text: doc.body })),
  };
  for (;;) {
    const text = frame(view, cap, delta);
    if (bytes(text) <= cap) return { ...view, text };
    if (view.parts.length <= 1) break;
    view.dropped.push(view.parts.shift()!.doc);
  }
  const doc = files.at(-1);
  if (!doc) return { ...view, text: '' };
  const data = Buffer.from(doc.body);
  const trial = (n: number, label: string): Budget => {
    const text = prefix(data, n);
    return { intro: label, dropped: view.dropped, clipped: new Map([[doc, bytes(text)]]), parts: [{ doc, text }] };
  };
  for (const label of [intro, shorter]) {
    let best: Fitted | undefined;
    for (let l = 0, r = data.length; l <= r; ) {
      const mid = Math.floor((l + r) / 2),
        state = trial(mid, label);
      const text = frame(state, cap, delta);
      if (bytes(text) <= cap) {
        best = { ...state, text };
        l = mid + 1;
      } else r = mid - 1;
    }
    if (best) return best;
  }
  const empty = trial(0, '');
  const note = escaped(marker(empty, cap)),
    text = escaped(note + '\n\n' + heading(doc, delta));
  if (bytes(text) <= cap) return { ...empty, text };
  return { ...empty, parts: [], text: prefix(Buffer.from(note), cap) };
}
function splitBudget(files: Document[], cap: number, delta: boolean, intro: string) {
  const whole = fit(files, cap, delta, intro);
  const homes = files.filter(global),
    local = files.filter((d) => !global(d));
  if (!homes.length || !local.length || !(whole.dropped.length || whole.clipped.size)) return whole;
  const left = fit(homes, cap, delta, intro),
    right = fit(local, cap, delta, intro);
  const visible = new Map([...left.parts, ...right.parts].map((part) => [part.doc, part]));
  const omitted = new Set([...left.dropped, ...right.dropped]);
  const joined: Budget = {
    intro: right.intro === intro || !left.intro ? right.intro : left.intro,
    dropped: files.filter((doc) => omitted.has(doc)),
    parts: files.flatMap((doc) => visible.get(doc) ?? []),
    clipped: new Map(
      global(files.at(-1)!) ? [...right.clipped, ...left.clipped] : [...left.clipped, ...right.clipped]
    ),
  };
  const text = frame(joined, cap, delta);
  return bytes(text) <= cap * 2 ? { ...joined, text } : whole;
}
export function renderInstructions(files: Document[], cap: number, mode: 'first' | 'reset' | 'delta') {
  const intro =
    mode === 'first'
      ? standard
      : mode === 'delta'
        ? ''
        : reset + (files.length ? standard : 'No workspace instructions are currently active.');
  const out = splitBudget(files, cap, mode === 'delta', intro);
  const represented = out.parts.filter((p) => p.text || !p.doc.body).map((p) => p.doc);
  return { text: out.text, represented };
}
