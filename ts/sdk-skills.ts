import type { UserMessage } from './sdk-recover.js';
import { SkillFiles, skillName, type SkillConfig, type Snapshot } from './skill-files.js';
import { toolDetails, type Tool, type ToolResult } from './tools.js';

type Entry = { name: string; description: string };
export type SkillCatalog = {
  kind: 'skill-catalog';
  form: 'catalog';
  entries: Entry[];
  incomplete?: boolean;
  update?: boolean;
};
export type SkillSource = SkillCatalog | { kind: 'skill-invocation'; form: 'instructions'; name: string };
export type SkillHistory = { published: boolean; visible?: SkillCatalog };

export function isSkill(source: Record<string, unknown>): source is SkillSource {
  if (source.kind === 'skill-invocation') return source.form === 'instructions' && skillName(source.name);
  if (source.kind !== 'skill-catalog' || source.form !== 'catalog') return false;
  return (
    (source.incomplete === undefined || typeof source.incomplete === 'boolean') &&
    (source.update === undefined || typeof source.update === 'boolean') &&
    Array.isArray(source.entries) &&
    source.entries.every((row) => row && skillName(row.name) && typeof row.description === 'string')
  );
}
function gestures(messages: UserMessage[]) {
  const seen = new Set<string>();
  for (const { source, content } of messages) {
    if (source.kind !== 'user') continue;
    for (const block of content) {
      if (block.type !== 'text' || typeof block.text !== 'string') continue;
      for (const word of block.text.split(/\s+/)) {
        if (!word.startsWith('/')) continue;
        const name = word.slice(1);
        if (skillName(name)) seen.add(name);
      }
    }
  }
  return seen;
}
function truncate(value: string, limit: number) {
  const normalized = value.replace(/\s+/g, ' ').trim();
  return normalized.length > limit ? normalized.slice(0, limit - 3) + '...' : normalized;
}
function catalog(
  snapshot: Snapshot,
  config: NonNullable<SkillConfig['tool']>,
  history: SkillHistory
): SkillCatalog | undefined {
  const entries = [...snapshot.selected.values()]
    .filter((d) => d.model && !config.excluded.has(d.name))
    .map((d) => ({ name: d.name, description: truncate(d.description, config.limit) }))
    .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  const { published, visible } = history;
  const incomplete = !snapshot.complete;
  if (
    visible &&
    !!visible.incomplete === incomplete &&
    visible.entries.length === entries.length &&
    entries.every(
      ({ name, description }, i) =>
        visible.entries[i].name === name && visible.entries[i].description === description
    )
  )
    return;
  if (!published && !incomplete && entries.length === 0) return;
  return {
    kind: 'skill-catalog',
    form: 'catalog',
    entries,
    ...(published ? { update: true } : {}),
    ...(incomplete ? { incomplete: true } : {}),
  };
}

