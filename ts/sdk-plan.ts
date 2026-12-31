import { Failure } from './errors.js';
import type { SDKHostRequests } from './sdk-host-questions.js';
import type { UserMessage } from './sdk-recover.js';
import type { Fields } from './sdk-timeline.js';
import { definition, toolAborted, toolDetails, type Tool, type ToolResult } from './tools.js';

export type SDKPlanConfig = { section?: string; command?: boolean; questions?: boolean };
export const planPolicySection = 'plan:policy';
export const planStatusSection = 'plan:status';
export const planActive = 'Plan mode is active. Follow the plan-mode instructions.';
export const planInactive = 'Plan mode is inactive. The plan-mode instructions no longer apply.';
type Selection = { active: boolean; narrate: boolean };
export type SDKPlanView = { active: boolean; entered: boolean };

export function planNotice(id: string, active: boolean): UserMessage {
  const text = active ? 'The user switched this session to plan mode.' : 'The user switched this session back to the default mode.';
  return { id, role: 'user', content: [{ type: 'text', text }], source: { kind: 'plan-mode', form: 'notice', summary: text } };
}

const planError = (code: string, text: string, errorName = 'PlanModeError'): ToolResult =>
  ({ text: 'Error: ' + text, code, [toolDetails]: { errorName, omitErrorReason: true } });
const invalidPlan = (detail: string) => planError('INVALID_ARGS', 'invalid arguments: ' + detail, 'ToolArgsError');

export class SDKPlan {
  active = false;
  entered = false;
  open = false;
  pending?: Selection;

  view(): SDKPlanView {
    const active = this.pending?.active ?? this.active;
    return { active, entered: this.entered || active };
  }

  fold(data: Fields): void {
    if (Object.keys(data).length !== 1 || typeof data.active !== 'boolean') throw new Failure('session_corrupt');
    this.active = data.active;
    this.entered ||= this.active;
    this.pending = undefined;
  }

  async select(active: boolean, commit: (active: boolean) => Promise<void>) {
    if (this.view().active === active) return 'noop';
    if (this.active === active) {
      this.pending = undefined;
      return 'cancelled';
    }
    if (this.open) {
      this.pending = { active, narrate: true };
      return 'queued';
    }
    await commit(active);
    return 'committed';
  }

  reviewTool(config: SDKPlanConfig, host: SDKHostRequests, sessionId: string, canAsk: boolean,
    serialize: (operation: () => Promise<ToolResult>) => Promise<ToolResult>): Tool {
    const schema = definition('exit_plan_mode', 'Use only in plan mode. Present your plan for the user\'s review and, on approval, leave plan mode. '
      + 'The user may approve (carry out the plan from your next step) or keep '
      + 'planning — their feedback comes back in the tool result; revise and present again.', {
      plan: { type: 'string', description: 'The complete plan, as markdown, starting with a # heading that names it.' },
    }, ['plan']);
    delete schema.function.parameters.additionalProperties;
    return { definition: schema, run: () => undefined, runContext: async (args, signal, callId) => {
      if (!Object.hasOwn(args, 'plan')) return invalidPlan('missing required property "plan"');
      const { plan } = args;
      if (typeof plan !== 'string') return invalidPlan('"plan" must be a string');
      if (!this.active) return planError('PLAN_NOT_ACTIVE', 'exit_plan_mode is only available in plan mode');
      if (!/^#\s+\S/u.test(plan.trim())) return invalidPlan('exit_plan_mode requires a non-empty markdown plan starting with a # heading');
      if (!config.questions) return planError('TOOL_CONTEXT_UNAVAILABLE',
        'no user-questions channel is available to review the plan; ask the user to switch the session mode instead', 'ToolContextUnavailableError');
      const reply = await host.askQuestions(sessionId, canAsk, [{ id: 'plan-review', header: 'Plan review',
        question: 'Approve this plan and leave plan mode?', detail: plan,
        options: [{ label: 'Approve', description: 'Leave plan mode; the plan is carried out from the next step.' },
          { label: 'Keep planning', description: 'Stay in plan mode; feedback goes back to the model.' }],
        intent: { kind: 'plan-review', approve: 'Approve', callId },
      }], callId, 0, signal);
      if (reply.code === 'ASK_CANCELLED') return {
        text: 'The user dismissed the plan review to reply in their own words; plan mode remains active.',
        [toolDetails]: { concludeTurn: true },
      };
      if (reply.code) return reply;
      const { answers: [{ selected, custom }] } = JSON.parse(reply.text) as { answers: [{ selected: string[]; custom?: string }] };
      if (selected.length !== 1 || selected[0] !== 'Approve' || custom !== undefined) return planError('PLAN_REVISION_REQUESTED', custom
        ? 'The user chose to keep planning; their feedback: ' + custom
        : 'The user chose to keep planning; revise the plan and present it again.');
      return serialize(async () => {
        if (signal.aborted) return toolAborted;
        this.pending = { active: false, narrate: false };
        return { text: 'Plan approved — plan mode exited; carry out the plan starting with your next step.' };
      });
    } };
  }
}
