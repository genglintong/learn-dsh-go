import * as zlib from 'node:zlib';
import { Failure } from './errors.js';

const corrupt = (): never => { throw new Failure('session_corrupt'); };

function scanNativeZstd(data: Buffer, limit = Number.POSITIVE_INFINITY): number[] {
  const ends: number[] = [];
  for (let offset = 0; offset < data.length;) {
    if (data.length - offset < 4) return ends;
    if (data.readUInt32LE(offset) !== 0xfd2fb528) return corrupt();
    offset += 4;
    if (offset === data.length) return ends;
    const descriptor = data[offset++];
    if (descriptor & 0x18) return corrupt();

    const size = descriptor >>> 6;
    const single = Boolean(descriptor & 0x20);
    const dictionary = descriptor & 3;
    offset += (single ? 0 : 1) + (dictionary === 3 ? 4 : dictionary) + (size ? 1 << size : Number(single));
    if (offset > data.length) return ends;
    for (;;) {
      if (data.length - offset < 3) return ends;
      const block = data.readUIntLE(offset, 3);
      const type = (block >>> 1) & 3;
      if (type === 3) return corrupt();
      offset += 3 + (type === 1 ? 1 : block >>> 3);
      if (offset > data.length) return ends;
      if (block & 1) break;
    }
    if (descriptor & 4) offset += 4;
    if (offset > data.length) return ends;
    ends.push(offset);
    if (ends.length >= limit) break;
  }
  return ends;
}

export function encodeNativeZstd(data: Buffer | string): Buffer {
  return zlib.zstdCompressSync(data, { params: { [zlib.constants.ZSTD_c_checksumFlag]: 1 } });
}

export const supportsNativeZstd = typeof zlib.zstdCompressSync === 'function' && typeof zlib.zstdDecompressSync === 'function';

export function decodeNativeZstdHeader(data: Buffer): Buffer | undefined {
  const [end] = scanNativeZstd(data, 1);
  return end === undefined ? undefined : decodeNativeZstd(data.subarray(0, end)).plaintext;
}

export function decodeNativeZstd(data: Buffer): { plaintext: Buffer; recovered?: Buffer; committed: number } {
  const ends = scanNativeZstd(data);
  if (!ends.length) return corrupt();
  let committed = 0;
  const frames = ends.map((end, index) => {
    let frame: Buffer;
    try {
      frame = zlib.zstdDecompressSync(data.subarray(committed, end));
    } catch {
      return corrupt();
    }
    committed = end;
    if (index === 0 && (!frame.length || frame.indexOf(0x0a) !== frame.length - 1)) return corrupt();
    return frame;
  });
  // Committed frames must end with a complete JSONL record.
  const last = frames.findLast(frame => frame.length);
  if (!last || last[last.length - 1] !== 0x0a) return corrupt();
  let recovered: Buffer | undefined;
  if (committed < data.length) {
    let available: Buffer | undefined;
    try {
      available = zlib.zstdDecompressSync(data.subarray(committed), { finishFlush: zlib.constants.ZSTD_e_flush });
    } catch {
      // A final frame may have ended before the decoder could emit data.
    }
    if (available) {
      const end = available.lastIndexOf(0x0a) + 1;
      if (end) {
        recovered = available.subarray(0, end);
        frames.push(recovered);
      }
    }
  }
  return { plaintext: Buffer.concat(frames), recovered, committed };
}
