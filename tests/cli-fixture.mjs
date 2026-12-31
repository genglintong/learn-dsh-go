import assert from 'node:assert/strict';
import { execFile, spawnSync } from 'node:child_process';
import { createServer } from 'node:http';

const ports = [
  ['Go', process.env.DSH_TEST_GO_BIN || './dist/dsh-go', []],
  ['TypeScript', process.execPath, [process.env.DSH_TEST_TS_ENTRY || 'dist/ts/cli.js']],
];
const environment = (extra = {}) => ({
  ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('DSH_') && key !== 'DEEPSEEK_API_KEY')),
  ...extra,
});
function cli(port, args, extra, input) {
  const [language, bin, base] = port;
  const result = spawnSync(bin, [...base, ...args], {
    env: environment(extra), input, encoding: 'utf8', timeout: 5000,
  });
  assert.ifError(result.error);
  return parseCLI(language, result);
}
function parseCLI(language, result) {
  assert.ok([0, 1, 2].includes(result.status), language);
  const output = result.stdout.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
  return { status: result.status, output, code: result.stderr.trim() };
}
// Nonblocking reads let independent log snapshots share one test deadline.
function cliAsync([language, bin, base], args, extra, signal) {
  return new Promise((resolve, reject) => {
    const child = execFile(bin, [...base, ...args], { env: environment(extra), signal, timeout: 5000 },
      (error, stdout, stderr) => {
        if (error && ![1, 2].includes(error.code)) return reject(error);
        resolve({ status: error?.code ?? 0, stdout, stderr });
      });
    child.stdin.end();
  }).then(result => parseCLI(language, result));
}
function both(args, env, input) {
  const results = ports.map(port => cli(port, args, env, input));
  assert.deepEqual(results[0], results[1]);
  return results[0];
}
const deadline = { timeout: 10000 };
async function withModel(handler, run, receiveFile) {
  const requests = [];
  const server = createServer(async (req, res) => {
    try {
      const parts = [];
      for await (const part of req) parts.push(part);
      const bytes = Buffer.concat(parts);
      if ((req.url.split('?')[0].endsWith('/files') || req.url.startsWith('/v1/files/')) && receiveFile) {
        await receiveFile(req, res, bytes);
        return;
      }
      const body = JSON.parse(bytes);
      requests.push({ method: req.method, url: req.url, body, beta: req.headers['anthropic-beta'],
        compact: req.headers['x-deepseek-harness-compact'], sessionIdentifier: req.headers['x-deepseek-harness-session-id'] });
      await handler(body, res);
    } catch {
      res.destroy();
    }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const env = {
    DSH_PROVIDER: 'deepseek', DSH_BASE_URL: `http://127.0.0.1:${server.address().port}`,
    DSH_MODEL: 'test-model', DEEPSEEK_API_KEY: 'synthetic-fixture',
  };
  try {
    await run(env, requests);
  } finally {
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
  }
}

export { ports, environment, cli, cliAsync, both, deadline, withModel };
