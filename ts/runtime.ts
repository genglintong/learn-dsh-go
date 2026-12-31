export type Message = { role: 'user' | 'assistant' | 'tool'; content: string };
export type Event = { seq: number; type: string; round?: number };
export type Result = { text: string; events: Event[] };

export class Failure extends Error {}

export interface Model {
  complete(messages: readonly Message[]): Promise<Message>;
}

export const scripted: Model = {
  async complete(messages) {
    return { role: 'assistant', content: 'echo: ' + messages.at(-1)!.content };
  },
};

export async function run(model: Model, prompt: string): Promise<Result> {
  if (!prompt.trim()) throw new Failure('invalid_prompt');
  const events: Event[] = [
    { seq: 1, type: 'turn.started' },
    { seq: 2, type: 'model.request', round: 1 },
  ];
  const answer = await model.complete([{ role: 'user', content: prompt }]);
  events.push({ seq: 3, type: 'turn.completed' });
  return { text: answer.content, events };
}
