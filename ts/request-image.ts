import { createHash, randomUUID } from 'node:crypto';
import { constants } from 'node:fs';
import { open, rename, unlink } from 'node:fs/promises';
import { join } from 'node:path';
import sharp, { type Sharp } from 'sharp';
import { encodeImageLadder, imageEncodingQualities as qualities, imageLongEdge as longEdge,
  imagePixelDimensions, imageWebPEffort as webpEffort, syncDirectory, type ImageRef, type ImageStore } from './attachments.js';
import { Failure } from './errors.js';
import { waitForFileLock } from './sdk-lock.js';

type Size = { width: number; height: number };
type Grid = Size & { tokens: number };
type ImageVersion = Pick<ImageRef, 'width' | 'height' | 'mediaType' | 'bytes'>;
type Preview = { ref: ImageRef; key: string; version: ImageVersion; data: Buffer };
export type RequestImage = Preview & { sourcePath: string };
export type RequestImagePolicy = { pixelBudget?: number; targetBytes?: number };
const defaultTargetBytes = 2 * 1024 ** 2;
export const maxRequestImageBytes = 32 * 1024 ** 2;
const resize = { minShrinkFactor: 1.1, byteHeadroom: 0.95 };
const maxImageTokens = 1024;
const patch = 14, cell = 42;
const pad = (value: number) => Math.ceil(value / patch) * patch;
const cells = (value: number) => Math.ceil(value / cell);
const gridTokens = (width: number, height: number) => cells(height) * (cells(width) + 1) + 2;
const aligned = (value: number) => Math.floor(value / patch) * patch;

function solveGrid(width: number, height: number): Size {
  const aspect = height / width;
  const cols = Math.sqrt((maxImageTokens - 2) / aspect + 0.25) - 0.5;
  const rows = cols * aspect;
  if (cols < 1) return { width: cell, height: Math.floor((maxImageTokens - 2) / 2) * cell };
  if (rows < 1) return { width: (maxImageTokens - 3) * cell, height: cell };
  const scale = Math.min(Math.floor(cols) * cell / width, Math.floor(rows) * cell / height);
  return { width: aligned(width * scale), height: aligned(height * scale) };
}

export function requestImageDimensions(source: Size, pixelBudget?: number): Size {
  const { width, height } = source;
  if (pixelBudget !== undefined) {
    const target = imagePixelDimensions(source, pixelBudget);
    return Math.max(target.width, target.height) > 4096 ? longEdge(source, 4096) : target;
  }
  const grid = gridTokens(pad(width), pad(height)) > maxImageTokens ? solveGrid(width, height) : source;
  return longEdge(source, Math.min(4096, width >= height ? grid.width : grid.height));
}

function resizeGrid({ width, height }: Size): Grid {
  const pixels = width * height;
  if (pixels < 544 ** 2) {
    const scale = Math.sqrt(544 ** 2 / pixels);
    width = Math.floor(width * scale);
    height = Math.floor(height * scale);
  }
  const direct = { width: pad(width), height: pad(height) };
  const resized = gridTokens(direct.width, direct.height) <= maxImageTokens ? direct : solveGrid(width, height);
  return { ...resized, tokens: gridTokens(resized.width, resized.height) };
}

export function visionImageTokens(size: Size): number {
  let grid = resizeGrid(size);
  for (let i = 1; i < 10; i++) {
    const next = resizeGrid(grid);
    if (next.width === grid.width && next.height === grid.height) return next.tokens;
    grid = next;
  }
  throw new Failure('invalid_model_request');
}

export function requestImageText(ref: ImageRef, vision: boolean, omitted: boolean, path: string, target: Size): string {
  if (!vision) return `[image omitted because this model accepts text only; attachment ${ref.attachmentId.slice(0, 15)}]`;
  const identity = ref.name === undefined ? ref.attachmentId : `${JSON.stringify(ref.name)} (${ref.attachmentId})`;
  const extension = ref.mediaType === 'image/jpeg' ? 'jpg' : ref.mediaType.slice(6);
  const access = path ? ` Normalized copy (read-only; may be resized or re-encoded): ${JSON.stringify(path)} (${ref.width}x${ref.height}px, ${ref.mediaType}).` +
    ` Source dimensions, format, and byte size may differ. Copy to a writable path ending in .${extension} before editing.` : '';
  if (omitted) return `[image omitted to fit request image limits; ${identity}.` +
    (access || ' No local normalized image path is available; ask the user to attach it again if needed.') + ']';
  return `Image ${identity}; request preview ${target.width}x${target.height}px.` +
    (access || ' It may be resized or re-encoded; source dimensions, format, and byte size may differ.');
}

function requestImage(ref: ImageRef, key: string, size: Size, mediaType: ImageRef['mediaType'], data: Buffer): Preview {
  return { ref, key, version: { ...size, bytes: data.length, mediaType }, data };
}

