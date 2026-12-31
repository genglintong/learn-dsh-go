import { randomUUID } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { object, type Fields } from './sdk-timeline.js';
import { definition, toolAborted, toolDetails, type Tool, type ToolResult } from './tools.js';

type Write = (frame: Fields) => Promise<void>;
type HostReply = { frame: Fields } | { aborted: true };
const pendingNotice = 'No answer batch arrived before the timeout. This is pending, not a skipped answer. '
  + 'Continue useful independent work. The user can still answer; their reply will be a user message '
  + 'identified as answer_to_pending_question with this callId and the original questions. '
  + 'Do not treat this as permission.';
const skippedAnswer = 'An answer item with empty selected and no custom means the user skipped that question: '
  + 'continue without it, do not ask it again, and do not treat the skip as permission.';

export class SDKHostRequests {
  permission?: (callID:string,signal:AbortSignal)=>Promise<string>;
  private readonly pending = new Map<string, (reply: HostReply) => void>();
  private closing = false;

  constructor(private readonly write: Write) {}

  beginShutdown(): void {
    this.closing = true;
  }

  accept(id: string, frame: Fields): void {
    const deliver = this.pending.get(id);
    if (!deliver) return;
    this.pending.delete(id);
    deliver({ frame });
  }

  async request(method: string, params: Fields, signal: AbortSignal, cancellation?: Fields): Promise<unknown> {
    signal.throwIfAborted();
    if (method==='approval/request' && this.permission && typeof params.callId==='string')
      return {outcome:await this.permission(params.callId,signal)};
    const id = 'req_' + randomUUID().replaceAll('-', '');
    let deliver!: (value: HostReply) => void;
    const reply = new Promise<HostReply>(resolve => { deliver = resolve; });
    const cancel = () => {
      if (!this.pending.delete(id)) return;
      if (cancellation) void this.write(cancellation).catch(() => {});
      deliver({ aborted: true });
    };
    this.pending.set(id, deliver);
    signal.addEventListener('abort', cancel, { once: true });
    try {
      await this.write({ jsonrpc: '2.0', id, method, params });
      const received = await reply;
      if ('aborted' in received) throw signal.reason;
      if (object(received.frame.error)) throw new Error('host request failed');
      return received.frame.result;
    } finally {
      signal.removeEventListener('abort', cancel);
      this.pending.delete(id);
    }
  }

  tool(sessionId: string, enabled: boolean, defaultSeconds = 0): Tool {
    const timed = defaultSeconds !== 0;
    const schema = definition('ask_user_question',
      timed
        ? 'Ask brief, direct, self-contained questions about missing information, preferences, or decisions. '
          + 'Use user-facing terms; assume no knowledge of background work or internal names. '
          + 'Use distinct stable question IDs. ' + skippedAnswer
          + ' A pending result instead means no answer batch arrived before the timeout and the user can still answer.'
        : 'Ask the user a concise question when you need confirmation, a choice, or missing information before proceeding. ' + skippedAnswer,
      {
        questions: { type: 'array', description: timed ? 'Questions to ask the user.' : 'Questions to ask the user before continuing.', items: {
          type: 'object', additionalProperties: true, required: ['id', 'question'],
          properties: {
            id: { type: 'string', description: 'Stable id for this question; echoed in the answer.' },
            question: { type: 'string', description: 'The specific question to ask the user.' },
            header: { type: 'string', description: 'Optional short heading for the question, such as "Confirm" or "Choose Mode".' },
            options: { type: 'array',
              description: 'Optional choices to show the user. If you recommend one, put it first and append "(Recommended)" to that label.',
              items: { type: 'object', additionalProperties: true, required: ['label'], properties: {
                label: { type: 'string', description: 'Short user-facing option label.' },
                description: { type: 'string', description: 'One sentence explaining the tradeoff or impact.' },
              } },
            },
            multi_select: { type: 'boolean', description: 'Whether the user may select more than one option. Defaults to false.' },
          },
        } },
        ...(timed ? { timeout: { type: 'integer',
          description: `Wait seconds for the entire batch (default ${defaultSeconds}); omit unless the user specifies a duration. Use -1 only when an answer is required before proceeding.` } } : {}),
      }, ['questions']);
    delete schema.function.parameters.additionalProperties;
    return { definition: schema, run: () => undefined, runContext: async (args, signal, callId) => {
      const parsed = readQuestions(args);
      const seconds = timed && Object.hasOwn(args, 'timeout') ? args.timeout : defaultSeconds;
      if (typeof seconds !== 'number' || !Number.isInteger(seconds)) {
        return questionArgsError([ ...('issues' in parsed ? parsed.issues : []), '"timeout" must be an integer' ].join('; '));
      }
      if ('issues' in parsed) return questionArgsError(parsed.issues.join('; '));
      const { questions } = parsed;
      if (timed) {
        if (seconds !== -1 && (seconds < 1 || seconds > 2_147_483)) {
          return questionArgsError('timeout must be -1 or a positive integer up to 2147483 seconds');
        }
        const ids = new Set();
        for (const question of questions) {
          if (ids.has(question.id)) return questionArgsError(`question id ${JSON.stringify(question.id)} must be unique within this call`);
          ids.add(question.id);
        }
      }
      if (!questions.length) return questionError('EMPTY_QUESTIONS', 'ask_user_question requires at least one question');
      return this.askQuestions(sessionId, enabled, questions, callId, seconds, signal);
    } };
  }