const escape = (s: string) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
// Model-facing protocol text matches the pinned MIT upstream (see THIRD_PARTY.md).
function content(doc: { name: string; directory: string; body: string;provider?:string }) {
  return [
    '<skill_content name="' + doc.name + '">',
    '<skill_resources>',
    doc.provider?'Resources for this skill are managed by provider "'+escape(doc.provider)+'".':'Base directory for this skill: ' + escape(doc.directory),
    (doc.provider?'':'Resolve relative paths mentioned by this skill against the base directory before using them. ')+'Load referenced resources only as needed.',
    '</skill_resources>',
    '',
    '<skill_instructions>',
    doc.body,
    '</skill_instructions>',
    '</skill_content>',
  ].join('\n');
}
function reminder({ entries, incomplete, update }: SkillCatalog) {
  const missing = !entries.length;
  const intro = update
    ? incomplete
      ? 'Skill discovery is incomplete. This catalog of currently available skills replaces every earlier available-skills list in this session:'
      : 'The available skill catalog changed. This complete catalog replaces every earlier available-skills list in this session:'
    : missing
      ? 'No skills could be confirmed in this discovery attempt.'
      : 'A skill is a reusable set of task-specific instructions. The following skills are available in this session:';
  const unavailable = incomplete
    ? 'No skills could be confirmed in this discovery attempt.'
    : 'No skills are currently available through the `skill` tool.';
  const usage = update
    ? missing
      ? unavailable + ' Do not use names from earlier skill catalogs.'
      : 'Use only names in this replacement catalog. If the user names a listed skill, or the task clearly matches its description, call the `skill` tool with the exact name before acting.'
    : missing
      ? 'Wait for an updated catalog before calling the `skill` tool. Do not infer skill instructions from an empty catalog.'
      : "If the user names a skill, or the task clearly matches a skill's description, call the `skill` tool with the exact skill name before taking task actions. Load all applicable skills, then follow their full instructions. This catalog contains summaries only; do not infer or follow a skill's instructions until it has been loaded.";
  const direct =
    update && missing
      ? 'A user may still invoke a skill directly; its <skill_content> block then appears in this conversation. Follow it, and do not call the `skill` tool for it.'
      : 'A user may also invoke a skill directly; its <skill_content> block then appears in this conversation. Follow it, and do not call the `skill` tool again for that skill.';
  return [
    '<system-reminder>',
    intro,
    '',
    '<available_skills>',
    ...entries.map((e) => '- `' + e.name + '`: ' + escape(e.description)),
    '</available_skills>',
    '',
    ...(incomplete
      ? [
          'Some skills could not be checked. Only confirmed skills are listed; a lower-priority definition of the same name may be selected when a preferred source is unavailable. Discovery will be retried on the next request.',
          '',
        ]
      : []),
    usage,
    direct,
    '</system-reminder>',
  ].join('\n');
}
function error(text: string, code = 'INVALID_ARGS'): ToolResult {
  const invalid = code === 'INVALID_ARGS';
  return {
    code,
    text: 'Error: ' + (invalid ? 'invalid arguments: ' : '') + text,
    [toolDetails]: { errorName: invalid ? 'ToolArgsError' : 'SkillError', omitErrorReason: true },
  };
}
export class SDKSkills {
  private readonly files: SkillFiles;
  constructor(private readonly config: SkillConfig) {
    this.files = new SkillFiles(config);
  }
  observe(path: string) {
    this.files.observe(path);
  }
  async messages(
    cwd: string,
    messages: UserMessage[],
    history: SkillHistory,
    id: () => string,
    signal: AbortSignal
  ) {
    const result: UserMessage[] = [];
    const add = (source: SkillSource, text: string) =>
      result.push({ id: id(), role: 'user', source, content: [{ type: 'text', text }] });
    const snapshot = await this.files.snapshot(cwd, signal);
    const next = catalog(snapshot, this.config.tool!, history);
    if (next) add(next, reminder(next));
    for (const name of gestures(messages)) {
      const doc = await this.files.load(snapshot, name, false, signal);
      if (typeof doc !== 'string') add({ kind: 'skill-invocation', name, form: 'instructions' }, content(doc));
    }
    signal.throwIfAborted();
    return result;
  }
  tool(cwd: () => string): Tool {
    return {
      definition: {
        type: 'function',
        function: {
          name: 'skill',
          description:
            'Load the full instructions for a skill. Call it before acting on a task that names or clearly matches a skill in the session skill catalog.',
          parameters: {
            type: 'object',
            properties: {
              name: { type: 'string', description: 'The exact skill name from the available skills list.' },
            },
            required: ['name'],
          },
        },
      },
      run: () => undefined,
      runContext: async (args, signal) => {
        if (!Object.hasOwn(args, 'name')) return error('missing required property "name"');
        const { name } = args;
        if (typeof name !== 'string') return error('"name" must be a string');
        if (!skillName(name)) return error('invalid skill name "' + name + '"');
        const snapshot = await this.files.snapshot(cwd(), signal);
        const doc = await this.files.load(snapshot, name, true, signal);
        if (typeof doc !== 'string') return content(doc);
        const reason =
          doc === 'SKILL_NOT_FOUND' ? 'unknown or no longer available' : 'not available for model invocation';
        return error('skill "' + name + '" is ' + reason, doc);
      },
    };
  }
}