function variantKey(ref: ImageRef, target: Size, targetBytes: number): string {
  const descriptor = JSON.stringify({
    transformVersion: 'request-image-v7', attachmentId: ref.attachmentId,
    targetWidth: target.width, targetHeight: target.height, maxImageBytes: maxRequestImageBytes, imageTargetBytes: targetBytes,
    resize,
    encoding: { webpQualities: qualities, webpEffort, jpegQualities: qualities,
      order: ['alpha:webp', 'opaque:jpeg'], colourspace: 'srgb' },
  });
  return createHash('sha256').update(descriptor).digest('hex');
}

async function readVariant(path: string, ref: ImageRef, key: string, target: Size, expectedAlpha: boolean): Promise<Preview | undefined> {
  try {
    const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
    let data: Buffer;
    try {
      const info = await file.stat();
      if (!info.isFile() || info.size <= 0 || info.size > maxRequestImageBytes) return;
      data = Buffer.allocUnsafe(info.size + 1);
      let size = 0;
      while (size < data.length) {
        const { bytesRead } = await file.read(data, size, data.length - size, null);
        if (bytesRead === 0) break;
        size += bytesRead;
      }
      if (size !== info.size) return;
      data = data.subarray(0, size);
    } finally { await file.close(); }
    const meta = await sharp(data, { failOn: 'error' }).metadata();
    const { width, height, format, hasAlpha } = meta;
    if (meta.depth !== 'uchar' || meta.space !== 'srgb' || width > target.width || height > target.height ||
        (format !== 'jpeg' && format !== 'webp' && format !== 'png') ||
        (hasAlpha !== expectedAlpha && !(expectedAlpha && format === 'webp'))) return;
    return requestImage(ref, key, { width, height }, `image/${format}`, data);
  } catch {
    // The cache can be rebuilt from the verified source.
  }
}

async function writeVariant(dir: string, path: string, data: Buffer, signal?: AbortSignal): Promise<void> {
  const temporary = join(dir, '.pending-' + randomUUID());
  const file = await open(temporary, 'wx', 0o600);
  try {
    try {
      await file.writeFile(data);
      await file.sync();
    } finally { await file.close(); }
    signal?.throwIfAborted();
    await rename(temporary, path);
    await syncDirectory(dir);
  } finally { await unlink(temporary).catch(() => {}); }
}

export async function readRequestImage(images: ImageStore, ref: ImageRef, policy: RequestImagePolicy, signal?: AbortSignal): Promise<RequestImage> {
  const { data: stored, store } = await images.readSource(ref);
  const sourcePath = store.displayPath(ref, store.displayRoot());
  signal?.throwIfAborted();
  const target = requestImageDimensions(ref, policy.pixelBudget);
  const targetBytes = policy.targetBytes ?? defaultTargetBytes;
  const key = variantKey(ref, target, targetBytes);
  if (target.width === ref.width && target.height === ref.height && stored.length <= targetBytes) {
    return { ref, key, version: ref, data: stored, sourcePath };
  }
  const raster = sharp(stored, { failOn: 'error' }).toColourspace('srgb');
  const alpha = (await raster.metadata()).hasAlpha;
  const prefix = key.slice(0, 2);
  try {
    let dir: string;
    try {
      dir = await store.directory('request-images', prefix);
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== 'ENOENT') throw error;
      dir = await store.directory('request-images', prefix, true);
    }
    const path = join(dir, key);
    const cached = await readVariant(path, ref, key, target, alpha);
    signal?.throwIfAborted();
    if (cached) return { ...cached, sourcePath };
    const release = await waitForFileLock(path + '.lock', signal);
    try {
      const published = await readVariant(path, ref, key, target, alpha);
      signal?.throwIfAborted();
      if (published) return { ...published, sourcePath };
      const version = await encodeVariant(ref, key, raster, target, targetBytes, alpha, signal);
      await writeVariant(dir, path, version.data, signal);
      return { ...version, sourcePath };
    } finally { await release(); }
  } catch (error) {
    signal?.throwIfAborted();
    if (error instanceof Failure && error.message === 'invalid_model_request') throw error;
    throw new Failure('attachment_io');
  }
}

async function encodeVariant(ref: ImageRef, key: string, raster: Sharp, target: Size, targetBytes: number, alpha: boolean,
  signal?: AbortSignal): Promise<Preview> {
  for (;;) {
    const preview = raster.clone().resize(target.width, target.height, { fit: 'fill', withoutEnlargement: true });
    const { data, mediaType } = await encodeImageLadder(preview, alpha, targetBytes, signal);
    signal?.throwIfAborted();
    if (data.length <= maxRequestImageBytes) {
      return requestImage(ref, key, target, mediaType, data);
    }
    const edge = Math.max(target.width, target.height);
    if (edge === 1) throw new Failure('invalid_model_request');
    const divisor = Math.max(resize.minShrinkFactor, Math.sqrt(data.length / (resize.byteHeadroom * maxRequestImageBytes)));
    target = longEdge(ref, Math.max(1, Math.min(edge - 1, Math.floor(edge / divisor))));
  }
}
