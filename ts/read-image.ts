import { constants } from 'node:fs';
import { lstat, open, realpath } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, extname, isAbsolute, resolve } from 'node:path';
import { imageSourceDimensionExceeded, imageSourcePixelsExceeded, sourceType, type ImageRef, type ImageStore } from './attachments.js';
import { definition, toolDetails, type Tool, type ToolResult } from './tools.js';

export const sdkAcceptsImages = (model: string) =>
  model === 'deepseek-flash' || (process.env.DSH_VISION_MODELS ?? '').split(',').some(entry => entry.trim() === model);

const extensions = new Map([
  ['.png', 'image/png'], ['.jpg', 'image/jpeg'], ['.jpeg', 'image/jpeg'],
  ['.webp', 'image/webp'], ['.gif', 'image/gif'],
]);

const failure = (errorName: string, code: string, reason: string): ToolResult =>
  ({ text: 'Error: ' + reason, code, [toolDetails]: { errorName } });
const readFailure = (path: string, name: string, code: string, reason: string) =>
  failure(name, code, `cannot read "${path}": ${reason}`);

function fsFailure(path: string, error: unknown): ToolResult {
  const code = (error as NodeJS.ErrnoException | undefined)?.code;
  if (code === 'ENOENT' || code === 'ENOTDIR') return readFailure(path, 'FsError', 'FS_NOT_FOUND', 'not found');
  if (code === 'EACCES' || code === 'EPERM') return readFailure(path, 'FsError', 'FS_PERMISSION_DENIED', 'permission denied');
  return readFailure(path, 'FsError', 'FS_READ_FAILED', 'file could not be read');
}

