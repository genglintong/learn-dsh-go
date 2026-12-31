import type { UserMessage } from './sdk-recover.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';
import type { Desktop } from './app-rows.js';

function elapsed(now: number, previous: number | undefined) {
  if (previous === undefined) return 'unavailable';
  let n = Math.max(0, Math.floor((now - previous) / 1000));
  const parts = [];
  for (const [unit, letter] of [
    [86400, 'd'],
    [3600, 'h'],
    [60, 'm'],
  ] as const) {
    if (n >= unit) parts.push(Math.floor(n / unit) + letter);
    n %= unit;
  }
  return [...parts, n + 's'].join(' ');
}
function formatter(timeZone?: string) {
  return new Intl.DateTimeFormat('en-US', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
    timeZoneName: 'longOffset',
  });
}
function report(zones: Set<string>, source: unknown) {
  if (object(source) && source.kind === 'user' && typeof source.clientTimeZone === 'string')
    zones.add(source.clientTimeZone);
}

export class RequestClock {
  private lastMessage?: number;
  private lastSample?: number;
  private turnSample?: number;
  private readonly zones = new Set<string>();
  observe({ type, time, data }: SDKEvent) {
    if (type === 'turn/start') {
      this.turnSample = undefined;
      this.zones.clear();
    }
    if (type === 'turn/end') this.turnSample = undefined;
    if (type === 'assistant/message' || type === 'tool/result' || type === 'user/message') this.lastMessage = time;
    if (type !== 'user/message') return;
    report(this.zones, data.source);
    if (object(data.source) && data.source.kind === 'time-context') this.lastSample = this.turnSample = time;
  }
  sample(
    config: Desktop,
    now: number,
    turn: number,
    step: number,
    messages: UserMessage[],
    id: () => string
  ): UserMessage | undefined {
    if (
      !config.clock ||
      (this.lastSample !== undefined && now >= this.lastSample && now - this.lastSample < config.refresh)
    )
      return;
    const current = new Set(this.zones);
    for (const message of messages) report(current, message.source);
    const selection = [...current].sort();
    const zone =
      selection.length === 1
        ? selection[0]
        : (config.zone ?? new Intl.DateTimeFormat().resolvedOptions().timeZone ?? 'UTC');
    const label =
      selection.length === 1 ? zone : selection.length ? 'mixed ' + JSON.stringify(selection) : 'unavailable';
    const advice =
      selection.length === 1
        ? 'Interpret otherwise-unqualified dates and times in this zone.'
        : 'Ask the user to clarify otherwise-unqualified dates and times.';
    const p = Object.fromEntries(
      formatter(zone)
        .formatToParts(now)
        .map((part) => [part.type, part.value])
    );
    const delta = p.timeZoneName === 'GMT' ? '+00:00' : p.timeZoneName.slice(3);
    const stamp = `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}:${p.second}${delta}[${zone}]`;
    const base = step === 1 ? 'model-visible message' : 'step context';
    const span = elapsed(now, step === 1 ? this.lastMessage : this.turnSample);
    const text = `Time sampled while preparing turn ${turn}, step ${step}: ${stamp}\nBrowser time zone for this request: ${label}. ${advice}\nElapsed since the preceding ${base}: ${span}.`;
    return {
      id: id(),
      role: 'user',
      source: { kind: 'time-context', form: 'snapshot', sections: [{ name: 'time-context', text }] },
      content: [{ type: 'text', text: '<system-reminder>\n' + text + '\n</system-reminder>' }],
    };
  }
}
