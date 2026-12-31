import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { once } from 'node:events';
import { pipeline } from 'node:stream/promises';
import { filename, Source } from './export-archive.js';

const archivePath = '/api/session.export',
  mdPath = '/api/session.markdown';
export function select(url: URL) {
  const archive = url.pathname === archivePath;
  if (!archive && url.pathname !== mdPath) return;
  const params = url.searchParams;
  const id = archive ? params.getAll('sessionId').at(-1) : params.get('sessionId');
  const include = archive ? params.getAll('includeDescendants').at(-1) : undefined;
  if (
    !id ||
    id === '.' ||
    id === '..' ||
    /[\\/\0]/u.test(id) ||
    (include !== undefined && include !== 'true' && include !== 'false')
  )
    return;
  return { id, archive, descendants: include === 'true' };
}
async function respond(req: IncomingMessage, res: ServerResponse, source: Source) {
  res.setHeader('Cache-Control', 'no-store');
  res.setHeader('X-Content-Type-Options', 'nosniff');
  res.setHeader('Cross-Origin-Resource-Policy', 'same-origin');
  const error = (status: number, message: string) => {
    res.writeHead(status, { 'Content-Type': 'text/plain; charset=utf-8' });
    res.end(req.method === 'HEAD' ? undefined : message);
  };
  if (
    req.headers['x-dsh-lesson'] !== 'local' ||
    req.headers.origin ||
    req.headers['sec-fetch-site'] === 'cross-site'
  )
    return error(403, 'forbidden');
  if (!['GET', 'HEAD'].includes(req.method ?? '')) {
    res.setHeader('Allow', 'GET, HEAD');
    return error(405, 'method not allowed');
  }
  const url = new URL(req.url ?? '/', 'http://127.0.0.1');
  if (url.pathname !== mdPath && url.pathname !== archivePath) return error(404, 'not found');
  const selected = select(url);
  if (!selected) return error(400, 'missing or invalid sessionId query parameter');
  const { id, archive, descendants } = selected;
  const controller = new AbortController();
  res.once('close', () => controller.abort());
  let snapshot;
  try {
    snapshot = await source.read(id, archive, controller.signal);
  } catch {
    return error(500, 'session ' + (archive ? 'log' : 'markdown') + ' export failed to read the stored log');
  }
  if (!snapshot) return error(404, 'session not found');
  if (archive) {
    res.writeHead(200, {
      'Content-Type': 'application/zip',
      'Content-Disposition': 'attachment; filename="' + filename(id) + '"',
    });
  } else res.writeHead(200, { 'Content-Type': 'text/markdown; charset=utf-8' });
  if (req.method === 'HEAD') {
    res.end();
    return;
  }
  await pipeline(source.body(snapshot, archive, descendants, controller.signal), res, {
    signal: controller.signal,
  });
}
export async function serve(source: Source) {
  const http = createServer({ maxHeaderSize: 16384 }, (req, res) => {
    void respond(req, res, source).catch(() => res.destroy());
  });
  http.headersTimeout=5000;
  http.keepAliveTimeout=30000;
  http.listen(0, '127.0.0.1');
  await once(http, 'listening');
  const addr = http.address();
  if (!addr || typeof addr === 'string') throw new Error();
  console.log(addr.port);
  try {
    process.stdin.resume();
    await Promise.race([once(process.stdin, 'end'), once(process, 'SIGINT')]);
  } finally {
    process.stdin.pause();
    http.closeAllConnections();
    await new Promise<void>((resolve) => http.close(() => resolve()));
  }
}
