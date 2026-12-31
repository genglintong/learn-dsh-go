import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { mkdtemp, writeFile, readFile, realpath, lstat, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { ImageUploadLimits } from './attachments.js';
import { OfficeProblem, problem, type DocumentInput } from './office-input.js';
import { object } from './sdk-timeline.js';

const exec = promisify(execFile);
const cli = fileURLToPath(new URL('../../node_modules/@deepseek-ai/libreoffice-kit/lib/cli.js', import.meta.url));
const unavailable =
  'The document converter is unavailable. Tell the user this operation is unavailable, or retry later if the cause may be temporary; do not substitute system soffice, npx, or another converter.';
type Image = { page?: number; sheet?: string; range?: string; png: Buffer };
type Result = {
  pageCount?: number;
  missingFonts?: string[];
  dpi?: number;
  images?: Image[];
  renderer?: string;
  data?: Buffer;
};
type Bounds = { count: number; bytes: number; pixels: number; dimension: number };
const tooLarge = () =>
  problem('OUTPUT_TOO_LARGE', 'The output is too large. Select fewer pages, a smaller range, or a lower dpi.');
function invalid(): never {
  return problem('INVALID_OUTPUT', 'The converter returned unreadable output.');
}
async function run(command: string, args: string[], cwd: string, signal: AbortSignal, maxBuffer = 1 << 20) {
  const env: NodeJS.ProcessEnv = { LANG: 'C', LC_ALL: 'C' };
  for (const key of [
    'PATH',
    'HOME',
    'TMPDIR',
    'TEMP',
    'TMP',
    'USERPROFILE',
    'SystemRoot',
    'WINDIR',
    'LOCALAPPDATA',
    'APPDATA',
    'FONTCONFIG_PATH',
    'FONTCONFIG_FILE',
    'XDG_CACHE_HOME',
  ])
    env[key] = process.env[key];
  try {
    const { stdout } = await exec(command, args, {
      signal,
      cwd,
      env,
      maxBuffer,
      encoding: 'buffer',
      windowsHide: true,
    });
    return stdout;
  } catch (e) {
    signal.throwIfAborted();
    const error = e as NodeJS.ErrnoException & { stderr?: Buffer };
    if (error.code === 'ENOENT') return problem('UNAVAILABLE', unavailable);
    if (error.code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER') return tooLarge();
    let code: unknown;
    try {
      code = JSON.parse(error.stderr?.toString('utf8') ?? '').code;
    } catch {
      /* Never forward engine diagnostics. */
    }
    if (code === 'output-too-large') return tooLarge();
    if (code === 'invalid-output') return invalid();
    if (code === 'timeout') return problem('TIMEOUT', 'The document operation timed out.');
    if (code === 'unavailable') return problem('UNAVAILABLE', unavailable);
    if (
      typeof code === 'string' &&
      ['invalid-document', 'unsupported-format', 'invalid-request', 'input-too-large'].includes(code)
    )
      return problem(code.toUpperCase().replaceAll('-', '_'), 'The document operation was rejected.');
    return problem('CONVERSION_FAILED', 'LibreOffice conversion failed.');
  }
}
async function regular(file: string, limit: number) {
  const stat = await lstat(file);
  if (!stat.isFile() || stat.size <= 0 || (await realpath(file)) !== file) return invalid();
  if (stat.size > limit) return tooLarge();
  const bytes = await readFile(file);
  if (bytes.length !== stat.size) return invalid();
  return bytes;
}
async function poppler(
  req: DocumentInput,
  input: string,
  cwd: string,
  signal: AbortSignal,
  bounds: Bounds
): Promise<Result> {
  const info = await run('pdfinfo', [input], cwd, signal, 65536);
  const pageCount = Number(/^Pages:\s+(\d+)\s*$/m.exec(info.toString())?.[1]);
  if (!Number.isSafeInteger(pageCount) || pageCount < 1) invalid();
  if ((req.pages?.length ?? pageCount) > bounds.count) return tooLarge();
  const pages = req.pages?.toSorted((a, b) => a - b) ?? Array.from({ length: pageCount }, (_, i) => i + 1);
  const dpi = req.dpi ?? 144,
    images: Image[] = [];
  let bytes = bounds.bytes;
  for (const page of pages) {
    if (page > pageCount) problem('INVALID_REQUEST', `Selected page lies outside the ${pageCount}-page document.`);
    const png = await run(
      'pdftoppm',
      ['-png', '-singlefile', '-f', String(page), '-l', String(page), '-r', String(dpi), input],
      cwd,
      signal,
      bytes
    );
    bytes -= png.length;
    images.push({ page, png });
  }
  return { pageCount, renderer: 'poppler', dpi, images };
}
async function engine(
  req: DocumentInput,
  input: string,
  cwd: string,
  signal: AbortSignal,
  bounds: Bounds
): Promise<Result> {
  if (req.ext === 'pdf' && req.renderer !== 'libreoffice') {
    try {
      return await poppler(req, input, cwd, signal, bounds);
    } catch (e) {
      if (!(e instanceof OfficeProblem) || e.code !== 'OFFICE_UNAVAILABLE') throw e;
      if (req.renderer === 'poppler')
        return problem('UNAVAILABLE', 'Poppler is unavailable. Omit renderer, or choose libreoffice.');
    }
  }
  const render = req.op === 'render';
  const output = join(cwd, render ? 'images' : 'output.' + req.format);
  const args = [
    cli,
    req.op,
    '--input',
    input,
    '--timeout-ms',
    '60000',
    '--max-input-bytes',
    String(50 << 20),
    '--max-output-bytes',
    String(100 << 20),
  ];
  if (render) {
    args.push(
      '--output-dir',
      output,
      '--max-pages',
      String(bounds.count),
      '--max-pixels',
      String(bounds.pixels),
      '--max-dimension',
      String(bounds.dimension)
    );
    if (req.dpi !== undefined) args.push('--dpi', String(req.dpi));
    if (req.pages) args.push('--pages', req.pages.join(','));
    if (req.range !== undefined) args.push('--range=' + req.range);
  } else args.push('--output', output);
  if (req.sheet !== undefined) args.push('--sheet=' + req.sheet);
  await lstat(cli).catch(() => problem('UNAVAILABLE', unavailable));
  const report = JSON.parse((await run(process.execPath, args, cwd, signal)).toString());
  if (!object(report)) return invalid();
  const missingFonts = Array.isArray(report.missingFonts)
    ? report.missingFonts.filter((v) => typeof v === 'string')
    : [];
  const pageCount = typeof report.pageCount === 'number' ? report.pageCount : undefined;
  if (!render) return { pageCount, missingFonts, data: await regular(output, 100 << 20) };
  if (!Array.isArray(report.images) || typeof report.dpi !== 'number' || !pageCount) return invalid();
  const images: Image[] = [];
  let remaining = bounds.bytes;
  for (const row of report.images) {
    if (!row || typeof row.path !== 'string' || dirname(row.path) !== output) return invalid();
    const png = await regular(row.path, remaining);
    remaining -= png.length;
    images.push({ page: row.page, range: row.range, sheet: row.sheet, png });
  }
  return { images, renderer: 'libreoffice', dpi: report.dpi, pageCount, missingFonts };
}

export async function convert(req: DocumentInput, bytes: Buffer, policy: ImageUploadLimits, abort: AbortSignal) {
  const bounds = {
    count: Math.min(20, policy.maxImagesPerMessage),
    bytes: Math.min(32 << 20, policy.maxMessageImageBytes),
    pixels: Math.min(8_388_608, policy.maxImagePixels),
    dimension: Math.min(8192, policy.maxImageDimension),
  };
  const tmp = await mkdtemp(join(tmpdir(), 'dsh-office-'));
  const signal = AbortSignal.any([abort, AbortSignal.timeout(60_000)]);
  try {
    const dir = await realpath(tmp);
    const input = join(dir, 'input.' + req.ext);
    await writeFile(input, bytes, { mode: 0o600, flag: 'wx', signal });
    const result = await engine(req, input, dir, signal, bounds);
    if (result.images) {
      if (!result.images.length) return invalid();
      if (result.images.length > bounds.count) return tooLarge();
      for (const { png } of result.images) {
        if (png.length < 24 || png.toString('ascii', 1, 4) !== 'PNG') return invalid();
        const width = png.readUInt32BE(16),
          height = png.readUInt32BE(20);
        if (width > bounds.dimension || height > bounds.dimension || width * height > bounds.pixels) return tooLarge();
      }
    }
    return result;
  } catch (e) {
    abort.throwIfAborted();
    if (signal.aborted) return problem('TIMEOUT', 'The document operation timed out.');
    if (e instanceof OfficeProblem) throw e;
    return invalid();
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
}
