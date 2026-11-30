import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isInstallCard, installRows, runtimeAppNames } from './appCards.js';

test('a failed first install is only an install card', () => {
  const dory = {
    id: 'dory',
    present: true,
    converged: false,
    reconcile_status: 'failed',
    last_error: 'validate: routes do not match',
  };
  const p5n = { id: 'p5n', present: true, converged: true, reconcile_status: 'idle' };
  const installing = installRows([dory, p5n]);
  assert.deepEqual(
    installing.map((a) => a.id),
    ['dory'],
  );
  assert.deepEqual(runtimeAppNames(['dory', 'p5n'], installing), ['p5n']);
});

test('a running reconcile hides the runtime card too', () => {
  const dory = { id: 'dory', present: true, converged: false, reconcile_status: 'running' };
  const installing = installRows([dory]);
  assert.equal(isInstallCard(dory), true);
  assert.deepEqual(runtimeAppNames(['dory'], installing), []);
});

test('a healthy app is only a runtime card', () => {
  const p5n = { id: 'p5n', present: true, converged: true, reconcile_status: '' };
  assert.equal(isInstallCard(p5n), false);
  assert.deepEqual(installRows([p5n]), []);
  assert.deepEqual(runtimeAppNames(['p5n'], installRows([p5n])), ['p5n']);
});
