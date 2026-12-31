import { Failure } from './errors.js';
import { applyImageOffload, selectImages } from './image-offload.js';
import type { Message } from './runtime.js';
import type { SurfaceNode } from './sdk-compact.js';
import { object, rowEvents, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';

type Target = { seq: number; imageIndexes: number[] };

export const hasImageOffload = (rows: SDKEventRow[]) =>
  rows.some(row => rowEvents(row).some(event => event.type === 'image/offload'));

export function imageOffloadTargets(nodes: readonly SurfaceNode[], count: number): Target[] {
  const targets: Target[] = [];
  for (const node of nodes) {
    const imageIndexes = selectImages(node.message, count);
    if (!imageIndexes.length) continue;
    targets.push({ seq: node.seq, imageIndexes });
    count -= imageIndexes.length;
    if (!count) return targets;
  }
  throw new Failure('session_corrupt');
}

export function projectImageOffload(nodes: SurfaceNode[], event: SDKEvent): void {
  const { targets } = event.data;
  if (event.surfaceOp || event.sourceEventSeqs?.length || Object.keys(event.data).length !== 1 ||
      !Array.isArray(targets) || !targets.length) throw new Failure('session_corrupt');
  const current = new Map(nodes.map(node => [node.seq, node]));
  const projected = new Map<SurfaceNode, Message>();
  for (const target of targets) {
    if (!object(target) || Object.keys(target).length !== 2 ||
        typeof target.seq !== 'number' || !Number.isSafeInteger(target.seq) ||
        !Array.isArray(target.imageIndexes) || !target.imageIndexes.length) throw new Failure('session_corrupt');
    const node = current.get(target.seq);
    if (!node || projected.has(node)) throw new Failure('session_corrupt');
    projected.set(node, applyImageOffload(node.message, target.imageIndexes));
  }
  for (const [node, message] of projected) node.message = message;
}
