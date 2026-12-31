import { createHash, randomUUID } from 'node:crypto';
import { constants, lstatSync, realpathSync } from 'node:fs';
import { link, lstat, mkdir, open, realpath, unlink } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import type { Metadata, Sharp } from 'sharp';
import { Failure } from './errors.js';
import { object } from './sdk-timeline.js';

const mib = 1024 * 1024;
export const defaultImageUploadLimits = {
  maxImageBytes: 50 * mib, maxMessageImageBytes: 200 * mib, maxImagesPerMessage: 20,
  maxImagePixels: 64_000_000, maxImageDimension: 65535,
  normalizedImageMaxPixels: 2048 * 2048, normalizedImageMaxDimension: 8192, normalizedImageMaxBytes: 4 * mib,
};
export type ImageUploadLimits = typeof defaultImageUploadLimits;
export const imageSourcePixelsExceeded = 'Image exceeds the configured decoded-pixel limit.';
export const imageSourceDimensionExceeded = 'Image exceeds the configured per-side pixel limit.';
export const imageEncodingQualities = [85, 75, 60] as const;
export const imageWebPEffort = 0;
const maxRasterSide = 0x7fffffff;
const attachmentIdPattern = /^sha256:[a-f0-9]{64}$/;
const mediaTypes = ['image/png', 'image/jpeg', 'image/webp'] as const;
type MediaType = typeof mediaTypes[number];
type Dimensions = { width: number; height: number };

export type TextBlock = { type: 'text'; text: string };
export type ImageRef = Dimensions & {
  attachmentId: string;
  mediaType: MediaType;
  bytes: number;
  name?: string;
  originalDimensions?: Dimensions;
};
export type ImageBlock = { type: 'image'; attachment: ImageRef };
export type UserContentBlock = TextBlock | ImageBlock;
export type SDKContentBlock = Record<string, unknown> & { type: string };
type PreparedImage = { ref: ImageRef; data: Buffer };
type EncodedRaster = Dimensions & { data: Buffer; mediaType: 'image/jpeg' | 'image/webp' };

function displayName(name: string | undefined): string | undefined {
  if (name === undefined) return;
  const leaf = name.slice(Math.max(name.lastIndexOf('/'), name.lastIndexOf('\\')) + 1);
  const clean = Buffer.from(leaf).toString('utf8').replace(/[\x00-\x1f\x7f]/g, '').replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '');
  const shortened = clean.slice(0, 255).replace(/[\uD800-\uDBFF]$/, '').replace(/\p{White_Space}+$/u, '');
  return shortened || undefined;
}

function onlyKeys(value: object, keys: readonly string[]): boolean {
  return Object.keys(value).every(key => keys.includes(key));
}

function positiveInt(value: unknown, max: number): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0 && value <= max;
}

function validReferenceDimensions(value: unknown): value is Dimensions & Record<string, unknown> {
  return object(value) && positiveInt(value.width, maxRasterSide) && positiveInt(value.height, maxRasterSide);
}

function validRef(value: unknown): value is ImageRef {
  if (!object(value) || !onlyKeys(value, ['attachmentId', 'mediaType', 'bytes', 'width', 'height', 'name', 'originalDimensions']) ||
      typeof value.attachmentId !== 'string' || value.attachmentId.length !== 71 || !attachmentIdPattern.test(value.attachmentId) ||
      !mediaTypes.some(type => type === value.mediaType) || !positiveInt(value.bytes, Number.MAX_SAFE_INTEGER) ||
      (Object.hasOwn(value, 'name') && (typeof value.name !== 'string' || value.name !== displayName(value.name))) ||
      !validReferenceDimensions(value)) return false;
  if (!Object.hasOwn(value, 'originalDimensions')) return true;
  const original = value.originalDimensions;
  return validReferenceDimensions(original) && onlyKeys(original, ['width', 'height']) &&
    original.width >= value.width && original.height >= value.height &&
    (original.width !== value.width || original.height !== value.height);
}

