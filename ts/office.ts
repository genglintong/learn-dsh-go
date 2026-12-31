import { createHash, randomUUID } from 'node:crypto';
import { lstat, mkdir, writeFile, unlink, rmdir } from 'node:fs/promises';
import { join, dirname, basename, extname, isAbsolute } from 'node:path';
import {
  defaultImageUploadLimits,
  type ImageUploadLimits,
  type ImageStore,
  type UserContentBlock,
  type ImageBlock,
} from './attachments.js';
import { appDefinition } from './app-spec.js';
import { convert } from './office-engine.js';
import { parseCommand, documentTools, OfficeProblem, snapshot, problem } from './office-input.js';
import type { ProjectAccess } from './project-disk.js';
import { FileError } from './project-window.js';
import { invalidArgs } from './tool-input.js';
import { toolDetails, toolAborted, type Tool, type ToolResult } from './tools.js';

type Output = { file: string; size: number; timer: NodeJS.Timeout };
type Agent = { owner: string; files: () => ProjectAccess; model: string; acceptImages: boolean; images: ImageStore };
const plural = (n: number) => (n === 1 ? '' : 's');

export class OfficeService {
  private outputs: Output[] = [];
  private total = 0;
  private active = 0;
  private waiting: (() => void)[] = [];
  private writes: Promise<unknown> = Promise.resolve();
  constructor(
    private readonly home: string,
    private readonly limits: ImageUploadLimits = defaultImageUploadLimits
  ) {}
  private async remove(entry: Output) {
    const index = this.outputs.indexOf(entry);
    if (index === -1) return;
    clearTimeout(entry.timer);
    this.outputs.splice(index, 1);
    this.total -= entry.size;
    const dir = dirname(entry.file);
    await unlink(entry.file).catch(() => {});
    await rmdir(dir).catch(() => {});
    await rmdir(dirname(dir)).catch(() => {});
  }
  private async save(owner: string, name: string, bytes: Buffer) {
    const commit = async () => {
      if (!this.home || !isAbsolute(this.home) || basename(name) !== name)
        problem('INVALID_OUTPUT', 'The output store is unavailable.');
      let dir = this.home;
      for (const part of [
        'office-kit',
        'outputs',
        'session-' + createHash('sha256').update(owner).digest('hex').slice(0, 24),
      ]) {
        dir = join(dir, part);
        await mkdir(dir, { mode: 0o700 }).catch((e) => {
          if (e.code !== 'EEXIST') throw e;
        });
        if (!(await lstat(dir)).isDirectory()) problem('INVALID_OUTPUT', 'Invalid output directory.');
      }
      const dest = join(dir, randomUUID());
      await mkdir(dest, { mode: 0o700 });
      const file = join(dest, name);
      try {
        await writeFile(file, bytes, { mode: 0o600, flag: 'wx' });
      } catch (e) {
        await unlink(file).catch(() => {});
        await rmdir(dest).catch(() => {});
        throw e;
      }
      while (this.outputs.length && this.total + bytes.length > 512 << 20) await this.remove(this.outputs[0]);
      const entry: Output = {
        file,
        size: bytes.length,
        timer: setTimeout(() => {
          this.writes = this.writes.then(() => this.remove(entry));
        }, 86_400_000).unref(),
      };
      this.outputs.push(entry);
      this.total += entry.size;
      return file;
    };
    const result = this.writes.then(commit);
    this.writes = result.catch(() => {});
    return result;
  }
  async close() {
    await this.writes;
    await Promise.all([...this.outputs].map((entry) => this.remove(entry)));
  }
  private async acquire(signal: AbortSignal) {
    signal.throwIfAborted();
    if (this.active < 2) {
      this.active++;
      return;
    }
    if (this.waiting.length >= 8)
      problem('BUSY', 'The document queue is full. Retry after other document operations finish.');
    await new Promise<void>((resolve, reject) => {
      const wake = () => {
        signal.removeEventListener('abort', stop);
        resolve();
      };
      const stop = () => {
        this.waiting.splice(this.waiting.indexOf(wake), 1);
        reject(signal.reason);
      };
      signal.addEventListener('abort', stop, { once: true });
      this.waiting.push(wake);
    });
  }
  private release() {
    const next = this.waiting.shift();
    if (next) next();
    else this.active--;
  }
  tools(agent: Agent): Tool[] {
    return documentTools.map((name) => ({
      definition: appDefinition(name),
      run: () => undefined,
      runContext: (args, signal) => this.execute(name, args, signal, agent),
    }));
  }
  private async execute(
    name: string,
    args: Record<string, unknown>,
    signal: AbortSignal,
    agent: Agent
  ): Promise<ToolResult> {
    const op = name.slice('document_'.length);
    let path = String(args.input);
    try {
      const req = parseCommand(name, args);
      const source = await snapshot(agent.files(), req.input, signal);
      path = source.path;
      if (op === 'render' && !agent.acceptImages)
        throw new OfficeProblem('MODEL_DOES_NOT_SUPPORT_IMAGES', `model "${agent.model}" does not accept images`);
      await this.acquire(signal);
      try {
        signal.throwIfAborted();
        const { images, data, dpi, pageCount, renderer, missingFonts } = await convert(
          req,
          source.bytes,
          this.limits,
          signal
        );
        const fonts = missingFonts?.length
          ? '\nFonts not installed and substituted: ' + missingFonts.join(', ') + '.'
          : '';
        if (images) {
          const n = images.length;
          const text = `Rendered ${n} image${plural(n)} of ${path} (${pageCount} in the document) at ${dpi} DPI with ${renderer}.${fonts}`;
          if (images.some((i) => i.png.length > this.limits.maxImageBytes))
            problem(
              'OUTPUT_TOO_LARGE',
              `an image exceeds the ${this.limits.maxImageBytes}-byte image limit; select a smaller range or a lower dpi`
            );
          const batch = await agent.images.prepare(
            images.map(({ png }) => ({ type: 'image', mimeType: 'image/png', data: png.toString('base64') }))
          );
          signal.throwIfAborted();
          await agent.images.publish(batch.images);
          const blocks: UserContentBlock[] = [{ type: 'text', text }];
          for (const [i, { page, sheet, range }] of images.entries()) {
            const image = batch.content[i] as ImageBlock;
            const { width, height } = image.attachment;
            const label = page ? 'Page ' + page : sheet ? `Sheet "${sheet}"` + (range ? ' ' + range : '') : 'Image';
            blocks.push({ type: 'text', text: `${label}: ${width}x${height} px` }, image);
          }
          return {
            text: blocks.map((b) => (b.type === 'text' ? b.text : '')).join(''),
            [toolDetails]: { blocks, meta: { path } },
          };
        }
        if (!data) return problem('INVALID_OUTPUT', 'The converter returned unreadable output.');
        const file = await this.save(agent.owner, basename(path, extname(path)) + '.' + req.format, data);
        const verb = op === 'convert' ? 'Converted' : 'Recalculated';
        const pages = pageCount ? `, ${pageCount} page${plural(pageCount)}` : '';
        const text = `${verb} ${path} to ${req.format} (${data.length} bytes${pages}): ${file}\nCopy this temporary file to its destination with the shell now; it may be deleted after a retention period or to free space, and is deleted when this conversation ends.${fonts}`;
        return { text, [toolDetails]: { meta: { path, file } } };
      } finally {
        this.release();
      }
    } catch (e) {
      if (signal.aborted) return toolAborted;
      if (e instanceof FileError)
        return {
          text: 'Error: ' + e.message,
          code: e.code,
          [toolDetails]: { errorName: 'FsError', omitErrorReason: true },
        };
      if (e instanceof OfficeProblem && e.code === 'INVALID_ARGS') return invalidArgs(e.message);
      const issue =
        e instanceof OfficeProblem
          ? e
          : new OfficeProblem('OFFICE_INVALID_OUTPUT', 'The converted file could not be stored.');
      return {
        text: `Error: cannot ${op} "${path}": ${issue.message}`,
        code: issue.code,
        [toolDetails]: { errorName: 'OfficeToolError', omitErrorReason: true },
      };
    }
  }
}
