import { once } from 'node:events';
import type { App } from './app.js';
import type { Event, Observer } from './runtime.js';
import { Failure } from './errors.js';

type ID = string | number | null;
type Progress = { jsonrpc: '2.0'; method: 'run/event'; params: { requestId: ID; event: Event } };
type Response = { jsonrpc: '2.0'; id: ID } &
  ({ result: unknown } | { error: { code: number; message: string } });

const bad = (id: ID, code: number, message: string): Response => ({ jsonrpc: '2.0', id, error: { code, message } });

function object(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function validID(id: unknown): id is ID {
  return id === null || typeof id === 'string' || Number.isSafeInteger(id);
}

export async function* inputFrameBatches(includeUnterminated: boolean, maxFrame: number): AsyncGenerator<Buffer[]> {
  let chunks: Buffer[] = [];
  let size = 0;

  function collect(piece: Buffer): void {
    size += piece.length;
    // Leave room for a possible CR before LF.
    if (size > maxFrame + 1) throw new Failure('rpc_input');
    if (piece.length) chunks.push(piece);
  }

  function finish(): Buffer {
    let frame = Buffer.concat(chunks, size);
    if (frame.at(-1) === 0x0d) frame = frame.subarray(0, -1);
    if (frame.length > maxFrame) throw new Failure('rpc_input');
    chunks = [];
    size = 0;
    return frame;
  }

  try {
    for await (const chunk of process.stdin) {
      const bytes: Buffer = chunk;
      const frames: Buffer[] = [];
      let start = 0;
      for (;;) {
        const end = bytes.indexOf(0x0a, start);
        if (end === -1) break;
        try {
          collect(bytes.subarray(start, end));
          frames.push(finish());
        } catch (error) {
          if (frames.length) yield frames;
          throw error;
        }
        start = end + 1;
      }
      if (frames.length) yield frames;
      collect(bytes.subarray(start));
    }
    if (size && includeUnterminated) yield [finish()];
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('rpc_input');
  }
}

export async function* inputFrames(includeUnterminated = true, maxFrame = 1024 * 1024): AsyncGenerator<Buffer> {
  for await (const frames of inputFrameBatches(includeUnterminated, maxFrame)) yield* frames;
}

async function write(frame: Response | Progress): Promise<void> {
  try {
    if (!process.stdout.write(JSON.stringify(frame) + '\n')) await once(process.stdout, 'drain');
  } catch {
    throw new Failure('rpc_output');
  }
}

export async function serve(app: App): Promise<void> {
  try {
    for await (const line of inputFrames()) {
      const [response, stop] = await dispatch(line, app);
      if (response) await write(response);
      if (stop) return;
    }
  } finally {
    process.stdin.pause();
  }
}

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

async function dispatch(line: Buffer, app: App): Promise<[Response | undefined, boolean]> {
  let value: unknown;
  try {
    value = JSON.parse(utf8.decode(line));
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
      case 'run': {
        if (!object(params) || typeof params.prompt !== 'string' ||
            (Object.hasOwn(params, 'session') && (typeof params.session !== 'string' || !params.session)) ||
            (Object.hasOwn(params, 'events') && typeof params.events !== 'boolean')) return invalid();
        const observe: Observer | undefined = id !== undefined && params.events === true
          ? event => write({ jsonrpc: '2.0', method: 'run/event', params: { requestId: id, event } })
          : undefined;
        result = await app.run(params.prompt, params.session as string | undefined, observe);
        break;
      }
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
