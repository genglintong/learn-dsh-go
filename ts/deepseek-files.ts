import { createHash } from 'node:crypto';
import { constants } from 'node:fs';
import { lstat, mkdir, open, realpath, unlink } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { syncDirectory } from './attachments.js';
import { DeepSeekUploadIndex, type UploadLease } from './deepseek-upload-index.js';
import { Failure } from './errors.js';
import { waitForFileLock } from './sdk-lock.js';
import { object } from './sdk-timeline.js';
import { providerErrorDetails } from './messages-errors.js';
import type { RequestImage } from './request-image.js';

export const filesBeta = 'files-api-2025-04-14';
const leaseSeconds = 604800;
const refreshMarginSeconds = 3600;
const timeoutMs = 20_000;
const maxRecordBytes = 16 * 1024;
const maxUploadMetadataBytes = 64 * 1024;
const maxListMetadataBytes = 16 * 1024 * 1024;
const maxErrorBytes = 1024 * 1024;
const createdAtPattern = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/;

type FileRecord = { fileId: string; expiresAt: number };
type FileMetadata = { id: string; filename: string; createdAt: number; bytes: number };
const quotaError = /quota|storage|stored files|file count|too many files/iu;
const errno = (error: unknown) => (error as NodeJS.ErrnoException | null)?.code;

