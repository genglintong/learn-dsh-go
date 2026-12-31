import { pwshSpecs } from './pwsh-schema.js';
import { jobsSpecs } from './jobs-schema.js';
import { Failure } from './errors.js';
import type { Fields } from './sdk-timeline.js';

export class CommandConfig {
  power = false;
  pwshPath?: string;
  independent = false;
  disabledPersistent = false;
  controls = false;
  local = false;
  env = false;
  enableRunInBackground = true;
  promoteOnTimeout = true;
  timeoutMs = 120000;
  maxTimeoutMs = 600000;
  maxOutputBytes = 64000;
  maxSpillBytes = 64 << 20;
  graceMs = 3000;
  maxConcurrentJobsPerOwner = 10;
  retainBytes = 256 << 10;
  settledRetainBytes = 16 << 10;
  pumpPollMs = 150;
  waitTimeoutMs = 30000;
  maxWaitTimeoutMs = 600000;
  inlineOutputBytes = 2048;
  completionDelivery: 'quiet' | 'wakeup' = 'wakeup';
  maxConsecutiveWakes = 0;

  patch(id: string, fields: Fields) {
    let keys: string[] = [];
    switch (id) {
      case 'shell-env':
        this.env = true;
        break;
      case 'tool-bash':
      case 'tool-pwsh':
        if (this.independent) throw new Failure('invalid_config');
        this.power = id === 'tool-pwsh';
        this.independent = true;
        keys = ['enableRunInBackground', 'promoteOnTimeout'];
        break;
      case 'pwsh-local':
      case 'pwsh-sandbox':
      case 'bash-local':
      case 'bash-sandbox':
        this.local = true;
        keys = ['timeoutMs', 'maxTimeoutMs', 'maxOutputBytes', 'maxSpillBytes', 'graceMs'];
        break;
      case 'jobs':
        keys = ['maxConcurrentJobsPerOwner', 'retainBytes', 'settledRetainBytes', 'pumpPollMs'];
        break;
      case 'tool-jobs':
        this.controls = true;
        keys = [
          'completionDelivery',
          'inlineOutputBytes',
          'maxConsecutiveWakes',
          'waitTimeoutMs',
          'maxWaitTimeoutMs',
        ];
        break;
      default:
        throw new Failure('invalid_config');
    }
    for (const [key, value] of Object.entries(fields)) {
      if (key === 'pwshPath' && (id === 'pwsh-local' || id === 'pwsh-sandbox') && typeof value === 'string') {
        this.pwshPath = value;
        continue;
      }
      if (!keys.includes(key)) throw new Failure('invalid_config');
      if (key === 'completionDelivery') {
        if (value !== 'wakeup' && value !== 'quiet') throw new Failure('invalid_config');
      } else if (id === 'tool-bash' || id === 'tool-pwsh') {
        if (typeof value !== 'boolean') throw new Failure('invalid_config');
      } else if (
        typeof value !== 'number' ||
        !Number.isInteger(value) ||
        value < 0 ||
        value > 0x7fffffff ||
        (!value && key !== 'inlineOutputBytes')
      )
        throw new Failure('invalid_config');
      Object.assign(this, { [key]: value });
    }
  }
  get background() {
    return this.enableRunInBackground;
  }
  get promotes() {
    return this.background && this.promoteOnTimeout;
  }
  definitions() {
    return jobsSpecs
      .filter((spec) => (spec.name === 'bash' ? this.independent : this.controls))
      .map((spec) => {
        if (spec.name !== 'bash') return spec;
        if (this.power) spec = pwshSpecs[0]!;
        const properties = { ...spec.properties };
        if (!this.background) delete properties.run_in_background;
        if (!this.promotes)
          properties.timeoutMs = {
            ...properties.timeoutMs,
            description:
              'Timeout in milliseconds. The executor applies its configured default and cap, and kills the command on expiry.',
          };
        return { ...spec, properties };
      });
  }
}
