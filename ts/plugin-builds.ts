import { join } from 'node:path';
import { parseDocument, isMap, isAlias, isNode, isScalar, visit } from 'yaml';
import { publish } from './atomic-write.js';
import { writerLock, readSmallFile } from './pid-lock.js';
import { Failure } from './errors.js';
const pendingLabel = 'set this to true or false';
const invalid = () => new Failure('plugin-manager/invalid-build-policy');
function allowed(name: string) {
  if (!name || /[*?\n\r\0]/.test(name) || /^(?:git\+)?https?:\/\/[^/]*@/i.test(name)) return false;
  const at = name.indexOf('@git+');
  if (at < 0) return true;
  try {
    const url = new URL(name.slice(at + 5).split('#')[0]);
    return !!url.host && !url.password && !(url.username && ['https:', 'http:'].includes(url.protocol));
  } catch {
    return false;
  }
}
export function blockedBuildNames(output: string) {
  const keys = /\bIgnored build scripts: (.+)/.exec(output)?.[1]?.split(',') ?? [];
  const git = /ERR_PNPM_GIT_DEP_PREPARE_NOT_ALLOWED[\s\S]*?^allowBuilds:\r?\n[ \t]+(.+?): true\r?$/m.exec(
    output
  )?.[1];
  if (git) keys.push(git);
  return keys.map((v) => v.trim()).filter(allowed);
}
async function readPolicy(file: string) {
  const raw = await readSmallFile(file, 1 << 20, 'plugin-manager/invalid-build-policy');
  const doc = parseDocument(raw?.trim() ? raw : '{}\n');
  if (doc.errors.length || !isMap(doc.contents)) throw invalid();
  doc.contents.flow = false;
  const builds = doc.get('allowBuilds', true);
  const keys = new Set<string>(),
    pending: string[] = [];
  if (builds !== undefined) {
    if (!isMap(builds)) throw invalid();
    builds.flow = false;
    visit(builds, (_, n) => {
      if (isAlias(n) || (isNode(n) && 'anchor' in n && n.anchor)) throw invalid();
    });
    for (const pair of builds.items) {
      if (!isScalar(pair.key) || typeof pair.key.value !== 'string') throw invalid();
      const key = pair.key.value;
      keys.add(key);
      if (isScalar(pair.value) && pair.value.value === pendingLabel && allowed(key)) pending.push(key);
    }
  }
  return { doc, pending, keys };
}
async function withPolicy(dir: string, op: (policy: Awaited<ReturnType<typeof readPolicy>>) => boolean) {
  const path = join(dir, 'pnpm-workspace.yaml');
  const release = await writerLock(path + '.lock', new AbortController().signal, 'FILE_LOCK_TIMEOUT');
  try {
    const policy = await readPolicy(path);
    if (op(policy)) await publish(path, String(policy.doc));
    return policy.pending;
  } finally {
    await release();
  }
}
export async function recordPendingBuilds(dir: string, output: string) {
  return withPolicy(dir, ({ doc, pending, keys }) => {
    const count = pending.length;
    for (const k of blockedBuildNames(output)) {
      if (keys.has(k)) continue;
      doc.setIn(['allowBuilds', k], pendingLabel);
      keys.add(k);
      pending.push(k);
    }
    return count !== pending.length;
  });
}
export async function approveBuilds(dir: string, names: readonly string[]) {
  await withPolicy(dir, ({ doc, pending }) => {
    if (names.some((key) => !pending.includes(key))) throw new Failure('plugin-manager/stale-approval');
    for (const key of names) doc.setIn(['allowBuilds', key], true);
    return names.length > 0;
  });
}
