import { Registry, type Module, type Definition, type Defaults, type Binding, projection } from './preset.js';
import { Failure } from './errors.js';
import { type SDKEventRow, type Fields, object } from './sdk-timeline.js';

export const registryID = 'agent-preset-registry',
  registryName = '@deepseek-ai/dsh-agent-preset-registry',
  declName = '@deepseek-ai/dsh-agent-preset';
const invalid = () => new Failure('invalid_config');
function hostModules(): Record<string, Module> {
  const prefix = '@deepseek-ai/dsh-';
  const table: Record<string, string[]> = {
    'tool-todo': ['todo_write'],
    'tool-fs-search': ['glob', 'grep'],
    'tool-web': ['web_fetch', 'web_search'],
    'tool-skill': ['skill'],
    'tool-ask-user': ['ask_user_question'],
    'tool-subagent-control': ['list_agents', 'send_message', 'wait_agent', 'interrupt_agent'],
    'tool-agent-team': ['team_task_create', 'team_task_get', 'team_task_list', 'team_task_update'],
    'tool-goal': ['get_goal', 'create_goal', 'update_goal'],
    'tool-jobs': ['job_list', 'job_output', 'job_kill'],
    'tool-bash': ['bash'],
    'tool-bash-persistent': ['bash'],
    'tool-pwsh': ['pwsh'],
    'tool-pwsh-persistent': ['pwsh'],
    'tool-workflow': ['workflow', 'structured_output'],
    'tool-registry-ptc': ['run_code'],
  };
  const modules: Record<string, Module> = Object.fromEntries(
    Object.entries(table).map(([key, tools]) => [prefix + key, { start: () => ({ tools }) }])
  );
  modules[prefix + 'tool-subagent'] = {
    start: ({ provider, toolName }) => {
      if (provider === 'spawn' && (toolName == null || toolName === 'subagent')) return { tools: ['subagent'] };
      if (provider === 'fork' && toolName === 'subagent_fork') return { tools: ['subagent_fork'] };
      throw invalid();
    },
  };
  modules[prefix + 'persona'] = {
    start: (cfg) => {
      if (typeof cfg.prefix !== 'string' || !cfg.prefix.trim()) throw invalid();
      return { sections: [cfg.prefix] };
    },
  };
  modules[prefix + 'tool-fs'] = {
    start: (cfg) => {
      const tools: string[] = [];
      for (const [key, tool] of Object.entries({
        read: 'read',
        readImage: 'read_image',
        write: 'write',
        edit: 'edit',
        applyPatch: 'apply_patch',
      })) {
        if (cfg[key] === undefined || cfg[key] === true) tools.push(tool);
        else if (cfg[key] !== false) throw invalid();
      }
      return { tools };
    },
  };
  return modules;
}

export class PresetPlan {
  defaults?: Defaults;
  private definitions: Definition[] = [];
  insert(name: string, id: string, cfg: Fields) {
    if (name === registryName) {
      if (
        this.defaults ||
        id !== registryID ||
        Object.entries(cfg).some(([k, v]) => !['default', 'selectedDefault'].includes(k) || typeof v !== 'string')
      )
        throw invalid();
      this.defaults = { ...cfg };
      return;
    }
    if (
      name !== declName ||
      !id ||
      typeof cfg.id !== 'string' ||
      !cfg.id.trim() ||
      !Array.isArray(cfg.plugins) ||
      Object.keys(cfg).some((k) => !['id', 'name', 'description', 'order', 'plugins'].includes(k)) ||
      [cfg.name, cfg.description].some((v) => v !== undefined && typeof v !== 'string') ||
      (cfg.order !== undefined && typeof cfg.order !== 'number') ||
      this.definitions.some((d) => d.id === cfg.id)
    )
      throw invalid();
    this.definitions.push(cfg as Definition);
  }
  async build() {
    if (!this.defaults) throw invalid();
    const r = new Registry({ ...this.defaults }, hostModules());
    try {
      for (const d of this.definitions) await r.register(d);
      return r;
    } catch {
      r.close();
      throw invalid();
    }
  }
}
export function restorePreset(r: Registry, initial: string | undefined, rows: SDKEventRow[], parent?: Binding) {
  if (parent) return parent.composeFrom();
  let chosen: string | null = initial ?? null;
  for (const { event } of rows) {
    if (event.type !== 'agent-preset/selected') continue;
    if (!object(event.data) || typeof event.data.agentPreset !== 'string' || !event.data.agentPreset)
      throw new Failure('session_corrupt');
    chosen = projection.apply(chosen, event);
  }
  const name = chosen ?? r.defaultId;
  return r.mount(name, name ?? null);
}
