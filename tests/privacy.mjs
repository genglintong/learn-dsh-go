// Local release check. Read committed blobs, not files in a developer's home.
// Values, authors, paths and exception bodies never go to the console.
import { spawnSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

const limit = 128 * 1024 * 1024;
function git(args, input) {
  const result = spawnSync('git', args, { input, maxBuffer: limit, env: { ...process.env, GIT_NO_REPLACE_OBJECTS: '1' } });
  if (result.status !== 0) throw new Error('git');
  return result.stdout;
}

const rules = [
  ['home-path', /(?:\/(?:Users|home|Volumes|private\/var\/folders|var\/folders)\/[^/\s]+\/|[a-z]:\\+Users\\+[^\\\s]+\\)/i],
  ['private-network', /(?<![\d.])(?:192\.168|10\.\d+|172\.(?:1[6-9]|2\d|3[01]))\.\d+\.\d+(?![\d.])/],
  ['url-credentials', /\b[a-z][a-z\d+.-]*:\/\/[^/\s"<>]+:[^/\s"<>]+@/i],
  ['credential', /\b(?:AKIA[0-9A-Z]{16}|sk-[\w-]{24,}|gh[pousr]_[\w-]{20,}|github_pat_[\w-]{28,}|xox[bpars]-[\w-]{24,}|eyJ[\w-]{15,}\.[\w-]{20,}\.)|-----BEGIN [A-Z ]*PRIVATE KEY-----/],
  ['authorization', /\bBearer\s+(?!synthetic-test\b)[\w.-]{14,}/i],
  // These four exact non-secret strings are used by the offline SDK and repair fixtures.
  ['account-secret', /\b(?:DSH_ACCOUNT_ACCESS_TOKEN|DEEPSEEK_API_KEY|DSH_MODEL_[a-z\d_]+_API_KEY)["']?\s*(?:=\s*["']?|:\s*["']|:\s+(?!(?:env|args|process|options|metadata|config)\.))(?!(?:(?:other-)?synthetic-fixture|isolated-files-cache-fixture|loopback-placeholder)(?![\w.%~+/=-]))[\w.%~+/=-]{14,}/i],
  ['account-secret', /\b(?:x-dsh-auth-token|x-api-key|code_verifier|authorize_id|device_id|access_token|refresh_token)["']?\s*[:=]\s*["']?[\w.%~+/=-]{14,}|["']token["']\s*:\s*["'][\w.%~+/=-]{16,}["']|\/(?:oauth\/callback|dsh\/authorize)\?(?:[^\s"'#]*&)?(?:state|code|authorize_id)=[\w.%~+/=-]{8,}/i],
  ['mail', /[\w.+-]+@(?!example\.(?:com|org|net|invalid)\b)[\w.-]+\.[a-z]{2,}\b/i],
  ['phone-or-id', /(?<!\w)(?:1[3-9]\d{9}|\d{17}[\dxX]|wx[a-f\d]{16})(?!\w)/],
  ['chat-export', /<(?:environment_context|user_instructions|turn_aborted|command_sessions|send_user_message_question_reply)>/],
];

export function inspect(path, data) {
  // Whole exports, abandoned staging files and unpacked attachment trees.
  if (/(?:^|\/)(?:\.dsh-export-[^/]*|dsh-session-[^/]*\.md|attachments-missing\.txt|media\/sha256:[a-f\d]{64}\.[^/]+|files\/[a-f\d]{2}\/[a-f\d]{64}\/[^/]+)$/i.test(path)) return 'local-artifact';
  if (/(^|\/)(?:\.env(?:\..*)?|\.npmrc|\.netrc|\.?credentials\.(?:ya?ml|json)[^/]*|cookies\.txt|storageState\.json[^/]*|\.dsh|storages|session_projcache(?:\.json)?|\.git|\.ssh|\.DS_Store|dist|node_modules|_work|_cart|_demo|_(?:solo|deep|prove)\d+)(\/|$)/i.test(path) ||
      /\.(?:pem|key|p12|jks|log|(?:db|sqlite\d*)(?:-journal|-wal|-shm)?|jsonl|zstd|zip|tar|gz|har|bak|json\.(?:deleting|bak\..+))$/i.test(path)) return 'local-artifact';
  if (path.endsWith('.png')) {
    if (!data.subarray(0, 8).equals(Buffer.from('89504e470d0a1a0a', 'hex'))) return 'unknown-image';
    for (let pos = 8; pos + 12 <= data.length;) {
      const tag = data.toString('ascii', pos + 4, pos + 8);
      if (!['IHDR', 'IDAT', 'IEND'].includes(tag)) return 'image-metadata';
      pos += data.readUInt32BE(pos) + 12;
      if (tag === 'IEND') return pos === data.length ? undefined : 'image-tail';
    }
    return 'unknown-image';
  }
  if (data.includes(0)) return 'binary-review';
  const text = path + '\n' + new TextDecoder('utf8', { fatal: true }).decode(data);
  // The public notification endpoint contains the lowercase segment /users/.
  // Keep looking for home paths on the same line and check the original text for every secret.
  const locations = text.replaceAll('/api/v0/users/notifications/', '/api/v0/notifications/');
  return rules.find(([kind, regex]) => regex.test(kind === 'home-path' ? locations : text))?.[0];
}

function checkTree(tree, seen, label) {
  const files = git(['ls-tree', '-rz', tree]).toString().split('\0').filter(Boolean).map((row, index) => {
    const tab = row.indexOf('\t');
    const [mode, type, hash] = row.slice(0, tab).split(' ');
    if (type !== 'blob' || !['100644', '100755'].includes(mode)) throw new Error('unsupported entry');
    return { index, hash, path: row.slice(tab + 1) };
  });
  if (!files.length) throw new Error('empty tree');
  // Check a repeated blob again if a different filename changes its meaning.
  const total = files.length;
  const pending = files.filter(file => {
    const key = file.hash + ':' + file.path;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
  if (!pending.length) return { failed: false, total };
  const input = pending.map(f => f.hash + '\n').join('');
  const data = git(['cat-file', '--batch'], input);
  let pos = 0, failed = false;
  for (const file of pending) {
    const newline = data.indexOf(10, pos);
    const [hash, type, size] = data.toString('ascii', pos, newline).split(' ');
    pos = newline + 1;
    const end = pos + Number(size);
    if (hash !== file.hash || type !== 'blob' || data[end] !== 10) throw new Error('blob');
    const issue = inspect(file.path, data.subarray(pos, end));
    if (issue) {
      console.error('%s 第 %d 个文件需复核，类别 %s', label, file.index + 1, issue);
      failed = true;
    }
    pos = end + 1;
  }
  if (pos !== data.length) throw new Error('incomplete');
  return { failed, total };
}

const privateMail = address => !/@(?:users\.noreply\.github\.com|[^@]+\.invalid)$/i.test(address);

function checkHistory(headTree, seen) {
  if (git(['rev-parse', '--is-shallow-repository']).toString().trim() !== 'false') {
    console.error('历史不完整，请获取完整分支与标签后再检查。');
    return true;
  }
  const trees = new Set([headTree]);
  let contacts = 0, messages = 0, commits = 0, tags = 0, failed = false;
  const rows = git(['log', '--all', '-z', '--format=%T%x00%ae%x00%ce%x00%an%x00%cn%x00%B']).toString().split('\0');
  if (rows.pop() !== '' || rows.length % 6) throw new Error('commit record');
  for (let i = 0; i < rows.length; i += 6) {
    const [tree, author, committer, name, by, message] = rows.slice(i, i + 6);
    commits++;
    if (privateMail(author) || privateMail(committer)) contacts++;
    if (inspect('commit.txt', Buffer.from([name, by, message].join('\n')))) messages++;
    if (!trees.has(tree)) {
      trees.add(tree);
      if (checkTree(tree, seen, '历史目录树 ' + trees.size).failed) failed = true;
    }
  }
  // Lightweight tags expose the commit. Annotated tags have their own identity and message.
  const names = git(['for-each-ref', '--format=%(objecttype) %(refname)', 'refs/tags/']).toString().trimEnd();
  for (const entry of names ? names.split('\n') : []) {
    const [kind, ref] = entry.split(' ');
    if (kind === 'commit') {
      if (inspect('tag.txt', Buffer.from(ref))) tags++;
      continue;
    }
    if (kind !== 'tag') throw new Error('tag target');
    const [target, mail, name, contents] = git(['for-each-ref',
      '--format=%(*objecttype)%00%(taggeremail:trim)%00%(taggername)%00%(contents)', ref]).toString().split('\0');
    if (target !== 'commit' || privateMail(mail) ||
        inspect('tag.txt', Buffer.from([ref, name, contents].join('\n')))) tags++;
  }
  console.log('本地可达 %d 个提交、%d 棵目录树。需复核邮箱的提交 %d，署名或消息 %d，标签 %d。', commits, trees.size, contacts, messages, tags);
  return failed || contacts > 0 || messages > 0 || tags > 0;
}

function run() {
  const args = process.argv.slice(2);
  if (args.some(x => !['--zip', '--history'].includes(x))) throw new Error('options');
  const zip = args.includes('--zip');
  if (zip && (args.includes('--history') || git(['status', '--porcelain', '--untracked-files=no']).length)) {
    console.error('请先核对已跟踪的改动。打包只允许使用已提交的目录树。');
    return 1;
  }
  const tree = git(['rev-parse', '--verify', 'HEAD^{tree}']).toString().trim();
  const seen = new Set();
  const result = checkTree(tree, seen, 'HEAD');
  console.log('HEAD 目录树检查了 %d 个文件。未跟踪文件与本地练习不进入导出。', result.total);
  const historyFailed = args.includes('--history') && checkHistory(tree, seen);
  if (result.failed || historyFailed) return 1;
  if (zip) {
    // Passing a tree (not a commit) keeps the Git commit ID out of the ZIP comment.
    const bytes = git(['archive', '--format=zip', '--prefix=dsh-lesson/', tree]);
    mkdirSync('dist', { recursive: true });
    writeFileSync('dist/dsh-lesson-source.zip', bytes, { flag: 'wx', mode: 0o600 });
    console.log('已生成 dist/dsh-lesson-source.zip，无 Git 历史。另请人工检查图像和示例。');
  }
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  try { process.exitCode = run(); }
  catch {
    console.error('未能完成本地检查或创建新文件，请核对 Git 仓库、文件类型和同名导出。');
    process.exitCode = 2;
  }
}
