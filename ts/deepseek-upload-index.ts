import { createHash, randomUUID } from 'node:crypto';
import { readSmallFile, writerLock } from './pid-lock.js';
import { open, rename, unlink } from 'node:fs/promises';
import { homedir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { syncDirectory } from './attachments.js';
import { Failure } from './errors.js';
import { object } from './sdk-timeline.js';

const maxIndexBytes = 64 * 1024 ** 2;
const refreshMarginMs = 60 * 60 * 1000;
const attachment = /^sha256:[a-f0-9]{64}$/;
const scopePattern = /^[a-f0-9]{64}$/;

export type UploadLease = { scope: string; attachmentId: string; variantId: string; fileId: string;
  bytes: number; createdAt: number; expiresAt: number };

export function configuredDshHome(): string | undefined {
  const configured = process.env.DSH_HOME;
  if (!configured?.trim()) return;
  if (configured === '~') return homedir();
  if (configured.startsWith('~/') || configured.startsWith('~\\')) return join(homedir(), configured.slice(2));
  return resolve(configured);
}

export function filesHome(store: string): string {
  return configuredDshHome() ?? (process.env.DSH_STORE ? store : join(homedir(), '.dsh'));
}

function parseLease(value: unknown): UploadLease | undefined {
  if (!object(value)) return;
  const { scope, attachmentId, variantId, fileId, bytes, createdAt, expiresAt } = value;
  const nonnegative = (raw: unknown): raw is number => typeof raw === 'number' && Number.isSafeInteger(raw) && raw >= 0;
  if (typeof scope !== 'string' || !scopePattern.test(scope) || typeof attachmentId !== 'string' || !attachment.test(attachmentId) ||
      typeof variantId !== 'string' || !attachment.test(variantId) || typeof fileId !== 'string' || !fileId.length ||
      !nonnegative(bytes) || !nonnegative(createdAt) || !nonnegative(expiresAt)) return;
  return { scope, attachmentId, variantId, fileId, bytes, createdAt, expiresAt };
}

export class DeepSeekUploadIndex {
  readonly scope: string;
  private readonly path: string;

  constructor(readonly root: string, endpoint: string, key: string, authName = 'x-api-key') {
    this.path = join(root, 'llm-deepseek', 'files-v3.json');
    this.scope = createHash('sha256').update(endpoint).update('\0')
      .update(JSON.stringify([[authName, key]])).digest('hex');
  }

  private async load(): Promise<UploadLease[]> {
    const contents = await readSmallFile(this.path, maxIndexBytes);
    if (contents === undefined) return [];
    let document: unknown;
    try { document = JSON.parse(contents); } catch { return []; }
    if (!object(document) || document.formatVersion !== 3 || !Array.isArray(document.records)) return [];
    const records: UploadLease[] = [];
    const keys = new Set<string>();
    for (const value of document.records) {
      const record = parseLease(value);
      if (!record) return [];
      const key = `${record.scope}\0${record.variantId}`;
      if (keys.has(key)) return [];
      keys.add(key);
      records.push(record);
    }
    return records;
  }

  private async save(records: UploadLease[]): Promise<void> {
    const candidate = this.path + '.' + randomUUID() + '.tmp';
    const file = await open(candidate, 'wx', 0o600);
    try {
      try {
        await file.writeFile(JSON.stringify({ formatVersion: 3, records }) + '\n');
        await file.sync();
      } finally { await file.close(); }
      await rename(candidate, this.path);
      await syncDirectory(dirname(this.path));
    } finally { await unlink(candidate).catch(() => {}); }
  }

  private find(records: readonly UploadLease[], variant: string, now: number): UploadLease | undefined {
    return records.find(record => record.scope === this.scope && record.variantId === variant && record.expiresAt - now > refreshMarginMs);
  }

  async get(variant: string): Promise<UploadLease | undefined> {
    return this.find(await this.load(), variant, Date.now());
  }

  async commit(candidate: UploadLease, signal: AbortSignal, consumeLegacy?: () => Promise<void>): Promise<UploadLease> {
    const release = await writerLock(this.path + '.lock', signal);
    try {
      signal.throwIfAborted();
      const records = await this.load();
      // Remove the migration source before publication so later invalidation cannot resurrect it.
      await consumeLegacy?.();
      const now = Date.now();
      const existing = this.find(records, candidate.variantId, now);
      if (existing) return existing;
      const retained = records.filter(record => record.expiresAt - now > refreshMarginMs);
      retained.push(candidate);
      await this.save(retained);
      return candidate;
    } finally { await release(); }
  }

  async remove(generations: ReadonlyMap<string, string>, signal: AbortSignal): Promise<void> {
    const release = await writerLock(this.path + '.lock', signal);
    try {
      signal.throwIfAborted();
      const records = await this.load();
      const retained = records.filter(record => record.scope !== this.scope || generations.get(record.variantId) !== record.fileId);
      if (records.length !== retained.length) await this.save(retained);
    } finally { await release(); }
  }
}
