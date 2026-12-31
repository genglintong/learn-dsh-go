import { randomUUID } from 'node:crypto';
import { link, mkdir, open, readdir, readFile, unlink } from 'node:fs/promises';
import { join } from 'node:path';
import { AttemptWriter, attemptIdPattern, inspectAttempts, type Attempt } from './attempts.js';
import { promptText, readUserContent, type UserContentBlock } from './attachments.js';
import { Failure } from './errors.js';
import type { Draft } from './runtime.js';

export type Record = Draft & { version: number; revision: number; attemptId?: string; sdkMessageId?: string };

export function requireSession(session: string): void {
  if (!/^[A-Za-z0-9_-]{1,64}$/.test(session)) throw new Failure('invalid_session');
}

const recordName = (revision: number) => String(revision).padStart(8, '0') + '.json';
const isIOCode = (error: unknown, code: string) => (error as NodeJS.ErrnoException | null)?.code === code;

function validUserContent(message: Record['messages'][number], sdk: boolean): boolean {
  const blocks = message.user_content_blocks;
  if (blocks === undefined) return true;
  return message.role === 'user' && (sdk || !message.sdk_context) && message.user_text_blocks === undefined && Array.isArray(blocks) &&
    blocks.every((block): block is UserContentBlock => readUserContent(block) !== undefined) &&
    blocks.some(block => block.type === 'image') && promptText(blocks) === message.content;
}

function validToolContent(message: Record['messages'][number]): boolean {
  const blocks = message.tool_content_blocks;
  if (blocks === undefined) return true;
  return message.role === 'tool' && !message.is_error && !!message.tool_call_id && Array.isArray(blocks) &&
    blocks.every((block): block is UserContentBlock => readUserContent(block) !== undefined) &&
    (blocks.length > 1 || blocks.some(block => block.type === 'image')) && promptText(blocks) === message.content;
}

function valid(record: Record | null, revision: number): record is Record {
  if (!record || record.version !== 1 || record.revision !== revision ||
      (record.sdkMessageId != null && record.sdkMessageId !== '' &&
       (typeof record.sdkMessageId !== 'string' || !/^msg-[0-9a-f]{32}$/.test(record.sdkMessageId))) ||
      (record.attemptId != null && record.attemptId !== '' &&
       (typeof record.attemptId !== 'string' || !attemptIdPattern.test(record.attemptId))) ||
      typeof record.text !== 'string' || !Array.isArray(record.events) || record.events.length < 2 ||
      !Array.isArray(record.messages) || record.messages.length < 2 ||
      !record.messages.every(message => message && validUserContent(message, !!record.sdkMessageId) && validToolContent(message)) ||
      record.messages[0].role !== 'user' || record.events[0]?.type !== 'turn.started' ||
      record.events.at(-1)?.type !== 'turn.completed') return false;
  const lastAssistant = record.messages.findLastIndex(message => message.role === 'assistant');
  if (lastAssistant < 0 || record.messages[lastAssistant].content !== record.text) return false;
  const results = record.messages.slice(lastAssistant + 1);
  if (!results.length) return true;
  const calls = record.messages[lastAssistant].tool_calls;
  return !!record.sdkMessageId && Array.isArray(calls) && calls.length === results.length
    && new Set(calls.map(call => call?.id)).size === calls.length
    && results.every((result, index) => {
      const call = calls[index];
      return call?.type === 'function' && !!call.function?.name && !!call.id
        && result.role === 'tool' && result.tool_call_id === call.id;
    });
}

export class Journal {
  constructor(readonly root: string) {}

  async startAttempt(session: string): Promise<AttemptWriter> {
    requireSession(session);
    return AttemptWriter.open(join(this.root, '.attempts', session));
  }

  async inspectAttempts(session: string, records: Record[]): Promise<Attempt[]> {
    requireSession(session);
    return inspectAttempts(join(this.root, '.attempts', session), records);
  }

  async load(session: string): Promise<Record[]> {
    requireSession(session);
    const dir = join(this.root, session);
    const records: Record[] = [];
    try {
      const entries = await readdir(dir, { withFileTypes: true });
      const revisions = entries.filter(entry => /^[0-9]{8}\.json$/.test(entry.name));
      revisions.sort((a, b) => a.name.localeCompare(b.name));
      for (const entry of revisions) {
        const next = records.length + 1;
        if (entry.name !== recordName(next) || !entry.isFile()) throw new Failure('session_corrupt');
        const data = await readFile(join(dir, entry.name), 'utf8');
        const record: Record | null = JSON.parse(data);
        if (!valid(record, next)) throw new Failure('session_corrupt');
        records.push(record);
      }
      return records;
    } catch (error) {
      if (error instanceof Failure) throw error;
      if (error instanceof SyntaxError) throw new Failure('session_corrupt');
      if (isIOCode(error, 'ENOENT') && (error as NodeJS.ErrnoException).path === dir) return [];
      throw new Failure('session_io');
    }
  }

  async commit(session: string, record: Record): Promise<void> {
    requireSession(session);
    if (record.revision < 1 || record.revision > 99999999 || !valid(record, record.revision)) {
      throw new Failure('session_corrupt');
    }
    const dir = join(this.root, session);
    const temporary = join(dir, '.pending-' + randomUUID());
    let created = false;
    try {
      await mkdir(dir, { recursive: true, mode: 0o700 });
      const file = await open(temporary, 'wx', 0o600);
      created = true;
      try {
        await file.writeFile(JSON.stringify(record) + '\n');
        await file.sync();
      } finally {
        await file.close();
      }
      // Publishing with link has no replace behavior on an existing revision.
      await link(temporary, join(dir, recordName(record.revision)));
    } catch (error) {
      throw new Failure(isIOCode(error, 'EEXIST') ? 'session_conflict' : 'session_io');
    } finally {
      if (created) await unlink(temporary).catch(() => {}); // Replay ignores pending paths.
    }
  }
}
