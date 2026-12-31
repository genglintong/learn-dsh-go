import { applicationRow, defaultDesktop, desktopPatch } from './app-rows.js';
import { officialOptions, type OfficialOptions, type OfficialProvider } from './official-provider.js';

import { accountOptions, type AccountOptions, type AccountProvider } from './account-provider.js';
import { type Catalog } from './discovery.js';
import { modelRefAllowed } from './credentials.js';
import type { CacheConfig } from './projection-cache.js';

import { readDepth, type DepthPolicy } from './sdk-tree.js';
import { DeliveryConfig, logPlugin, packagePlugin } from './sdk-delivery.js';
import { titleDefaults, configureTitle, titlePolicy, type TitleConfig } from './sdk-title.js';
import { WorkflowConfig } from './workflow-config.js';
import { ProgramConfig } from './ptc-config.js';
import { WebConfig, webPlugins } from './web-config.js';
import { mcpConfig, type MCPConfig } from './mcp-config.js';
import type { TeamConfig } from './team-board.js';

import { readTodoConfig, type TodoConfig } from './sdk-todo.js';
import { readRepeatConfig, type RepeatConfig } from './sdk-repetition.js';
import { addSpill, type SpillConfig } from './spill-store.js';
import { searchConfig } from './sdk-search.js';
import type { SearchOptions } from './search-format.js';

import { insertSkill, type SkillConfig } from './skill-files.js';

import { instructionConfig, type InstructionConfig } from './instruction-files.js';
import { fileConfig, type ProjectConfig } from './project-files.js';
import type { Row } from './profile-document.js';
import { readLayerFile } from './launcher-profile.js';
import { parse } from 'yaml';
import { Failure } from './errors.js';
import { sdkAcceptsImages } from './read-image.js';
import { maxRequestImageBytes, type RequestImagePolicy } from './request-image.js';
import { object } from './sdk-timeline.js';
import { CommandConfig } from './jobs-config.js';
import { pwshConfigured } from './pwsh-schema.js';
import { resolvePowerShell } from './pwsh.js';
import { bashPluginDescription, bashTerminalDefaults, type SDKBashOptions } from './sdk-bash.js';
import { insertApprovalPlugin, type SDKApprovalConfig } from './sdk-approval.js';
import { completePresetConfig, insertPresets, patchSandbox, type SDKPermissionConfig } from './sdk-permissions.js';
import type { SDKGoalConfig } from './sdk-goal.js';
import type { SDKPlanConfig } from './sdk-plan.js';
import { defaultImageUploadLimits, type ImageUploadLimits } from './attachments.js';
import type { SDKSessionPatch } from './sdk-native-timeline.js';

type CatalogModel = { images?: RequestImagePolicy; contextWindow?: number };
export type SDKModelCatalog = ReadonlyMap<string, CatalogModel>;
export type SDKDeepSeekConfig = {
  accountConfig?: AccountOptions; account?: AccountProvider;
  accountModels?: Catalog; accountImages?: SDKModelCatalog;
  options: OfficialOptions; official?: OfficialProvider; officialModels?: Catalog;
  apiKeyEnv?: string; catalog?: SDKModelCatalog };
import {PresetPlan,registryName,declName} from './sdk-presets.js';
export type SDKRuntimeConfig = {
  desktop?:import('./app-rows.js').Desktop;
  application?: string; profileDir?:string; entries?:Record<string,unknown>[]; acp?: import('./acp-input.js').ACPConfig;
  presetPlan?:PresetPlan; projection?:CacheConfig; workflow: WorkflowConfig; program: ProgramConfig; depth:DepthPolicy; delivery:DeliveryConfig; titles: TitleConfig; web: WebConfig; mcp?: MCPConfig[]; noMCPResources?: boolean; timed?: boolean; commands:CommandConfig; team?: TeamConfig; tasks?: TodoConfig; repeat?: RepeatConfig; spills?: SpillConfig; search?: SearchOptions; skills?: SkillConfig; compactCommand?: boolean; feedback?: boolean; exportCommand?: boolean; instructions?: InstructionConfig; fileConfig?: ProjectConfig; observeFiles?: boolean; controller?: boolean; subagents?: boolean; childProviders?: ('spawn' | 'fork')[]; childLimit?: number; childQuery?: boolean; childControls?: { interrupt: boolean }; deepSeek: SDKDeepSeekConfig; bash: SDKBashOptions; askUser?: boolean; questionTimeout?: number;
  approval?: SDKApprovalConfig; permissions: SDKPermissionConfig; permissionQuery?: boolean; goals: SDKGoalConfig; plan: SDKPlanConfig;
  imageLimits?: ImageUploadLimits; attachmentHome?: string; sessions?: SDKSessionPatch };

