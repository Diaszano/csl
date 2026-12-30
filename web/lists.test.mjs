import assert from 'node:assert/strict';
import { test } from 'node:test';

import { moveBefore } from './lists.js';

test('moves before the target, forward and backward', () => {
  const list = ['a', 'b', 'c'].map((Type) => ({ Type }));
  const types = () => list.map((s) => s.Type).join('');
  moveBefore(list, 0, list, 2);
  assert.equal(types(), 'bac');
  moveBefore(list, 2, list, 0);
  assert.equal(types(), 'cba');
  moveBefore(list, 0, list, list.length);
  assert.equal(types(), 'bac');
});

test('a group cannot move into its own descendants', () => {
  const inner = { Type: 'group', Children: [{ Type: 'model' }] };
  const outer = { Type: 'group', Children: [inner] };
  const line = [outer];
  assert.equal(moveBefore(line, 0, outer.Children, 0), false);
  assert.equal(moveBefore(line, 0, inner.Children, 0), false);
  assert.deepEqual(line, [outer]);
});
