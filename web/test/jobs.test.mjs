import test from 'node:test';
import assert from 'node:assert/strict';
import { nextBatch } from '../src/lib/jobs.js';

const j = (id, state) => ({ id, state });

test('a run of work counts from the first file to the last', () => {
  let b = nextBatch(null, [j(3, 'done'), j(2, 'failed')]);
  assert.equal(b.total, 0, 'what was over before is not counted');
  b = nextBatch(b, [j(5, 'queued'), j(4, 'working'), j(3, 'done')]);
  assert.deepEqual([b.total, b.busy], [2, 2]);
  b = nextBatch(b, [j(6, 'queued'), j(5, 'working'), j(4, 'done'), j(3, 'done')]);
  assert.deepEqual([b.total, b.busy], [3, 2], 'more came in meanwhile');
  b = nextBatch(b, [j(6, 'done'), j(5, 'failed'), j(4, 'done')]);
  assert.deepEqual([b.total, b.busy, [...b.ids].sort(), b.runs], [3, 0, [4, 5, 6], 1]);
  b = nextBatch(b, [j(6, 'done'), j(5, 'failed'), j(4, 'done')]);
  assert.deepEqual([b.total, b.runs], [3, 1], 'the result stays');
  b = nextBatch(b, [j(7, 'done'), j(6, 'done')]);
  assert.deepEqual([...b.ids], [7], 'one that was done between two looks is a run of its own');
  b = nextBatch(b, [j(1, 'working')]);
  assert.deepEqual([b.total, b.busy], [1, 1], 'after a restart of the server');
});
