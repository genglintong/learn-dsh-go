import type { Change } from './plugin-profile.js';

const errorSteps: Readonly<Record<string, string>> = {
  'management-required': 'This entry belongs to plugin management itself and cannot be changed.',
  unaddressable:
    'This entry has no unique profile patch target; tell the user to edit the profile patch file directly.',
  'unknown-plugin': 'Call list_plugins and retry with an exact entryId.',
  'invalid-spec': 'Retry with an npm package name, a git URL, a tarball URL, or an absolute local directory.',
  'already-installed':
    'The package is already installed. To reload its files after an in-place change, call set_plugin with enabled true on its entry from list_plugins; to install another version, call remove_bundle first, then install_bundle again.',
  'ambiguous-install':
    'The dependency change named no single package; call list_bundles to see what was installed.',
  'not-bundle':
    'The package declares no dsh.bundle and cannot be managed as a plugin; install a DSH plugin bundle instead.',
  'not-removable': 'Call list_bundles; only bundles marked removable can be removed.',
  'stop-profile':
    'This profile runs without HMR; tell the user to stop DSH and run `dsh plugin --profile <profile> remove <bundle>`.',
  'bundle-in-use':
    'Call list_plugins, disable the entries from other layers that still use this bundle, then retry.',
  'stale-approval': 'Call install_bundle again without approvedBuilds to read the current pendingBuilds.',
  'incompatible-version':
    "Install a version compatible with the running DSH. A version exemption needs the user's explicit acceptance of crash and data-loss risk.",
  'unsupported-platform':
    'This bundle cannot run on the current Host platform; ask the user to use a supported Host.',
  'unexpected-package':
    'The source installed another package or version than requested and was rolled back; report this to the user.',
  'operation-error': 'Report the diagnostic to the user; retry only after its cause is addressed.',
};
const failureSteps: Readonly<Record<string, string>> = {
  'pnpm-missing': 'pnpm is not available to DSH; tell the user to install pnpm.',
  timeout: 'Retry, or retry with another registry.',
  'not-found': 'Check the package name and version with the user, then retry.',
  'no-matching-version': 'Retry with a published version.',
  network: 'Retry later or pass another registry.',
  'disk-full': 'Tell the user to free disk space, then retry.',
  permission: 'Tell the user DSH cannot write the profile directory; retry after they fix its permissions.',
  'build-blocked':
    'Ask the user whether to allow the install scripts of the packages in pendingBuilds; if they approve, retry with approvedBuilds.',
};
const restartSteps: Readonly<Record<string, string>> = {
  'no-hmr': 'this profile applies changes only at startup',
  'package-moved':
    'an installed package now resolves to another directory, or the change replaces a package the DSH installation provides; remove a package before installing it from another location',
  'host-module': 'the change reaches modules DSH itself loaded',
  'unmanaged-plugin': 'the change reaches a plugin running outside the plugin list',
  'module-comparison': 'DSH could not compare loaded plugins with their files',
};

export function withNextStep(r: Change) {
  let nextStep: string;
  switch (r.application) {
    case 'applied':
      return r;
    case 'overridden':
      nextStep =
        'Saved, but a higher-priority layer such as the agent preset overrides it; tell the user it is not in effect.';
      break;
    case 'cancelled':
      nextStep = 'The installation was cancelled and its files restored; nothing changed.';
      break;
    case 'restart-required': {
      const why = r.restartReason && restartSteps[r.restartReason];
      nextStep = 'Tell the user to restart DSH to apply this change' + (why ? ': ' + why : '') + '.';
      break;
    }
    default: {
      const code = r.error?.code ?? 'operation-error';
      const kind = code === 'operation-error' ? r.packageResult?.kind : undefined;
      nextStep = (kind ? failureSteps[kind] : undefined) ?? errorSteps[code] ?? errorSteps['operation-error'];
    }
  }
  return { ...r, nextStep };
}