async function responseObject(response: Response, limit: number): Promise<unknown> {
  const reader = response.body?.getReader();
  if (!reader) return;
  try {
    const chunks: Uint8Array[] = [];
    let bytes = 0;
    for (;;) {
      const { value, done } = await reader.read();
      if (done) return JSON.parse(Buffer.concat(chunks).toString('utf8'));
      bytes += value.byteLength;
      if (bytes > limit) return;
      chunks.push(value);
    }
  } catch {
    // Responses can be truncated, malformed, or HTML from a gateway.
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

export async function readMessagesProviderError(response: Response) {
  return providerErrorDetails(await responseObject(response, maxErrorBytes));
}

function isStaleFile(detail: string): boolean {
  const file = /\bfile(?:[_ -]?(?:id|api|not[_ -]?found|deleted|expired))?/iu;
  const missing = /(?:expired|not[_ -]?found|deleted|do(?:es)? not exist|not created under (?:this|your) account)/iu;
  const invalidId = /(?:invalid.{0,20}file[_ -]?(?:id|api)|file[_ -]?(?:id|api).{0,20}invalid)/iu;
  return file.test(detail) && (missing.test(detail) || invalidId.test(detail));
}

function namesFile(detail: string, id: string): boolean {
  const token = /[\p{L}\p{N}_-]/u;
  for (let index = detail.indexOf(id); index >= 0; index = detail.indexOf(id, index + 1)) {
    const end = index + id.length;
    const left = [...detail.slice(Math.max(0, index - 2), index)].at(-1) ?? '';
    const right = [...detail.slice(end, end + 2)][0] ?? '';
    if (!token.test(left) && !token.test(right)) return true;
  }
  return false;
}

function validFileID(value: unknown): value is string {
  return typeof value === 'string' && value.length > 0 && Buffer.byteLength(value) <= 4096;
}

function fileMetadata(body: unknown): FileMetadata {
  if (!object(body) || !validFileID(body.id) || body.type !== 'file' || typeof body.filename !== 'string' ||
      !body.filename.length || typeof body.mime_type !== 'string' || typeof body.size_bytes !== 'number' ||
      !Number.isSafeInteger(body.size_bytes) || body.size_bytes < 0 || typeof body.created_at !== 'string' ||
      !createdAtPattern.test(body.created_at)) throw new Failure('provider_http');
  const createdAt = Math.floor(Date.parse(body.created_at) / 1000);
  if (!Number.isSafeInteger(createdAt) || createdAt < 0) throw new Failure('provider_http');
  return { id: body.id, filename: body.filename, createdAt, bytes: body.size_bytes };
}

async function readRecord(path: string): Promise<FileRecord | undefined> {
  try {
    const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
    try {
      const info = await file.stat();
      if (!info.isFile() || info.size > maxRecordBytes) return;
      const record: unknown = JSON.parse(await file.readFile('utf8'));
      if (object(record) && validFileID(record.fileId) &&
          typeof record.expiresAt === 'number' && Number.isSafeInteger(record.expiresAt) && record.expiresAt >= 0) {
        return { fileId: record.fileId, expiresAt: record.expiresAt };
      }
    } finally {
      await file.close();
    }
  } catch (error) {
    if (errno(error) !== 'ENOENT' && !(error instanceof SyntaxError)) throw error;
  }
}

async function withRecordLock<T>(path: string, signal: AbortSignal, operation: () => Promise<T>): Promise<T> {
  const release = await waitForFileLock(path + '.lock', signal);
  try {
    signal.throwIfAborted();
    return await operation();
  } finally {
    await release();
  }
}

const recordPath = (directory: string, key: string) => join(directory, key + '.json');

function retryAfter(value: string | null): number {
  if (!value) return 0;
  if (/^\d+$/.test(value)) {
    const seconds = Number(value);
    return seconds <= 0xffffffff ? seconds * 1000 : 0;
  }
  const until = Date.parse(value);
  return Number.isFinite(until) ? until - Date.now() : 0;
}

export class DeepSeekFiles {
  private readonly legacyScope: string;
  private readonly index: DeepSeekUploadIndex;
  private quotaRecovery?: Promise<number>;

  constructor(private readonly root: string, private readonly endpoint: string, private readonly key: string,
    private readonly quotaBatch = 0, home = root, private readonly authName = 'x-api-key') {
    this.index = new DeepSeekUploadIndex(home, endpoint, key, authName);
    this.legacyScope = createHash('sha256').update(endpoint).update('\0').update(key).digest('hex');
  }

  private async directory(root: string, scope: string, create: boolean): Promise<string> {
    if (create) await mkdir(root, { recursive: true, mode: 0o700 });
    let current = await realpath(root);
    for (const part of ['.attachments', 'v1', 'deepseek-files', scope]) {
      const next = join(current, part);
      if (create) {
        try {
          await mkdir(next, { mode: 0o700 });
          await syncDirectory(current);
        } catch (error) {
          if (errno(error) !== 'EEXIST') throw error;
        }
      }
      if (!(await lstat(next)).isDirectory()) throw new Failure('attachment_corrupt');
      current = next;
    }
    return current;
  }

  async resolve(images: ReadonlyMap<string, RequestImage>, caller?: AbortSignal): Promise<Map<string, string> | undefined> {
    if (!images.size) return;
    try {
      const batch = new AbortController();
      const active = caller ? AbortSignal.any([caller, batch.signal]) : batch.signal;
      const pending = images.entries();
      const ids = new Map<string, string>();
      const worker = async () => {
        for (const [attachment, image] of pending) {
          if (active.aborted) return;
          const deadline = performance.now() + timeoutMs;
          const signal = AbortSignal.any([active, AbortSignal.timeout(timeoutMs)]);
          try {
            ids.set(attachment, await this.ensure(image, deadline, signal));
          } catch {
            batch.abort();
            return;
          }
        }
      };
      await Promise.all(Array.from({ length: Math.min(3, images.size) }, worker));
      if (!active.aborted) return ids;
    } catch {
      // Local index failures take the same request-wide inline path as upload failures.
    }
  }

  private async ensure(image: RequestImage, deadline: number, signal: AbortSignal): Promise<string> {
    const variant = 'sha256:' + image.key;
    const cached = await this.index.get(variant);
    signal.throwIfAborted();
    if (cached) return cached.fileId;
    const directory = await this.directory(this.index.root, this.index.scope, true);
    return withRecordLock(recordPath(directory, image.key), signal, async () => {
      const published = await this.index.get(variant);
      if (published) return published.fileId;
      const legacy = this.authName==='x-api-key' ? await this.migrate(image, signal) : undefined;
      if (legacy) return legacy.fileId;
      const uploaded = await this.upload(image, deadline, signal);
      signal.throwIfAborted();
      const selected = await this.index.commit(this.lease(image, uploaded), signal);
      // An official writer may upload outside the course's per-variant lock.
      if (selected.fileId !== uploaded.fileId) await this.deleteFile(uploaded.fileId, signal).catch(() => {});
      return selected.fileId;
    });
  }

  private lease(image: RequestImage, record: FileRecord): UploadLease {
    return { scope: this.index.scope, attachmentId: image.ref.attachmentId, variantId: 'sha256:' + image.key,
      fileId: record.fileId, bytes: image.version.bytes, createdAt: (record.expiresAt - leaseSeconds) * 1000,
      expiresAt: record.expiresAt * 1000 };
  }

  private async migrate(image: RequestImage, signal: AbortSignal): Promise<UploadLease | undefined> {
    let directory: string;
    try { directory = await this.directory(this.root, this.legacyScope, false); } catch { return; }
    const path = recordPath(directory, image.key);
    if (!await readRecord(path)) return;
    return withRecordLock(path, signal, async () => {
      const record = await readRecord(path);
      if (!record || record.expiresAt <= Math.floor(Date.now() / 1000) + refreshMarginSeconds ||
          record.expiresAt < leaseSeconds || !Number.isSafeInteger(record.expiresAt * 1000)) return;
      return this.index.commit(this.lease(image, record), signal, async () => {
        await unlink(path);
        await syncDirectory(dirname(path));
      });
    });
  }

  async invalidate(used: ReadonlyMap<string, string>, images: ReadonlyMap<string, RequestImage>, detail: string, caller?: AbortSignal): Promise<boolean> {
    if (!isStaleFile(detail)) return false;
    const named = [...used].filter(([, fileId]) => namesFile(detail, fileId));
    try {
      const timeout = AbortSignal.timeout(timeoutMs);
      const signal = caller ? AbortSignal.any([caller, timeout]) : timeout;
      const generations = new Map(Array.from(named.length ? named : used,
        ([attachment, fileId]) => ['sha256:' + images.get(attachment)!.key, fileId]));
      await this.index.remove(generations, signal);
      return true;
    } catch {
      return false;
    }
  }

  private request(path: string, method: string, signal: AbortSignal, body?: FormData): Promise<Response> {
    return fetch(this.endpoint + path, {
      method, redirect: 'manual', signal, body,
      headers: { [this.authName]: this.key, 'anthropic-version': '2023-06-01', 'anthropic-beta': filesBeta },
    });
  }

  private async reserveQuotaSlot(signal: AbortSignal): Promise<boolean> {
    if (!this.quotaBatch) return false;
    const previous = this.quotaRecovery;
    let settle!: (slots: number) => void;
    const next = new Promise<number>(resolve => { settle = resolve; });
    this.quotaRecovery = next;
    let available = 0;
    try {
      if (previous) available = await previous;
      signal.throwIfAborted();
      if (available === 0) available = await this.reclaimOldestOwned(signal);
      if (available === 0) return false;
      available--;
      return true;
    } finally {
      settle(available);
      if (this.quotaRecovery === next) this.quotaRecovery = undefined;
    }
  }

  private async reclaimOldestOwned(signal: AbortSignal): Promise<number> {
    const candidates: FileMetadata[] = [];
    const seen = new Set<string>();
    const cursors = new Set<string>();
    let after: string | undefined;
    for (;;) {
      const query = new URLSearchParams({ limit: '1000', ...(after === undefined ? {} : { after_id: after }) });
      const response = await this.request('/files?' + query, 'GET', signal);
      if (!response.ok) {
        await response.body?.cancel().catch(() => {});
        throw new Failure('provider_http');
      }
      const body = await responseObject(response, maxListMetadataBytes);
      if (!object(body) || !Array.isArray(body.data) || typeof body.has_more !== 'boolean' ||
          (body.last_id != null && typeof body.last_id !== 'string') ||
          (body.first_id != null && typeof body.first_id !== 'string')) throw new Failure('provider_http');
      for (const item of body.data) {
        const file = fileMetadata(item);
        if (!file.filename.startsWith('dsh-') || seen.has(file.id)) continue;
        seen.add(file.id);
        candidates.push(file);
      }
      candidates.sort((left, right) => left.createdAt - right.createdAt);
      candidates.splice(this.quotaBatch);
      if (!body.has_more || !validFileID(body.last_id) || cursors.has(body.last_id)) break;
      after = body.last_id;
      cursors.add(after);
    }
    // Read every page before removing a file that the provider may use as a cursor.
    for (const file of candidates) await this.deleteFile(file.id, signal);
    return candidates.length;
  }

  private async deleteFile(id: string, signal: AbortSignal): Promise<void> {
    if (id === '.' || id === '..') throw new Failure('provider_http');
    const response = await this.request('/files/' + encodeURIComponent(id), 'DELETE', signal);
    const body = await responseObject(response, maxUploadMetadataBytes);
    if (!response.ok || !object(body) || body.id !== id || body.type !== 'file_deleted') throw new Failure('provider_http');
  }

  private async upload({ ref, key, version, data }: RequestImage, deadline: number, signal: AbortSignal): Promise<FileRecord> {
    const filename = `dsh-${ref.attachmentId.slice(7, 23)}-${key.slice(0, 8)}.${version.mediaType.slice(6)}`;
    const form = new FormData();
    form.set('expires_after[anchor]', 'created_at');
    form.set('expires_after[seconds]', String(leaseSeconds));
    form.set('file', new Blob([Uint8Array.from(data).buffer], { type: version.mediaType }), filename);
    let reclaimed = false;
    for (let attempt = 0; ; attempt++) {
      const response = await this.request('/files', 'POST', signal, form);
      if (response.ok) return this.uploadRecord(response, data.byteLength);
      const { detail } = await readMessagesProviderError(response);
      if (attempt >= 2) throw new Failure('provider_http');
      if (quotaError.test(detail)) {
        if (reclaimed || !await this.reserveQuotaSlot(signal)) throw new Failure('provider_http');
        reclaimed = true;
        continue;
      }
      if (response.status !== 429) throw new Failure('provider_http');
      const wait = Math.max(500, retryAfter(response.headers.get('retry-after')));
      if (wait >= deadline - performance.now()) throw new Failure('provider_http');
      await delay(wait, undefined, { signal });
    }
  }

  private async uploadRecord(response: Response, bytes: number): Promise<FileRecord> {
    const file = fileMetadata(await responseObject(response, maxUploadMetadataBytes));
    if (file.bytes !== bytes) throw new Failure('provider_http');
    return { fileId: file.id, expiresAt: file.createdAt + leaseSeconds };
  }
}
