import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { checkRoutes, checkFlows } from './auth-scenario.mjs';
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, realpath, rm, writeFile, readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';

const ref = 'DSH_MODEL_SHOP_API_KEY';
const custom = (name) => '- id: llm-deepseek\n  config:\n    apiKeyEnv: ' + JSON.stringify(name) + '\n';
async function temporary(fn) {
  const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-reference-')));
  try {
    const patch = join(root, 'provider.yml');
    await writeFile(patch, custom(ref));
    await mkdir(join(root, 'workspace'));
    await fn(root, patch);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
}
export function registerAuthorization({
  projectPorts,
  projectDeadline,
  cli,
  sdkProcess,
  sdkOK,
  sdkPrompt,
  withModel,
  messagesAnswer,
  messagesToolCalls,
  planSDKEnvironment,
}) {
  for (const name of ['routes', 'flows']) {
    if (process.env.DSH_TEST_AUTH_ROOT)
      test('SDK credential component Original ' + name, { timeout: 15000 }, () =>
        temporary(async (root) => {
          const result = spawnSync(
            process.env.DSH_TEST_AUTH_NODE || process.execPath,
            [fileURLToPath(new URL('./auth-original.mjs', import.meta.url)), name],
            {
              cwd: root,
              encoding: 'utf8',
              timeout: 12000,
              env: { HOME: root, PATH: process.env.PATH, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
            }
          );
          assert.equal(result.status, 0, 'original ' + name);
          assert.ok(result.stdout.trim() === 'ok');
        })
      );
    test('SDK credential component TypeScript ' + name, { timeout: 10000 }, async () => {
      const { EnvironmentCredentials, parseCredentialKey, isCredentialRefName } = await import(
        '../dist/ts/credentials.js'
      );
      const store = new EnvironmentCredentials(() => undefined);
      if (name === 'routes') {
        const { DeepSeekAuth } = await import('../dist/ts/deepseek-auth.js');
        const account = {};
        await checkRoutes({
          router: new DeepSeekAuth(store, account),
          credentials: store,
          account,
          parse: parseCredentialKey,
          valid: isCredentialRefName,
        });
      } else {
        const { AuthorizationService, AuthorizationDeclinedError } = await import('../dist/ts/authorization.js');
        class Paused extends EnvironmentCredentials {
          async modifyRecord(key, fn) {
            return super.modifyRecord(key, async (current) => {
              const next = await fn(current);
              await this.block?.();
              return next;
            });
          }
        }
        const paused = new Paused(() => undefined);
        const svc = new AuthorizationService(paused);
        await checkFlows({
          service: svc,
          store: paused,
          subscribe: (cb) => svc.subscribe(cb),
          decline: () => new AuthorizationDeclinedError(),
        });
      }
    });
  }
  for (const port of projectPorts.filter((p) => p[0] !== 'Original'))
    test(
      'SDK credential isolation ' + port[0] + ' hides explicitly selected custom names from a terminal',
      { timeout: 20000, skip: process.platform === 'win32' },
      (t) =>
        temporary(async (root, patch) => {
          const alias = 'LESSON_BASKET_SLOT';
          await writeFile(patch, custom(alias));
          let sent = 0,
            expected = true,
            hidden = false;
          const sample = 'basket' + String(23 * 4);
          await withModel(
            async (body, res) => {
              sent++;
              expected &&= res.req.headers['x-api-key'] === sample;
              if (sent === 1)
                return messagesToolCalls(res, [
                  {
                    type: 'tool_use',
                    id: 'price',
                    name: 'bash',
                    input: {
                      command:
                        'if command printenv LESSON_BASKET_SLOT >/dev/null || command printenv DSH_ACCOUNT_ACCESS_TOKEN >/dev/null || command printenv DSH_ACCOUNT_BASE_URL >/dev/null; then echo inherited; else echo isolated; fi',
                    },
                  },
                ]);
              const result = body.messages.at(-1).content.find((b) => b.type === 'tool_result');
              hidden = JSON.stringify(result ?? {}).includes('isolated');
              messagesAnswer(res, 'done');
            },
            async (env) => {
              const sdk = await sdkProcess(
                port,
                { ...planSDKEnvironment(root, env), DSH_STORE: '', DSH_MODEL_KEY_REFS: alias, [alias]: sample, DSH_ACCOUNT_ACCESS_TOKEN:sample, DSH_ACCOUNT_BASE_URL:'https://shop.invalid' },
                t,
                ['--patch', patch]
              );
              try {
                await sdkOK(sdk, 'initialize', {
                  cwd: join(root, 'workspace'),
                  provider: 'deepseek-official',
                  model: 'deepseek-v4-pro',
                });
                await sdkOK(sdk, 'session/prompt', sdkPrompt('demo', 'basket price'));
                await sdkOK(sdk, 'session/wait', { sessionId: 'demo' });
                await sdkOK(sdk, 'shutdown');
                assert.equal(sent, 2);
                assert.ok(expected, 'selected model source');
                assert.ok(hidden, 'environment must not cross the tool boundary');
              } finally {
                await sdk.close();
              }
            }
          );
        })
    );

  for (const port of projectPorts) {
    test(
      'SDK credential reference ' + port[0] + ' selects one declared source for Messages',
      projectDeadline(port),
      (t) =>
        temporary(async (root, patch) => {
          let sent = 0,
            expected = false,
            other = false;
          const sample = 'basket' + String(7 * 13);
          await withModel(
            async (_body, res) => {
              sent++;
              expected = res.req.headers['x-api-key'] === sample;
              other = !!res.req.headers.authorization;
              messagesAnswer(res, 'done');
            },
            async (env) => {
              const session = await sdkProcess(
                port,
                { ...planSDKEnvironment(root, env), DSH_STORE: '', [ref]: '  ' + sample + '  ' },
                t,
                ['--patch', patch]
              );
              try {
                await sdkOK(session, 'initialize', {
                  cwd: join(root, 'workspace'),
                  provider: 'deepseek-official',
                  model: 'deepseek-v4-pro',
                });
                await sdkOK(session, 'session/prompt', sdkPrompt('demo', 'basket price'));
                await sdkOK(session, 'session/wait', { sessionId: 'demo' });
                await sdkOK(session, 'shutdown');
                assert.equal(sent, 1);
                assert.ok(expected, 'wire must carry only the selected value');
                assert.ok(!other, 'unexpected fallback');
                assert.ok(!JSON.stringify(session.frames).includes(sample), 'unexpected value in control channel');
              } finally {
                await session.close();
              }
            }
          );
          for (const file of await readdir(root, { recursive: true, withFileTypes: true }))
            if (file.isFile()) {
              const bytes = await readFile(join(file.parentPath, file.name));
              assert.ok(!bytes.includes(sample), 'unexpected value in saved material');
            }
        })
    );
    if (port[0] !== 'Original')
      test(
        'SDK credential reference ' + port[0] + ' rejects an undeclared environment name before startup',
        projectDeadline(port),
        () =>
          temporary(async (root, patch) => {
            for (const name of ['OTHER_VALUE', 'DSH_ACCOUNT_ACCESS_TOKEN','DSH_ACCOUNT_BASE_URL', '../x', 'BAD-REF', '', null, 0, 'DSH_MODEL_1_API_KEY ']) {
              await writeFile(patch, custom(name));
              const r = cli(
                port,
                ['--profile', 'sdk-minimal', '--patch', patch],
                { DSH_HOME: join(root, 'home') },
                ''
              );
              assert.equal(r.code, 'invalid_config');
            }
          })
      );
  }
}
