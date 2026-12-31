import { Failure } from './errors.js';
import { numberTool, type Tool } from './tools.js';

export function configuredTools(config?: string): Tool[] {
  if (!config) return [];
  return config.split(',').map(name => {
    if (name === 'catalog-label') return numberTool('catalog_label', 'Label a catalog ID', 'id', id => 'label:' + id);
    throw new Failure('invalid_config');
  });
}