export function readUserContent(value: unknown): UserContentBlock | undefined {
  if (!object(value)) return;
  if (value.type === 'text' && typeof value.text === 'string' && onlyKeys(value, ['type', 'text'])) {
    return { type: 'text', text: value.text };
  }
  if (value.type === 'image' && onlyKeys(value, ['type', 'attachment']) && validRef(value.attachment)) {
    return { type: 'image', attachment: value.attachment };
  }
}

export function readSDKUserContent(value: unknown): SDKContentBlock | undefined {
  if (!object(value) || typeof value.type !== 'string') return;
  if (value.type === 'text' && typeof value.text !== 'string') return;
  if (value.type === 'image' && !validRef(value.attachment)) return;
  return value as SDKContentBlock;
}

function supportedUploadMedia(value: unknown): boolean {
  return value === 'image/gif' || mediaTypes.some(type => type === value);
}

function validQueryUpload(block: Record<string, unknown>): boolean {
  return typeof block.data === 'string' &&
      supportedUploadMedia(block.mimeType) &&
      (!Object.hasOwn(block, 'name') || typeof block.name === 'string') &&
      onlyKeys(block, ['type', 'data', 'mimeType', 'name']);
}

export function queryInputBlocks(value: unknown): Record<string, unknown>[] {
  if (!Array.isArray(value) || value.length === 0) throw new Failure('session/query requires a non-empty contentBlocks array');
  const blocks = value.map((block): Record<string, unknown> => {
    if (!object(block) || typeof block.type !== 'string') {
      throw new Failure('SDK content blocks require a string type');
    }
    if (block.type === 'text' && (typeof block.text !== 'string' || !onlyKeys(block, ['type', 'text']))) {
      throw new Failure('SDK text blocks require only type and string text');
    }
    if (block.type === 'image') {
      if (Object.hasOwn(block, 'data')) {
        if (!validQueryUpload(block)) {
          throw new Failure('SDK encoded images require string data, a supported mimeType and an optional string name');
        }
      } else if (!object(block.attachment)) {
        throw new Failure('SDK image blocks require encoded data or a durable attachment reference');
      }
    }
    return block;
  });
  if (blocks.every(block => block.type === 'text' && typeof block.text === 'string' && !block.text.trim())) {
    throw new Failure('session/query requires non-blank text or non-text content');
  }
  return blocks;
}

export function promptBlocks(value: unknown): SDKContentBlock[] {
  if (value == null) throw new Failure(`Cannot read properties of ${String(value)} (reading 'filter')`);
  if (!Array.isArray(value)) throw new Failure('blocks.filter is not a function');
  return value.map((block): SDKContentBlock => {
    if (block === null) throw new Failure("Cannot read properties of null (reading 'type')");
    if (object(block) && block.type === 'image' && Object.hasOwn(block, 'data')) {
      return { type: 'image', data: block.data, mimeType: block.mimeType, name: block.name };
    }
    const stored = readSDKUserContent(block);
    if (stored) return stored;
    throw new Failure(object(block) && block.type === 'image' ? 'invalid_attachment_ref' : 'unsupported_content_block');
  });
}

export function promptText(blocks: readonly UserContentBlock[]): string {
  return blocks.flatMap(block => block.type === 'text' ? [block.text] : []).join('');
}

function decodeUpload(data: unknown): Buffer {
  if (typeof data === 'string') {
    const decoded = Buffer.from(data, 'base64');
    if (data.length !== 0 && decoded.toString('base64') === data) return decoded;
  } else if (!Array.isArray(data) && !(object(data) &&
      (Object.hasOwn(data, 'length') || (data.type === 'Buffer' && Array.isArray(data.data))))) {
    const received = data == null ? String(data) : object(data) ? 'an instance of Object' : `type ${typeof data} (${String(data)})`;
    throw new Failure('The first argument must be of type string or an instance of Buffer, ArrayBuffer, or Array or an Array-like Object. Received ' + received);
  }
  throw new Failure('Image upload is not canonical base64.');
}

function checkUploadName(name: unknown): void {
  if (name === undefined || typeof name === 'string') return;
  if (name === null) throw new Failure("Cannot read properties of null (reading 'slice')");
  if (Array.isArray(name)) throw new Failure('leaf.replace is not a function');
  throw new Failure('value.lastIndexOf is not a function');
}

