import { Failure } from './errors.js';
import { object, type Fields } from './sdk-timeline.js';

const controls = new Set([
  'time-context',
  'action-cards',
  'creation-recommendations',
  'plugin-recommendations',
  'present',
  'tool-cordis',
  'cordis-host-runner',
  'tool-ask-user',
  'tool-plugin-manager',
  'file-reference-local',
  'deliverable-file-references',
  'skill-office',
  'tool-document',
  'tool-schedule',
  'schedule',
]);
export const applicationRow = (id: unknown): id is string => typeof id === 'string' && controls.has(id);

export type Desktop = {
  clock: boolean;
  refresh: number;
  zone?: string;
  cards: boolean;
  disabled: Set<string>;
  maxFiles: number;
};
export const defaultDesktop = (): Desktop => ({
  clock: true,
  refresh: 600_000,
  cards: true,
  disabled: new Set(),
  maxFiles: 8,
});

export function desktopPatch(options: Desktop, entry: Fields) {
  const invalid = (): never => {
    throw new Failure('invalid_config');
  };
  const id = entry.id;
  if (!applicationRow(id) || Object.keys(entry).length < 2) return invalid();
  for (const [key, value] of Object.entries(entry)) {
    if (key === 'id') continue;
    if (key === 'disabled' && typeof value === 'boolean') {
      if (value) options.disabled.add(id);
      else options.disabled.delete(id);
      if (id === 'time-context') options.clock = !value;
      continue;
    }
    if (key !== 'config' || !object(value)) return invalid();
    // Each config replaces only the corresponding row's settings. Keep
    // activation separate, including when disabled and config travel together.
    switch (id) {
      case 'present':
        options.maxFiles = 8;
        break;
      case 'time-context':
        options.refresh = 600_000;
        delete options.zone;
        break;
      case 'action-cards':
        options.cards = true;
        break;
      case 'tool-ask-user':
        continue;
    }
    for (const [name, param] of Object.entries(value)) {
      if (
        id === 'time-context' &&
        name === 'refreshIntervalMs' &&
        typeof param === 'number' &&
        Number.isSafeInteger(param) &&
        param >= 0
      )
        options.refresh = param;
      else if (id === 'time-context' && name === 'timeZone' && typeof param === 'string') {
        try {
          options.zone = new Intl.DateTimeFormat('en-US', { timeZone: param }).resolvedOptions().timeZone;
        } catch {
          invalid();
        }
      } else if (id === 'action-cards' && name === 'enabled' && typeof param === 'boolean') options.cards = param;
      else if (
        id === 'present' &&
        name === 'maxFiles' &&
        typeof param === 'number' &&
        Number.isSafeInteger(param) &&
        param > 0
      )
        options.maxFiles = param;
      else invalid();
    }
  }
}

export function allowsSkill(settings: Desktop, name: string) {
  const off = settings.disabled;
  switch (name) {
    case 'office':
      return !off.has('skill-office');
    case 'official-plugins':
      return settings.cards && !off.has('action-cards') && !off.has('plugin-recommendations');
    case 'personalized-pages':
      return settings.cards && !off.has('action-cards') && !off.has('creation-recommendations');
    default:
      return true;
  }
}

export function desktopSections(settings: Desktop, all: Record<string, string>) {
  const off = settings.disabled;
  const result = { ...all };
  if (off.has('file-reference-local')) delete result['context:file-reference'];
  if (off.has('schedule') || off.has('tool-schedule')) delete result['tool:schedule'];
  if (off.has('deliverable-file-references')) delete result['ui:deliverable-file-references'];
  return result;
}
