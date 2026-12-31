import { Failure } from './errors.js';
import { toolDetails, type Tool, type ToolResult } from './tools.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';

type Item = { content: string; status: 'pending' | 'in_progress' | 'completed' };
export type TodoConfig = { parallel: boolean; enabled: boolean; interval: number; max: number };
export type TaskSource = {
  kind: 'todo-reminder';
  form: 'snapshot';
  sections: [{ name: 'todo-reminder'; text: string }];
};
const states = ['pending', 'in_progress', 'completed'];
const header =
  '<system-reminder>\nAn open task list has remained unchanged while the work continued. Reconcile it with actual progress before proceeding when the list is still useful. Invoke `todo_write` with `todos` set to the entire replacement array: move finished work to `completed` as soon as it finishes, mark work currently underway `in_progress`, and leave later work `pending`. Rebuild the array when its items no longer match the task. If tracking adds no value, clear the recorded list with `todos: []`. Keep this maintenance note out of the response to the user.\n\nCurrent todo list:';
const omitted =
  '[todo items outside this excerpt omitted; rebuild or clear the list instead of guessing their contents]';
const render = (lines: string[]) => [header, ...lines, '</system-reminder>'].join('\n');
const floor = render([omitted]).length;
const positive = (v: unknown, min: number): v is number =>
  typeof v === 'number' && Number.isSafeInteger(v) && v >= min;

export function readTodoConfig(c: Fields): TodoConfig {
  const { allowParallelInProgress: parallel, reminder = {}, ...rest } = c;
  if (typeof parallel !== 'boolean' || !object(reminder) || Object.keys(rest).length)
    throw new Failure('invalid_config');
  const { enabled = false, intervalSteps: interval = 64, maxReminderChars: max = 16384, ...other } = reminder;
  if (typeof enabled !== 'boolean' || !positive(interval, 1) || !positive(max, floor) || Object.keys(other).length)
    throw new Failure('invalid_config');
  return { parallel, enabled, interval, max };
}
export function validTaskSource(source: Fields, text?: string): source is Fields & TaskSource {
  return (
    source.kind === 'todo-reminder' &&
    source.form === 'snapshot' &&
    Array.isArray(source.sections) &&
    source.sections.length === 1 &&
    source.sections[0]?.name === 'todo-reminder' &&
    source.sections[0]?.text === text
  );
}
function itemShape(v: unknown): v is Item {
  return object(v) && typeof v.content === 'string' && typeof v.status === 'string' && states.includes(v.status);
}
function parseTasks(args: Fields, parallel: boolean): Item[] | string {
  if (!('todos' in args)) return 'missing required property "todos"';
  if (!Array.isArray(args.todos)) return '"todos" must be an array';
  const list: Item[] = [];
  const issues: string[] = [];
  const keys = ['content', 'status'];
  for (const [index, raw] of args.todos.entries()) {
    const path = 'todos[' + index + ']';
    if (!object(raw)) {
      issues.push('"' + path + '" must be an object');
      continue;
    }
    for (const key of keys)
      if (!Object.hasOwn(raw, key)) issues.push('missing required property "' + path + '.' + key + '"');
    for (const key of keys) {
      if (!Object.hasOwn(raw, key)) continue;
      const field = '"' + path + '.' + key + '"';
      if (typeof raw[key] !== 'string') issues.push(field + ' must be a string');
      else if (key === 'status' && !states.includes(raw[key]))
        issues.push(field + ' must be one of ' + JSON.stringify(states));
    }
    for (const key of Object.keys(raw))
      if (!keys.includes(key))
        issues.push('"' + path + '.' + key + '" is not a declared property (additionalProperties: false)');
    if (itemShape(raw)) list.push({ content: raw.content.trim(), status: raw.status });
  }
  if (issues.length) return issues.join('; ');
  const seen = new Set<string>();
  let active = 0;
  for (const [index, t] of list.entries()) {
    if (!t.content) return 'todos[' + index + '].content must be a non-empty string';
    if (seen.has(t.content)) return 'todos[' + index + '].content duplicates ' + JSON.stringify(t.content);
    seen.add(t.content);
    if (t.status === 'in_progress') active++;
  }
  if (!parallel && active > 1) return 'at most one task may be in_progress (got ' + active + ')';
  return list;
}

