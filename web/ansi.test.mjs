import assert from 'node:assert/strict';
import { test } from 'node:test';

import { color256, parseANSI } from './ansi.js';

test('colors, attributes and reset', () => {
  const [line] = parseANSI('\x1b[1;38;2;1;2;3mab\x1b[0mcd');
  assert.deepEqual(line, [
    { text: 'ab', style: { bold: true, fg: 'rgb(1,2,3)' }, link: '' },
    { text: 'cd', style: {}, link: '' },
  ]);
});

test('OSC 8 links and several lines', () => {
  const lines = parseANSI('\x1b]8;;https://x.test\x1b\\go\x1b]8;;\x1b\\\nnext');
  assert.equal(lines.length, 2);
  assert.equal(lines[0][0].link, 'https://x.test');
  assert.equal(lines[1][0].text, 'next');
});

test('256-color cube and grays', () => {
  assert.equal(color256(16), 'rgb(0,0,0)');
  assert.equal(color256(231), 'rgb(255,255,255)');
  assert.equal(color256(232), 'rgb(8,8,8)');
});
