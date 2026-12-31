import { readFileSync } from 'node:fs';

const source = process.argv[2];
if (!source) throw new Error('Usage: node tests/generate-sdk-time-zones.mjs <tzdata.zi>');

const lines = readFileSync(source, 'utf8').split('\n');
const names = new Set(Intl.supportedValuesOf('timeZone'));
for (const line of lines) {
  if (/^[LZ] /.test(line)) {
    const fields = line.split(/\s+/);
    names.add(fields[1]);
    if (fields[0] === 'L') names.add(fields[2]);
  }
}

console.log(`# Intl time-zone names, Node ${process.versions.node}, ICU ${process.versions.icu}, tz ${process.versions.tz}`);
console.log(`# IANA candidate names from ${lines[0].replace('# ', '')}`);
for (const name of [...names].sort()) {
  let canonical;
  try {
    canonical = new Intl.DateTimeFormat('en-US', { timeZone: name }).resolvedOptions().timeZone;
  } catch {
    continue;
  }
  if (canonical) console.log(canonical === name ? name : `${name}\t${canonical}`);
}