export function todoTool(config: TodoConfig, write: (todos: Item[]) => Promise<unknown>): Tool {
  const middle = config.parallel
    ? 'While work remains, keep the todos being worked on `in_progress`, several only when work runs in parallel. '
    : 'While work remains, keep exactly one todo `in_progress`. ';
  return {
    definition: {
      type: 'function',
      function: {
        name: 'todo_write',
        description:
          'Record and update a task list to plan multi-step work and show progress; skip it for trivial single-step tasks. Add one todo per concrete step before you start. ' +
          middle +
          'Mark each todo `completed` as soon as it is done.',
        parameters: {
          type: 'object',
          required: ['todos'],
          properties: {
            todos: {
              type: 'array',
              description: 'The COMPLETE task list, replacing any previous list.',
              items: {
                type: 'object',
                additionalProperties: false,
                required: ['content', 'status'],
                properties: {
                  content: { type: 'string', description: 'What the task is — a short imperative line.' },
                  status: {
                    type: 'string',
                    description: 'pending (not started) | in_progress (now) | completed (done).',
                    enum: [...states],
                  },
                },
              },
            },
          },
        },
      },
    },
    run: () => undefined,
    async runContext(args, signal): Promise<ToolResult> {
      const items = parseTasks(args, config.parallel);
      if (typeof items === 'string')
        return {
          text: 'Error: invalid arguments: ' + items,
          code: 'INVALID_ARGS',
          [toolDetails]: { errorName: 'ToolArgsError', omitErrorReason: true },
        };
      if (signal.aborted) return { text: 'Error: tool call aborted', code: 'ABORTED' };
      await write(items);
      const [pending, active, done] = states.map((status) => items.filter((t) => t.status === status).length);
      return {
        text: 'Updated todo list: ' + pending + ' pending, ' + active + ' in progress, ' + done + ' completed.',
      };
    },
  };
}

// This state is derived from events, in contrast to the transient repeat chain.
export class TaskSnapshot {
  visible: Item[] | null = null;
  private pending: Item[] | null = null;
  private replies = 0;
  apply({ type, data }: SDKEvent) {
    if (type === 'turn/start') this.visible = null;
    if (type === 'todo/write') {
      if (!Array.isArray(data.todos) || !data.todos.every((item) => itemShape(item) && item.content))
        throw new Failure('session_corrupt');
      this.visible = data.todos;
      this.pending = data.todos.some((t) => t.status !== 'completed') ? data.todos : null;
      this.replies = 0;
    }
    if (type === 'user/message' && object(data.source) && data.source.kind === 'todo-reminder') this.replies = 0;
    if (type === 'assistant/message' && this.pending) this.replies++;
  }
  due(config: TodoConfig | undefined) {
    if (!config?.enabled || !this.pending || this.replies < config.interval) return;
    const lines = this.pending.map((t, i) => String(i + 1) + '. [' + t.status + '] ' + JSON.stringify(t.content));
    const all = render(lines);
    if (all.length <= config.max) return all;
    const first = this.pending.findIndex((t) => t.status !== 'completed');
    let left = first,
      right = first,
      budget = config.max - floor;
    const accept = (line: string) => {
      if (1 + line.length > budget) return false;
      budget -= 1 + line.length;
      return true;
    };
    if (accept(lines[first])) {
      right++;
      if (left && accept(lines[left - 1])) left--;
      while (right < lines.length && accept(lines[right])) right++;
      while (left && accept(lines[left - 1])) left--;
    }
    return render([...lines.slice(left, right), omitted]);
  }
}
