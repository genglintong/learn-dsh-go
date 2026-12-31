import { once } from 'node:events';
import { createInterface } from 'node:readline';
import type { App } from './app.js';
import { Failure } from './errors.js';

type ID = string | number | null;
type Response = { jsonrpc: '2.0'; id: ID } &
  ({ result: unknown } | { error: { code: number; message: string } });

const bad = (id: ID, code: number, message: string): Response => ({ jsonrpc: '2.0', id, error: { code, message } });

function object(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function validID(id: unknown): id is ID {
  return id === null || typeof id === 'string' || Number.isSafeInteger(id);
}

export async function serve(app: App): Promise<void> {
  const input = createInterface({ input: process.stdin, crlfDelay: Infinity });
  try {
    for await (const line of input) {
      if (Buffer.byteLength(line) > 1024 * 1024) throw new Failure('rpc_input');
      const [response, stop] = await dispatch(line, app);
      if (response && !process.stdout.write(JSON.stringify(response) + '\n')) {
        await once(process.stdout, 'drain');
      }
      if (stop) return;
    }
  } finally {
    input.close();
    process.stdin.pause();
  }
}

async function dispatch(line: string, app: App): Promise<[Response | undefined, boolean]> {
  let value: unknown;
  try {
    value = JSON.parse(line);
  } catch {
    return [bad(null, -32700, 'parse_error'), false];
  }
  if (!object(value) || value.jsonrpc !== '2.0' ||
      typeof value.method !== 'string' || !value.method || (Object.hasOwn(value, 'id') && !validID(value.id))) {
    return [bad(null, -32600, 'invalid_request'), false];
  }

  // The guard above checks the ID for requests. Notifications omit it.
  const id = value.id as ID | undefined;
  const params = Object.hasOwn(value, 'params') ? value.params : {};
  const respond = (response: Response): [Response | undefined, boolean] => [id === undefined ? undefined : response, false];
  const invalid = () => respond(bad(id ?? null, -32602, 'invalid_params'));
  let result: unknown;
  let stop = false;
  try {
    switch (value.method) {
      case 'run':
        if (!object(params) || typeof params.prompt !== 'string' ||
            (Object.hasOwn(params, 'session') && (typeof params.session !== 'string' || !params.session))) return invalid();
        result = await app.run(params.prompt, params.session as string | undefined);
        break;
      case 'replay':
        if (!object(params) || typeof params.session !== 'string' || !params.session) return invalid();
        result = await app.replay(params.session);
        break;
      case 'shutdown':
        if (!object(params) || Object.keys(params).length) return invalid();
        result = null;
        stop = true;
        break;
      default:
        return respond(bad(id ?? null, -32601, 'method_not_found'));
    }
  } catch (error) {
    return respond(bad(id ?? null, -32000, error instanceof Failure ? error.message : 'internal_error'));
  }
  return [id === undefined ? undefined : { jsonrpc: '2.0', id, result }, stop];
}
