import { readFileSync } from 'node:fs';
import type { ToolDefinition } from './tools.js';

// Static wire declarations only. Registering a handler and authorizing a
// particular call remain responsibilities of the mounted application.
const data = JSON.parse(readFileSync(new URL('../../go/internal/appspec/tools.json', import.meta.url), 'utf8'));
export function appDefinition(name: string): ToolDefinition {
  if (data[name]?.name !== name) throw new Error('missing application tool');
  return { type: 'function', function: structuredClone(data[name]) };
}
export function filePermissions(): Record<string, unknown> {
  return structuredClone(data.filePermissions);
}

export type StockSkill = { name: string; description: string; body: string; provider?: string; user: boolean };
export const stock: { sections: Record<string, string>; skills: StockSkill[] } = JSON.parse(
  readFileSync(new URL('../../go/internal/appspec/stock.json', import.meta.url), 'utf8')
);
