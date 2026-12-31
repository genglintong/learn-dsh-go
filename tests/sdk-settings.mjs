import { registerComponent } from './register-component.mjs';
export function registerSettings() {
  registerComponent({
    pkg: 'settings',
    title: 'settings forms',
    prefix: 'Settings',
    methods: ['Forms', 'Layers', 'Paths', 'Invalid', 'Conflict', 'Redact', 'Policy', 'Legacy', 'Controller'],
    extra: ['Lifecycle', 'Concurrent'],
  });
}
