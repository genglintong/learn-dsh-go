type Hunk = { path: string; oldText: string | null; newText: string };

function rows(s: string) {
  const lines = s.split(/(?<=\n)/);
  return s === '' ? [] : lines;
}

// Keep context around separated edits. The bounded search is
// presentation-only. It does not influence what is written to disk.
export function hunks(path: string, before: string, after: string) {
  const result: Hunk[] = [];
  if (before === after) return result;
  function dense(s: string) {
    if (s.length <= 500000) return false;
    let n = 0;
    for (let pos = s.indexOf('\n'); pos >= 0; pos = s.indexOf('\n', pos + 1)) if (++n > 500000) return true;
    return false;
  }
  if (dense(before) || dense(after)) {
    return [{ path, oldText: before === '' ? null : before.replace(/\n$/, ''), newText: after.replace(/\n$/, '') }];
  }
  const left = rows(before), right = rows(after);
  function emit(a: number, b: number, x: number, y: number) {
    const join = (lines: string[]) => lines.join('').replace(/\n$/, '');
    result.push({ path, oldText: x === a ? null : join(left.slice(a, x)), newText: join(right.slice(b, y)) });
  }
  let i = 0, j = 0, l = left.length, r = right.length;
  while (i < l && j < r && left[i] === right[j]) { i++; j++; }
  while (l > i && r > j && left[l - 1] === right[r - 1]) { l--; r--; }
  let startLeft = Math.max(i - 3, 0), startRight = Math.max(j - 3, 0);
  for (const span of alignedRuns(left.slice(i, l), right.slice(j, r))) {
    if (span.size <= 6) continue;
    const x = i + span.left, y = j + span.right;
    emit(startLeft, startRight, x + 3, y + 3);
    startLeft = x + span.size - 3;
    startRight = y + span.size - 3;
  }
  emit(startLeft, startRight, Math.min(left.length, l + 3), Math.min(right.length, r + 3));
  return result;
}

// Myers' shortest edit script over the middle. The row at [d][i] is
// reached by i deletions and d-i insertions plus any unchanged lines.
function alignedRuns(left: string[], right: string[]) {
  const cap = 512;
  if (!left.length || !right.length || Math.abs(left.length - right.length) > cap) return [];
  const layers = [new Uint32Array([0])];
  const drop = (last: Uint32Array, i: number) => i > 0 && (i === last.length || last[i - 1] >= last[i]);
  let scanned = 0;
  for (let d = 1; d <= Math.min(cap, left.length + right.length); d++) {
    const last = layers[d - 1], row = new Uint32Array(d + 1);
    for (let i = 0; i <= d; i++) {
      let x = drop(last, i) ? last[i - 1] + 1 : last[i], y = x - 2 * i + d;
      while (x < left.length && y < right.length && left[x] === right[y]) {
        if (++scanned > 4 << 20) return [];
        x++; y++;
      }
      row[i] = x;
      if (x !== left.length || y !== right.length) continue;
      const spans: {left: number; right: number; size: number}[] = [];
      for (let step = d; step; step--) {
        const layer = layers[step - 1], deleted = drop(layer, i);
        if (deleted) i--;
        const size = x - layer[i] - Number(deleted);
        if (size) spans.push({left: x - size, right: y - size, size});
        x = layer[i];
        y = x - 2 * i + step - 1;
      }
      return spans.reverse();
    }
    layers.push(row);
  }
  return [];
}
