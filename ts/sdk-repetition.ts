import { Failure } from './errors.js';
import { object, type Fields } from './sdk-timeline.js';

export type RepeatSource = { kind: 'repeat-tool-reminder'; form: 'notice'; summary: string };
export type RepeatConfig = {
  thresholds: number[];
  include: RegExp[];
  exclude: RegExp[];
  restart: RegExp[];
  preview: number;
};
const invalid = () => new Failure('invalid_config');
const patterns = (value: unknown) => {
  if (!Array.isArray(value) || !value.every((p) => typeof p === 'string')) throw invalid();
  return value.map(
    (p) =>
      new RegExp(
        '^' +
          p
            .split('*')
            .map((part: string) => part.replace(/[|\\{}()[\]^$+?.]/g, '\\$&'))
            .join('.*') +
          '$'
      )
  );
};
export function readRepeatConfig(fields: Fields): RepeatConfig {
  const {
    include = [],
    exclude = [],
    restartCountAfter = [],
    thresholds = [3, 5, 8],
    argumentsPreviewChars: preview = 500,
    ...other
  } = fields;
  if (
    typeof preview !== 'number' ||
    !Number.isSafeInteger(preview) ||
    preview < 1 ||
    Object.keys(other).length ||
    !Array.isArray(thresholds) ||
    !thresholds.length ||
    !thresholds.every((n) => Number.isSafeInteger(n) && n >= 2) ||
    new Set(thresholds).size !== thresholds.length
  )
    throw invalid();
  return {
    include: patterns(include),
    exclude: patterns(exclude),
    restart: patterns(restartCountAfter),
    thresholds: [...thresholds].sort((a, b) => a - b),
    preview,
  };
}
export function validRepeatSource(source: Fields): source is Fields & RepeatSource {
  return (
    source.kind === 'repeat-tool-reminder' &&
    source.form === 'notice' &&
    typeof source.summary === 'string' &&
    source.summary.length > 0
  );
}
function ordered(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(ordered);
  if (object(v))
    return Object.fromEntries(
      Object.keys(v)
        .sort()
        .map((k) => [k, ordered(v[k])])
    );
  return v;
}
function canonical(raw: string) {
  try {
    return JSON.stringify(ordered(JSON.parse(raw || '{}')));
  } catch {
    return JSON.stringify(raw);
  }
}
const gentle =
  'You are repeating the exact same tool call with identical arguments. Carefully analyze the previous result before calling again: if the task is not complete, try a different approach or different arguments instead of repeating the call.';
export class RepeatChain {
  private last?: { name: string; args: string; count: number };
  reset() {
    this.last = undefined;
  }
  observe(c: RepeatConfig, name: string, raw: string, failed: boolean) {
    const matches = (rules: RegExp[]) => rules.some((rule) => rule.test(name));
    if (!failed && matches(c.restart)) {
      this.reset();
      return;
    }
    if ((c.include.length && !matches(c.include)) || matches(c.exclude)) return;
    const args = canonical(raw);
    const count = this.last?.name === name && this.last.args === args ? this.last.count + 1 : 1;
    this.last = { name, args, count };
    if (!c.thresholds.includes(count)) return;
    const shown =
      args.length <= c.preview
        ? args
        : args.slice(0, c.preview) + '… (+' + (args.length - c.preview) + ' more chars)';
    const text =
      count === c.thresholds[0]
        ? gentle
        : 'Repeated tool call detected:\n- tool: ' +
          name +
          '\n- consecutive_calls: ' +
          count +
          '\n- arguments: ' +
          shown +
          '\nThe repeated calls are not making progress. Do not call this tool with these exact arguments again. Inspect the latest result and choose a different action, different arguments, or finish the task if enough evidence has been gathered.';
    return { text, summary: name + ' × ' + count };
  }
}
