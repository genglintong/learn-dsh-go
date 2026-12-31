import { component } from './official-component.mjs';
import { checkDirectory, checkRefresh } from './directory-scenario.mjs';
const library = await component(process.env.DSH_TEST_AUTH_ROOT, 'dsh-llm-deepseek');
if (process.argv[2] === 'catalog') await checkDirectory(library);
else await checkRefresh(library);
console.log('ok');