export function sourceType(data: Buffer) {
  if (data.subarray(0, 8).equals(Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]))) return 'image/png';
  if (data[0] === 0xff && data[1] === 0xd8 && data[2] === 0xff) return 'image/jpeg';
  if (data.toString('latin1', 0, 4) === 'RIFF' && data.toString('latin1', 8, 12) === 'WEBP') return 'image/webp';
  const signature = data.toString('latin1', 0, 6);
  if (signature === 'GIF87a' || signature === 'GIF89a') return 'image/gif';
}

function cleanImageChunks(data: Buffer, start: number, riff: boolean, allowed: string[]): boolean {
  for (let offset = start; offset < data.length;) {
    if (offset + 8 > data.length) return false;
    const kind = data.toString('latin1', offset + (riff ? 0 : 4), offset + (riff ? 4 : 8));
    const size = riff ? data.readUInt32LE(offset + 4) : data.readUInt32BE(offset);
    const end = offset + (riff ? 8 + size + (size & 1) : 12 + size);
    if (!allowed.includes(kind) || end > data.length) return false;
    // These fixed-size PNG fields describe resolution and color, not text metadata.
    if (!riff && (kind === 'pHYs' && (size !== 9 || data[offset + 16] > 1) ||
      kind === 'sRGB' && (size !== 1 || data[offset + 8] > 3) ||
      kind === 'gAMA' && (size !== 4 || data.readUInt32BE(offset + 8) === 0) ||
      kind === 'cHRM' && size !== 32)) return false;
    if (kind === 'VP8X' && (size !== 10 || (data[offset + 8] & ~0x10) !== 0)) return false;
    if (kind === 'IEND') return size === 0 && end === data.length;
    offset = end;
  }
  return riff;
}

function cleanJPEG(data: Buffer): boolean {
  let scan = false;
  for (let offset = 2; offset < data.length;) {
    if (scan) {
      offset = data.indexOf(0xff, offset);
      if (offset < 0) return false;
    }
    if (data[offset] !== 0xff) return false;
    while (data[offset] === 0xff) offset++;
    const marker = data[offset++];
    if (scan && (marker === 0 || (marker >= 0xd0 && marker <= 0xd7))) continue;
    if (marker === 0xd9) return offset === data.length;
    if (offset + 2 > data.length) return false;
    const size = data.readUInt16BE(offset);
    if (size < 2 || offset + size > data.length || marker === 0xfe || (marker >= 0xe1 && marker <= 0xef) ||
        (marker === 0xe0 && (size !== 16 || data.toString('latin1', offset + 2, offset + 7) !== 'JFIF\x00'))) return false;
    offset += size;
    scan = marker === 0xda;
  }
  return false;
}

function cleanRaster(source: Buffer, meta: Metadata): boolean {
  if (meta.mediaType === 'image/gif' || (meta.pages ?? 1) > 1 || meta.hasProfile || meta.exif || meta.xmp ||
      meta.icc || meta.iptc || meta.tifftagPhotoshop || meta.comments || meta.orientation ||
      meta.depth !== 'uchar' || meta.space !== 'srgb') return false;
  if (meta.mediaType === 'image/png') return source.byteLength >= 33 && source[24] === 8 && source[25] !== 0 && source[25] !== 4 &&
    cleanImageChunks(source, 8, false, ['IHDR', 'IDAT', 'IEND', 'PLTE', 'tRNS', 'pHYs', 'gAMA', 'sRGB', 'cHRM']);
  if (meta.mediaType === 'image/jpeg') return cleanJPEG(source);
  return source.readUInt32LE(4) === source.byteLength - 8 && cleanImageChunks(source, 12, true, ['VP8 ', 'VP8L', 'VP8X', 'ALPH']);
}

const digest = (data: Buffer) => createHash('sha256').update(data).digest('hex');

export function imageLongEdge(source: Dimensions, edge: number): Dimensions {
  const { width, height } = source;
  if (edge >= Math.max(width, height)) return { width, height };
  return width >= height ? { width: edge, height: Math.max(1, Math.round(edge * height / width)) }
    : { width: Math.max(1, Math.round(edge * width / height)), height: edge };
}

