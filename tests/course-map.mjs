import { readFileSync } from 'node:fs';

export const units = [
  ['01-first-turn', '01'],
  ['02-messages', '02', 'tool calls preserve order'],
  ['03-tools', '02', 'tool calls preserve order'],
  ['04-composition', '03'],
  ['05-session', '04'],
  ['06-journal', '04'],
  ['07-provider', '05'],
  ['08-sse', '05'],
  ['09-rpc', '06'],
  ['10-capstone', '07'],
];

// Only list exceptions to the unit's default stage. Match the public test title.
const focus = [
  [[2, 3, 4], '01', 'CLI separates'],
  [[91, 92, 99], '02', 'tool calls preserve order'],
  [[17, 18], '02', 'round budget'],
  [[25, 33], '02', 'quantity accepts'],
  [[36, 37], '03', 'authorization precedes'],
  [[51, 52, 53, 54, 55], '04', 'replay distinguishes'],
  [[83, 84], '06', 'typed IDs'],
  [[35, 40, 62, 63, 64, 65, 66, 67, 70, 75, 76, 77], '05', 'HTTP sends schemas'],
  [[31, 34, 38], '03', 'profile denies'],
  [[39, 93, 94, 95], '07', 'installs an opt-in'],
  [[56, 57, 98], '05', 'concurrent Go and TS'],
  [[60], '08', 'successful and failed attempts'],
  [[69, 78, 79], '05', 'rejects HTTP failure'],
  [[71, 72, 73, 74, 80], '05', 'SSE framing'],
  [[81, 87], '06', 'live RPC reads one frame'],
  [[82], '06', 'malformed UTF-8'],
  [[85, 86, 88], '06', 'JSON-RPC framing'],
  [[89], '08', 'RPC progress precedes'],
  [[90], '08', 'live notifications correlate'],
  [[97], '04', 'restart, cross-language history'],
];

export function lesson(number) {
  if (!Number.isInteger(number) || number < 1 || number > 100) throw new RangeError('Expected lesson 001–100');
  const [name, defaultStage, defaultTitle = ''] = units[Math.floor((number - 1) / 10)];
  const file = `docs/lessons/${name}.md`;
  const lines = readFileSync(file, 'utf8').split('\n');
  const id = String(number).padStart(3, '0');
  const start = lines.findIndex(line => line.startsWith(`## ${id} `));
  if (start < 0) throw new Error(`Lesson ${id} is missing from ${file}`);
  const end = lines.findIndex((line, i) => i > start && /^(## |\*\*排查\*\*)/.test(line));
  if (end < 0 || !lines[end].startsWith('**排查**')) throw new Error(`Lesson ${id} has no troubleshooting step`);
  const [, gate, titlePrefix] = focus.find(([ids]) => ids.includes(number)) ?? [[], defaultStage, defaultTitle];
  return {
    file, line: start + 1, title: lines[start].slice(3),
    exercise: lines.slice(start + 1, end + 1).join('\n').trim(),
    pattern: number === 100 ? null : `^chapter ${gate} ${titlePrefix}`,
  };
}
