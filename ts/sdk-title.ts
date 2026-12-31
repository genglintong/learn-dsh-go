import type { SDKEvent, Fields } from './sdk-timeline.js';

export type TitleConfig = {
  llm?: TitlePolicy;
  disabled?: boolean;
  fallbackMaxBytes: number;
  fallbackMaxWords: number;
  maxTitleBytes: number;
};
export const titleDefaults = (): TitleConfig => ({ fallbackMaxBytes: 40, fallbackMaxWords: 5, maxTitleBytes: 80 });
export function configureTitle(config: TitleConfig, fields: Fields) {
  const invalid = () => new Error('invalid title configuration');
  for (const [key, value] of Object.entries(fields)) {
    if (
      !['fallbackMaxWords', 'fallbackMaxBytes', 'maxTitleBytes'].includes(key) ||
      typeof value !== 'number' ||
      !Number.isInteger(value) ||
      value <= 0 ||
      value > 2147483647
    )
      throw invalid();
    Object.assign(config, { [key]: value });
  }
  if (config.fallbackMaxBytes > config.maxTitleBytes) throw invalid();
}

export function cleanTitle(input: string): string {
  return input
    .replace(/(?:\x1b\]|\u009d)(?:(?!\x07|\x1b\\)[\s\S])*(?:\x07|\x1b\\|$)/gu, '')
    .replace(/(?:\x1b\[|\u009b)[0-?]*[ -/]*[@-~]/gu, '')
    .replace(/\x1b[@-_]/gu, '')
    .replace(
      /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\u009f\u200b\u200e\u200f\u202a-\u202e\u2060-\u2064\u2066-\u206f\ufeff]/gu,
      ''
    )
    .replace(/\s+/gu, ' ')
    .trim();
}

export function fitUTF8(text: string, max: number) {
  let used = 0,
    end = 0;
  for (const ch of text) {
    used += Buffer.byteLength(ch);
    if (used > max) break;
    end += ch.length;
  }
  return text.slice(0, end).trimEnd();
}

export class TitleState {
  first?: { seq: number; text: string };
  current?: string;
  private pending = false;
  private firstLive = false;
  private consumed = false;
  observe(event: SDKEvent, live: boolean) {
    const kind = (event.data.source as Fields | undefined)?.kind;
    if (event.type === 'session/title' && typeof kind === 'string') {
      this.current = kind;
      this.consumed = true;
      delete this.first;
      this.pending = false;
      return;
    }
    if (
      event.type !== 'user/message' ||
      kind !== 'user' ||
      this.consumed ||
      this.current ||
      !Array.isArray(event.data.content)
    )
      return;
    const text = event.data.content
      .filter((b: Fields) => b.type === 'text' && typeof b.text === 'string')
      .map((b: Fields) => b.text)
      .join('\n');
    if (!cleanTitle(text)) return;
    if (!this.first) {
      this.first = { seq: event.seq, text };
      this.firstLive = live;
    }
    if (live) this.pending = true;
  }
  next(config: TitleConfig) {
    if (config.disabled || !this.pending || !this.first || this.current) return;
    this.pending = false;
    this.consumed = true;
    const first = this.first;
    delete this.first;
    const words = cleanTitle(first.text).split(' ').slice(0, config.fallbackMaxWords);
    const title = fitUTF8(words.join(' '), config.fallbackMaxBytes);
    return { title, seq: first.seq, input: this.firstLive ? frame(first, config.llm) : undefined };
  }
}

function frame(first: { seq: number; text: string }, policy?: TitlePolicy) {
  if (!policy || Buffer.byteLength(first.text) > policy.maxInputBytes) return;
  // Timeline seqs are internal. Embedded JSON needs the native coordinate.
  const text =
    'Generate the session title from this JSON array of human messages:\n' +
    JSON.stringify([{ seq: first.seq - 1, text: first.text }]);
  if (Buffer.byteLength(text) <= policy.maxInputBytes) return text;
}

export const titleProvider = 'session-title-first-prompt-llm';
type TitlePolicy = {
  targetWords: number;
  targetCjkCharacters: number;
  maxInputBytes: number;
  maxOutputTokens: number;
  timeoutMs: number;
  provider?: string;
  model?: string;
};
export function titlePolicy(fields: Fields): TitlePolicy {
  const numeric = ['targetWords', 'targetCjkCharacters', 'maxInputBytes', 'maxOutputTokens', 'timeoutMs'];
  const route = ['provider', 'model'];
  const invalid = () => new Error('invalid title policy');
  if (Object.keys(fields).some((key) => ![...numeric, ...route].includes(key))) throw invalid();
  for (const key of numeric) {
    const n = fields[key];
    if (typeof n !== 'number' || !Number.isInteger(n) || n <= 0 || n > 2147483647) throw invalid();
  }
  if (
    route.some((key) => key in fields) &&
    !route.every((key) => typeof fields[key] === 'string' && fields[key].trim())
  )
    throw invalid();
  return fields as TitlePolicy;
}
// Keep the wording and framing of DSH's first-prompt provider. See docs/sources.md.
export function titleSystem(policy: TitlePolicy): string {
  return [
    'Create a concise title for an AI coding-assistant session from the supplied human messages.',
    'Return only the title on one line, **in plain text of natural language**, with no quotes, prefix, explanation, Markdown, XML, or terminal control codes. No code is allowed.',
    'Use the language of the messages.',
    'Aim for about ' +
      policy.targetWords +
      ' words in non-CJK languages or ' +
      policy.targetCjkCharacters +
      ' CJK characters.',
    'If the messages give little to name, still return a short best-effort title, such as Greeting, instead of explaining.',
  ].join('\n');
}
export function parseTitle(text: string, cap: number): string {
  const line =
    text
      .split(/\r?\n/u)
      .map((t) => t.trim())
      .find((t) => t.length > 0) ?? '';
  const wrap = /^(\*{1,3})(\S(?:.*\S)?)\1$/u.exec(line);
  const stripped = wrap && !wrap[2]!.includes(wrap[1]!) ? wrap[2]! : line;
  return fitUTF8(cleanTitle(stripped), cap);
}
