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

const extraGates = new Map([[35, '05'], [40, '05'], [57, '05'], [92, '02'], [97, '04'], [98, '05']]);

export function lesson(number) {
  const [file, unitGate] = units[Math.floor((number - 1) / 10)];
  return { file: `docs/lessons/${file}.md`, gate: extraGates.get(number) ?? unitGate };
}
