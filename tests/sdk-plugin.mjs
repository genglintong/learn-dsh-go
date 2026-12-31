import { registerComponent } from './register-component.mjs';
export function registerPlugin() {
  registerComponent({
    pkg: 'plugin',
    title: 'plugin plans',
    prefix: 'Plugin',
    methods: [
      'Spec',
      'Origins',
      'Dependencies',
      'Route',
      'Fault',
      'Releases',
      'Facts',
      'Target',
      'Mention',
      'Recall',
      'Limit',
      'Builds',
      'Stale',
      'Policy',
    ],
    extra: ['Safety'],
  });
}
