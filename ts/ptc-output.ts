import type { ImageRef, UserContentBlock } from './attachments.js';
import { toolDetails, type ToolResult } from './tools.js';

export type Piece = { text?: string; image?: string };
export const failedProgram = (kind: string, message: string): ToolResult => ({
  code: 'CODE_RUN_FAILED',
  text: 'Error: code run failed (' + kind + '): ' + message,
  [toolDetails]: { errorName: 'CodeRunFailedError' },
});

export class ProgramOutput {
  private blocks: UserContentBlock[] = [];
  private left: number;
  private pending = '';
  private count = 0;
  cut = false;
  constructor(bytes: number) {
    this.left = bytes - 2;
  }
  private flush() {
    if (this.pending) {
      this.blocks.push({ type: 'text', text: this.pending });
      this.pending = '';
    }
  }
  add(part: Piece, images: Map<string, ImageRef>) {
    if (this.cut) return;
    if (this.count++) this.left--;
    if (part.image) {
      const attachment = images.get(part.image);
      if (!attachment) {
        this.cut = true;
        return;
      }
      const block = { type: 'image' as const, attachment };
      this.left -= Buffer.byteLength(JSON.stringify(block));
      if (this.left < 0) {
        this.cut = true;
        return;
      }
      this.flush();
      this.blocks.push(block);
      return;
    }
    const text = part.text ?? '';
    const cost = Buffer.byteLength(JSON.stringify(text));
    if (cost <= this.left) {
      this.pending += text;
      this.left -= cost;
      return;
    }
    this.left -= 2;
    for (const point of text) {
      const length = Buffer.byteLength(JSON.stringify(point)) - 2;
      if (length > this.left) break;
      this.pending += point;
      this.left -= length;
    }
    this.cut = true;
  }
  result(error?: string): ToolResult {
    if (error)
      return failedProgram(
        'exception',
        error +
          (this.pending ? '\nCaptured output:\n' + this.pending : '') +
          (this.cut ? '\nOutput was truncated.' : '')
      );
    this.flush();
    if (this.cut)
      this.blocks.push({
        type: 'text',
        text: 'Program completed. Output was truncated; read current state for missing information without repeating completed actions.',
      });
    if (!this.blocks.length) return { text: '(run_code completed with no output)' };
    return {
      text: this.blocks.map((b) => (b.type === 'text' ? b.text : '')).join(''),
      [toolDetails]: { blocks: this.blocks },
    };
  }
}