export function readImageTool(store: ImageStore, model: string, vision: boolean, cwd: () => string): Tool {
  const byteLimit = store.singleImageMessageByteLimit;
  return {
    definition: definition('read_image', 'Read a PNG/JPEG/WebP/GIF file and return the image itself. ' +
      'Large images are downscaled automatically; do not install image libraries or create thumbnails to inspect an image.',
    { file_path: { type: 'string', description: 'Path to the image file, resolved by the filesystem backend.' } }, ['file_path']),
    concurrencySafe: true,
    run: () => undefined,
    async runContext(args, signal) {
      const requested = args.file_path;
      if (typeof requested !== 'string' || !requested.trim() || requested.includes('\x00') || Object.keys(args).length !== 1) {
        return failure('ToolArgsError', 'INVALID_ARGS', 'invalid arguments: file_path must be a non-empty string');
      }
      const extension = extname(requested).toLowerCase();
      const declared = extensions.get(extension);
      if (extension && !declared) {
        return readFailure(requested, 'ImageInputError', 'IMAGE_UNSUPPORTED_FORMAT',
          `the ${extension} extension does not declare a supported image format; read_image accepts PNG/JPEG/WebP/GIF files, including extension-less files in those formats`);
      }
      if (!vision) {
        return failure('ImageInputError', 'MODEL_DOES_NOT_SUPPORT_IMAGES',
          `cannot read "${requested}" as an image: model "${model}" does not declare image input; switch to an image-capable model to read images`);
      }

      signal.throwIfAborted();
      const path = requested === '~' || requested.startsWith('~/') || process.platform === 'win32' && requested.startsWith('~\\')
        ? homedir() + requested.slice(1) : requested;
      const spelling = isAbsolute(path) ? path : process.platform === 'win32' ? resolve(cwd(), path) : cwd() + '/' + path;
      let canonical: string;
      let data: Buffer;
      try {
        canonical = await realpath(spelling);
        const expected = await lstat(canonical, { bigint: true });
        if (!expected.isFile()) return readFailure(canonical, 'FsError', 'FS_NOT_REGULAR_FILE', 'not a regular file');
        if (expected.size > BigInt(byteLimit)) {
          return readFailure(canonical, 'FsError', 'FS_TOO_LARGE', `${expected.size} bytes exceeds the ${byteLimit}-byte limit`);
        }
        const file = await open(canonical, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
        try {
          const actual = await file.stat({ bigint: true });
          if (!actual.isFile() || actual.dev !== expected.dev || actual.ino !== expected.ino) {
            return readFailure(canonical, 'FsError', 'FS_READ_FAILED', 'file changed before read');
          }
          const chunks: Buffer[] = [];
          let bytes = 0;
          for await (const chunk of file.createReadStream({ start: 0, end: byteLimit, autoClose: false, signal })) {
            chunks.push(chunk);
            bytes += chunk.byteLength;
          }
          if (bytes > byteLimit) return readFailure(canonical, 'FsError', 'FS_TOO_LARGE', `content exceeds the ${byteLimit}-byte limit`);
          data = Buffer.concat(chunks, bytes);
        } finally { await file.close(); }
      } catch (error) {
        signal.throwIfAborted();
        return fsFailure(resolve(spelling), error);
      }

      signal.throwIfAborted();
      const mediaType = declared ?? sourceType(data);
      if (!mediaType) {
        return readFailure(canonical, 'ImageInputError', 'IMAGE_UNSUPPORTED_FORMAT',
          'the file content is not a supported image format; read_image accepts PNG/JPEG/WebP/GIF');
      }
      let prepared;
      try {
        prepared = await store.prepareImage(data, mediaType, basename(canonical));
      } catch (error) {
        const code = error instanceof Error ? error.message : '';
        switch (code) {
          case 'Declared image type does not match its bytes.':
            return readFailure(canonical, 'AttachmentError', 'IMAGE_TYPE_MISMATCH', `the ${extension} extension declares ${mediaType}, but the bytes use a different image format; rename the file to match its actual format if it is PNG/JPEG/WebP/GIF, or convert it to one of those formats`);
          case imageSourcePixelsExceeded:
            return readFailure(canonical, 'AttachmentError', 'IMAGE_TOO_MANY_PIXELS',
              `the image exceeds the ${store.sourceImageDimensions.maxPixels}-pixel decoded-size limit; downscale the image and read the smaller copy`);
          case imageSourceDimensionExceeded:
            return readFailure(canonical, 'AttachmentError', 'IMAGE_DIMENSION_TOO_LARGE',
              `at least one image side exceeds the ${store.sourceImageDimensions.maxDimension}px limit; downscale the image and read the smaller copy`);
          default:
            return readFailure(canonical, 'AttachmentError', 'INVALID_IMAGE',
              'the bytes do not decode as a supported PNG/JPEG/WebP/GIF image; the file may be truncated or corrupt');
        }
      }
      signal.throwIfAborted();
      try {
        await store.publish([prepared]);
      } catch {
        return failure('AttachmentError', 'ATTACHMENT_WRITE_FAILED', 'Stored attachment failed.');
      }
      const text = imageEnvelope(canonical, prepared.ref);
      return { text, [toolDetails]: { path: canonical,
        blocks: [{ type: 'text', text }, { type: 'image', attachment: prepared.ref }] } };
    },
  };
}

function imageEnvelope(path: string, ref: ImageRef): string {
  let scaled = '';
  if (ref.originalDimensions) {
    const x = (ref.originalDimensions.width / ref.width).toFixed(2);
    const y = (ref.originalDimensions.height / ref.height).toFixed(2);
    const advice = x === y ? `multiply coordinates by ${x}` : `multiply x coordinates by ${x} and y coordinates by ${y}`;
    scaled = ` (downscaled from ${ref.originalDimensions.width}x${ref.originalDimensions.height} px; ${advice} to locate features in the original file)`;
  }
  return `<path>${path}</path>\n<type>image</type>\n<content>\n${ref.mediaType} image, ${ref.width}x${ref.height} px, ${ref.bytes} bytes${scaled}\n</content>`;
}
