import { Failure } from './errors.js';
import { object, type Fields } from './sdk-timeline.js';

const corrupt = (): never => { throw new Failure('session_corrupt'); };

export function normalizeNativeV0(kind: string, data: Fields, sessionId: string, seq: number): Fields {
  switch (kind) {
    case 'turn/start':
      if (!Object.hasOwn(data, 'trigger')) return data;
      if (Object.keys(data).length !== 2 || !Object.hasOwn(data, 'turn') ||
          !object(data.trigger) || typeof data.trigger.kind !== 'string' || !data.trigger.kind) return corrupt();
      return { turn: data.turn };
    case 'request/header': {
      if (data.reason === 'fallback') throw new Failure('session_format_unsupported');
      if (!object(data.header)) return corrupt();
      if (!Object.hasOwn(data.header, 'messagePrefix')) return data;
      const { messagePrefix, ...header } = data.header;
      if (!Array.isArray(messagePrefix)) return corrupt();
      return { ...data, header };
    }
    case 'user/message':
      if (Object.hasOwn(data, 'id') || Object.hasOwn(data, 'role') || Object.hasOwn(data, 'message') ||
          !Object.hasOwn(data, 'content') || !Object.hasOwn(data, 'source')) return data;
      return { ...data, id: 'legacy-message:' + sessionId + ':' + seq, role: 'user' };
    case 'assistant/message': {
      if (Object.hasOwn(data, 'message') || !Object.hasOwn(data, 'content') || !Object.hasOwn(data, 'provenance')) return data;
      const { content, provenance, ...event } = data;
      if (!object(provenance)) return corrupt();
      return { ...event, message: { id: 'legacy-message:' + sessionId + ':' + seq, role: 'assistant',
        content, source: { ...provenance, kind: 'model' } } };
    }
    default: return data;
  }
}
