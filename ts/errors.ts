export class Failure extends Error {}

export type ProviderFacts = { code: string; message: string; status?: number; providerRetryAfterMs?: number; offloadImages?: number };

export class ProviderFailure extends Failure {
  constructor(readonly code: string, message: string, readonly metadata: Omit<ProviderFacts, 'code' | 'message'> = {}) { super(message); }
}
