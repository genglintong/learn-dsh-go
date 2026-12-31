import { registerComponent } from './register-component.mjs';
export function registerPresets() {
  registerComponent({
    pkg: 'preset',
    title: 'agent presets',
    prefix: 'Preset',
    methods: [
      'Shape',
      'Roster',
      'Invalid',
      'Scope',
      'Renew',
      'Lease',
      'Select',
      'Queue',
      'Projection',
      'Inventory',
    ],
    extra: ['Services', 'Display', 'Conditional'],
  });
}
