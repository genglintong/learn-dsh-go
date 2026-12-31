// Loopback-only Messages streams shared by wire and official client probes.
// The model sees the entire history, including cwd reminders and old tool
// calls. Route a scripted response on the latest user blocks only.
export function currentInput(body) {
  const latest = body.messages.at(-1);
  const blocks = latest?.role === 'user' ? latest.content : [];
  return {
    hasText: text => blocks.some(b => b.type === 'text' && b.text === text),
    hasResult: id => blocks.some(b => b.type === 'tool_result' && b.tool_use_id === id),
  };
}

export function messagesToolCalls(response, calls, inputTokens = 1) {
  const events = [
    { type: 'message_start', message: { id: 'fixture', model: 'fixture-model', content: [], usage: { input_tokens: inputTokens } } },
    ...calls.flatMap((content_block, index) => [
      { type: 'content_block_start', index, content_block }, { type: 'content_block_stop', index },
    ]),
    { type: 'message_delta', delta: { stop_reason: 'tool_use' }, usage: { output_tokens: 1 } }, { type: 'message_stop' },
  ];
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  response.end(events.map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join(''));
}

export function messagesAnswer(response, text, inputTokens = 1, stopReason = 'end_turn') {
  const events = [
    { type: 'message_start', message: { id: 'fixture', model: 'fixture-model', content: [], usage: { input_tokens: inputTokens } } },
    { type: 'content_block_start', index: 0, content_block: { type: 'text', text: '' } },
    { type: 'content_block_delta', index: 0, delta: { type: 'text_delta', text } },
    { type: 'content_block_stop', index: 0 },
    { type: 'message_delta', delta: { stop_reason: stopReason }, usage: { output_tokens: 1 } },
    { type: 'message_stop' },
  ];
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  response.end(events.map(event => 'event: ' + event.type + '\ndata: ' + JSON.stringify(event) + '\n\n').join(''));
}
