import { createHash } from 'node:crypto';
import { open, readFile, readdir } from 'node:fs/promises';
import { join } from 'node:path';
import { isDeepStrictEqual } from 'node:util';
import { Failure } from './errors.js';
import { decodeNativeZstd, decodeNativeZstdHeader } from './sdk-native-zstd.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const generationName = /^session(?:\.v([1-9][0-9]*))?\.jsonl(?:\.zstd)?$/;
const count = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;

type CatalogFact = { version: number; childId: string; childCreatedAt: number; mode: string; label?: string };
type ChildHeader = { id: string; version: number; origin: 'subagent'; parentSession: string; createdAt: number; isSeeded: boolean };
type ChildWitness = { path: string; digest: string; fact: CatalogFact };

function childHeader(input: unknown, parentSession: string): ChildHeader | undefined {
  if (!object(input) || input.type !== 'session' || input.origin !== 'subagent' || input.parentSession !== parentSession) return;
  if (typeof input.id !== 'string' || !input.id || !count(input.version) || !count(input.createdAt)) throw new Failure('session_corrupt');
  return { id: input.id, version: input.version, createdAt: input.createdAt, origin: 'subagent', parentSession, isSeeded: input.isSeeded === true };
}

export async function readNativeHeader(path: string, compressed: boolean): Promise<unknown> {
  const file = await open(path, 'r');
  const page = Buffer.alloc(8192);
  let input = Buffer.alloc(0);
  try {
    for (;;) {
      const { bytesRead } = await file.read(page);
      if (!bytesRead) return;
      input = Buffer.concat([input, page.subarray(0, bytesRead)]);
      const end = compressed ? -1 : input.indexOf(0x0a);
      const header = compressed ? decodeNativeZstdHeader(input) : end < 0 ? undefined : input.subarray(0, end);
      if (header) return JSON.parse(utf8.decode(header));
    }
  } finally {
    await file.close();
  }
}

function fromChild(expected: ChildHeader, version: number, raw: Buffer, compressed: boolean): CatalogFact {
  const unavailable = { version: 1, childId: expected.id, childCreatedAt: expected.createdAt, mode: 'unknown' };
  let header: unknown, events: unknown[];
  try {
    const input = compressed ? decodeNativeZstd(raw).plaintext : raw.subarray(0, raw.lastIndexOf(0x0a) + 1);
    const [line, ...body] = utf8.decode(input.subarray(0, -1)).split('\n');
    header = JSON.parse(line);
    events = version < 3 || version > 4 ? [] : body.map(line => JSON.parse(line));
  } catch {
    return unavailable;
  }
  if (!isDeepStrictEqual(childHeader(header, expected.parentSession), expected)) throw new Failure('session_io');
  if (version < 3 || version > 4 || expected.version !== version) return unavailable;
  let cut = false;
  let descriptors = 0;
  let descriptor: unknown;
  for (const [seq, row] of events.entries()) {
    if (!object(row) || row.seq !== seq || typeof row.type !== 'string' || !row.type || !Object.hasOwn(row, 'data')) return unavailable;
    if (row.type === 'subagent/descriptor') {
      descriptor = row.data;
      descriptors++;
    }
    if (row.type === 'session/end-seed') {
      if (!object(row.data)) return unavailable;
      if (row.data.inherited === true) {
        cut = true;
        descriptors = 0;
        descriptor = undefined;
      }
    }
  }
  if (descriptors !== 1 || cut !== expected.isSeeded || !object(descriptor) ||
      ![1, 2, 3].some(version => version === descriptor.version)) return unavailable;
  const mode = descriptor.version === 1 ? 'continuable' : descriptor.mode;
  if (typeof descriptor.provider !== 'string' || (mode !== 'continuable' && mode !== 'one-shot') ||
      (Object.hasOwn(descriptor, 'label') && typeof descriptor.label !== 'string') ||
      (mode === 'continuable' && typeof descriptor.label !== 'string')) return unavailable;
  return { ...unavailable, version: 0, mode, ...(typeof descriptor.label === 'string' ? { label: descriptor.label } : {}) };
}

export async function collectNativeChildCatalog(root: string, sourceDirectory: string, parent: string, compressed: boolean): Promise<ChildWitness[]> {
  const children = new Map<string, { path: string; version: number; header: ChildHeader }>();
  for (const item of await readdir(root, { recursive: true, withFileTypes: true })) {
    if (!item.isFile() || item.parentPath === sourceDirectory || item.name.endsWith('.zstd') !== compressed) continue;
    const match = generationName.exec(item.name);
    if (!match) continue;
    const path = join(item.parentPath, item.name);
    const header = childHeader(await readNativeHeader(path, compressed).catch(() => undefined), parent);
    if (!header) continue;
    const version = Number(match[1] ?? 0);
    if (!Number.isSafeInteger(version)) throw new Failure('session_format_unsupported');
    const previous = children.get(header.id);
    if (previous?.version === version) throw new Failure('session_format_unsupported');
    if (!previous || previous.version < version) children.set(header.id, { path, version, header });
  }
  const result: ChildWitness[] = [];
  for (const { path, version, header } of children.values()) {
    const raw = await readFile(path);
    result.push({ path, digest: createHash('sha256').update(raw).digest('hex'), fact: fromChild(header, version, raw, compressed) });
  }
  return result.sort((left, right) => left.fact.childCreatedAt - right.fact.childCreatedAt ||
    Number(left.fact.childId > right.fact.childId) - Number(left.fact.childId < right.fact.childId));
}

function savedFact(data: Fields): CatalogFact {
  const { version, childId, childCreatedAt, mode, label } = data;
  if (typeof childId !== 'string' || !childId || !count(childCreatedAt) || !count(version) || version > 2 ||
      typeof mode !== 'string' || !['continuable', 'one-shot', 'external', 'unknown'].includes(mode) ||
      (version === 2) !== (mode === 'external') || version === 0 && mode === 'unknown' ||
      mode === 'continuable' && typeof label !== 'string' || Object.hasOwn(data, 'label') && typeof label !== 'string') {
    throw new Failure('session_corrupt');
  }
  return { version, childId, childCreatedAt, mode, ...(typeof label === 'string' ? { label } : {}) };
}

export function completeNativeChildCatalog(events: SDKEvent[], witnesses: ChildWitness[], created: number): void {
  const owned = new Map<string, CatalogFact>();
  const start = events.findLastIndex(event => event.type === 'session/end-seed' && event.data.inherited === true) + 1;
  for (const event of events.slice(start)) {
    if (event.type !== 'subagent/catalog') continue;
    const fact = savedFact(event.data);
    if (owned.has(fact.childId)) throw new Failure('session_format_unsupported');
    owned.set(fact.childId, fact);
  }
  const time = events.at(-1)?.time ?? created;
  for (const { fact } of witnesses) {
    const before = owned.get(fact.childId);
    if (before) {
      if (before.childCreatedAt !== fact.childCreatedAt || fact.version === 0 && (before.mode !== fact.mode || before.label !== fact.label)) {
        throw new Failure('session_format_unsupported');
      }
      continue;
    }
    events.push({ type: 'subagent/catalog', seq: events.length + 1, time, data: fact });
  }
}
