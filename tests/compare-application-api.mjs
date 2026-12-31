// Extract the pinned public API *data*. Do not import or execute any module
// in the reference checkout. Reject expressions, spreads and computed keys.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFile, writeFile } from 'node:fs/promises';
import ts from 'typescript';

const [dir, option] = process.argv.slice(2);
if (!dir || (option && option !== '--write')) throw Error('provide a DSH checkout and optional --write');
const revision = '841f76d3c51966375ebed9b25512ebce4ac02079';
const file = 'packages/extensions/cordis-host-runner/src/api-catalog.ts';
const source = execFileSync('git', ['-C', dir, 'show', revision + ':' + file], {
  encoding: 'utf8',
  maxBuffer: 4 << 20,
});
const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true);
function literal(node) {
  if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) return node.text;
  if (ts.isArrayLiteralExpression(node)) return node.elements.map(literal);
  if (ts.isObjectLiteralExpression(node))
    return Object.fromEntries(
      node.properties.map((field) => {
        assert.ok(ts.isPropertyAssignment(field) && (ts.isIdentifier(field.name) || ts.isStringLiteral(field.name)));
        return [field.name.text, literal(field.initializer)];
      })
    );
  if (node.kind === ts.SyntaxKind.FalseKeyword || node.kind === ts.SyntaxKind.TrueKeyword)
    return node.kind === ts.SyntaxKind.TrueKeyword;
  throw Error('unexpected catalog data at ' + tree.getLineAndCharacterOfPosition(node.pos).line);
}
const result = {};
for (const row of tree.statements)
  if (ts.isVariableStatement(row))
    for (const d of row.declarationList.declarations) {
      const key = d.name.getText(tree);
      if (!['SERVICE_API', 'EVENT_API', 'TYPE_API'].includes(key)) continue;
      const items = literal(d.initializer);
      result[key] = key === 'EVENT_API' ? items.filter((e) => !e.name.startsWith('cordis/')) : items;
    }
assert.equal(Object.keys(result).length, 3);
const data = JSON.stringify(result, null, 2) + '\n';
const target = new URL('../go/internal/appspec/api.json', import.meta.url);
if (option === '--write') await writeFile(target, data);
else assert.ok(data === (await readFile(target, 'utf8')), 'the public Service/Event/Type catalog changed');
console.log(
  'Pinned host API directory',
  Object.entries(result).map(([k, v]) => [k, v.length])
);

const docs = 'packages/preset/agent-preset/skills/dsh-doc/';
const office = 'packages/skill/skill-office/assets/office/';
const files = execFileSync('git', ['-C', dir, 'ls-tree', '-r', '--name-only', revision, '--', docs, office], {
  encoding: 'utf8',
})
  .trim()
  .split('\n');
const resources = {};
for (const file of files) {
  const [name, prefix] = file.startsWith(docs) ? ['dsh-doc', docs] : ['office', office];
  assert.ok(file.startsWith(prefix) && /^[\w./-]+$/.test(file) && !file.includes('..'));
  const bytes = execFileSync('git', ['-C', dir, 'show', revision + ':' + file]);
  const text = bytes.toString('utf8');
  assert.ok(Buffer.from(text).equals(bytes));
  (resources[name] ??= {})[file.slice(prefix.length)] = text;
}
const bundle = JSON.stringify(resources, null, 2) + '\n';
const path = new URL('../go/internal/appspec/resources.json', import.meta.url);
if (option === '--write') await writeFile(path, bundle);
else assert.ok(bundle === (await readFile(path, 'utf8')), 'stock skill resource mismatch');
console.log('Pinned skill resources', files.length);
