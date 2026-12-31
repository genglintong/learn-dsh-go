// Loaded only by the Node SDK process for a disposable lease exercise.
// Change one pathname right after open(2). No delay or global file watcher.
import fs from 'node:fs/promises';
import { syncBuiltinESMExports } from 'node:module';
const open = fs.open;
const target = process.env.DSH_TEST_LEASE_PATH;
let count = 0;
if (!target || !target.endsWith('/lead-session/session.lock')) throw new Error('missing test lease');
fs.open = async (path, ...args) => {
  const handle = await open(path, ...args);
  if (path !== target) return handle;
  try {
    const index = ++count;
    await fs.appendFile(target + '.opens', '1');
    if (index <= Number(process.env.DSH_TEST_LEASE_CHANGES)) {
      await fs.rename(path, path + '.old-' + index);
      if (process.env.DSH_TEST_LEASE_MODE === 'replace') await fs.writeFile(path, '', { flag: 'wx' });
    }
    return handle;
  } catch (err) {
    await handle.close();
    throw err;
  }
};
syncBuiltinESMExports();
