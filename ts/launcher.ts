import { join } from 'node:path';
import { homedir } from 'node:os';
import { Failure } from './errors.js';
import { parseLauncher } from './launcher-args.js';
import type { Diagnostic } from './launcher-schema.js';
import type { Row } from './profile-document.js';

const help = `Usage: dsh [--profile] <name> [options] [app-args...]
       dsh plugin --profile <name> <command> [args...]

  --patch <path>                 add a YAML patch (repeatable)
  --from-default-profile <name>  replace a custom profile with a shipped template
  --dump-default-config          show bundle layers only
  --dump-config                  show composed YAML with origins
  --dump-config-schema           show JSON Schema and completeness
  -V, --version                  show the DSH compatibility version

Inspect acp, headless, sdk, sdk-minimal or web. Run headless or sdk-minimal.
The launcher stops at the first application argument. See headless --help.
`;

export function emitSchema({
  document,
  notes,
  complete,
}: {
  document: unknown;
  notes: Diagnostic[];
  complete: boolean;
}) {
  process.stdout.write(JSON.stringify(document, null, 2) + '\n');
  for (const n of notes)
    process.stderr.write(
      'dsh: ' + n.level + ':' + (n.path ? ' [' + n.path + ']' : '') + ' ' + n.message + '\n'
    );
  return complete ? 0 : 1;
}

export type Start = { runtime: string; dir?:string; entries?:Record<string,unknown>[]; paths: string[]; args: string[]; changes: Row[] };

export async function launch(
  argv: string[],
  home: string | undefined,
  boot: (start: Start) => Promise<number>
) {
  try {
    const req = parseLauncher(argv);
    if (req.mode === 'plugin' || req.mode === 'plugin-help') {
      const { manage, pluginUsage } = await import('./launcher-plugin.js');
      if (req.mode === 'plugin-help') {
        process.stdout.write(pluginUsage);
        return 0;
      }
      return await manage(home ?? join(homedir(), '.dsh-lesson'), req);
    }
    if (req.mode === 'help') {
      process.stdout.write(help);
      return 0;
    }
    if (req.mode === 'version') {
      const { getDshRuntimeVersion } = await import('./plugin-compatibility.js');
      process.stdout.write(getDshRuntimeVersion() + '\n');
      return 0;
    }
    if (
      req.mode === 'run' &&
      !req.from &&
      (req.name === 'lesson-controller' || (!home && req.name === 'sdk-minimal'))
    )
      return await boot({ runtime: req.name, paths: req.patches, args: req.args, changes: [] });
    const { prepareProfile } = await import('./launcher-profile.js');
    const { overlayPaths, layersFor } = await import('./launcher-layers.js');
    home ??= join(homedir(), '.dsh-lesson');
    const selection = await prepareProfile(home, req);
    if (req.mode === 'run') {
      const { startup } = await import('./launcher-runtime.js');
      const { runtime, changes, skipped, warnings } = await startup(selection, home);
      for (const _ of skipped) process.stderr.write('dsh: skipped unavailable profile bundle\n');
      for (let i = 0; i < warnings; i++) process.stderr.write('dsh: skipped unmatched bundle patch\n');
      const paths = await overlayPaths(selection.dir, home, req.patches, false);
      let entries;
      if (runtime==='sdk'||runtime==='web') {
        const {compose}=await import('./launcher-dump.js');
        const {layers}=await layersFor(selection,home,req);
        entries=compose(layers).entries.map(({id,name,disabled,group})=>({id,name,disabled,group}));
      }
      return await boot({ runtime, dir:selection.dir, entries,paths, args: req.args, changes });
    }
    const { compose, renderGroups } = await import('./launcher-dump.js');
    const { layers, skipped } = await layersFor(selection, home, req);
    const tree = compose(layers);
    for (const _ of skipped) process.stderr.write('dsh: skipped unavailable profile bundle\n');
    if (req.mode === '--dump-config-schema') {
      const { buildSchema } = await import('./launcher-schema.js');
      return emitSchema(await buildSchema(req.name, selection.dir, home, tree, skipped));
    }
    const text = renderGroups(tree);
    for (const w of tree.warnings) process.stderr.write('dsh: [' + w.label + '] ' + w.message + '\n');
    process.stdout.write(text);
    return 0;
  } catch (e) {
    process.stderr.write('dsh: ' + (e instanceof Failure ? e.message : 'invalid_config') + '\n');
    return 1;
  }
}
