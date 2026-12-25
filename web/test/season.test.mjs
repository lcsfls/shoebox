import test from 'node:test';
import assert from 'node:assert/strict';
import { editionFor, effectsFor, easterSunday, defaults, setMode, greeting } from '../src/lib/season.js';

const day = (m, d, y = 2026) => new Date(y, m - 1, d, 12);
const auto = { ...defaults };

test('each edition comes and goes with its season', () => {
  for (const [m, d, want] of [[10, 14, ''], [10, 15, 'halloween'], [10, 31, 'halloween'], [11, 1, 'halloween'], [11, 2, ''], [11, 30, ''], [12, 1, 'winter'], [12, 30, 'winter'], [12, 31, 'newyear'], [1, 1, 'newyear'], [1, 2, 'winter'], [3, 28, ''], [3, 29, 'easter'], [4, 6, 'easter'], [4, 7, ''], [6, 19, ''], [6, 20, 'summer'], [7, 4, 'summer'], [7, 5, ''], [1, 6, 'winter'], [1, 7, '']]) {
    assert.equal(editionFor(auto, day(m, d)), want, `${d}.${m}.`);
  }
});
test('each can be switched off or left on alone', () => {
  assert.equal(editionFor({ ...auto, halloween: 'off' }, day(10, 31)), '');
  assert.equal(editionFor({ ...auto, halloween: 'off' }, day(12, 24)), 'winter');
  assert.equal(editionFor({ ...auto, mode: 'off' }, day(12, 24)), '');
  assert.equal(editionFor({ ...auto, mode: 'on' }, day(10, 31)), 'winter');
});
test('Easter Sunday', () => {
  for (const [y, m, d] of [[2024, 3, 31], [2025, 4, 20], [2026, 4, 5], [2027, 3, 28], [2028, 4, 16], [2030, 4, 21], [2038, 4, 25]]) {
    const e = easterSunday(y);
    assert.deepEqual([e.getMonth() + 1, e.getDate()], [m, d], String(y));
  }
});
test('snow goes on over New Year, under the fireworks', () => {
  assert.deepEqual(effectsFor(auto, day(12, 31)).sort(), ['fireworks', 'snow']);
  assert.deepEqual(effectsFor({ ...auto, mode: 'off' }, day(12, 31)), ['fireworks']);
  assert.deepEqual(effectsFor({ ...auto, fireworks: false }, day(1, 1)), ['snow']);
  assert.deepEqual(effectsFor({ ...auto, newyear: 'on' }, day(7, 20)), ['fireworks']);
  assert.deepEqual(effectsFor(auto, day(8, 1)), []);
});
test('only one edition is always on', () => {
  const s = setMode({ ...auto, mode: 'on', easter: 'off' }, 'halloween', 'on');
  assert.deepEqual([s.halloween, s.mode, s.easter], ['on', 'auto', 'off']);
});
test('greetings', () => {
  assert.equal(greeting('halloween', day(10, 31)), 'Happy Halloween');
  assert.equal(greeting('halloween', day(10, 16)), 'Boo');
  assert.equal(greeting('winter', day(12, 25)), 'Happy holidays');
  assert.equal(greeting('winter', day(12, 3)), 'Hello');
  assert.equal(greeting('newyear', day(1, 1)), 'Happy New Year');
  assert.equal(greeting('easter', day(4, 5)), 'Happy Easter');
  assert.equal(greeting('easter', day(3, 30)), 'Hello');
});
