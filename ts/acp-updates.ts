import type { ImageStore, ImageRef } from './attachments.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';
import { ContextBreakdownProjection } from './sdk-context-breakdown.js';
import { internal } from './acp-input.js';

// History contributes to occupancy, but never generates fresh notifications.
// A model fragment is invisible until the corresponding event was committed.
export class Updates {
  private readonly meter = new ContextBreakdownProjection();
  private reason = 'end_turn';
  private failed = false;
  constructor(
    private readonly notify: (update: Fields) => Promise<void>,
    private readonly images: ImageStore
  ) {}
  replay(event: SDKEvent) {
    this.meter.apply(event);
  }
  begin() {
    this.failed = false;
    this.reason = 'end_turn';
  }
  finish(signal: AbortSignal) {
    if (signal.aborted) return 'cancelled';
    if (this.failed) internal('turn failed');
    return this.reason;
  }
  private async block(row: Fields) {
    if ((row.type === 'text' || row.type === 'reasoning') && typeof row.text === 'string' && row.text)
      return { type: 'text', text: row.text };
    if (row.type === 'image' && object(row.attachment)) {
      const ref = row.attachment as ImageRef;
      const data = await this.images.read(ref).catch(() => undefined);
      if (data) return { type: 'image', mimeType: ref.mediaType, data: data.toString('base64') };
    }
  }
  async observe(event: SDKEvent, size?: number) {
    this.meter.apply(event);
    const { type, data } = event;
    switch (type) {
      case 'assistant/message':
      case 'tool/result': {
        const { message } = data;
        if (!object(message) || !Array.isArray(message.content)) return;
        const body = [];
        for (const block of message.content) {
          if (!object(block)) continue;
          const content = await this.block(block);
          if (!content) continue;
          if (type === 'tool/result') body.push({ type: 'content', content });
          else
            await this.notify({
              sessionUpdate: block.type === 'reasoning' ? 'agent_thought_chunk' : 'agent_message_chunk',
              messageId: message.id,
              content,
            });
        }
        if (type === 'tool/result') {
          await this.notify({
            sessionUpdate: 'tool_call_update',
            toolCallId: message.toolCallId,
            status: message.isError ? 'failed' : 'completed',
            content: body,
          });
        } else if (data.usage !== undefined && size) {
          const { systemTokens, toolsTokens, messageTokens } = this.meter.view();
          await this.notify({ sessionUpdate: 'usage_update', size, used: systemTokens + toolsTokens + messageTokens });
        }
        break;
      }
      case 'tool/call': {
        let rawInput = data.arguments;
        if (typeof rawInput === 'string') {
          try {
            rawInput = JSON.parse(rawInput);
          } catch {
            /* keep the original malformed argument */
          }
        }
        await this.notify({
          sessionUpdate: 'tool_call',
          toolCallId: data.callId,
          title: data.name,
          kind: 'other',
          status: 'in_progress',
          rawInput,
        });
        break;
      }
      case 'turn/end':
        if (object(data.reason)) {
          if (data.reason.kind === 'max-tokens') this.reason = 'max_tokens';
          if (data.reason.kind === 'error') this.failed = true;
        }
        break;
      case 'agent/error':
        this.failed = true;
        break;
    }
  }
}
