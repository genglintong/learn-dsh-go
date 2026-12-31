import { pathToFileURL } from 'node:url';
import { join } from 'node:path';
import { readdirSync, readFileSync, existsSync } from 'node:fs';
export async function component(root, name) {
  const entry = name === 'schemastery' ? 'index.mjs' : 'index.js';
  let file = join(root, '@deepseek-ai', name, 'lib', entry);
  if (!existsSync(file)) {
    const dir = join(root, '.pnpm');
    const names = readdirSync(dir).filter((entry) => entry.startsWith('@deepseek-ai+' + name + '@'));
    if (names.length !== 1) throw new Error('ambiguous test module ' + name);
    file = join(dir, names[0], 'node_modules', '@deepseek-ai', name, 'lib', entry);
  }
  const meta = JSON.parse(readFileSync(join(file, '..', '..', 'package.json'), 'utf8'));
  if (name === 'schemastery' && meta.version !== '3.20.1') throw new Error('wrong schema test module');
  if (name.startsWith('dsh-') && meta.version !== '0.2.3-alpha.3') throw new Error('wrong test module ' + name);
  return import(pathToFileURL(file).href);
}

export async function componentInternals(root, name, symbols) {
  const { registerHooks } = await import('node:module');
  if (!symbols.every((s) => /^[a-zA-Z][0-9a-zA-Z]*$/.test(s))) throw new Error('invalid test symbol');
  // In an isolated test process only, expose the pinned bundle's private
  // functions. Keep its imports, file contents and callers unchanged.
  const suffix = '/@deepseek-ai/' + name + '/lib/index.js';
  const hook = registerHooks({
    load(url, context, next) {
      const loaded = next(url, context);
      if (!url.endsWith(suffix)) return loaded;
      const source = Buffer.from(loaded.source).toString('utf8');
      return { ...loaded, source: source + '\nexport { ' + symbols.join(', ') + ' };\n' };
    },
  });
  try {
    return await component(root, name);
  } finally {
    hook.deregister();
  }
}