const invalid = () => new Failure('invalid_config');
const isPositiveInteger = (value: unknown): value is number =>
  typeof value === 'number' && Number.isSafeInteger(value) && value > 0;

function terminalPatch(values: Record<string, unknown>): typeof bashTerminalDefaults {
  const terminal = { ...bashTerminalDefaults, timeoutMs: 30_000 };
  for (const key of ['rows', 'cols', 'scrollbackLines', 'scrollbackMaxBytes', 'maxReadBytes'] as const) {
    if (!Object.hasOwn(values, key)) continue;
    const value = values[key];
    if (isPositiveInteger(value)) terminal[key] = value;
    else terminal.unavailable = true;
  }
  for (const key of ['idleSilenceMs', 'timeoutMs', 'disposeGraceMs', 'pollIntervalMs', 'handoffGraceMs', 'promptTailGraceMs'] as const) {
    if (!Object.hasOwn(values, key)) continue;
    const value = values[key];
    if ((isPositiveInteger(value) && value <= 0x7fffffff) || (key === 'promptTailGraceMs' && value === 0)) terminal[key] = value;
    else terminal.unavailable = true;
  }
  if (Object.hasOwn(values, 'backendType')) {
    if (typeof values.backendType === 'string' && values.backendType) terminal.backendType = values.backendType;
    else terminal.unavailable = true;
  }
  if (values.shellDialect === 'pwsh') {
    terminal.power = true;
    terminal.shellPath = resolvePowerShell();
    terminal.shellArgs = ['-NoLogo', '-NoProfile'];
  } else if (Object.hasOwn(values, 'shellDialect') && values.shellDialect !== 'bash') terminal.unavailable = true;
  if (Object.hasOwn(values, 'shellPath')) {
    if (typeof values.shellPath === 'string') terminal.shellPath = values.shellPath || terminal.shellPath;
    else terminal.unavailable = true;
  }
  if (Object.hasOwn(values, 'shellArgs')) {
    const args = values.shellArgs;
    if (Array.isArray(args) && args.every(arg => typeof arg === 'string')) {
      if (args.length) terminal.shellArgs = args;
    } else terminal.unavailable = true;
  }
  terminal.unavailable ||= terminal.maxReadBytes > terminal.scrollbackMaxBytes;
  terminal.unavailable ||= terminal.handoffGraceMs < terminal.pollIntervalMs
    || (terminal.promptTailGraceMs !== 0 && terminal.promptTailGraceMs < terminal.pollIntervalMs);
  if (Object.hasOwn(values, 'exactProbeAfterMs')) {
    const value = values.exactProbeAfterMs;
    terminal.unavailable ||= !isPositiveInteger(value) || value > 0x7fffffff;
  }
  return terminal;
}

function parseQuestion(fields:Record<string,unknown>){
  const mode = Object.hasOwn(fields, 'mode') ? fields.mode : 'legacy';
  const seconds = Object.hasOwn(fields, 'timeout') ? fields.timeout : 120;
  if (Object.keys(fields).some(key => key !== 'mode' && key !== 'timeout')
    || (mode !== 'legacy' && mode !== 'timed')
    || (seconds !== -1 && (!isPositiveInteger(seconds) || seconds > 2_147_483))) throw invalid();
  return mode === 'timed' ? seconds : 0;
}

