import { object, protocol } from './account-platform.js';
const text = (v: unknown): v is string => typeof v === 'string';
function optional(v: unknown) {
  if (v == null || v === '') return null;
  if (!text(v)) throw protocol();
  return v;
}
export function profile(v: unknown) {
  if (!object(v) || !text(v.email) || v.mobile === null || v.mobile_number === null) throw protocol();
  const identity = v.id_profile;
  if (identity != null && (!object(identity) || identity.name === undefined)) throw protocol();
  const mobile = optional(v.mobile),
    number = optional(v.mobile_number);
  if (v.id != null && !text(v.id)) throw protocol();
  return {
    id: v.id ?? null,
    name: optional(identity?.name),
    avatarUrl: optional(identity?.picture),
    contact: mobile ?? number ?? optional(v.email),
  };
}
export type Profile = ReturnType<typeof profile>;
const decimal = /^-?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i;
function wallets(v: unknown) {
  if (!Array.isArray(v)) throw protocol();
  return v.map((item: unknown) => {
    if (
      !object(item) ||
      !text(item.balance) ||
      !decimal.test(item.balance) ||
      (item.currency !== 'USD' && item.currency !== 'CNY')
    )
      throw protocol();
    return { currency: item.currency, balance: item.balance };
  });
}
export function balance(v: unknown) {
  if (!object(v)) throw protocol();
  return { status: 'ready' as const, value: wallets(v.normal_wallets), bonusWallets: wallets(v.bonus_wallets) };
}
function timestamp(v: unknown) {
  if (
    !text(v) ||
    !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(v) ||
    !Number.isFinite(Date.parse(v))
  )
    throw protocol();
  return v;
}
export function notice(v: unknown) {
  if (!object(v) || !text(v.id) || !text(v.title) || !text(v.body) || !Array.isArray(v.actions)) throw protocol();
  const actions = v.actions.map((a: unknown) => {
    if (!object(a) || !text(a.label) || (a.style !== 'primary' && a.style !== 'secondary') || !object(a.target))
      throw protocol();
    const target = a.target;
    if (target.type !== 'dismiss' && (target.type !== 'app_route' || target.name !== 'account')) throw protocol();
    return {
      label: a.label,
      style: a.style,
      target: target.type === 'dismiss' ? { type: target.type } : { type: target.type, name: target.name },
    };
  });
  return {
    id: v.id,
    title: v.title,
    body: v.body,
    createdAt: timestamp(v.created_at),
    displayUntil: v.display_until === null ? null : timestamp(v.display_until),
    actions,
    ...(v.data === undefined ? {} : { data: v.data }),
  };
}
export function notifications(v: unknown) {
  if (
    !object(v) ||
    typeof v.next_poll_after !== 'number' ||
    !(v.next_poll_after > 0 && v.next_poll_after <= 2147483.647) ||
    !Array.isArray(v.notifications)
  )
    throw protocol();
  const entries = v.notifications.flatMap((item: unknown) => {
    try {
      return [notice(item)];
    } catch {
      return [];
    }
  });
  return { nextPollAfterSeconds: v.next_poll_after, notifications: entries };
}