export function imagePixelDimensions(source: Dimensions, maxPixels: number): Dimensions {
  const pixels = source.width * source.height;
  if (pixels <= maxPixels) return { width: source.width, height: source.height };
  const scale = Math.sqrt(maxPixels / pixels);
  let edge = Math.max(1, Math.floor(Math.max(source.width, source.height) * scale));
  let target = imageLongEdge(source, edge);
  while (target.width * target.height > maxPixels && edge > 1) target = imageLongEdge(source, --edge);
  return target;
}

export async function encodeImageLadder(pipeline: Sharp, alpha: boolean, targetBytes: number, signal?: AbortSignal): Promise<EncodedRaster> {
  const mediaType = alpha ? 'image/webp' : 'image/jpeg';
  let smallest: EncodedRaster | undefined;
  for (const quality of imageEncodingQualities) {
    signal?.throwIfAborted();
    const encoder = alpha ? pipeline.clone().webp({ quality, effort: imageWebPEffort }) : pipeline.clone().jpeg({ quality });
    const { data, info: { width, height } } = await encoder.toBuffer({ resolveWithObject: true });
    const encoded: EncodedRaster = { data, width, height, mediaType };
    if (data.byteLength <= targetBytes) return encoded;
    if (!smallest || data.byteLength < smallest.data.byteLength) smallest = encoded;
  }
  return smallest!;
}

async function prepareImageBytes(source: Buffer, declaredMedia: string, filename: string | undefined,
  limits: Readonly<ImageUploadLimits>): Promise<PreparedImage> {
  if (source.byteLength > limits.maxImageBytes) throw new Failure('Image exceeds the configured byte limit.');
  const detected = sourceType(source);
  if (!detected) throw new Failure('invalid_image');
  try {
    const { default: sharp } = await import('sharp');
    const raster = sharp(source, { failOn: 'error', limitInputPixels: false });
    const meta = await raster.metadata();
    if (meta.mediaType !== detected) throw new Failure('invalid_image');
    const dimensions = meta.autoOrient;
    if (!validReferenceDimensions(dimensions)) throw new Failure('invalid_image');
    const { width, height } = dimensions;
    if (width * height > limits.maxImagePixels) throw new Failure(imageSourcePixelsExceeded);
    if (Math.max(width, height) > limits.maxImageDimension) throw new Failure(imageSourceDimensionExceeded);
    await raster.stats(); // Force decoding before trusting a pass-through candidate.
    if (detected !== declaredMedia) throw new Failure('Declared image type does not match its bytes.');
    const name = displayName(filename);
    const extra = name === undefined ? {} : { name };
    if (detected !== 'image/gif' && cleanRaster(source, meta) && source.byteLength <= limits.normalizedImageMaxBytes &&
        width * height <= limits.normalizedImageMaxPixels && Math.max(width, height) <= limits.normalizedImageMaxDimension) return {
      data: source,
      ref: { attachmentId: 'sha256:' + digest(source), mediaType: detected, bytes: source.byteLength, width, height, ...extra },
    };
    const target = imagePixelDimensions(dimensions, limits.normalizedImageMaxPixels);
    const edge = Math.max(target.width, target.height);
    const scale = Math.min(1, limits.normalizedImageMaxDimension / edge);
    const pipeline = raster.clone().autoOrient().toColourspace('srgb').resize({
      width: Math.max(1, Math.floor(target.width * scale)), height: Math.max(1, Math.floor(target.height * scale)),
      fit: 'inside', withoutEnlargement: true,
    });
    const encoded = await encodeImageLadder(pipeline, meta.hasAlpha, limits.normalizedImageMaxBytes);
    const original = encoded.width !== width || encoded.height !== height ? { originalDimensions: { width, height } } : {};
    return { data: encoded.data, ref: { attachmentId: 'sha256:' + digest(encoded.data), mediaType: encoded.mediaType,
      bytes: encoded.data.byteLength, width: encoded.width, height: encoded.height, ...extra, ...original } };
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('invalid_image');
  }
}

const ioCode = (error: unknown) => (error as NodeJS.ErrnoException | undefined)?.code;

