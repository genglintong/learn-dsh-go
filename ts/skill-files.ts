import { readdir, realpath } from 'node:fs/promises';
import { homedir } from 'node:os';
import { dirname, join, relative, resolve, sep } from 'node:path';
import { parse } from 'yaml';
import { Failure } from './errors.js';
import { findRoot, local, probe } from './instruction-files.js';
import { stockDirectory } from './app-resources.js';
import type { StockSkill } from './app-spec.js';

const valid = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
export const skillName = (v: unknown): v is string => typeof v === 'string' && valid.test(v);
type Fields = Record<string, unknown>;
type Provider = {
  includeDefaultRoots: boolean;
  watch: boolean;
  customSkillDirs: string[];
  dshHome?: string;
  agentsHome?: string;
  bundledSkillDir?: string;
};
export type SkillConfig = {
  stock?:{items:StockSkill[];home:string};
  cacheLimit?: number;
  local?: Provider;
  tool?: { limit: number; excluded: Set<string> };
};
const invalid = (): never => {
  throw new Failure('invalid_config');
};
export function insertSkill(config: SkillConfig, id: string, fields: Fields) {
  const only = (allowed: string[]) => {
    if (Object.keys(fields).some((k) => !allowed.includes(k))) invalid();
  };
  const limit = (key: string, fallback: number, min: number) => {
    const n = Object.hasOwn(fields, key) ? fields[key] : fallback;
    return typeof n === 'number' && Number.isSafeInteger(n) && n >= min ? n : invalid();
  };
  const flag = (key: string) =>
    !Object.hasOwn(fields, key) ? true : typeof fields[key] === 'boolean' ? fields[key] : invalid();
  const list = (key: string) => {
    const v = Object.hasOwn(fields, key) ? fields[key] : [];
    return Array.isArray(v) && v.every((x) => typeof x === 'string' && x.length > 0) ? (v as string[]) : invalid();
  };
  const value = (k: string, fallback?: string) =>
    !Object.hasOwn(fields, k) ? fallback : typeof fields[k] === 'string' ? fields[k] : invalid();
  if (id === 'skill') {
    only(['collectCacheMaxEntries']);
    config.cacheLimit = limit('collectCacheMaxEntries', 128, 1);
  } else if (id === 'tool-skill') {
    only(['catalogDescriptionMaxLength', 'excludedSkills']);
    const names = list('excludedSkills');
    if (!names.every(skillName)) invalid();
    config.tool = { limit: limit('catalogDescriptionMaxLength', 500, 3), excluded: new Set(names) };
  } else {
    only([
      'providerName',
      'includeDefaultRoots',
      'dshHome',
      'agentsHome',
      'customSkillDirs',
      'bundledSkillDir',
      'watch',
    ]);
    if (!value('providerName', 'filesystem')) invalid();
    const defaults = flag('includeDefaultRoots');
    config.local = {
      includeDefaultRoots: defaults,
      watch: flag('watch'),
      customSkillDirs: list('customSkillDirs'),
      dshHome: value('dshHome') || (defaults ? process.env.DSH_HOME : undefined),
      agentsHome: value('agentsHome') || (defaults ? process.env.DSH_AGENTS_HOME : undefined),
      bundledSkillDir: value('bundledSkillDir') || (defaults ? process.env.DSH_BUNDLED_SKILL_DIR : undefined),
    };
  }
}

type Root = { base: string; path: string; skipSystem?: boolean };
type Locator = { root: Root; file: string };
type Metadata={name:string;description:string;model:boolean;user:boolean};
type Candidate = Metadata & ({at: Locator}|{bundled: StockSkill});
type Definition = Metadata & { at:Locator;body: string };
export type Snapshot = { selected: Map<string, Candidate>; complete: boolean };
type Entry = { roots: Root[]; snapshot: Snapshot };

const absolute = (s: string) =>
  s === '~' ? homedir() : s.startsWith('~/') ? join(homedir(), s.slice(2)) : resolve(s);
