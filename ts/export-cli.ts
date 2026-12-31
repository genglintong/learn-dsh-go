import { randomUUID } from 'node:crypto';
import { mkdir, mkdtemp, lstat, realpath, link, open, rm, writeFile, unlink } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { parseArgs } from 'node:util';
import { Source, logName } from './export-archive.js';
import { serve } from './export-http.js';

const invalid = new Error('SESSION_EXPORT_INVALID_CONFIG');
async function directory(path: string) {
  if (!path || !(await lstat(path)).isDirectory()) throw invalid;
  return realpath(path);
}

async function publish(path: string, stream: AsyncIterable<Uint8Array>) {
  const temp = join(dirname(path), '.dsh-export-' + randomUUID());
  const file = await open(temp, 'wx', 0o600);
  try {
    for await (const buf of stream) {
      let i = 0;
      while (i < buf.length) {
        const { bytesWritten } = await file.write(buf, i, buf.length - i);
        if (!bytesWritten) throw new Error();
        i += bytesWritten;
      }
    }
    await file.sync();
    await file.close();
    await link(temp, path);
  } finally {
    await file.close();
    await unlink(temp);
  }
}
async function demoFiles() {
  const root = await mkdtemp(join(tmpdir(), 'dsh-export-demo-'));
  try {
    const dir = join(root, '--demo--', 'alpha');
    await mkdir(dir, { recursive: true });
    const rows = [
      { type: 'session', id: 'alpha', version: 4, createdAt: 1, cwd: '/demo', isSeeded: false, delegationDepth: 0 },
      {
        type: 'user/message',
        time: 2,
        seq: 0,
        surfaceOp: 'append',
        data: {
          id: 'line-0',
          role: 'user',
          source: { kind: 'user' },
          content: [{ type: 'text', text: '6 × 7 = 42' }],
        },
      },
      { type: 'feedback/record', time: 3, seq: 1, data: { category: 'task-result' } },
    ];
    await writeFile(join(dir, logName), rows.map((e) => JSON.stringify(e) + '\n').join(''), { mode: 0o600 });
    return root;
  } catch (e) {
    await rm(root, { recursive: true });
    throw e;
  }
}
async function start() {
  const { values: v } = parseArgs({
    options: {
      root: { type: 'string' },
      compression: { type: 'string', default: 'none' },
      level: { type: 'string', default: '6' },
      'attachment-home': { type: 'string' },
      'include-path': { type: 'boolean' },
      id: { type: 'string' },
      out: { type: 'string' },
      format: { type: 'string', default: 'markdown' },
      serve: { type: 'boolean' },
      descendants: { type: 'boolean' },
      demo: { type: 'boolean' },
    },
  });
  if (
    !['zip', 'markdown'].includes(v.format) ||
    !['none', 'zstd'].includes(v.compression) ||
    !/^[0-9]$/u.test(v.level)
  )
    throw invalid;
  if (v.demo && (v.root || v['attachment-home'] || v.id || v.compression !== 'none' || v['include-path']))
    throw invalid;
  if (v.serve && (v.id || v.out || v.format !== 'markdown' || v.descendants)) throw invalid;
  if (!v.serve && (!v.out || (!v.id && !v.demo) || (v.descendants && v.format !== 'zip'))) throw invalid;
  const demo = v.demo ? await demoFiles() : undefined;
  try {
    const root = await directory(demo ?? v.root ?? '');
    const attachmentHome = v['attachment-home'] ? await directory(v['attachment-home']) : '';
    const config = new Source({
      root,
      compression: v.compression,
      attachmentHome,
      includePath: !!v['include-path'],
      level: Number(v.level),
    });
    if (v.serve) return await serve(config);
    const archive = v.format === 'zip',
      controller = new AbortController();
    process.once('SIGINT', () => controller.abort());
    const snap = await config.read(demo ? 'alpha' : v.id!, archive, controller.signal);
    if (!snap) throw new Error();
    await publish(v.out!, config.body(snap, archive, !!v.descendants, controller.signal));
  } finally {
    if (demo) await rm(demo, { recursive: true });
  }
}
start().catch((e) => {
  console.error(
    e === invalid || String(e?.code ?? '').startsWith('ERR_PARSE_ARGS')
      ? invalid.message
      : e?.code === 'EEXIST'
        ? 'SESSION_EXPORT_DESTINATION_EXISTS'
        : 'SESSION_EXPORT_FAILED'
  );
  process.exitCode = 1;
});
