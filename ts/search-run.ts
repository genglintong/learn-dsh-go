import { spawn } from 'node:child_process';
import { isAbsolute } from 'node:path';
import { toolAborted, type ToolResult } from './tools.js';
import { searchError, type SearchOptions } from './search-format.js';

class Capture {
  private parts: Buffer[] = [];
  private size = 0;
  lossy = false;
  constructor(
    private limit: number,
    private tail = false
  ) {}
  push(chunk: Buffer) {
    if (!this.tail) {
      const left = this.limit - this.size;
      if (chunk.length > left) this.lossy = true;
      if (left <= 0) return;
      chunk = chunk.subarray(0, left);
    }
    this.parts.push(chunk);
    this.size += chunk.length;
    while (this.size > this.limit) {
      this.lossy = true;
      const drop = Math.min(this.parts[0].length, this.size - this.limit);
      if (drop === this.parts[0].length) this.parts.shift();
      else this.parts[0] = this.parts[0].subarray(drop);
      this.size -= drop;
    }
  }
  text() {
    return Buffer.concat(this.parts, this.size).toString('utf8');
  }
}

function failure(kind: string, status: number, stderr: Capture) {
  let detail = stderr.text().trim();
  if (detail && stderr.lossy) detail += ' [stderr truncated]';
  if (/regex parse error|error parsing glob/i.test(detail))
    return searchError('SEARCH_INVALID_PATTERN', kind + ' pattern rejected by ripgrep: ' + detail);
  return searchError(
    'SEARCH_FAILED',
    kind + ' search failed (exit ' + status + ')' + (detail ? ': ' + detail : '')
  );
}

// Collect before parsing JSON lines. The close event also waits for the two
// pipes to finish, even if the process already emitted exit.
export async function runSearch(
  kind: string,
  argv: string[],
  cwd: string,
  opts: SearchOptions,
  parent: AbortSignal
): Promise<string | ToolResult> {
  const launch = () =>
    searchError('SEARCH_FAILED', kind + ' could not start its search command (ripgrep launch failed)');
  if (parent.aborted) return toolAborted;
  let exe: string;
  try {
    exe = process.env.DSH_RG_PATH || (await import('@vscode/ripgrep')).rgPath;
    if (!isAbsolute(exe)) return launch();
  } catch {
    return launch();
  }
  if (parent.aborted) return toolAborted;
  const stdout = new Capture(opts.rawOutputMaxBytes),
    stderr = new Capture(opts.stderrMaxBytes, true);
  let child;
  try {
    child = spawn(exe, argv, {
      cwd,
      stdio: ['ignore', 'pipe', 'pipe'],
      env: { LC_ALL: 'C', SystemRoot: process.env.SystemRoot },
    });
  } catch {
    return launch();
  }
  const proc = child;
  let kill: NodeJS.Timeout | undefined;
  const signal = parent;
  const stop = () => {
    proc.kill('SIGINT');
    kill = setTimeout(() => proc.kill('SIGKILL'), opts.graceMs);
  };
  signal.addEventListener('abort', stop, { once: true });
  try {
    proc.stdout.on('data', (b: Buffer) => stdout.push(b));
    proc.stderr.on('data', (b: Buffer) => stderr.push(b));
    const status = await new Promise<number | null>((resolve) => {
      proc.once('error', () => resolve(null));
      proc.once('close', (code) => resolve(code));
    });
    if (signal.aborted && signal.reason?.name !== 'TimeoutError') return toolAborted;
    if (signal.aborted)
      return searchError(
        'SEARCH_ABORTED',
        kind + ' was aborted before completion (tool timeout or caller cancellation)'
      );
    if (proc.signalCode)
      return searchError('SEARCH_FAILED', kind + ' search command was killed by signal ' + proc.signalCode);
    if (status === null) return launch();
    if (status !== 0 && status !== 1) return failure(kind, status, stderr);
    const suffix =
      ' within the ' + opts.rawOutputMaxBytes + '-byte cap; narrow pattern, path, or include and retry';
    if (stdout.lossy)
      return searchError(
        'SEARCH_RAW_OUTPUT_OVERFLOW',
        kind + ' produced more raw output than the subprocess seam retained' + suffix
      );
    const data = stdout.text();
    const bytes = Buffer.byteLength(data);
    if (bytes > opts.rawOutputMaxBytes)
      return searchError(
        'SEARCH_RAW_OUTPUT_OVERFLOW',
        kind +
          ' produced ' +
          bytes +
          ' bytes of raw output, over the ' +
          opts.rawOutputMaxBytes +
          '-byte cap; narrow pattern, path, or include and retry'
      );
    return status === 1 ? '' : data;
  } finally {
    clearTimeout(kill);
    signal.removeEventListener('abort', stop);
  }
}