export async function syncDirectory(path: string): Promise<void> {
  if (process.platform === 'win32') return;
  const directory = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW);
  try { await directory.sync(); } finally { await directory.close(); }
}

type ImageDirectory = 'objects' | 'request-images';

export class ImageStore {
  private readonly attachmentHome?: string;
  private readonly legacy?: ImageStore;

  constructor(readonly journalRoot: string, private readonly limits = defaultImageUploadLimits, home?: string, readLegacy = false) {
    if (home === undefined) return;
    const expanded = home === '~' ? homedir()
      : home.startsWith('~/') || home.startsWith('~\\') ? join(homedir(), home.slice(2)) : home;
    this.attachmentHome = resolve(expanded);
    if (readLegacy) this.legacy = new ImageStore(journalRoot);
  }

  private directoryParts(category: ImageDirectory): string[] {
    if (this.attachmentHome === undefined) return ['.attachments', 'v1', category];
    return category === 'objects' ? ['attachments', 'v1', category] : ['cache', 'attachments', category];
  }

  displayRoot(): string {
    if (this.attachmentHome !== undefined) return this.attachmentHome;
    if (!this.journalRoot) return '';
    try { return realpathSync(this.journalRoot); } catch { return ''; }
  }

  displayPath(ref: ImageRef, root: string): string {
    if (!root) return '';
    const hash = ref.attachmentId.slice(7);
    return join(root, ...this.directoryParts('objects'), hash.slice(0, 2), hash);
  }

  displayRequestPath(ref: ImageRef, root: string): string {
    const path = this.displayPath(ref, root);
    if (!this.legacy || !path) return path;
    try { lstatSync(path); } catch (error) {
      if (ioCode(error) !== 'ENOENT') return path;
      const oldPath = this.legacy.displayPath(ref, this.legacy.displayRoot());
      try {
        if (oldPath && lstatSync(oldPath).isFile()) return oldPath;
      } catch { /* The legacy location is advisory here. */ }
    }
    return path;
  }

  async directory(category: ImageDirectory, prefix: string, create = false): Promise<string> {
    const root = this.attachmentHome ?? this.journalRoot;
    if (create && this.attachmentHome !== undefined) await mkdir(root, { recursive: true, mode: 0o700 });
    let dir = await realpath(root);
    for (const part of [...this.directoryParts(category), prefix]) {
      const child = join(dir, part);
      if (create) await mkdir(child, { mode: 0o700 }).catch(error => {
        if (ioCode(error) !== 'EEXIST') throw error;
      });
      if (!(await lstat(child)).isDirectory()) throw new Failure('attachment_corrupt');
      if (create) await syncDirectory(dir);
      dir = child;
    }
    return dir;
  }

  get singleImageMessageByteLimit(): number {
    return Math.min(this.limits.maxImageBytes, this.limits.maxMessageImageBytes);
  }

  prepareImage(data: Buffer, mediaType: string, name?: string): Promise<PreparedImage> {
    return prepareImageBytes(data, mediaType, name, this.limits);
  }

  get sourceImageDimensions() {
    return { maxPixels: this.limits.maxImagePixels, maxDimension: this.limits.maxImageDimension };
  }

  async prepare(blocks: readonly SDKContentBlock[]): Promise<{ content: SDKContentBlock[]; images: PreparedImage[] }> {
    // Wire decoding precedes every attachment-store limit and MIME check.
    const uploads = blocks.filter(block => block.type === 'image' && Object.hasOwn(block, 'data'))
      .map(block => ({ data: decodeUpload(block.data), mimeType: block.mimeType, name: block.name }));
    if (uploads.length > this.limits.maxImagesPerMessage) throw new Failure('Image batch exceeds the configured image-count limit.');
    const bytes = uploads.reduce((total, upload) => total + upload.data.length, 0);
    if (bytes > this.limits.maxMessageImageBytes) throw new Failure('Image batch exceeds the configured aggregate image-byte limit.');
    for (const upload of uploads) {
      if (!supportedUploadMedia(upload.mimeType)) throw new Failure(`Image type ${String(upload.mimeType)} is not accepted by this deployment.`);
    }
    const content: SDKContentBlock[] = [];
    const images = new Map<string, PreparedImage>();
    let next = 0;
    for (const block of blocks) {
      if (block.type === 'image' && Object.hasOwn(block, 'data')) {
        const upload = uploads[next++];
        const name = typeof upload.name === 'string' ? upload.name : undefined;
        const prepared = await this.prepareImage(upload.data, String(upload.mimeType), name);
        checkUploadName(upload.name);
        content.push({ type: 'image', attachment: prepared.ref });
        images.set(prepared.ref.attachmentId, prepared);
      } else {
        content.push(block);
      }
    }
    return { content, images: [...images.values()] };
  }

