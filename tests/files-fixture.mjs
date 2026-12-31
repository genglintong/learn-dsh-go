import assert from 'node:assert/strict';

export const filesBeta = 'files-api-2025-04-14';

export async function acceptFile(request, response, body, uploads, code = 200, authHeader = 'x-api-key') {
  assert.equal(request.method, 'POST');
  assert.equal(request.headers['anthropic-version'], '2023-06-01');
  assert.equal(request.headers['anthropic-beta'], filesBeta);
  assert.ok(request.headers[authHeader]);
  const contentType = request.headers['content-type'];
  const form = await new Response(body, { headers: { 'content-type': contentType } }).formData();
  assert.deepEqual([...form.keys()].sort(), ['expires_after[anchor]', 'expires_after[seconds]', 'file']);
  assert.equal(form.get('expires_after[anchor]'), 'created_at');
  assert.equal(form.get('expires_after[seconds]'), '604800');
  const file = form.get('file');
  assert.match(file.name, /^dsh-[a-f0-9]{16}-[a-f0-9]{8}\.(png|jpeg|webp)$/);
  const data = Buffer.from(await file.arrayBuffer()).toString('base64');
  const id = 'file-fixture-' + (uploads.length + 1);
  uploads.push({ id, filename: file.name, type: file.type, data });
  response.writeHead(code, { 'Content-Type': 'application/json' });
  response.end(JSON.stringify(code === 200 ? {
    id, type: 'file', filename: file.name, mime_type: file.type, size_bytes: file.size, created_at: new Date().toISOString(),
  } : code === 429
    ? { error: { type: 'rate_limit_error', message: 'fixture upload rate limit' } }
    : { error: { type: 'not_found_error', message: 'fixture has no Files API' } }));
}

export function rejectFileId(response, id) {
  response.writeHead(400, { 'Content-Type': 'application/json' });
  response.end(JSON.stringify({ error: { type: 'invalid_request_error', message: `file ${id} expired` } }));
}

export function quotaFilesFixture({ rejectedUploads = 1, inventory = 'owned', sticky = false } = {}) {
  const operations = [];
  const uploads = [];
  const firstAttempts = Promise.withResolvers();
  let posts = 0;
  const file = (id, date, filename = 'dsh-test.png') => ({
    id, type: 'file', filename, mime_type: 'image/png', size_bytes: 1, created_at: date,
  });
  const reply = (response, status, value) => {
    response.writeHead(status, { 'Content-Type': 'application/json' });
    response.end(JSON.stringify(value));
  };
  async function handle(request, response, body) {
    const path = new URL(request.url, 'http://127.0.0.1');
    assert.equal(request.headers['anthropic-beta'], filesBeta);
    assert.equal(request.headers['anthropic-version'], '2023-06-01');
    assert.ok(request.headers['x-api-key']);
    if (request.method === 'POST' && path.pathname === '/v1/files') {
      operations.push('upload');
      const attempt = ++posts;
      if (attempt === rejectedUploads) firstAttempts.resolve();
      if (attempt <= rejectedUploads || sticky) {
        await firstAttempts.promise;
        return reply(response, 429, { error: { type: 'invalid_request_error', code: 'file_quota', message: 'file count quota exceeded' } });
      }
      return await acceptFile(request, response, body, uploads);
    }
    if (request.method === 'GET' && path.pathname === '/v1/files') {
      assert.deepEqual([...path.searchParams.keys()].sort(), path.searchParams.has('after_id') ? ['after_id', 'limit'] : ['limit']);
      assert.equal(path.searchParams.get('limit'), '1000');
      const cursor = path.searchParams.get('after_id');
      operations.push(cursor === null ? 'first page' : 'second page');
      const foreign = file('older-foreign', '2024-01-01T00:00:00Z', 'user-example.png');
      if (inventory === 'foreign') return reply(response, 200, { data: [foreign], has_more: false });
      if (cursor === null) return reply(response, 200, { data: [
        file('newer-owned', '2024-01-04T00:00:00Z'), file('page-cursor', '2024-01-03T00:00:00Z'),
      ], last_id: 'page-cursor', has_more: true });
      assert.equal(cursor, 'page-cursor');
      if (inventory === 'malformed') return reply(response, 200, { data: [], has_more: 'yes' });
      return reply(response, 200, { data: [
        file('oldest-owned', '2024-01-02T00:00:00Z'), foreign,
      ], has_more: false });
    }
    assert.equal(request.method, 'DELETE');
    const id = path.pathname.split('/').at(-1);
    const candidate = { 'oldest-owned': 'delete oldest owned', 'page-cursor': 'delete next owned' }[id];
    assert.ok(candidate);
    operations.push(candidate);
    reply(response, 200, { id, type: 'file_deleted' });
  }
  return { handle, operations, uploads };
}
