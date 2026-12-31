import { readFile } from 'node:fs/promises';
import { basename } from 'node:path';
import type { ChildEntry } from './sdk-spawn.js';
import { descriptorPosition } from './sdk-child-fork.js';
import {
  findNativeSDKLog,
  nativeLogFilename,
  parseNativeSDKLog,
  type SDKSessionStorage,
} from './sdk-native-timeline.js';
import { decodeNativeZstd } from './sdk-native-zstd.js';
import type { SDKEventRow } from './sdk-timeline.js';

export type DepthPolicy = { shared?: number; spawn?: number; fork?: number };
export function readDepth(raw: unknown, provider: boolean) {
  if (raw === 'provider-managed' && provider) return -1;
  if (typeof raw !== 'number' || !Number.isSafeInteger(raw) || raw < 0 || Object.is(raw, -0))
    throw new Error('invalid depth');
  return raw;
}
export const depthOf = (name?: string) => (name ? name.split('/').length : 0);
export const childPath = (parent: string | undefined, name: string) => (parent ? parent + '/' + name : name);

export function orderedMembers(catalog: ChildEntry[], root: string) {
  const children = new Map<string, ChildEntry[]>();
  for (const e of catalog) {
    const parent = e.owner ?? root;
    const group = children.get(parent) ?? [];
    group.push(e);
    children.set(parent, group);
  }
  const stack = [...(children.get(root) ?? [])].reverse();
  const seen = new Set([root]),
    result: ChildEntry[] = [];
  while (stack.length) {
    const e = stack.pop()!;
    if (seen.has(e.id)) continue;
    seen.add(e.id);
    result.push(e);
    const nested = children.get(e.id);
    if (nested) for (let i = nested.length - 1; i >= 0; i--) stack.push(nested[i]!);
  }
  return result;
}

// Read committed data without opening a writer or repairing a branch.
export async function branchRows(entry: ChildEntry, storage: SDKSessionStorage): Promise<SDKEventRow[]> {
  if (!entry.owner || !entry.id || !entry.createdAt) throw new Error('corrupt');
  let data: Buffer;
  try {
    const path = await findNativeSDKLog(storage.root, entry.id, storage.compression);
    if (!path || basename(path) !== nativeLogFilename(storage.compression)) throw new Error('unavailable');
    data = await readFile(path);
  } catch {
    throw new Error('unavailable');
  }
  const bytes =
    storage.compression === 'zstd' ? decodeNativeZstd(data).plaintext : data.subarray(0, data.lastIndexOf(10) + 1);
  try {
    const first = bytes.indexOf(10);
    if (first < 0) throw new Error('missing header');
    const header = JSON.parse(bytes.subarray(0, first).toString('utf8'));
    if (header.type !== 'session' || header.id !== entry.id || header.version !== 4)
      throw new Error('missing generation');
  } catch {
    throw new Error('unavailable');
  }
  const { rows } = parseNativeSDKLog(bytes, entry.id, 4, {
    parent: entry.owner,
    createdAt: entry.createdAt,
    depth: depthOf(entry.name),
  });
  const pos = descriptorPosition(rows);
  if (pos < 0) throw new Error('corrupt');
  return rows.slice(pos + 1);
}
