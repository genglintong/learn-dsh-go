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
function check(markdown, location, minRefs) {
  const re = /\[`([^`\n]+)`\]\(https:\/\/github\.com\/deepseek-ai\/deepseek-harness\/blob\/([0-9a-f]+)\/((?:packages|vendor\/timer|apps\/cli\/src)\/[\w./-]+)#L(\d+)-L(\d+)\)/g;
  const matches = [...markdown.matchAll(re)];
  assert.ok(matches.length >= minRefs, location);
  for (const [, symbol, commit, file, first, last] of matches) {
    assert.equal(commit, pinned, location);
    if (!files.has(file)) {
      const text = execFileSync('git', ['-C', repo, 'show', pinned + ':' + file], { encoding: 'utf8' });
      files.set(file, text.trimEnd().split('\n'));
    }
    const lines = files.get(file);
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
  console.log('Go 主线 ' + chapterRefs + ' 处，小课 ' + (references - chapterRefs) + ' 处，涉及 ' + files.size + ' 个原版文件。');
  console.log('已检查固定提交、文件、行区间与符号。行为需要另跑对照实验。');
}