  async askQuestions(sessionId: string, enabled: boolean, questions: Fields[], callId: string,
    seconds: number, signal: AbortSignal): Promise<ToolResult> {
    const pending = () => ({ text: JSON.stringify({ pending: true, callId, message: pendingNotice }) });
    if (!enabled) {
      if (seconds <= 0) return questionError('NO_PROVIDER', 'no user-questions answerer accepted the request');
      try {
        await delay(seconds * 1000, undefined, { signal });
      } catch {
        return this.closing ? questionError('ASK_ABORTED', 'ask_user_question was aborted before the user answered') : toolAborted;
      }
      return pending();
    }
    const timeout = seconds > 0 ? new AbortController() : undefined;
    const timer = timeout && setTimeout(() => timeout.abort(), seconds * 1000);
    const wait = timeout ? AbortSignal.any([signal, timeout.signal]) : signal;
    try {
      let answer: unknown;
      try {
        const requestId = randomUUID();
        answer = await this.request('user-question/ask', { requestId, sessionId, questions }, wait,
          { jsonrpc: '2.0', method: 'user-question.cancelled', params: { requestId, sessionId } });
      } catch {
        if (signal.aborted) return this.closing ? questionError('ASK_ABORTED', 'SDK server is shutting down') : toolAborted;
        if (timeout?.signal.aborted) return pending();
        return questionError('PROVIDER_ERROR', 'SDK host could not answer the user question');
      }
      if (signal.aborted) return toolAborted;
      return renderAnswer(answer, questions);
    } finally {
      clearTimeout(timer);
    }
  }
}

function readQuestions(args: Fields): { questions: Fields[] } | { issues: string[] } {
  if (!Object.hasOwn(args, 'questions')) return { issues: ['missing required property "questions"'] };
  const value = args.questions;
  if (!Array.isArray(value)) return { issues: ['"questions" must be an array'] };
  const issues: string[] = [];
  const questions: Fields[] = [];
  for (const [index, question] of value.entries()) {
    const path = `questions[${index}]`;
    if (!object(question)) {
      issues.push(`"${path}" must be an object`);
      continue;
    }
    requiredFields(question, path, ['id', 'question'], issues);
    stringFields(question, path, ['id', 'question', 'header'], issues);
    const { id, question: text, header, options, multi_select } = question;
    if (Object.hasOwn(question, 'options')) {
      if (!Array.isArray(options)) issues.push(`"${path}.options" must be an array`);
      else for (const [optionIndex, option] of options.entries()) {
        const optionPath = `${path}.options[${optionIndex}]`;
        if (!object(option)) issues.push(`"${optionPath}" must be an object`);
        else {
          requiredFields(option, optionPath, ['label'], issues);
          stringFields(option, optionPath, ['label', 'description'], issues);
        }
      }
    }
    if (Object.hasOwn(question, 'multi_select') && typeof multi_select !== 'boolean') {
      issues.push(`"${path}.multi_select" must be a boolean`);
    }
    questions.push({ id, question: text, ...(header === undefined ? {} : { header }),
      ...(options === undefined ? {} : { options }), ...(multi_select === undefined ? {} : { multiSelect: multi_select }) });
  }
  return issues.length ? { issues } : { questions };
}

function requiredFields(value: Fields, path: string, fields: string[], issues: string[]): void {
  for (const key of fields) {
    if (!Object.hasOwn(value, key)) issues.push(`missing required property "${path}.${key}"`);
  }
}

function stringFields(value: Fields, path: string, fields: string[], issues: string[]): void {
  for (const key of fields) {
    if (Object.hasOwn(value, key) && typeof value[key] !== 'string') issues.push(`"${path}.${key}" must be a string`);
  }
}

function questionError(code: string, text: string): ToolResult {
  return { text: 'Error: ' + text, code, [toolDetails]: { errorName: 'UserQuestionError', omitErrorReason: true } };
}

function questionArgsError(detail: string): ToolResult {
  return { text: 'Error: invalid arguments: ' + detail, code: 'INVALID_ARGS',
    [toolDetails]: { errorName: 'ToolArgsError', omitErrorReason: true } };
}

function renderAnswer(value: unknown, questions: Fields[]): ToolResult {
  const bad = () => questionError('BAD_ANSWER', 'SDK host must answer each question id exactly once with selected labels and optional custom text');
  if (!object(value)) return bad();
  if (Object.hasOwn(value, 'cancelled')) {
    return value.cancelled === true && Object.keys(value).length === 1
      ? questionError('ASK_CANCELLED', 'The user dismissed the SDK question') : bad();
  }
  if (!Array.isArray(value.answers) || value.answers.length !== questions.length) return bad();
  const answers: Fields[] = [];
  const ids = new Set<string>();
  for (const answer of value.answers) {
    if (!object(answer) || typeof answer.id !== 'string' || ids.has(answer.id)
      || !Array.isArray(answer.selected) || answer.selected.some(label => typeof label !== 'string')
      || (Object.hasOwn(answer, 'custom') && typeof answer.custom !== 'string')) return bad();
    ids.add(answer.id);
    answers.push({ id: answer.id, selected: answer.selected, ...(answer.custom === undefined ? {} : { custom: answer.custom }) });
  }
  if (!questions.every(question => ids.has(question.id as string))) return bad();
  return { text: JSON.stringify({ answers }) };
}
