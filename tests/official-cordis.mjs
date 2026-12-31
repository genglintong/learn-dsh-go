// Optional preloader for a separate *original* CLI process only. Its
// published dependency range also accepts newer event-dispatch semantics.
import { readFileSync, realpathSync } from 'node:fs';
import { registerHooks } from 'node:module';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

const root = new URL(import.meta.url).searchParams.get('root');
if (!root) throw Error('missing pinned Cordis test installation');
const directory = join(realpathSync(root), '@deepseek-ai', 'cordis');
const meta = JSON.parse(readFileSync(join(directory, 'package.json'), 'utf8'));
if (meta.name !== '@deepseek-ai/cordis' || meta.version !== '4.2.0-alpha.2') {
  throw Error('expected the Cordis version in the pinned DSH source');
}
const url = pathToFileURL(realpathSync(join(directory, 'lib', 'index.js'))).href;
registerHooks({
  resolve(name, context, next) {
    if (name === '@deepseek-ai/cordis') return { url, shortCircuit: true };
    return next(name, context);
  },
});
