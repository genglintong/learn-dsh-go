import { readFile } from 'node:fs/promises';
import { basename, dirname, join } from 'node:path';
import { Failure } from './errors.js';
import { buildForkSeed } from './fork.js';
import { SDKTimeline } from './sdk-timeline.js';
import { acquireNativeSDKLease, findNativeSDKLog, nativeLogFilename, parseNativeSDKLog, resolveNativeSessionStorage, type SDKSessionStorage } from './sdk-native-timeline.js';
import { decodeNativeZstd } from './sdk-native-zstd.js';

// An offline snapshot, never a resume: do not migrate or repair the source.
export async function forkNative(args: string[]) {
  const compressed = args[0] === '--zstd';
  if (compressed) args = args.slice(1);
  if (!process.env.DSH_HOME?.trim() || process.env.DSH_STORE || args.length < 2 || args.length > 3) throw new Failure('invalid_config');
  const [source, child, cut] = args;
  if (![source, child].every(id => /^[A-Za-z0-9_-]{1,64}$/.test(id))) throw new Failure('invalid_session');
  if (source === child) throw new Failure('session_already_exists');
  if (cut !== undefined && (!/^\d+$/.test(cut) || !Number.isSafeInteger(Number(cut)))) throw new Failure('INVALID_BOUNDARY');
  const storage = resolveNativeSessionStorage({ compression: compressed ? 'zstd' : 'none' });
  await storage.checkEncoding();
  const path = await findNativeSDKLog(storage.root, source, storage.compression);
  if (!path) throw new Failure('unknown_session');
  if (basename(path) !== nativeLogFilename(storage.compression)) throw new Failure('session_format_unsupported');
  const release = await acquireNativeSDKLease(join(dirname(path), 'session.lock'));
  try {
    return await publishFork(storage, await readFile(path), source, child, cut === undefined ? undefined : Number(cut));
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('session_io');
  } finally { await release(); }
}

// A controller request without atSeq includes the last closed turn plus
// standalone events, stopping before the next input or turn. The lower-level
// offline command deliberately defaults to the whole history.
export function controllerCut(events: { type: string; surfaceOp?: unknown }[], requested?: number): number {
  if (requested !== undefined) {
    if (!Number.isSafeInteger(requested) || requested < 0) throw new Failure('gateway/bad-request');
    if (requested >= events.length) throw new Failure('session/fork-unavailable');
    return requested;
  }
  let last = events.findLastIndex(row => row.type === 'turn/end');
  if (last < 0) throw new Failure('session/fork-unavailable');
  while (last + 1 < events.length) {
    const next = events[last + 1];
    if (next.type === 'turn/start' || next.type === 'agent/inbox/spliced' ||
        next.type === 'user/message' && next.surfaceOp === 'append') break;
    last++;
  }
  return last;
}

export async function publishFork(storage: SDKSessionStorage, physical: Buffer, source: string, child: string,
  cut?: number, controller?: 'controller' | 'side') {
  try {
    const compressed = storage.compression === 'zstd';
    const decoded = compressed ? decodeNativeZstd(physical) : { plaintext: physical, committed: physical.length };
    if (decoded.committed !== physical.length || decoded.plaintext.at(-1) !== 10) throw new Failure('session_corrupt');
    const raw = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(decoded.plaintext);
    const [header, ...rows] = raw.slice(0, -1).split('\n');
    if (controller) cut = controllerCut(rows.map(line => JSON.parse(line)), cut);
    if (cut !== undefined && cut >= rows.length) throw new Failure('INVALID_BOUNDARY');
    if (cut !== undefined) rows.length = cut + 1;
    const prefix = rows.length ? rows.join('\n') + '\n' : '';
    const { origin } = parseNativeSDKLog(Buffer.from(header + '\n' + prefix), source);
    const snapshot = buildForkSeed({ events: rows.map(line => JSON.parse(line)) });
    const { inheritedEventCount, events } = snapshot;
    // Preserve inherited bytes even for unfamiliar fields and large numbers.
    const payload = prefix + events.slice(inheritedEventCount).map(event => JSON.stringify(event) + '\n').join('');
    const timeline = await SDKTimeline.open('', child, origin, false, storage);
    try {
      const preset = JSON.parse(header).agentPreset;
      if (typeof preset === 'string') timeline.initialPreset = preset;
      await timeline.publishSeed(payload, controller === 'side' ? source : undefined);
      return { inheritedEventCount, eventCount: events.length };
    } finally { await timeline.close(); }
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure(error instanceof SyntaxError || error instanceof TypeError ? 'session_corrupt' : 'session_io');
  }
}
