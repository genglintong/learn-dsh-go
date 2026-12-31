import { checkedTool, invalidArgs } from './tool-input.js';
import { toolDetails, toolAborted, type ToolResult } from './tools.js';
import { pluginSpecs } from './plugin-schema.js';
import { withNextStep } from './plugin-tool-result.js';
import { getDshRuntimeVersion, validatePluginVersionExemption, type Change } from './plugin-profile.js';
import { publicInstall } from './sdk-packages.js';
import { safeEntry, packageName } from './plugin-inventory.js';
import { publicPluginChange, type SDKPlugins } from './sdk-plugins.js';
import type { Fields } from './sdk-timeline.js';

type Permission = (id: string, reason: string, signal: AbortSignal) => Promise<ToolResult | undefined>;
const result = (value: unknown) => ({ text: JSON.stringify(value) });

function reason(args: Fields) {
  const detail: Fields = { action: args.action };
  if (typeof args.target === 'string') {
    if (safeEntry(args.target) || packageName(args.target)) detail.target = args.target;
    else
      try {
        validatePluginVersionExemption(args.target, getDshRuntimeVersion());
        detail.target = args.target;
      } catch {
        /* Omit paths and registry inputs. */
      }
  }
  for (const key of ['limit', 'offset', 'enabled', 'acceptRisk'])
    if (args[key] !== undefined) detail[key] = args[key];
  if (args.runtimeVersion === getDshRuntimeVersion()) detail.runtimeVersion = args.runtimeVersion;
  return (
    'escalate sandbox to danger-full-access: plugin_manager ' +
    JSON.stringify(detail) +
    '. Profile changes persist across sessions; installed Host code runs outside the workspace sandbox.'
  );
}
function denied(code?: string): ToolResult {
  const suffix =
    code === 'APPROVAL_REJECTED' ? 'REJECTED' : code === 'APPROVAL_CANCELLED' ? 'CANCELLED' : 'UNAVAILABLE';
  const message = {
    REJECTED:
      'the user rejected escalating this plugin management operation to "danger-full-access"; it stays denied, so stop and explain instead of working around it',
    CANCELLED: 'approval for escalating to "danger-full-access" was cancelled',
    UNAVAILABLE:
      'sandbox escalation to "danger-full-access" requires approval, but no approval channel is available',
  }[suffix];
  return {
    code: 'SANDBOX_ESCALATION_' + suffix,
    text: 'Error: ' + message,
    [toolDetails]: { errorName: 'SandboxEscalationError', omitErrorReason: true },
  };
}
async function page(host: SDKPlugins, args: Fields) {
  const offset = args.offset ?? 0,
    limit = args.limit ?? 25;
  if (
    typeof offset !== 'number' ||
    !Number.isInteger(offset) ||
    offset < 0 ||
    typeof limit !== 'number' ||
    !Number.isInteger(limit) ||
    limit < 1 ||
    limit > 100
  )
    return invalidArgs('offset must be a non-negative integer and limit must be an integer from 1 to 100');
  const rows =
    args.action === 'list_plugins'
      ? await host.manager.listPublicPlugins()
      : await host.manager.listPublicBundles();
  const entries = rows.slice(offset, offset + limit).map((row) => {
    const visible: Fields = { ...row };
    delete visible.meta;
    if (Array.isArray(visible.rows)) {
      delete visible.update;
      delete visible.listedByDefault;
      visible.rows = visible.rows.map(({ meta, ...declaration }) => declaration);
    }
    return visible;
  });
  const next = offset + entries.length;
  return result({ entries, total: rows.length, nextOffset: next < rows.length ? next : null });
}
async function run(host: SDKPlugins, args: Fields, signal: AbortSignal): Promise<ToolResult> {
  const { target, action, enabled, runtimeVersion } = args;
  const m = host.manager;
  let receipt: Change;
  switch (action) {
    case 'list_plugins':
    case 'list_bundles':
      return page(host, args);
    case 'list_version_exemptions':
      return result({ runtimeVersion: getDshRuntimeVersion(), ...m.listVersionExemptions() });
    case 'set_plugin':
    case 'set_bundle':
      if (typeof target !== 'string' || typeof enabled !== 'boolean')
        return invalidArgs('target and enabled are required');
      receipt = await (action === 'set_plugin'
        ? m.setPluginEnabled(target, enabled)
        : m.setBundleEnabled(target, enabled));
      break;
    case 'set_version_exemption':
      if (typeof target !== 'string' || typeof runtimeVersion !== 'string' || typeof enabled !== 'boolean')
        return invalidArgs('target package-name@version, runtimeVersion, and enabled are required');
      receipt = await m.setVersionExemption(target, runtimeVersion, enabled, args.acceptRisk === true);
      break;
    case 'remove_bundle':
      if (typeof target !== 'string') return invalidArgs('target bundle name is required');
      receipt = await m.removeBundle(target);
      break;
    case 'install_bundle': {
      if (typeof target !== 'string') return invalidArgs('target package spec is required');
      let file;
      try {
        if (args.registry !== undefined || args.approvedBuilds !== undefined) throw new Error();
        file = host.archives.file(target);
      } catch {
        return invalidArgs('only a configured local archive without registry or build overrides is supported');
      }
      receipt = publicInstall(
        await m.installBundle(file, { signal, ...(typeof enabled === 'boolean' ? { enabled } : {}) })
      );
      break;
    }
    default:
      return invalidArgs('unknown plugin management action');
  }
  return result(withNextStep(publicPluginChange(receipt)));
}
export function pluginTool(host: SDKPlugins, full: () => boolean, approve: Permission) {
  return checkedTool(pluginSpecs[0], async (args, signal, id) => {
    if (!full()) {
      const answer = await approve(id, reason(args), signal).catch(() => ({ code: 'APPROVAL_UNAVAILABLE' }));
      if (answer) return denied(answer.code);
    }
    if (signal.aborted) return toolAborted;
    try {
      return await run(host, args, signal);
    } catch {
      return {
        code: 'TOOL_ERROR',
        text: 'Error: plugin management operation unavailable',
        [toolDetails]: { errorName: 'Error', omitErrorReason: true },
      };
    }
  });
}
