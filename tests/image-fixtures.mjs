import { createHash } from 'node:crypto';
import { crc32, deflateSync } from 'node:zlib';

export const png = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQI12P4z8DQAAAEgQGA11ChygAAAABJRU5ErkJggg==';
export const jpeg = '/9j/2wBDAAYEBQYFBAYGBQYHBwYIChAKCgkJChQODwwQFxQYGBcUFhYaHSUfGhsjHBYWICwgIyYnKSopGR8tMC0oMCUoKSj/2wBDAQcHBwoIChMKChMoGhYaKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCgoKCj/wAARCAABAAEDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAf/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/8QAFQEBAQAAAAAAAAAAAAAAAAAABgj/xAAUEQEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIRAxEAPwCdABykX//Z';
export const webp = 'UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoBAAEAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA=';
export const gif = 'R0lGODlhAQABAPAAAP8AAAAAACH5BAAAAAAALAAAAAABAAEAAAICRAEAOw==';
export const imageID = data => 'sha256:' + createHash('sha256').update(Buffer.from(data, 'base64')).digest('hex');
// Filenames observed from the fixed SDK release with the two 1224×1429 fixtures.
export const requestVariantKeys = [
  '559396f6088fd496861da24199dd62db60ab6732047f3af0a153af2b8e59b45b',
  'd3cbd9888cd0b7e905e6d10cbcb19a04ad03b6dfa593995b3dae985f352d63ce',
];

export const imagePolicyRoutes = [
  { id: 'deepseek-flash', dimensions: [1187, 1386], variants: 1 },
  { id: 'synthetic-low', imagePixelBudget: 'low', dimensions: [474, 553], variants: 2 },
  { id: 'synthetic-same-area', imagePixelBudget: 262144, dimensions: [474, 553], variants: 2 },
  { id: 'synthetic-other-area', imagePixelBudget: 900000, dimensions: [878, 1025], variants: 3 },
  { id: 'synthetic-soft-bytes', imagePixelBudget: 'low', imageTargetBytes: 1, dimensions: [474, 553], variants: 4 },
  { id: 'synthetic-larger-soft-target', imagePixelBudget: 'low', imageTargetBytes: 4194304, dimensions: [474, 553], variants: 5 },
];
export const imagePressureRoutes = imagePolicyRoutes.slice(0, 2).map(route => ({ ...route, contextWindow: 1_048_576 }));
// Read in first-upload order from the fixed release's request-image cache.
export const imagePolicyVariantKeys = [
  requestVariantKeys[0],
  '26a4a4d7699a95d47792217b3bc44aa4a8c841e549168ef3862d8bc7a60e7b60',
  'f88df227c1fd143106570b1171dcbf846582b3a8ea0c5c487fa104fa335cdf6a',
  '64a9834b93cd5beb8b9fab5bf0c97a32c8b0c45dbf5501ebef13c92f89357c9c',
  '9762e52173998896dfee997d7c57bfecbb86261f9463f9d58c69281e701398b0',
];

export function imagePolicyPatch(routes = imagePolicyRoutes) {
  const models = routes.map(({ id, inputModalities = ['text', 'image'], imagePixelBudget, imageTargetBytes, contextWindow }) =>
    ({ id, inputModalities, imagePixelBudget, imageTargetBytes, contextWindow }));
  const yaml = models.map(({ id, ...config }) => `      - id: ${JSON.stringify(id)}\n` + Object.entries(config)
    .filter(([, value]) => value !== undefined).map(([key, value]) => `        ${key}: ${JSON.stringify(value)}\n`).join('')).join('');
  return '- id: llm-deepseek\n  config:\n    models:' + (yaml ? '\n' + yaml : ' []\n');
}

export function expectedImageBudgetFailure(representation, count) {
  return {
    code: 'IMAGE_OFFLOAD_REQUIRED',
    message: `DeepSeek Messages ${representation} request images exceed the route budget; ${count} more oldest occurrence(s) must be offloaded.`,
    offloadImages: count,
  };
}
export const imageBlock = (data = png, mimeType = 'image/png', name) => ({
  type: 'image', data, mimeType, ...(name === undefined ? {} : { name }),
});

export function pngWithComment(bytes) {
  const input = Buffer.from(png, 'base64');
  const data = Buffer.concat([Buffer.from('tEXtComment\0'), Buffer.alloc(bytes, 'x')]);
  const length = Buffer.alloc(4);
  const checksum = Buffer.alloc(4);
  length.writeUInt32BE(data.length - 4);
  checksum.writeUInt32BE(crc32(data));
  return Buffer.concat([input.subarray(0, -12), length, data, checksum, input.subarray(-12)]).toString('base64');
}

export function pngRaster(width, height, alpha = false) {
  function chunk(type, body) {
    const data = Buffer.concat([Buffer.from(type), body]);
    const head = Buffer.alloc(4);
    head.writeUInt32BE(body.length);
    const checksum = Buffer.alloc(4);
    checksum.writeUInt32BE(crc32(data));
    return Buffer.concat([head, data, checksum]);
  }
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width);
  header.writeUInt32BE(height, 4);
  header[8] = 8;
  header[9] = alpha ? 6 : 2;
  const channels = alpha ? 4 : 3;
  const stride = width * channels + 1;
  const raster = Buffer.alloc(stride * height);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const at = y * stride + x * channels + 1;
      raster[at] = 80 + 60 * (x >= width / 2);
      raster[at + 1] = 110 + 40 * (y >= height / 2);
      raster[at + 2] = 180;
      if (alpha) raster[at + 3] = x >= width / 2 ? 255 : 96;
    }
  }
  return Buffer.concat([Buffer.from('89504e470d0a1a0a', 'hex'), chunk('IHDR', header),
    chunk('IDAT', deflateSync(raster)), chunk('IEND', Buffer.alloc(0))]).toString('base64');
}
