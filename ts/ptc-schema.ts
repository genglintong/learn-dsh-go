import type { ToolSpec } from './tool-input.js';
export const ptcOnly =
  '`run_code` is the only tool you can call directly — a tool call naming any other tool fails. Reach every tool the SDK declares below from inside the program.';

export const ptcSpecs: ToolSpec[] = [
  {
    name: 'run_code',
    description:
      'Execute TypeScript using only the tool bindings declared in the system prompt. Supply code and a short description. Use top-level await and inspect(...values) to show results. This course runtime has no ambient file, network, module or process access. Call the declared tools for IO. Tool effects survive failures. Do not request sandbox escalation.',
    properties: {
      code: {
        type: 'string',
        description: "The TypeScript program to execute, following this tool's execution instructions.",
      },
      description: {
        type: 'string',
        description:
          'Clear, concise description of what this program does in active voice, 5-10 words (shown in the UI). Examples: "Count TODO markers across packages"; "Read failing test and its fixture"; "Rename config key in every cordis.yml".',
      },
      timeoutMs: {
        type: 'number',
        description:
          'Positive elapsed-time budget in milliseconds, including nested tool and approval waits. Default 120000; capped at 600000. Zero does not disable the deadline.',
      },
      sandbox_permissions: {
        type: 'string',
        description: 'Wider sandbox mode for this complete program execution; requires justification and approval.',
        enum: ['workspace-write', 'danger-full-access'],
      },
      justification: {
        type: 'string',
        description:
          'Reason this complete program needs wider access, shown to the user for approval. Use the language of the user’s current request.',
      },
    },
    required: ['code', 'description'],
  },
];
