import { randomBytes } from 'node:crypto';
import { mkdir, open, readFile, readdir, type FileHandle } from 'node:fs/promises';
import { join } from 'node:path';
import type { Record } from './store.js';
import { Failure } from './errors.js';

export const attemptIdPattern = /^[0-9a-f]{32}$/;

type AttemptEvent = { seq: number; type: string; round?: number; code?: string };

export type Attempt = {
  id: string;
  status: 'unclosed' | 'committed' | 'failed';
  revision?: number;
  events: AttemptEvent[];
};

export class AttemptWriter {
  private seq = 0;

  private constructor(readonly id: string, private readonly file: FileHandle) {}

  static async open(directory: string): Promise<AttemptWriter> {
    try {
      const id = randomBytes(16).toString('hex');
      await mkdir(directory, { recursive: true, mode: 0o700 });
      return new AttemptWriter(id, await open(join(directory, id + '.jsonl'), 'wx', 0o600));
    } catch {
      throw new Failure('audit_io');
    }
  }

  async append(event: Omit<AttemptEvent, 'seq'>): Promise<void> {
    try {
      await this.file.writeFile(JSON.stringify({ seq: this.seq + 1, ...event }) + '\n');
      await this.file.sync();
      this.seq++;
    } catch {
      throw new Failure('audit_io');
    }
  }

  async close(): Promise<void> {
    await this.file.close().catch(() => {}); // Every reported event was already synced.
  }
}

export async function inspectAttempts(directory: string, records: Record[]): Promise<Attempt[]> {
  const revisions = new Map<string, number>();
  for (const record of records) {
    if (record.attemptId) {
      if (revisions.has(record.attemptId)) throw new Failure('audit_corrupt');
      revisions.set(record.attemptId, record.revision);
    }
  }
  try {
    const names = (await readdir(directory, { withFileTypes: true })).sort((a, b) =>
      a.name < b.name ? -1 : a.name > b.name ? 1 : 0);
    const attempts: Attempt[] = [];
    for (const entry of names) {
      if (!entry.name.endsWith('.jsonl')) continue;
      const id = entry.name.slice(0, -6);
      if (!attemptIdPattern.test(id)) continue;
      if (!entry.isFile()) throw new Failure('audit_corrupt');
      const text = await readFile(join(directory, entry.name), 'utf8');
      attempts.push(project(id, revisions.get(id), text));
      revisions.delete(id);
    }
    if (revisions.size) throw new Failure('audit_corrupt');
    return attempts;
  } catch (error) {
    if (error instanceof Failure) throw error;
    if (error instanceof SyntaxError) throw new Failure('audit_corrupt');
    const io = error as NodeJS.ErrnoException;
    if (io.code === 'ENOENT' && io.path === directory) {
      if (revisions.size) throw new Failure('audit_corrupt');
      return [];
    }
    throw new Failure('audit_io');
  }
}

function project(id: string, revision: number | undefined, contents: string): Attempt {
  const attempt: Attempt = { id, status: revision ? 'committed' : 'unclosed', revision, events: [] };
  const lines = contents.split('\n');
  lines.pop(); // A final partial write is outside the visible prefix.
  for (const [index, line] of lines.entries()) {
    const event = JSON.parse(line) as AttemptEvent | null;
    if (!event || event.seq !== index + 1 || (index === 0) !== (event.type === 'turn.started') ||
        (event.round != null && !Number.isSafeInteger(event.round)) ||
        (event.code != null && typeof event.code !== 'string')) throw new Failure('audit_corrupt');
    switch (event.type) {
      case 'attempt.failed':
        if (revision || !event.code || index !== lines.length - 1) throw new Failure('audit_corrupt');
        attempt.status = 'failed';
        break;
      case 'turn.started':
      case 'turn.completed':
        break;
      case 'model.request':
      case 'tool.request':
      case 'tool.result':
        if (!event.round || event.round < 1) throw new Failure('audit_corrupt');
        break;
      default:
        throw new Failure('audit_corrupt');
    }
    const { seq, type, round, code } = event;
    attempt.events.push({ seq, type, round: round || undefined, code: code || undefined });
  }
  if (revision && attempt.events.at(-1)?.type !== 'turn.completed') throw new Failure('audit_corrupt');
  return attempt;
}