  async read(ref: ImageRef): Promise<Buffer> {
    if (!validRef(ref)) throw new Failure('invalid_attachment_ref');
    const hash = ref.attachmentId.slice(7);
    try {
      const path = join(await this.directory('objects', hash.slice(0, 2)), hash);
      const expected = await lstat(path);
      if (!expected.isFile() || expected.size !== ref.bytes) throw new Failure('attachment_corrupt');
      const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
      let data: Buffer;
      try {
        const stat = await file.stat();
        if (!stat.isFile() || stat.size !== ref.bytes || expected.dev !== stat.dev || expected.ino !== stat.ino) {
          throw new Failure('attachment_corrupt');
        }
        data = Buffer.allocUnsafe(ref.bytes + 1);
        let size = 0;
        while (size < data.length) {
          const { bytesRead } = await file.read(data, size, data.length - size, null);
          if (bytesRead === 0) break;
          size += bytesRead;
        }
        if (size !== ref.bytes) throw new Failure('attachment_corrupt');
        data = data.subarray(0, size);
      } finally { await file.close(); }
      if (digest(data) !== hash || sourceType(data) !== ref.mediaType) throw new Failure('attachment_corrupt');
      try {
        const { default: sharp } = await import('sharp');
        const meta = await sharp(data, { failOn: 'error', limitInputPixels: false }).metadata();
        if (meta.mediaType !== ref.mediaType || meta.width !== ref.width || meta.height !== ref.height) {
          throw new Failure('attachment_corrupt');
        }
      } catch { throw new Failure('attachment_corrupt'); }
      return data;
    } catch (error) {
      if (error instanceof Failure) throw error;
      const code = ioCode(error);
      throw new Failure(code === 'ENOENT' ? 'attachment_missing' : code === 'ELOOP' ? 'attachment_corrupt' : 'attachment_io');
    }
  }

  async publish(images: readonly PreparedImage[]): Promise<void> {
    const existing = new Set<string>();
    // Check existing objects for the whole batch before linking any new names.
    for (const { ref } of images) {
      try {
        await this.read(ref);
        existing.add(ref.attachmentId);
      } catch (error) {
        if (!(error instanceof Failure) || error.message !== 'attachment_missing') throw error;
      }
    }
    for (const { ref, data } of images) {
      let temporary: string | undefined;
      try {
        const dir = await this.directory('objects', ref.attachmentId.slice(7, 9), true);
        if (!existing.has(ref.attachmentId)) {
          const path = join(dir, ref.attachmentId.slice(7));
          const candidate = join(dir, '.pending-' + randomUUID());
          const file = await open(candidate, 'wx', 0o600);
          temporary = candidate;
          try {
            await file.writeFile(data);
            await file.chmod(0o400);
            await file.sync();
          } finally { await file.close(); }
          try { await link(temporary, path); } catch (error) {
            if (ioCode(error) !== 'EEXIST') throw error;
            await this.read(ref);
          }
        }
        // The existing file may have been linked by another process moments ago.
        await syncDirectory(dir);
      } catch (error) {
        if (error instanceof Failure) throw error;
        throw new Failure('attachment_io');
      } finally {
        if (temporary) await unlink(temporary).catch(() => {});
      }
    }
  }

  async readSource(ref: ImageRef): Promise<{ data: Buffer; store: ImageStore }> {
    try {
      return { data: await this.read(ref), store: this };
    } catch (error) {
      if (!this.legacy || !(error instanceof Failure) || error.message !== 'attachment_missing') throw error;
      return { data: await this.legacy.read(ref), store: this.legacy };
    }
  }
}