export async function loadSDKConfig(paths: readonly string[], base?: string, changes: readonly Row[] = [], application?: string): Promise<SDKRuntimeConfig> {
  const approval: SDKApprovalConfig = {};
  const permissions: SDKPermissionConfig = {};
  const goals: SDKGoalConfig = { maxRounds: 256, blockedAfter: 3 };
  const plan: SDKPlanConfig = {};
  const windows = process.platform === 'win32';
  const active = new Map([['terminal-bash', !windows], ['terminal-pwsh', windows],
    ['persistent-bash', !windows], ['persistent-pwsh', windows]]);
  const tools: Record<string, SDKBashOptions> = {'persistent-bash': {}, 'persistent-pwsh': {power: true}};
  const terminals = {'terminal-bash': bashTerminalDefaults, 'terminal-pwsh': terminalPatch({shellDialect:'pwsh', timeoutMs:300000})};
  const config: SDKRuntimeConfig = { application, workflow:new WorkflowConfig(), program:new ProgramConfig(), depth:{}, delivery:new DeliveryConfig(), titles:titleDefaults(), web: new WebConfig(), commands:new CommandConfig(),deepSeek: { options:officialOptions() }, bash: {}, approval, permissions, goals, plan };
  if(application==='sdk')config.desktop=defaultDesktop();
  if (application === 'acp') config.acp = {provider:'deepseek-official', model:'deepseek-v4-flash', sessionListPageSize:100, images:false};
  const insertedPlugins = new Set<string>();
  let filesDisabled = false;
  let fileFields: Record<string, unknown> | undefined;
  const initial = base ? [base] : [];
  const deploymentMode=application==='sdk'||application==='acp'?process.env.DSH_PERMISSION_MODE:undefined;
  if(deploymentMode!==undefined&&!['read-only','workspace-write','danger-full-access'].includes(deploymentMode))throw invalid();
  if (changes.length) initial.push(JSON.stringify(changes));
  for (let i = 0; i < initial.length + paths.length; i++) {
    try {
      // Accept only the known storage root. Never evaluate patch expressions.
      const input = i < initial.length ? initial[i] : await readLayerFile(paths[i - initial.length]);
      const patch: unknown = parse(input!,{customTags:[{
        tag:'tag:yaml.org,2002:js',
        resolve(value:string){if(value!=="dshHomePath('storages')")throw invalid();return value}
      }]});
      if (!Array.isArray(patch)) throw invalid();
      for (const entry of patch) {
        if (object(entry) && Object.keys(entry).length === 1 && Array.isArray(entry.insert) && entry.insert.length) {
          for (const plugin of entry.insert) {
            if (!object(plugin) || typeof plugin.id !== 'string' || insertedPlugins.has(plugin.id)
              || Object.keys(plugin).some(key => key !== 'id' && key !== 'name' && key !== 'config')
              || (Object.hasOwn(plugin, 'config') && !object(plugin.config))) throw invalid();
            const { id } = plugin;
            if (plugin.name===registryName||plugin.name===declName) {
              (config.presetPlan??=new PresetPlan()).insert(plugin.name,id,object(plugin.config)?plugin.config:{});
              config.delivery.add(id,plugin.name);
              insertedPlugins.add(id);
              continue;
            }
            if (plugin.name === '@deepseek-ai/dsh-mcp-client') {
              if (!object(plugin.config) || !id) throw invalid();
              config.delivery.add(id, plugin.name);
              (config.mcp ??= []).push(mcpConfig(plugin.config, config.mcp));
              insertedPlugins.add(id);
              continue;
            }
            const name = '@deepseek-ai/dsh-' + (id === 'ptc-runtime' ? 'ptc-runtime-node' : id === 'session-title-llm' ? 'session-title-first-prompt-llm' : id === 'timeout-policy' ? 'tool-call-timeout-policy' : id === 'approval' ? 'user-approval' : id === 'permission' ? 'permission-presets' : id === 'tool-subagent-fork' ? 'tool-subagent' : id);
            if (plugin.name !== name) throw invalid();
            config.delivery.add(id, name);
            const fields = object(plugin.config) ? {...plugin.config} : {};
            if ('maxDepth' in fields && ['subagent','tool-subagent','tool-subagent-fork'].includes(id)) {
              const scope = id === 'subagent' ? 'shared' : id === 'tool-subagent' ? 'spawn' : 'fork';
              config.depth[scope] = readDepth(fields.maxDepth, scope !== 'shared');
              delete fields.maxDepth;
            }
            if (id === 'storage') {
              if (Object.keys(fields).length) throw invalid();
            } else if (id === 'storage-json') {
              if (Object.keys(fields).length !== 1 || fields.root !== "dshHomePath('storages')") throw invalid();
            } else if (id === 'storage-domain') {
              if (Object.keys(fields).length !== 1 || fields.backend !== 'json') throw invalid();
            } else if (id === 'session-projection-cache') {
              const {writeEveryEvents, writeIntervalMs} = fields;
              if (Object.keys(fields).length !== 2 || !isPositiveInteger(writeEveryEvents) ||
                !isPositiveInteger(writeIntervalMs) || writeEveryEvents>2147483647 || writeIntervalMs>2147483647) throw invalid();
              config.projection = {writeEveryEvents, writeIntervalMs};
            } else if (id === 'llm-deepseek-account') {
              config.deepSeek.accountConfig = accountOptions(fields);
            } else if (id === 'session-title-llm') {
              config.titles.llm = titlePolicy(fields);
            } else if (id === 'timeout-policy') {
              if (Object.keys(fields).length) throw invalid();
              config.timed = true;
            } else if (id === 'tool-todo') {
              config.tasks = readTodoConfig(fields);
            } else if (id === 'repeat-tool-reminder') {
              config.repeat = readRepeatConfig(fields);
            } else if (id === 'spill-local' || id === 'spill-policy') {
              addSpill(config.spills ??= {}, id, fields);
            } else if (id === 'tool-fs-search') {
              config.search = searchConfig(fields);
            } else if (id === 'skill' || id === 'tool-skill' || id === 'skill-filesystem') {
              config.skills ??= {};
              insertSkill(config.skills, id, fields);
            } else if (id === 'agent-instructions') {
              config.instructions = instructionConfig(fields);
            } else if (id === 'fs-observation-policy') {
              if (Object.keys(fields).length) throw invalid();
              config.observeFiles = true;
            } else if (id === 'user-questions') {
              if (plugin.config !== undefined) throw invalid();
            } else if (id === 'tool-ask-user') {
              config.questionTimeout = parseQuestion(fields);
            } else if (id === 'permission') {
              insertPresets(permissions, fields);
            } else if (id === 'plan-mode') {
              if (Object.keys(fields).length !== 1 || typeof fields.section !== 'string' || !fields.section.trim()) throw invalid();
              plan.section = fields.section;
            } else if (id === 'goal' || id === 'tool-goal') {
              const key = id === 'goal' ? 'defaultMaxGoalRounds' : 'blockedAfterConsecutiveRounds';
              if (Object.keys(fields).some(field => field !== key)) throw invalid();
              if (Object.hasOwn(fields, key)) {
                const value = fields[key];
                if (!isPositiveInteger(value)) throw invalid();
                if (id === 'goal') goals.maxRounds = value;
                else goals.blockedAfter = value;
              }
            } else if (id === 'agent-team') {
              const { maxTasks = 256, defaultEnabled = false, ...extra } = fields;
              if (!isPositiveInteger(maxTasks) || typeof defaultEnabled !== 'boolean' || Object.keys(extra).length) throw invalid();
              config.team = { maxTasks, defaultEnabled, tools: false };
            } else if (id === 'tool-agent-team') {
              if (Object.keys(fields).length) throw invalid();
            } else if (id === 'tool-subagent-fork') {
              if (Object.keys(fields).length !== 2 || fields.provider !== 'fork' || fields.toolName !== 'subagent_fork') throw invalid();
            } else if (id === 'subagent-fork-in-process') {
              if (Object.keys(fields).some(key => key !== 'providerName' || fields.providerName !== 'fork')) throw invalid();
            } else if (id === 'tool-subagent') {
              if (fields.provider !== 'spawn' || Object.keys(fields).some(k => k !== 'provider' && k !== 'toolName')
                || ('toolName' in fields && fields.toolName !== 'subagent')) throw invalid();
            } else if (id === 'subagent') {
              if (Object.keys(fields).some(k => k !== 'maxActiveSubagents')) throw invalid();
              if ('maxActiveSubagents' in fields) {
                if (!isPositiveInteger(fields.maxActiveSubagents)) throw invalid();
                config.childLimit = fields.maxActiveSubagents;
              }
            } else if (id === 'session-query-sqlite') {
              if (Object.keys(fields).length !== 2 || fields.path !== ':memory:' || fields.openAt !== 'never') throw invalid();
              config.childQuery = true;
            } else if (id === 'tool-subagent-control') {
              if (Object.keys(fields).some(k => k !== 'interrupt') ||
                ('interrupt' in fields && typeof fields.interrupt !== 'boolean')) throw invalid();
              config.childControls = { interrupt: fields.interrupt !== false };
            } else if (id === 'ptc-runtime' || id === 'tool-registry-ptc') {
              config.program.patch(id,fields);
            } else if(id==='workflow-ptc'||id==='tool-workflow') {
              config.workflow.patch(id,fields);
            } else if (webPlugins.includes(id)) {
              config.web.patch(id,fields);
            } else if (id === 'pwsh-sandbox' || id === 'pwsh-local' || id === 'tool-pwsh' || id === 'bash-sandbox' || id === 'bash-local' || id === 'shell-env' || id === 'tool-bash' || id === 'tool-jobs') {
              config.commands.patch(id,fields);
              if(id==='bash-local'||id==='pwsh-local') approval.bashLocal=true;
            } else if (id === 'subagent-spawn-in-process'
              || id === 'commands' || id === 'command-feedback' || id === 'session-log-export' || id === 'command-compact' || id === 'command-goal' || id === 'goal-round-driver') {
              if (Object.keys(fields).length) throw invalid();
            } else {
              const defaults=id==='approval'&&i===0&&deploymentMode==='danger-full-access'?{policy:'never'}:fields;
              await insertApprovalPlugin(approval, id, defaults);
            }
            insertedPlugins.add(id);
          }
          continue;
        }
        if (object(entry) && typeof entry.id === 'string') {
          if (config.desktop && applicationRow(entry.id)) {
            if (entry.id === 'tool-ask-user' && object(entry.config)) config.questionTimeout = parseQuestion(entry.config);
            desktopPatch(config.desktop,entry);
            continue;
          }
          if (entry.id === 'tool-fs') {
            if (Object.keys(entry).length < 2) throw invalid();
            for (const [key, value] of Object.entries(entry)) {
              if (key === 'id') continue;
              if (key === 'disabled' && typeof value === 'boolean') filesDisabled = value;
              else if (key === 'config' && object(value)) fileFields = value;
              else throw invalid();
            }
            continue;
          }
          if (base && ['otel','session-telemetry-otel','session-title-llm'].includes(entry.id)
            && entry.disabled === true && Object.keys(entry).length === 2) continue;
          if (entry.id === logPlugin || entry.id === packagePlugin) {
            config.delivery.configure(entry.id, entry);
            continue;
          }
          if (active.has(entry.id) && typeof entry.disabled === 'boolean' && Object.keys(entry).length === 2) {
            active.set(entry.id,!entry.disabled);
            continue;
          }
          if (typeof entry.disabled === 'boolean') config.delivery.disable(entry.id, entry.disabled);
          if (entry.id === 'tool-registry-native' && typeof entry.disabled === 'boolean' && Object.keys(entry).length===2) {
            config.program.nativeDisabled=entry.disabled;
            continue;
          }
        }

        if (object(entry) && entry.id === 'session-title' && Object.keys(entry).length === 2) {
          if (typeof entry.disabled === 'boolean') config.titles.disabled = entry.disabled;
          else if (object(entry.config)) configureTitle(config.titles,entry.config);
          else throw invalid();
          continue;
        }
        if (object(entry) && entry.id === 'mcp-resources' && Object.keys(entry).length === 2 && typeof entry.disabled === 'boolean') {
          config.noMCPResources = entry.disabled;
          continue;
        }
        if (!object(entry) || Object.keys(entry).length !== 2 || !object(entry.config)) throw invalid();
        if (entry.id === 'acp' && config.acp) {
          for (const [key,value] of Object.entries(entry.config)) {
            if ((key === 'model' || key === 'provider') && typeof value === 'string' && value.trim()) config.acp[key]=value;
            else if (key === 'sessionListPageSize' && typeof value === 'number' && Number.isSafeInteger(value) && value>0)
              config.acp.sessionListPageSize=value;
            else throw invalid();
          }
          continue;
        }
        if(entry.id==='jobs'){config.commands.patch('jobs',entry.config);continue;}
        if (entry.id === 'sessions') {
          const { root, compression } = entry.config;
          if (Object.keys(entry.config).some(key => key !== 'root' && key !== 'compression') ||
              (Object.hasOwn(entry.config, 'root') && (typeof root !== 'string' || !root || root.includes('\0'))) ||
              (Object.hasOwn(entry.config, 'compression') && compression !== 'none' && compression !== 'zstd')) throw invalid();
          config.sessions = { ...config.sessions, ...entry.config };
          continue;
        }
        if (entry.id === 'terminal-bash'||entry.id === 'terminal-pwsh') {
          terminals[entry.id] = terminalPatch(entry.config);
          continue;
        }
        if (entry.id === 'sandbox-policy') {
          patchSandbox(permissions, i===0&&deploymentMode?{...entry.config,mode:deploymentMode}:entry.config);
          continue;
        }
        if (entry.id === 'attachment-local') {
          const limits = { ...defaultImageUploadLimits };
          let home: string | undefined;
          for (const [key, value] of Object.entries(entry.config)) {
            if (key === 'dshHome') {
              if (typeof value !== 'string') throw invalid();
              home = value;
              continue;
            }
            if (!Object.hasOwn(limits, key) || !isPositiveInteger(value)) throw invalid();
            limits[key as keyof ImageUploadLimits] = value;
          }
          config.imageLimits = limits;
          config.attachmentHome = home;
          continue;
        }
        if (!Object.keys(entry.config).length) throw invalid();
        if (entry.id === 'persistent-bash' || entry.id === 'persistent-pwsh') {
          // The profile adds its own description. Patching the plugin replaces that bundle config.
          const power = entry.id === 'persistent-pwsh';
          const tool: SDKBashOptions = { power, description: power ? pwshConfigured : bashPluginDescription };
          tools[entry.id] = tool;
          for (const [key, value] of Object.entries(entry.config)) {
            if (key === 'description' && typeof value === 'string' && value.trim()) tool.description = value;
            else if (key === 'backendType' && typeof value === 'string' && value.trim()) tool.backendType = value;
            else if (key === 'timeoutMs' && isPositiveInteger(value) && value <= 0x7fffffff) tool.timeoutMs = value;
            else if (key === 'maxOutputChars' && isPositiveInteger(value)) tool.maxOutputChars = value;
            else throw invalid();
          }
          continue;
        }
        if (entry.id !== 'llm-deepseek') throw invalid();
        const {apiKeyEnv,...rest}=entry.config;
        if (Object.hasOwn(entry.config, 'apiKeyEnv')) {
          if (typeof apiKeyEnv !== 'string' || !modelRefAllowed(apiKeyEnv)) throw invalid();
          config.deepSeek.apiKeyEnv = apiKeyEnv;
        }
        config.deepSeek.options=officialOptions(rest);
      }
    } catch {
      throw invalid();
    }
  }
  if (config.skills && !config.skills.cacheLimit) throw invalid();
  if ((insertedPlugins.has('storage-json') && !insertedPlugins.has('storage')) ||
    (insertedPlugins.has('storage-domain') && !insertedPlugins.has('storage-json')) ||
    (config.projection && !insertedPlugins.has('storage-domain'))) throw invalid();
  const spawn = insertedPlugins.has('tool-subagent');
  const fork = insertedPlugins.has('tool-subagent-fork');
  config.subagents = spawn || fork || config.workflow.installed;
  if (config.workflow.enabled&&!config.workflow.installed || config.workflow.installed&&!config.program.runtime) throw invalid();
  if ((spawn || config.workflow.installed) !== insertedPlugins.has('subagent-spawn-in-process') || fork !== insertedPlugins.has('subagent-fork-in-process') ||
      config.subagents !== insertedPlugins.has('subagent') || (!config.subagents && config.childControls)) throw invalid();
  if (config.team) {
    if (!config.subagents) throw invalid();
    config.team.tools = insertedPlugins.has('tool-agent-team');
  } else if (insertedPlugins.has('tool-agent-team')) throw invalid();
  config.childProviders = [];
  if (spawn) config.childProviders.push('spawn');
  if (fork) config.childProviders.push('fork');
  config.askUser = !config.desktop?.disabled.has('tool-ask-user') && (application === 'sdk' || insertedPlugins.has('user-questions') && insertedPlugins.has('tool-ask-user'));
  plan.command = !!plan.section && insertedPlugins.has('commands');
  plan.questions = insertedPlugins.has('user-questions');
  config.feedback = insertedPlugins.has('commands') && insertedPlugins.has('command-feedback');
  config.exportCommand = insertedPlugins.has('commands') && insertedPlugins.has('session-log-export');
  config.compactCommand = insertedPlugins.has('commands') && insertedPlugins.has('command-compact');
  config.permissionQuery = insertedPlugins.has('commands') && permissions.presets !== undefined;
  if (insertedPlugins.has('goal')) {
    goals.query = insertedPlugins.has('commands') && insertedPlugins.has('command-goal');
    goals.driver = insertedPlugins.has('goal-round-driver');
    goals.tools = insertedPlugins.has('tool-goal');
  }
  // Resolve each pair after disabled flags and replacement config have been applied.
  config.delivery.disable('terminal-bash',!active.get('terminal-bash') && !active.get('terminal-pwsh'));
  config.delivery.disable('tool-bash-persistent',!active.get('persistent-bash'));
  config.delivery.disable('tool-pwsh-persistent',!active.get('persistent-pwsh'));
  config.commands.disabledPersistent = !active.get('persistent-bash') && !active.get('persistent-pwsh');
  if(active.get('persistent-bash') && active.get('persistent-pwsh')) throw invalid();
  if(!config.commands.disabledPersistent){
    config.bash = tools[active.get('persistent-pwsh') ? 'persistent-pwsh' : 'persistent-bash']!;
    const pair = Object.entries(terminals).find(([id,t])=>active.get(id) && t.power === !!config.bash.power && t.backendType === (config.bash.backendType ?? 'shell'));
    config.bash.terminal = pair?.[1] ?? {...bashTerminalDefaults,unavailable:true};
  }

  if (config.commands.waitTimeoutMs > config.commands.maxWaitTimeoutMs) throw invalid();
  if(config.commands.independent && (!config.commands.disabledPersistent || !config.commands.local || !config.commands.env || config.commands.power !== (insertedPlugins.has('pwsh-local')||insertedPlugins.has('pwsh-sandbox'))))throw invalid();
  if (permissions.presets) {
    if (!insertedPlugins.has('bash-sandbox') && !insertedPlugins.has('pwsh-sandbox') || insertedPlugins.has('pwsh-local') || insertedPlugins.has('bash-local') || !approval.policy) throw invalid();
    completePresetConfig(permissions, approval.policy);
  }
  approval.bashLocal ||= insertedPlugins.has('bash-sandbox') || insertedPlugins.has('pwsh-sandbox');
  config.program.validate();
  // An absent config in sdk-minimal still exposes read_image. An explicitly
  // disabled file plugin must expose none, including after a config change.
  if (filesDisabled) {
    config.delivery.disable('tool-fs', true);
    config.fileConfig = fileConfig({
      read: false, readImage: false, write: false, edit: false, applyPatch: false,
    });
  } else if (fileFields) config.fileConfig = fileConfig(fileFields);
  return config;
}

export function sdkImagePolicy(catalog: SDKModelCatalog | undefined, model: string): RequestImagePolicy | undefined {
  if (catalog) return catalog.get(model)?.images;
  return sdkAcceptsImages(model) ? {} : undefined;
}
