import { registerComponent } from './register-component.mjs';
export function registerProfile() {
  registerComponent({
    pkg: 'profile',
    title: 'profile editor',
    prefix: 'Profile',
    methods: ['Compose', 'Defaults', 'Edit', 'Restore', 'Overlay', 'Lock', 'Symbolic'],
    extra: ['Release'],
  });
}
