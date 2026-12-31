export const units = [
  ['01-first-turn', '01'],
  ['02-messages', '02'],
  ['03-tools', '02'],
  ['04-composition', '03'],
  ['05-session', '04'],
  ['06-journal', '04'],
  ['07-provider', '05'],
  ['08-sse', '05'],
  ['09-rpc', '06'],
  ['10-capstone', '07'],
];

const extraGates = new Map([[35, '05'], [40, '05'], [57, '05'], [92, '02'], [97, '04'], [98, '05'], [89, '08'], [90, '08']]);

const focused = new Map([
  [57, 'concurrent Go and TS'],
  [81, 'live RPC reads one frame'],
  [82, 'malformed UTF-8'],
  [89, 'RPC progress precedes'],
  [90, 'live notifications correlate'],
  [98, 'concurrent Go and TS'],
]);

export function lesson(number) {
  const [file, unitGate] = units[Math.floor((number - 1) / 10)];
  return { file: `docs/lessons/${file}.md`, gate: extraGates.get(number) ?? unitGate, focused: focused.get(number) };
}
