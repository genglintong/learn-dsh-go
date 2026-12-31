import { ConfigEditor, defaultID } from './profile.js';
import { SettingsForms, SettingsController, RemoteError, type Op, type Schema } from './settings.js';
import type { Fields } from './profile-document.js';

export class ModelSettings {
  private forms: SettingsForms;
  private ctrl: SettingsController;
  constructor(editor: ConfigEditor, presets = false) {
    this.forms = new SettingsForms(editor);
    const field = (required = false): Schema => ({
      type: 'string',
      meta: { volatile: true, ...(required ? { required } : {}) },
    });
    this.forms.register(defaultID, {
      type: 'object',
      dict: { provider: field(true), model: field(true), reasoningEffort: field() },
    });
    this.forms.configure(defaultID, false);
    if (presets) {
      this.forms.register('agent-preset-registry', {
        type: 'object',
        dict: { default: { type: 'string' }, selectedDefault: field() },
      });
      this.forms.configure('agent-preset-registry', false);
    }
    this.ctrl = new SettingsController(this.forms);
  }
  close() {
    this.forms.close();
  }
  async handle(method: string, params: Fields) {
    if (method === 'settings/describe') return this.ctrl.describe();
    const { ns, expectedRevision: expected } = params;
    if (
      typeof ns !== 'string' ||
      (expected !== undefined && (typeof expected !== 'number' || !Number.isSafeInteger(expected) || expected < 0))
    )
      throw new RemoteError('gateway/bad-request');
    switch (method) {
      case 'settings/update':
        return this.ctrl.update(ns, params.patch as Fields, expected);
      case 'settings/replace':
        return this.ctrl.replace(ns, params.section as Fields, expected);
      case 'settings/mutate':
        return this.ctrl.mutate(ns, params.ops as Op[], expected);
      default:
        throw new RemoteError('gateway/bad-request');
    }
  }
}
