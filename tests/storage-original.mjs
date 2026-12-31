import { component } from './official-component.mjs';
import { exerciseStorage } from './storage-scenario.mjs';
const root = process.cwd();
const [
  { Context },
  { default: Storage, StorageError },
  { JsonStorageBackend },
  { DomainFacility, defineDomain, descriptorOf },
] = await Promise.all(
  ['cordis', 'dsh-storage', 'dsh-storage-json', 'dsh-storage-domain'].map((x) =>
    component(process.env.DSH_TEST_STORAGE_ROOT, x)
  )
);
const ctx = new Context();
const mounted = await ctx.plugin(Storage);
const storage = ctx.storage;
const backend = new JsonStorageBackend(root);
const unregister = storage.backend.register('json', backend);
const facility = new DomainFacility(ctx, { backend: 'json', routes: { routed: 'empty' } });
const unmount = storage.mount('domain', facility);
try {
  await exerciseStorage(
    {
      root,
      storage,
      StorageError,
      defineDomain,
      open: (s) => facility.open(s),
      openRaw: (s) => backend.kv.open(descriptorOf(s)),
      subscribe: (f) => ctx.on('domain/changed', f),
    },
    process.argv[2]
  );
} finally {
  await facility.closeAll();
  unmount();
  unregister();
  await backend.close();
  await mounted.dispose();
}
