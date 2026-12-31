import { openSync, writeSync, closeSync, unlinkSync, mkdtempSync, rmdirSync } from 'node:fs';
import { randomUUID } from 'node:crypto';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import type { CommandConfig } from './jobs-config.js';

export const tail = (b: Buffer, n: number) => {
  if (b.length <= n) return b;
  let at = b.length - n;
  while (at < b.length && (b[at] & 0xc0) === 0x80) at++;
  return b.subarray(at);
};
export const line = (body: string, marker: string) =>
  !body || body.endsWith('\n') ? body + marker : body + '\n' + marker;
export const channels = (out: string, err: string) => (err ? line(out, '[stderr]\n' + err) : out);

// Keep the retained tail bounded separately from the job_output cursor.
export class StreamTail {
  private bytes = Buffer.alloc(0);
  private total = 0;
  private seen = 0;
  private fd?: number;
  private unavailable = false;
  private cut = false;
  path?: string;
  private dir?: string;
  private discard() {
    this.close();
    try {
      if (this.path) unlinkSync(this.path);
    } catch {}
    this.path = undefined;
    try {
      if (this.dir) rmdirSync(this.dir);
    } catch {}
    this.dir = undefined;
    this.unavailable = true;
  }
  private write(b: Buffer) {
    let offset = 0;
    while (offset < b.length) {
      const n = writeSync(this.fd!, b, offset, b.length - offset);
      if (!n) throw new Error('no progress');
      offset += n;
    }
  }
  append(data: Buffer, c: CommandConfig) {
    this.total += data.length;
    if (this.total > c.maxOutputBytes) {
      this.cut = true;
      if (this.total > c.maxSpillBytes) this.discard();
      if (!this.unavailable) {
        try {
          if (this.fd === undefined) {
            this.dir = mkdtempSync(join(tmpdir(), 'dsh-subprocess-'));
            const file = join(this.dir, 'dsh-subprocess-' + randomUUID() + '.log');
            this.fd = openSync(file, 'wx', 0o600);
            this.path = file;
            this.write(this.bytes);
          }
          this.write(data);
        } catch {
          this.discard();
        }
      }
    }
    this.bytes = Buffer.from(tail(Buffer.concat([this.bytes, data]), c.maxOutputBytes));
  }
  close() {
    if (this.fd !== undefined) {
      try {
        closeSync(this.fd);
      } catch {
        this.path = undefined;
      }
      this.fd = undefined;
    }
  }
  pull(dst: OutputDelta, err: boolean, cap: number, final: boolean) {
    const n = this.total - this.seen;
    if (n <= 0) return;
    if (n > this.bytes.length) dst.lost = true;
    let data = this.bytes.subarray(Math.max(0, this.bytes.length - n));
    this.seen = this.total;
    if (!final && data.length) {
      let start = data.length - 1;
      while (start > 0 && (data[start] & 0xc0) === 0x80) start--;
      const b = data[start];
      const need = b >= 0xf0 && b <= 0xf4 ? 4 : b >= 0xe0 && b <= 0xef ? 3 : b >= 0xc2 && b <= 0xdf ? 2 : 1;
      if (data.length - start < need) {
        this.seen -= data.length - start;
        data = data.subarray(0, start);
      }
    }
    dst.append(Buffer.from(data), err, cap);
    return {
      text: data.toString('utf8'),
      channel: err ? ('stderr' as const) : ('stdout' as const),
      ...(n > this.bytes.length ? { gapBefore: true as const } : {}),
    };
  }

  release() {
    this.bytes = Buffer.alloc(0);
  }
  text() {
    return (
      this.bytes.toString('utf8') +
      (this.cut ? '\n[output truncated; full output: ' + (this.path ?? '(unavailable)') + ']' : '')
    );
  }
}

export class OutputDelta {
  private chunks: { err: boolean; data: Buffer }[] = [];
  private bytes = 0;
  total = 0;
  lost = false;

  append(data: Buffer, err: boolean, cap: number) {
    if (!data.length) return;
    this.chunks.push({ err, data });
    this.bytes += data.length;
    this.total += data.length;
    while (this.bytes > cap) {
      const item = this.chunks[0];
      const drop = this.bytes - cap;
      this.lost = true;
      if (this.chunks.length > 1 || drop >= item.data.length) {
        this.bytes -= item.data.length;
        this.chunks.shift();
        continue;
      }
      const keep = tail(item.data, item.data.length - drop);
      this.bytes -= item.data.length - keep.length;
      item.data = Buffer.from(keep);
    }
  }
  take(paths: (string | undefined)[]) {
    const channel = (err: boolean) =>
      Buffer.concat(this.chunks.filter((c) => c.err === err).map((c) => c.data)).toString('utf8');
    let text = channels(channel(false), channel(true));
    if (this.lost)
      text = line(
        text,
        '[some output was dropped from memory; full output: ' +
          (paths.filter(Boolean).join(', ') || '(unavailable)') +
          ']'
      );
    this.bytes = 0;
    this.chunks = [];
    this.lost = false;
    return text;
  }
}
