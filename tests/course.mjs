import assert from 'node:assert/strict';
import { readFile, readdir, stat } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import test from 'node:test';
import { lesson, units } from './course-map.mjs';

test('all 100 small lessons are ordered and give an action and a checkable result', async () => {
  const index = await readFile('docs/lessons/README.md', 'utf8');
  const numbers = [];
  const hints = new Set();
  for (const [name] of units) {
    const file = `docs/lessons/${name}.md`;
    const content = await readFile(file, 'utf8');
    assert.match(content, /\[Go [^\]]+\]/);
    assert.match(content, /\[TS [^\]]+\]/);
    assert.match(content, /\[源码索引\]/);
    assert.match(content, /本单元与原版 DSH 的逐步对照/);
    assert.match(content, /```go\n/);
    assert.match(content, /```ts\n/);
    assert.match(content, /npm run lesson -- 0[1-8]/);
    const heads = [...content.matchAll(/^## (\d{3}) (.+)$/gm)];
    assert.equal(heads.length, 10, file);
    for (const [i, head] of heads.entries()) {
      const body = content.slice(head.index, heads[i + 1]?.index);
      assert.match(body, /^\*\*动手\*\*　\S.+$/m, head[0]);
      assert.match(body, /^\*\*验收\*\*　\S.+$/m, head[0]);
      const hint = body.match(/^\*\*排查\*\*　(.+)$/m)?.[1];
      assert.ok(hint && !hints.has(hint), head[0]);
      hints.add(hint);
      const title = head[0].slice(3);
      assert.ok(index.includes(`[${title}](${name}.md#${slug(title)})`), title);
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
  const bookDocs = (await readdir('book')).filter(file => file.endsWith('.md'));
  const files = ['CONTRIBUTING.md', 'SECURITY.md', 'docs/publication.md', 'docs/go-gaps.md', 'docs/teaching-research.md', 'THIRD_PARTY.md', ...bookDocs.map(file => 'book/' + file),
    'README.md', 'AGENTS.md', 'docs/IMPLEMENTATION.md', 'docs/protocol.md', 'docs/sources.md',
    'docs/original-dsh.md', 'docs/parity.md', ...(await readdir('docs/labs')).filter(name => name.endsWith('.md')).map(name => 'docs/labs/' + name),
    ...unitDocs.map(name => `docs/lessons/${name}`)];
  const headings = new Map();
  const { commit, excerpts } = JSON.parse(await readFile('book/assets/dsh-excerpts.json', 'utf8'));
  const original = 'https://github.com/deepseek-ai/deepseek-harness/blob/' + commit + '/';
  for (const file of files) {
    const content = await readFile(file, 'utf8');
    for (const [, label, href] of content.matchAll(/\[([^\]\n]+)\]\(([^\s)]+)\)/g)) {
      // The reader also offers a local preview when a supplementary link
      // reuses one of the checked excerpts. It searches for the link text.
      if (href.startsWith(original)) {
        const code = excerpts[href.slice(original.length)];
        if (code) assert.ok(code.includes(label.replace(/^`|`$/g, '')), file + ' cannot highlight ' + label);
      }
      // URI schemes such as dsh-plugin may also contain digits, +, - or .
      if (/^[a-z][a-z0-9+.-]*:/i.test(href)) continue;
      const [path, anchor] = href.split('#');
      const target = path ? resolve(dirname(file), path) : resolve(file);
      assert.ok((await stat(target)).isFile(), `${file} links to ${href}`);
      if (!anchor) continue;
      if (!headings.has(target)) {
        const doc = await readFile(target, 'utf8');
        const titles = [...doc.matchAll(/^#{1,6} (.+)$/gm)].map(([, title]) => slug(title));
        headings.set(target, new Set(titles));
      }
      assert.ok(headings.get(target).has(decodeURIComponent(anchor)), `${file} links to ${href}`);
    }
  }
});

test('original DSH comparison follows every course unit at the same upstream commit', async () => {
  const text = await readFile('docs/original-dsh.md', 'utf8');
  const sections = [...text.matchAll(/^## (0[1-9]|10) /gm)];
  assert.equal(sections.length, units.length);
  for (const [i, section] of sections.entries()) {
    const body = text.slice(section.index, sections[i + 1]?.index);
    assert.match(body, new RegExp(`lessons/${units[i][0]}\\.md`));
    assert.ok((body.match(/github\.com\/deepseek-ai\/deepseek-harness\/blob\/841f76d3c51966375ebed9b25512ebce4ac02079\//g) ?? []).length >= 2);
  }
});

test('each lesson opens its own exercise and selects runnable course contracts', async () => {
  const contracts = await readFile('tests/course-contract.mjs', 'utf8');
  const names = [...contracts.matchAll(/^test\('([^']+)'/gm)].map(match => match[1]);
  for (let number = 1; number <= 100; number++) {
    const item = lesson(number);
    const id = String(number).padStart(3, '0');
    assert.ok(item.title.startsWith(id + ' '), id);
    assert.match(item.exercise, /^\*\*动手\*\*/m, id);
    assert.match(item.exercise, /^\*\*验收\*\*/m, id);
    assert.doesNotMatch(item.exercise, /^## /m, id);
    const line = item.exercise.split('\n').find(line => line.startsWith('**对照原版 DSH**'));
    assert.ok(line?.includes('deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/'), id);
    assert.match(line, /#L\d+-L\d+\)/, id);
    assert.match(line, /\[Go 主线 \d{2}\]\(\.\.\/\.\.\/book\//, id);
    if (number === 100) assert.equal(item.pattern, null);
    else assert.ok(names.some(name => new RegExp(item.pattern).test(name)), id);
  }
});

test('running chapter 10 cannot silently select chapter 100', async () => {
  const page = (await readdir('book')).find(file => file.startsWith('10-'));
  const text = await readFile('book/' + page, 'utf8');
  const commands = [...text.matchAll(/go test -v \.\/_work -run '([^']+)'/g)];
  assert.ok(commands.length);
  for (const [, pattern] of commands) {
    const test = new RegExp(pattern);
    assert.equal(test.test('Test10Audit'), true);
    assert.equal(test.test('Test100Budget'), false);
  }
});

test('each Go chapter leads from a runnable exercise to tested code and pinned original symbols', async () => {
  const files = (await readdir('book')).filter(file => /^\d{2,}-.*\.md$/.test(file)).sort((a, b) => parseInt(a, 10) - parseInt(b, 10));
  assert.equal(files.length, 450);
  const samples = files.map(name => name.replace(/^\d+-/, '').slice(0, -3));
  assert.equal(new Set(samples).size, files.length, 'duplicate chapter slug breaks the demo selector');
  const index = await readFile('book/README.md', 'utf8');
  for (const [i, file] of files.entries()) {
    const n = String(i + 1).padStart(2, '0');
    const base = file.slice(0, -3).replace('-', '_');
    const text = await readFile('book/' + file, 'utf8');
    assert.ok(text.startsWith('# ' + n + ' '), file);
    const title = text.split('\n', 1)[0].slice(2);
    assert.ok(title.slice(n.length + 1).length >= 7, file + ' has an incomplete title');
    assert.ok(index.includes('[' + title + '](' + file + ')'), file);
    for (const neighbor of [files[i - 1], files[i + 1]].filter(Boolean)) assert.ok(text.includes('](' + neighbor + ')'), file);
    const end = n === '10' || (Number(n) >= 10 && Number(n) * 10 <= files.length) ? '([^0-9]|$)' : '';
    for (const needle of ['go run ./cmd/learn ' + n, "go test -v ./_work -run '^Test" + n + end + "'",
      '../go/learn/' + base + '.go', '../go/learn/' + base + '_test.go', '原版 DSH', '../ts/']) {
      assert.ok(text.includes(needle), file + ' missing ' + needle);
    }
    assert.ok((text.match(/deepseek-harness\/blob\/841f76d3c51966375ebed9b25512ebce4ac02079\/(?:packages|vendor\/timer|apps\/cli\/src)\/.+?#L\d+-L\d+/g) ?? []).length >= 3, file);
    const testSource = await readFile('go/learn/' + base + '_test.go', 'utf8');
    assert.ok(testSource.includes('func Test' + n), file);
    if (['04', '07', '09', '12', '14', '18'].includes(n) || Number(n) >= 21) {
      // Validate the link and the runnable overlay together. Course packages
      // evolve independently; avoid a second hard-coded chapter-to-package map.
      const targets = [...text.matchAll(new RegExp("\\.\\./go/(harness|cmd/dsh|internal/[a-z0-9_-]+)/deep" + n + "_test\\.go", 'g'))];
      assert.ok(targets.length > 0, file + ' missing deep exercise link');
      const target = targets[0][1];
      assert.ok(targets.every(entry => entry[1] === target), file + ' inconsistent exercise packages');
      assert.match(text, new RegExp("-overlay=\\./_deep" + n + "/overlay\\.json[^\\n]+\\./" + target + "\\s"), file);
      for (const needle of ['## 进阶实作', 'go run ./cmd/learn -deep ' + n, '-overlay=./_deep' + n + '/overlay.json',
        '../go/' + target + '/deep' + n + '_test.go', "'^TestDeep" + n + end + "'"]) assert.ok(text.includes(needle), file + ' missing ' + needle);
      const deep = await readFile('go/' + target + '/deep' + n + '_test.go', 'utf8');
      assert.ok(deep.includes('func TestDeep' + n), file);
    }
  }
});

test('the Go reading guide and offline excerpts follow the actual chapter links', async () => {
  const guide = await readFile('book/reading.md', 'utf8');
  const edition = JSON.parse(await readFile('book/assets/dsh-excerpts.json', 'utf8'));
  assert.equal(edition.commit, '841f76d3c51966375ebed9b25512ebce4ac02079');
  assert.match(edition.attribution, /MIT/);
  assert.match(edition.attribution, /HMR.*Shigma/);
  const notices = await readFile('THIRD_PARTY.md', 'utf8');
  assert.match(notices, /packages\/boot\/hmr\/LICENSE.*Shigma.*licenses\/cordis-timer\.txt/);
  assert.match(await readFile('licenses/cordis-timer.txt', 'utf8'), /Shigma/);
  const written = new Set();
  const seen = new Set();
  const titles = (await readdir('book')).filter(file => /^\d{2,}-.*\.md$/.test(file));
  const files = [...titles.map(f => 'book/' + f), 'book/start.md', 'book/cart.md', ...units.map(([u]) => 'docs/lessons/' + u + '.md')];
  const pattern = /\[`([^`\n]+)`\]\(https:\/\/github\.com\/deepseek-ai\/deepseek-harness\/blob\/([0-9a-f]+)\/((?:packages|vendor\/timer|apps\/cli\/src)\/[\w./-]+#L(\d+)-L(\d+))\)/g;
  for (const path of files) {
    const md = await readFile(path, 'utf8');
    // Every upstream file link in a chapter becomes a reader target.
    // A plain-text label would otherwise bypass both the excerpt and guide checks.
    const references = [...md.matchAll(pattern)];
    if (path.startsWith('book/')) {
      const links = md.match(/\]\(https:\/\/github\.com\/deepseek-ai\/deepseek-harness\/blob\//g) ?? [];
      assert.equal(references.length, links.length, path + ' needs an exact symbol and line range for each DSH file link');
    }
    for (const [match, symbol, sha, key, first, last] of references) {
      assert.equal(sha, edition.commit, path);
      assert.ok(edition.excerpts[key]?.includes(symbol), path + ' ' + key);
      assert.equal(edition.excerpts[key].split('\n').length, Number(last) - Number(first) + 1, path);
      seen.add(key);
      if (!/^book\/\d{2,}-/.test(path)) continue;
      const file = path.slice(5);
      written.add('| [' + file.split('-', 1)[0] + '](' + file + ') | ' + match + ' |');
    }
  }
  const rows = guide.split('\n').filter(s => /^\| \[\d{2,}\]/.test(s));
  for (const row of rows) {
    const fields = row.split(' | ');
    assert.ok(fields[2].length > 20, row);
    assert.ok(written.delete(fields.slice(0, 2).join(' | ') + ' |'), row);
  }
  assert.equal(written.size, 0, 'missing explanatory rows ' + [...written].join('\n'));
  assert.deepEqual(seen, new Set(Object.keys(edition.excerpts)));
});

test('source distribution keeps the two licenses and reproducible npm artifacts', async () => {
  assert.match(await readFile('LICENSE', 'utf8'), /^MIT License/);
  assert.match(await readFile('licenses/CC-BY-4.0.txt', 'utf8'), /^Attribution 4\.0 International/);
  const { packages } = JSON.parse(await readFile('package-lock.json', 'utf8'));
  for (const [name, pkg] of Object.entries(packages)) {
    if (!name) continue;
    assert.match(pkg.resolved, /^https:\/\/registry\.npmjs\.org\//, name);
    assert.match(pkg.integrity, /^sha512-/, name);
  }
});

test('the optional Office engine uses the same reviewed ZIP implementation as exports', async () => {
  const { packages } = JSON.parse(await readFile('package-lock.json', 'utf8'));
  const resolved = Object.entries(packages)
    .filter(([path]) => path.endsWith('/fflate'))
    .map(([, pkg]) => pkg.version);
  assert.deepEqual(resolved, [packages[''].dependencies.fflate]);
});
