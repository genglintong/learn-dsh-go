import test from 'node:test';
import { registerTimerContracts } from './timer-fixture.mjs';
const root = process.argv[2];
if (!root) throw new Error('需要原版 Git 目录');
await registerTimerContracts(test);
await registerTimerContracts(test, root);
