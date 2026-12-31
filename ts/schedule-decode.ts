import { createHash } from 'node:crypto';
import { isDeepStrictEqual } from 'node:util';
import { z } from 'zod';
import { canonicalTimeZone } from './civiltime.js';
import { Cron } from './schedule-cron.js';
import { Rule } from './schedule-rule.js';

const nonempty = z.string().min(1);
const clean = nonempty.refine((s) => s === s.trim());
const stamp = z.iso.datetime({ precision: 3 }).refine((s) => !s.startsWith('0000-') && new Date(s).toISOString() === s);
const shared = { id: clean, title: clean.refine((s) => s.length <= 120), prompt: clean, scheduledAt: stamp };
const time = z.string().regex(/^(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d\.\d{3}$/);
const timeZone = z.string().refine((v) => !!canonicalTimeZone(v));
const weekdays = z
  .array(z.int().min(1).max(7))
  .min(1)
  .refine((ns) => ns.every((n, i) => !i || n > ns[i - 1]));
const record = z.discriminatedUnion('kind', [
  z.strictObject({ ...shared, kind: z.literal('at') }),
  z.strictObject({ ...shared, kind: z.literal('after'), afterSeconds: z.int().positive() }),
  z.strictObject({
    ...shared,
    kind: z.literal('every'),
    everySeconds: z
      .int()
      .min(60)
      .max(Math.floor(Number.MAX_SAFE_INTEGER / 1000)),
  }),
  z.strictObject({ ...shared, kind: z.literal('daily'), time, timeZone }),
  z.strictObject({ ...shared, kind: z.literal('weekly'), time, timeZone, weekdays }),
  z.strictObject({ ...shared, kind: z.literal('cron'), expression: z.string(), timeZone }),
  z.strictObject({ ...shared, kind: z.literal('rrule'), rrule: z.string() }),
]);
const receipt = z.strictObject({
  scheduledAt: stamp,
  deliveredAt: stamp,
  messageId: clean,
  targetSessionId: nonempty.optional(),
});
const create = z.strictObject({ cwd: nonempty.optional(), agentPreset: nonempty.optional() }).default({});
const target = z.discriminatedUnion('kind', [
  z.strictObject({ kind: z.literal('session'), sessionId: nonempty }),
  z.strictObject({ kind: z.literal('new_once'), sessionId: nonempty.optional(), create }),
  z.strictObject({ kind: z.literal('new'), create }),
]);
const persisted = z.strictObject({
  record,
  sessionId: z.unknown().optional(),
  target: target.optional(),
  status: z.enum(['active', 'paused', 'ended', 'inactive']).default('active'),
  involvedSessionIds: z.array(nonempty).optional(),
  createdAt: stamp.optional(),
  updatedAt: stamp.optional(),
  lastDelivery: receipt.optional(),
  pendingDelivery: z.strictObject({ targetSessionId: nonempty }).optional(),
  deliveryHistory: z
    .strictObject({
      earlierRecordsUnavailable: z.boolean(),
      earlierRecordsPruned: z.boolean().default(false),
      records: z.array(receipt.extend({ prompt: z.string().optional() })),
    })
    .optional(),
});

type Stored = z.infer<typeof persisted>;
type BareReceipt = z.infer<typeof receipt>;
export type Receipt = BareReceipt & { targetSessionId: string; prompt?: string };
export type Target = {
  kind: 'session' | 'new_once' | 'new';
  sessionId?: string;
  create?: { cwd?: string; agentPreset?: string };
};
export type Task = Omit<
  Stored,
  'sessionId' | 'target' | 'lastDelivery' | 'deliveryHistory' | 'status' | 'involvedSessionIds'
> & {
  target: Target;
  involvedSessionIds: string[];
  status: 'active' | 'paused' | 'ended';
  lastDelivery?: Receipt;
  deliveryHistory: { records: Receipt[]; earlierRecordsUnavailable: boolean; earlierRecordsPruned: boolean };
};
export const empty = () => ({
  records: [] as Receipt[],
  earlierRecordsUnavailable: false,
  earlierRecordsPruned: false,
});

// The old binding is meaningful only if no explicit target exists. Never
// invent a historical receipt destination from a future reservation.
export function readTask(raw: unknown): Task {
  const {
    record,
    sessionId,
    target: saved,
    status,
    lastDelivery,
    deliveryHistory,
    involvedSessionIds,
    ...metadata
  } = persisted.parse(raw);
  if (record.kind === 'rrule' && new Rule(record.rrule, false).expression !== record.rrule)
    throw Error('noncanonical RRULE');
  if (record.kind === 'cron' && new Cron(record.expression, record.timeZone).expression !== record.expression)
    throw Error('noncanonical Cron');
  const original = saved
    ? saved.kind === 'new'
      ? undefined
      : saved.sessionId
    : sessionId === undefined
      ? undefined
      : nonempty.parse(sessionId);
  const destination: Target =
    saved ?? (original ? { kind: 'session', sessionId: original } : { kind: 'new_once', create: {} });
  if (destination.kind === 'new_once')
    destination.sessionId ??= 'session-schedule-' + createHash('sha256').update(record.id).digest('hex');
  const address = (receipt: BareReceipt): Receipt => {
    const targetSessionId = receipt.targetSessionId ?? original;
    if (!targetSessionId) throw Error('missing receipt destination');
    return { ...receipt, targetSessionId };
  };
  const last = lastDelivery && address(lastDelivery);
  const history = deliveryHistory
    ? { ...deliveryHistory, records: deliveryHistory.records.map(address) }
    : { ...empty(), earlierRecordsUnavailable: true, records: last ? [last] : [] };
  if (new Set(history.records.map((r) => r.messageId)).size !== history.records.length)
    throw Error('duplicate receipt');
  const tail = history.records.at(-1);
  if (tail) {
    const { prompt: _, ...withoutPrompt } = tail;
    if (!isDeepStrictEqual(withoutPrompt, last)) throw Error('latest receipt mismatch');
  } else if (last) throw Error('missing latest receipt');
  return {
    record,
    ...metadata,
    target: destination,
    status: status === 'inactive' ? 'ended' : status,
    involvedSessionIds: involvedSessionIds ?? (destination.sessionId ? [destination.sessionId] : []),
    ...(last ? { lastDelivery: last } : {}),
    deliveryHistory: history,
  };
}
