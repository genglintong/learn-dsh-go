import { createStorage, defineDomain } from '../dist/ts/storage.js';
import { exerciseStorage } from './storage-scenario.mjs';
const root = process.cwd();
if (!process.argv[2]?.startsWith('exchange/') || !process.env.DSH_TEST_STORAGE_ROOT)
  throw new Error('Go test helper');
const storage = createStorage(root);
try {
  await exerciseStorage(
    {
      storage,
      root,
      defineDomain,
      open: (s) => storage.domain.open(s),
      subscribe: (f) => storage.domain.subscribe(f),
    },
    process.argv[2]
  );
} finally {
  await storage.close();
}
