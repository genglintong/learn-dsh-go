// Tiny OpenDocument sources. A hard-coded stale zero keeps "recalculate"
// distinguishable from a successful byte-for-byte copy of the input.
import { zipSync, strToU8, strFromU8, unzipSync } from 'fflate';
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';

function document(family, content) {
  const mime = 'application/vnd.oasis.opendocument.' + family;
  const xml = (value) => strToU8('<?xml version="1.0" encoding="UTF-8"?>' + value);
  return zipSync({
    mimetype: [strToU8(mime), { level: 0 }],
    'META-INF/manifest.xml':
      xml(`<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">
    <manifest:file-entry manifest:full-path="/" manifest:media-type="${mime}"/>
    <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
  </manifest:manifest>`),
    'content.xml': xml(`<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
   xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
   xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2" office:version="1.3">
    <office:body><office:${family}>${content}</office:${family}></office:body>
   </office:document-content>`),
  });
}
export async function createOfficeFiles(cwd) {
  const cell = (n) =>
    `<table:table-cell office:value-type="float" office:value="${n}"><text:p>${n}</text:p></table:table-cell>`;
  const sheet = document(
    'spreadsheet',
    `<table:table table:name="Stock"><table:table-column table:number-columns-repeated="3"/>
 <table:table-row>${cell(12)}${cell(3)}
 <table:table-cell table:formula="of:=[.A1]*[.B1]" office:value-type="float" office:value="0"><text:p>0</text:p></table:table-cell>
 </table:table-row></table:table>`
  );
  const note = document('text', '<text:p>Item price 12, quantity 3, total 36.</text:p>');
  await writeFile(join(cwd, 'price list.odt'), note);
  await writeFile(join(cwd, 'stock.ods'), sheet);
  return { sheet, note };
}
export function hasRecalculatedFormula(bytes) {
  const parts = unzipSync(bytes);
  const xml = strFromU8(parts['xl/worksheets/sheet1.xml']);
  return /<f[^>]*>A1\*B1<\/f>\s*<v>36<\/v>/.test(xml);
}
