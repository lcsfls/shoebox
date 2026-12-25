import test from 'node:test';
import assert from 'node:assert/strict';
import { editionFor, setMode, greeting } from '../src/lib/season.js';

const day = (m, d) => new Date(2026, m - 1, d, 12);
const auto = { mode: 'auto', halloween: 'auto' };

test('each edition comes and goes with its season', () => {
  for (const [m, d, want] of [[10, 14, ''], [10, 15, 'halloween'], [10, 31, 'halloween'], [11, 1, 'halloween'], [11, 2, ''], [11, 30, ''], [12, 1, 'winter'], [1, 6, 'winter'], [1, 7, ''], [7, 1, '']]) {
    assert.equal(editionFor(auto, day(m, d)), want, `${d}.${m}.`);
  }
});
test('each can be switched off or left on alone', () => {
  assert.equal(editionFor({ ...auto, halloween: 'off' }, day(10, 31)), '');
  assert.equal(editionFor({ ...auto, halloween: 'off' }, day(12, 24)), 'winter');
  assert.equal(editionFor({ ...auto, mode: 'off' }, day(12, 24)), '');
  assert.equal(editionFor({ ...auto, mode: 'on' }, day(10, 31)), 'winter');
});
test('only one edition is always on', () => {
  assert.deepEqual(setMode({ mode: 'on', halloween: 'auto' }, 'halloween', 'on'), { mode: 'auto', halloween: 'on' });
  assert.deepEqual(setMode({ mode: 'off', halloween: 'auto' }, 'halloween', 'on'), { mode: 'off', halloween: 'on' });
});
test('greetings', () => {
  assert.equal(greeting('halloween', day(10, 31)), 'Happy Halloween');
  assert.equal(greeting('halloween', day(10, 16)), 'Boo');
  assert.equal(greeting('winter', day(12, 25)), 'Happy holidays');
  assert.equal(greeting('winter', day(12, 3)), 'Hello');
});
