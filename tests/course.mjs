import assert from 'node:assert/strict';
import { readFile, readdir, stat } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import test from 'node:test';
import { lesson, units } from './course-map.mjs';

test('all 100 small lessons are ordered and give an action and a checkable result', async () => {
  const numbers = [];
  for (const [name] of units) {
    const file = `docs/lessons/${name}.md`;
    const content = await readFile(file, 'utf8');
    assert.match(content, /\[Go [^\]]+\]/);
    assert.match(content, /\[TS [^\]]+\]/);
    assert.match(content, /\[源码索引\]/);
    const heads = [...content.matchAll(/^## (\d{3}) (.+)$/gm)];
    assert.equal(heads.length, 10, file);
    for (const [i, head] of heads.entries()) {
      const body = content.slice(head.index, heads[i + 1]?.index);
      assert.match(body, /^\*\*动手\*\*　\S.+$/m, head[0]);
      assert.match(body, /^\*\*验收\*\*　\S.+$/m, head[0]);
      const number = Number(head[1]);
      assert.equal(lesson(number).file, file);
      numbers.push(number);
    }
  }
  assert.deepEqual(numbers, Array.from({ length: 100 }, (_, i) => i + 1));
});

function slug(title) {
  return title.toLowerCase().replace(/[^\p{L}\p{N}_ -]/gu, '').replace(/ /g, '-');
}

test('local course links point to real files and headings', async () => {
  const unitDocs = (await readdir('docs/lessons')).filter(file => file.endsWith('.md'));
  const files = ['README.md', 'AGENTS.md', 'docs/IMPLEMENTATION.md', 'docs/protocol.md', 'docs/sources.md',
    ...unitDocs.map(name => `docs/lessons/${name}`)];
  for (const file of files) {
    const content = await readFile(file, 'utf8');
    for (const [, href] of content.matchAll(/\[[^\]\n]+\]\(([^\s)]+)\)/g)) {
      if (/^[a-z]+:/i.test(href)) continue;
      const [path, anchor] = href.split('#');
      const target = path ? resolve(dirname(file), path) : resolve(file);
      assert.ok((await stat(target)).isFile(), `${file} links to ${href}`);
      if (!anchor) continue;
      const doc = await readFile(target, 'utf8');
      const headings = [...doc.matchAll(/^#{1,6} (.+)$/gm)].map(([, title]) => slug(title));
      assert.ok(headings.includes(decodeURIComponent(anchor)), `${file} links to ${href}`);
    }
  }
});
