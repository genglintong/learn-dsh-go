import { dirname, relative, resolve } from 'node:path';
import {
  baseDirs,
  candidates,
  chain,
  digest,
  findRoot,
  globalDir,
  group,
  probe,
  projectDir,
  validRule,
  type Candidate,
  type InstructionConfig,
} from './instruction-files.js';
import { renderInstructions, type Document, type Rule } from './instruction-text.js';
import type { UserMessage } from './sdk-recover.js';

export type InstructionSource = {
  kind: 'agent-instructions';
  form: 'instructions';
  baseline?: true;
  baselineIdentity?: string;
  changes: Rule[];
};
export function isInstruction(value: unknown): value is InstructionSource {
  if (!value || typeof value !== 'object') return false;
  const { kind, form, baseline, baselineIdentity, changes } = value as InstructionSource;
  if (
    kind !== 'agent-instructions' ||
    form !== 'instructions' ||
    !Array.isArray(changes) ||
    !changes.every(validRule)
  )
    return false;
  return baseline === true
    ? typeof baselineIdentity === 'string' && !!baselineIdentity
    : baseline === undefined && baselineIdentity === undefined && changes.length > 0;
}
const change = ({ dir, body, ...rule }: Document): Rule => rule;
const remove = (rule: Rule): Rule => ({ action: 'remove', scope: rule.scope, path: rule.path });
const withdrawn = (file: Candidate): Document => ({
  dir: file.dir,
  scope: file.scope,
  path: file.path,
  body: '',
  action: 'remove',
});
type Groups = Map<string, Candidate[]>;
export function instructionPath(name: string, args: string) {
  if (!['read', 'write', 'edit'].includes(name)) return;
  try {
    const path = JSON.parse(args)?.file_path;
    if (typeof path === 'string') return path.trim();
  } catch {
    return;
  }
}
export class InstructionReader {
  private prepared?: string;
  private excluded = new Set<string>();
  private async prepare(
    base: Groups,
    cfg: InstructionConfig,
    reset: boolean,
    identity: string,
    signal: AbortSignal
  ) {
    const seen = new Set<string>(),
      documents: Document[] = [],
      peers = new Map<string, string>();
    for (const files of base.values()) {
      const kept = new Map<string, string>();
      for (const file of files) {
        signal.throwIfAborted();
        if (seen.has(file.absolute)) continue;
        seen.add(file.absolute);
        const doc = await probe(file, cfg.maxSourceBytes, signal);
        if (typeof doc === 'string') continue;
        const key = digest(doc.body.trim()),
          prior = kept.get(key);
        if (prior) peers.set(doc.scope, prior);
        else {
          kept.set(key, doc.scope);
          documents.push(doc);
        }
      }
    }
    const result =
      documents.length || reset
        ? renderInstructions(documents, cfg.maxBytes, reset ? 'reset' : 'first')
        : { text: '', represented: [] };
    const excluded = new Set(documents.map((d) => d.scope));
    for (const doc of result.represented) excluded.delete(doc.scope);
    for (const [copy, prior] of peers) if (excluded.has(prior)) excluded.add(copy);
    this.prepared = identity;
    this.excluded = excluded;
    return result;
  }
  private async changes(
    check: Groups,
    base: Groups,
    cfg: InstructionConfig,
    active: Map<string, Rule>,
    signal: AbortSignal
  ) {
    const visited = new Set<string>(),
      updates: Document[] = [];
    for (const [dir, files] of check) {
      const kept = new Set<string>(),
        batch: Document[] = [];
      for (const file of files) {
        signal.throwIfAborted();
        if (visited.has(file.absolute)) continue;
        visited.add(file.absolute);
        const prior = active.get(file.scope),
          present = prior && prior.action !== 'remove';
        if (base.has(dir) && this.excluded.has(file.scope)) {
          if (present) updates.push(withdrawn(file));
          continue;
        }
        const doc = await probe(file, cfg.maxSourceBytes, signal);
        if (doc === 'unavailable') {
          batch.length = 0;
          break;
        }
        if (doc === 'absent') {
          if (present) batch.push(withdrawn(file));
          continue;
        }
        const key = digest(doc.body.trim());
        if (kept.has(key)) {
          if (present) batch.push(withdrawn(file));
          continue;
        }
        kept.add(key);
        if (!present) batch.push(doc);
        else if (prior.digest !== doc.digest) batch.push({ ...doc, action: 'replace' });
      }
      updates.push(...batch);
    }
    return updates;
  }
  async compose(
    cfg: InstructionConfig,
    cwd: string,
    visible: InstructionSource[],
    paths: string[],
    id: () => string,
    signal: AbortSignal
  ): Promise<UserMessage | undefined> {
    if (cfg.maxBytes <= 0) return;
    const root = await findRoot(cwd, cfg.projectRootMarkers, signal);
    const identity = JSON.stringify({ projectRoot: relative(cwd, root), ...cfg });
    const active = new Map<string, Rule>(),
      base = baseDirs(root, cwd, cfg);
    const baseline = visible.findLast((src) => src.baseline);
    const keep = baseline?.baselineIdentity === identity;
    for (const source of visible) for (const rule of source.changes) active.set(rule.scope, rule);
    const blocks: string[] = [];
    const source: InstructionSource = { kind: 'agent-instructions', form: 'instructions', changes: [] };
    if (!keep || this.prepared !== identity) {
      const reset = !!baseline && !keep;
      const { text, represented } = await this.prepare(base, cfg, reset, identity, signal);
      if (text && !keep) {
        source.baseline = true;
        source.baselineIdentity = identity;
        blocks.push(text);
        const current = new Set(represented.map((d) => d.scope));
        if (reset)
          for (const rule of baseline.changes) {
            if (rule.action !== 'remove' && !current.has(rule.scope)) source.changes.push(remove(rule));
          }
        source.changes.push(...represented.map(change));
        for (const rule of source.changes) active.set(rule.scope, rule);
      }
    }
    const check: Groups = new Map(keep ? base : []);
    for (const scope of active.keys()) {
      const dir = group(scope.split('\0')[0]);
      if (dir !== globalDir && !base.has(dir)) check.set(dir, candidates(root, dir, cfg));
    }
    for (const path of paths) {
      for (const sub of chain(cwd, dirname(resolve(cwd, path))).slice(1)) {
        const dir = projectDir(root, sub);
        check.set(dir, candidates(root, dir, cfg));
      }
    }
    const updates = await this.changes(check, base, cfg, active, signal);
    if (updates.length) {
      const { text, represented } = renderInstructions(updates, cfg.maxBytes, 'delta');
      if (text && represented.length) {
        blocks.push(text);
        source.changes.push(...represented.map(change));
      }
    }
    signal.throwIfAborted();
    if (blocks.length)
      return { id: id(), role: 'user', content: blocks.map((text) => ({ type: 'text', text })), source };
  }
}
