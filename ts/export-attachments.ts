import { constants } from 'node:fs';
import { open, lstat, realpath } from 'node:fs/promises';
import { join } from 'node:path';
import { createHash } from 'node:crypto';
import { ImageStore, type ImageRef } from './attachments.js';
import { Failure } from './errors.js';
import { field, list, text, number, type Fields, type Raw } from './query-projection.js';

const extension = new Map([
  ['image/png', 'png'],
  ['image/jpeg', 'jpg'],
  ['image/gif', 'gif'],
  ['image/webp', 'webp'],
]);
const reserved = /^(?:con|prn|aux|nul|com[1-9]|lpt[1-9])$/iu;
function leaf(name: string) {
  const first = name.split('.')[0].replace(/[. ]+$/u, '');
  return (
    !!name &&
    Buffer.byteLength(name) <= 255 &&
    name.trim() === name &&
    !name.endsWith('.') &&
    !reserved.test(first) &&
    !/[\\/<>\u0000-\u001f\u007f:"|?*]/u.test(name)
  );
}
function pathFor(kind: string, ref: Fields) {
  const key = text(ref.attachmentId),
    name = text(ref.name);
  if (!/^sha256:[a-f0-9]{64}$/u.test(key) || number(ref.bytes) < 0) return;
  if (kind === 'image') {
    const suffix = extension.get(text(ref.mediaType));
    if (suffix) return 'media/' + key + '.' + suffix;
  } else if (leaf(name)) return 'files/' + key.slice(7, 9) + '/' + key.slice(7) + '/' + name;
}
function invalid(): never {
  throw new Failure('attachment_corrupt');
}
async function openFile(home: string, path: string) {
  let target = home;
  for (const part of ['attachments', 'v1', ...path.split('/')]) {
    target = join(target, part);
    const stat = await lstat(target);
    if (stat.isSymbolicLink()) invalid();
  }
  const before = await lstat(target);
  if (!before.isFile() || (await realpath(target)) !== target) invalid();
  const file = await open(target, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const stat = await file.stat();
    if (!stat.isFile() || stat.ino !== before.ino || stat.dev !== before.dev) invalid();
    return file;
  } catch (error) {
    await file.close();
    throw error;
  }
}
async function* fileData(file: Awaited<ReturnType<typeof openFile>>, ref: Fields, signal: AbortSignal) {
  const hash = createHash('sha256');
  let remaining = number(ref.bytes);
  const buffer = Buffer.alloc(64 << 10);
  while (true) {
    signal.throwIfAborted();
    const { bytesRead } = await file.read(buffer);
    if (!bytesRead) break;
    remaining -= bytesRead;
    if (remaining < 0) invalid();
    const part = buffer.subarray(0, bytesRead);
    hash.update(part);
    yield part;
  }
  if (remaining !== 0 || 'sha256:' + hash.digest('hex') !== ref.attachmentId) invalid();
}
export type Entry = { name: string; data: Uint8Array | AsyncIterable<Uint8Array> };
export class References {
  private images = new Map<string, Fields>();
  private files = new Map<string, Fields>();
  private add(content: unknown) {
    for (const raw of list(content)) {
      const b = field(raw);
      if (!b.attachment || typeof b.attachment !== 'object') continue;
      const ref = field(b.attachment),
        id = text(ref.attachmentId);
      if (b.type === 'image') this.images.set(id, ref);
      if (b.type === 'file') this.files.set(id + '\0' + text(ref.name), ref);
    }
  }
  event(e: Raw) {
    const d = e.data;
    switch (e.type) {
      case 'user/message':
      case 'tool/ptc-dispatch':
        this.add(d.content);
        break;
      case 'system/message':
      case 'developer/message':
      case 'tool/result':
      case 'team/message/queued':
        this.add(field(d.message).content);
        break;
      case 'agent/inbox/spliced':
        for (const item of list(d.inserted)) this.add(field(item).content);
        break;
      case 'compaction/summary':
        this.add(d.summary);
        this.add(d.rawOutput);
        break;
      case 'assistant/message':
      case 'assistant/attempt':
        if (e.type === 'assistant/message') this.add(field(d.message).content);
        for (const row of list(d.stream)) {
          const chunk = field(field(row).chunk);
          if (field(row).type === 'chunk' && chunk.type === 'block-end') this.add([chunk.block]);
        }
        break;
    }
  }
  async *entries(home: string, signal: AbortSignal): AsyncGenerator<Entry> {
    const notes: string[] = [];
    const store = home ? new ImageStore('', undefined, home) : undefined;
    for (const [kind, refs] of [
      ['image', this.images],
      ['file', this.files],
    ] as const) {
      for (const ref of refs.values()) {
        signal.throwIfAborted();
        const name = pathFor(kind, ref);
        if (!name) {
          notes.push('invalid-' + kind + '\tInvalid attachment reference.');
          continue;
        }
        const absent = () =>
          notes.push(
            name + '\t' + (kind === 'file' ? 'File attachment object is missing.' : 'Attachment object is missing.')
          );
        if (!store) {
          absent();
          continue;
        }
        if (kind === 'image') {
          let data: Buffer;
          try {
            data = await store.read(ref as ImageRef);
          } catch (e) {
            if (e instanceof Failure && e.message === 'attachment_missing') {
              absent();
              continue;
            }
            if (e instanceof Failure && e.message === 'invalid_attachment_ref') {
              notes.push(name + '\tInvalid attachment reference.');
              continue;
            }
            throw e;
          }
          yield { name, data };
        } else {
          let f;
          try {
            f = await openFile(home, name);
          } catch (e) {
            if (field(e).code === 'ENOENT') {
              absent();
              continue;
            }
            throw e;
          }
          try {
            yield { name, data: fileData(f, ref, signal) };
          } finally {
            await f.close();
          }
        }
      }
    }
    if (notes.length) yield { name: 'attachments-missing.txt', data: Buffer.from(notes.join('\n') + '\n') };
  }
}
