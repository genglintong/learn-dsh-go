// Run against a local upstream Git object database. Reading the pinned
// blobs also works in a bare checkout and ignores uncommitted upstream edits.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { units } from './course-map.mjs';

const pinned = '841f76d3c51966375ebed9b25512ebce4ac02079';
const repo = process.argv[2];
if (!repo) {
  console.error('Usage: npm run compare:book -- <upstream-git-directory>');
  process.exit(2);
}
// The timer and hot-reload packages each supply their own MIT notice.
const notice = readFileSync('licenses/cordis-timer.txt');
for (const path of ['vendor/timer/LICENSE', 'packages/boot/hmr/LICENSE']) {
  assert.ok(execFileSync('git', ['-C', repo, 'show', pinned + ':' + path]).equals(notice), path);
}
const files = new Map();
const issues = [];
const excerpts = new Map();
const cacheFile = 'book/assets/dsh-excerpts.json';
let references = 0;
function sourceLines(file) {
  if (!files.has(file)) {
    const text = execFileSync('git', ['-C', repo, 'show', pinned + ':' + file], { encoding: 'utf8' });
    files.set(file, text.trimEnd().split('\n'));
  }
  return files.get(file);
}

// Index and attribution pages also point at files that have no local excerpt.
// Check their actual Git object types, including directories without a suffix.
function checkSourceLinks() {
  const entries = execFileSync('git', ['-C', repo, 'ls-tree', '-rtz', '--full-tree', pinned],
    { encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 });
  const types = new Map([['', 'tree']]);
  for (const row of entries.split('\0')) {
    if (row) types.set(row.slice(row.indexOf('\t') + 1), row.split(' ', 2)[1]);
  }
  const links = new Set();
  for (const dir of ['.', 'book', 'docs']) {
    const docs = readdirSync(dir, { recursive: dir !== '.' }).filter(name => name.endsWith('.md'));
    for (const name of docs) {
      const page = dir + '/' + name;
      const text = readFileSync(page, 'utf8');
      const re = /\]\(https:\/\/github\.com\/deepseek-ai\/deepseek-harness\/(tree|blob)\/([^/#)]+)(?:\/([^#)]*))?(?:#([^)]+))?\)/g;
      for (const [href, kind, commit, target = '', fragment] of text.matchAll(re)) {
        if (links.has(href)) continue;
        links.add(href);
        const file = decodeURIComponent(target).replace(/\/$/, '');
        if (commit !== pinned || types.get(file) !== kind) {
          issues.push(page + ' → ' + file + ' (check revision and ' + kind + ' path)');
        }
        if (!fragment || types.get(file) !== 'blob') continue;
        const range = /^L(\d+)(?:-L(\d+))?$/.exec(fragment);
        if (!range) continue;
        const start = Number(range[1]), end = Number(range[2] ?? range[1]);
        if (start < 1 || end < start || end > sourceLines(file).length) {
          issues.push(page + ' → ' + file + '#' + fragment + ' (line range)');
        }
      }
    }
  }
  return links.size;
}

function check(markdown, location, minRefs) {
  const re = /\[`([^`\n]+)`\]\(https:\/\/github\.com\/deepseek-ai\/deepseek-harness\/blob\/([0-9a-f]+)\/((?:packages|vendor\/timer|apps\/cli\/src)\/[\w./-]+)#L(\d+)-L(\d+)\)/g;
  const matches = [...markdown.matchAll(re)];
  assert.ok(matches.length >= minRefs, location);
  for (const [, symbol, commit, file, first, last] of matches) {
    assert.equal(commit, pinned, location);
    const lines = sourceLines(file);
    const start = Number(first), end = Number(last);
    if (start < 1 || end < start || end > lines.length || !lines.slice(start - 1, end).join('\n').includes(symbol)) {
      issues.push(location + ' → ' + file + ':' + first + '-' + last + ' (' + symbol + ')');
    }
    const key = file + '#L' + first + '-L' + last;
    excerpts.set(key, lines.slice(start - 1, end).join('\n'));
    references++;
  }
}

const chapters = readdirSync('book').filter(f => /^\d{2,}-.*\.md$/.test(f));
for (const file of chapters) check(readFileSync('book/' + file, 'utf8'), file, 3);
check(readFileSync('book/start.md', 'utf8'), 'book/start.md', 4);
check(readFileSync('book/cart.md', 'utf8'), 'book/cart.md', 7);
const chapterRefs = references;
for (const [unit] of units) {
  const entries = readFileSync('docs/lessons/' + unit + '.md', 'utf8').split(/^## (?=\d{3} )/m).slice(1);
  assert.equal(entries.length, 10, unit);
  for (const item of entries) {
    const row = item.split('\n').find(line => line.startsWith('**对照原版 DSH**'));
    assert.ok(row, item.slice(0, 3));
    check(row, item.slice(0, 3), 1);
  }
}
const excerptFiles = files.size;
const sourceLinks = checkSourceLinks();
if (issues.length) {
  console.error(issues.join('\n'));
  process.exitCode = 1;
} else {
  const edition = {
    commit: pinned,
    attribution: 'DeepSeek Harness, Copyright (c) 2026 DeepSeek. MIT License. fs-patch also includes code adapted from OpenAI Codex, Copyright 2025 OpenAI (Apache-2.0). Cordis timer and packages/boot/hmr (HMR), Copyright (c) 2021-present Shigma (MIT). See THIRD_PARTY.md, licenses/fs-patch.txt and licenses/cordis-timer.txt.',
    excerpts: Object.fromEntries([...excerpts].sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)),
  };
  const data = JSON.stringify(edition, null, 2) + '\n';
  if (process.argv[3] === '--write-excerpts') writeFileSync(cacheFile, data);
  assert.ok(readFileSync(cacheFile, 'utf8') === data,
    '书中原版片段与 Git 固定版本不同。核对链接和许可后可追加 --write-excerpts 重建。');
  console.log('已逐字核对本机阅读器的 ' + excerpts.size + ' 段原版源码。');
  console.log('Go 主线 ' + chapterRefs + ' 处，小课 ' + (references - chapterRefs) + ' 处，涉及 ' + excerptFiles + ' 个原版文件。');
  console.log('另核对全书 ' + sourceLinks + ' 个去重后的原版链接，含目录、文件和源码行号。');
  console.log('已检查固定提交、文件、行区间与符号。行为需要另跑对照实验。');
}
