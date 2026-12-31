import { Failure } from './errors.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';

const corrupt = (): never => { throw new Failure('session_corrupt'); };
const v3BlockTypes = new Set(['text', 'reasoning', 'image', 'file', 'tool-call', 'tool-result']);
const canonicalProducers = new Set([
  'agent-instructions', 'session-reference', 'team-message', 'goal', 'skill-invocation', 'skill-catalog',
  'coordinator', 'subagent-report', 'subagent-settled', 'webhook', 'agent-message', 'model-selection',
  'plan-mode', 'time-context', 'tmux-context', 'user-approval', 'repeat-tool-reminder', 'tool-cordis',
  'cordis-host-runner', 'tool-goal', 'tool-jobs', 'hooks-codex', 'hooks-claude-code', 'schedule', 'dsh-session-title-llm',
]);

function producer(plugin: string, role: unknown): string {
  switch (plugin) {
    case 'compact': return 'compact-checkpoint';
    case 'tools-code-mode':
    case 'tools-ptc': return 'ptc-mode';
    case 'dsh-compaction-basic': return 'compact-basic';
    case '@deepseek-ai/dsh-system-prompt': return role === 'system' ? 'system-prompt' : 'runtime-context';
    default: return canonicalProducers.has(plugin) ? plugin : 'plugin:' + plugin;
  }
}

function liftToolResult(message: Fields, source: Fields): Fields {
  const { id, role: _role, source: _source, content, ...outer } = message;
  if (typeof id !== 'string' || !id || source.kind !== 'tool' || typeof source.callId !== 'string' || !source.callId ||
      !Array.isArray(content) || content.length !== 1 || !object(content[0])) return corrupt();
  const wrapper: Fields = content[0];
  const { type, toolCallId, content: result, isError, ...inner } = wrapper;
  if (type !== 'tool-result' || toolCallId !== source.callId || !Array.isArray(result) ||
      (Object.hasOwn(wrapper, 'isError') && typeof isError !== 'boolean')) return corrupt();
  if (result.some(block => object(block) && block.type === 'tool-result')) throw new Failure('session_format_unsupported');
  return {
    id, role: 'tool', source, toolCallId, content: result,
    ...(isError === undefined ? {} : { isError }),
    ...Object.fromEntries(Object.entries(outer).map(([key, value]) => ['plugin:message:' + key, value])),
    ...Object.fromEntries(Object.entries(inner).map(([key, value]) => ['plugin:result:' + key, value])),
  };
}

function migrateMessage(value: unknown, toolResult = false): Fields {
  if (!object(value) || !object(value.source)) return corrupt();
  let source = value.source;
  if (source.kind === 'plugin') {
    const { plugin, ...fields } = source;
    if (typeof plugin !== 'string') return corrupt();
    source = { ...fields, kind: producer(plugin, value.role) };
  }
  const message = toolResult && value.role === 'user' ? liftToolResult(value, source) : { ...value, source };
  if (!Array.isArray(message.content)) return corrupt();
  const content = message.content.map(block => {
    if (!object(block) || typeof block.type !== 'string') return corrupt();
    return v3BlockTypes.has(block.type) ? block : { ...block, type: 'plugin:' + block.type };
  });
  return { ...message, content };
}

export function migrateV3MessageData(event: SDKEvent): Fields {
  const data = event.data;
  switch (event.type) {
    case 'user/message': return migrateMessage(data);
    case 'system/message':
    case 'assistant/message':
    case 'tool/result':
      return { ...data, message: migrateMessage(data.message, event.type === 'tool/result') };
    case 'agent/inbox/spliced':
    case 'session/title-llm-request': {
      const key = event.type === 'agent/inbox/spliced' ? 'inserted' : 'messages';
      const messages = data[key];
      if (!Array.isArray(messages)) return corrupt();
      return { ...data, [key]: messages.map(message => migrateMessage(message)) };
    }
    case 'request/header':
      if (object(data.header) && Array.isArray(data.header.tools) &&
          data.header.tools.some(tool => object(tool) && Object.hasOwn(tool, 'deferLoading'))) {
        throw new Failure('session_format_unsupported');
      }
      return data;
    default: return data;
  }
}