async function sources(fs: Provider | undefined, cwd: string, signal: AbortSignal) {
  const roots: Root[] = [];
  if (!fs) return roots;
  const add = (base: string, sub = '.', skipSystem = false) =>
    roots.push({ base: absolute(base), path: join(absolute(base), sub), skipSystem });
  if (fs.includeDefaultRoots) {
    const project = await findRoot(cwd, ['.git'], signal);
    add(project, '.dsh/skills');
    add(project, '.agents/skills');
  }
  for (const dir of fs.customSkillDirs) add(dir);
  if (fs.includeDefaultRoots) {
    if (fs.dshHome) add(fs.dshHome, 'skills', true);
    if (fs.agentsHome) add(fs.agentsHome, 'skills');
  }
  if (fs.bundledSkillDir) add(fs.bundledSkillDir);
  return roots;
}
function invocation(meta: Fields, key: string, fallback: boolean) {
  if (!Object.hasOwn(meta, key)) return fallback;
  const raw = meta[key];
  if (typeof raw === 'boolean') return raw;
  if (typeof raw !== 'string' && typeof raw !== 'number') return undefined;
  const text = String(raw).toLowerCase();
  if (['1', 'yes', 'true', 'on'].includes(text)) return true;
  if (['0', 'no', 'false', 'off'].includes(text)) return false;
  return undefined;
}
function parseFile(text: string, at: Locator): Definition | undefined {
  const open = /^---\r?\n/.exec(text);
  if (!open) return;
  const rest = text.slice(open[0].length);
  const end = /^---\r?(?:\n|$)/m.exec(rest);
  if (!end) return;
  let meta: Fields;
  try {
    meta = parse(rest.slice(0, end.index));
  } catch {
    return;
  }
  if (!meta || typeof meta !== 'object' || Array.isArray(meta)) return;
  const { name, description } = meta;
  if (!skillName(name) || typeof description !== 'string' || !description) return;
  if (['modelInvocable', 'userInvocable', 'disableModelInvocation'].some((k) => Object.hasOwn(meta, k))) return;
  const disabled = invocation(meta, 'disable-model-invocation', false);
  const user = invocation(meta, 'user-invocable', true);
  if (disabled === undefined || user === undefined) return;
  return { name, description, model: !disabled, user, at, body: rest.slice(end.index + end[0].length).trim() };
}
async function checkRoot(root: Root) {
  const path = await realpath(root.path);
  const base = await realpath(root.base);
  if (path !== base && !local(relative(base, path))) throw new Error('unavailable skill root');
}
async function read(at: Locator, signal: AbortSignal) {
  const { root, file } = at;
  const doc = await probe(
    { base: root.path, absolute: file, dir: dirname(file), path: file, scope: file },
    1 << 20,
    signal
  );
  if (doc === 'unavailable') throw new Error('unavailable skill file');
  if (doc !== 'absent') return parseFile(doc.body, at);
}
const absent = (e: unknown) => ['ENOENT', 'ENOTDIR'].includes((e as NodeJS.ErrnoException)?.code ?? '');
async function scan(root: Root, signal: AbortSignal) {
  const found: Candidate[] = [];
  try {
    await checkRoot(root);
    const entries = await readdir(root.path, { withFileTypes: true });
    entries.sort((a, b) => a.name.localeCompare(b.name));
    for (const entry of entries) {
      signal.throwIfAborted();
      const { name } = entry;
      if ((root.skipSystem && name === '.system') || entry.isSymbolicLink()) continue;
      if (!entry.isDirectory() && !name.endsWith('.md')) continue;
      const file = entry.isDirectory() ? join(root.path, name, 'SKILL.md') : join(root.path, name);
      const doc = await read({ root, file }, signal);
      if (doc) {
        const { body, ...summary } = doc;
        found.push(summary);
      }
    }
  } catch (error) {
    signal.throwIfAborted();
    if (!absent(error)) throw error;
  }
  return found;
}

export class SkillFiles {
  private readonly cached = new Map<string, Entry>();
  private revision = 0;
  constructor(private readonly config: SkillConfig) {}
  async snapshot(cwd: string, signal: AbortSignal): Promise<Snapshot> {
    signal.throwIfAborted();
    const cached = this.cached.get(cwd);
    if (cached) return cached.snapshot;
    const revision = this.revision;
    const roots = await sources(this.config.local, cwd, signal);
    const snapshot: Snapshot = { selected: new Map(), complete: true };
    for (const root of roots) {
      try {
        for (const entry of await scan(root, signal)) {
          if (!snapshot.selected.has(entry.name)) snapshot.selected.set(entry.name, entry);
        }
      } catch {
        signal.throwIfAborted();
        snapshot.complete = false;
      }
    }
    signal.throwIfAborted();
    for(const skill of this.config.stock?.items??[]){
      if(!snapshot.selected.has(skill.name))snapshot.selected.set(skill.name,{
        name:skill.name,description:skill.description,model:true,user:skill.user,bundled:skill
      });
    }
    if (revision === this.revision && snapshot.complete && this.config.local?.watch === false) {
      this.cached.set(cwd, { roots, snapshot });
      if (this.cached.size > (this.config.cacheLimit ?? 128)) this.cached.delete(this.cached.keys().next().value!);
    }
    return snapshot;
  }
  observe(path: unknown) {
    if (typeof path !== 'string' || this.config.local?.watch !== false) return;
    this.revision++;
    for (const { roots } of this.cached.values()) {
      if (
        roots.some((r) => {
          const rel = relative(r.path, path);
          if (!local(rel)) return false;
          const parts = rel.split(sep);
          if (r.skipSystem && parts[0] === '.system') return false;
          return (
            (parts.length === 1 && parts[0].endsWith('.md')) || (parts.length === 2 && parts[1] === 'SKILL.md')
          );
        })
      ) {
        this.cached.clear();
        break;
      }
    }
  }
  async load(snapshot: Snapshot, name: string, model: boolean, signal: AbortSignal) {
    const origin = snapshot.selected.get(name);
    if (!origin || this.config.tool?.excluded.has(name)) return 'SKILL_NOT_FOUND';
    if (model && !origin.model) return 'SKILL_NOT_MODEL_INVOCABLE';
    if('bundled' in origin){
      if(!model&&!origin.user)return 'SKILL_NOT_FOUND';
      const {body,provider}=origin.bundled;
      try{
        const directory=provider?'':await stockDirectory(this.config.stock!.home,name);
        signal.throwIfAborted();
        return {name,directory,body,provider};
      }catch{signal.throwIfAborted();return 'SKILL_NOT_FOUND';}
    }
    let doc: Definition | undefined;
    try {
      await checkRoot(origin.at.root);
      doc = await read(origin.at, signal);
    } catch {
      signal.throwIfAborted();
    }
    if (!doc) return 'SKILL_NOT_FOUND';
    if (doc.name !== name) {
      this.observe(origin.at.file);
      return 'SKILL_NOT_FOUND';
    }
    if (model && !doc.model) return 'SKILL_NOT_MODEL_INVOCABLE';
    if (!model && !doc.user) return 'SKILL_NOT_FOUND';
    return { name, directory: dirname(origin.at.file), body: doc.body };
  }
}
