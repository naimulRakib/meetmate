import assert from "node:assert/strict";
import { test } from "node:test";
import { Blinks, openness } from "../src/face/blink.ts";

const FRAME = 50;
/** Feeds a list of [opening, frames] and returns the blinks counted. */
function count(...parts) {
  const b = new Blinks();
  let at = 1000;
  for (const [open, frames] of parts) for (let i = 0; i < frames; i++) b.add(open, at += FRAME);
  return b.count;
}

test("openness is height over width", () => {
  const eye = [[0, 0], [1, -1], [3, -1], [4, 0], [3, 1], [1, 1]].map(([x, y]) => ({ x, y }));
  assert.equal(openness(eye), 0.5);
});
test("two blinks count as two", () => assert.equal(count([0.3, 15], [0.12, 4], [0.3, 10], [0.12, 4], [0.3, 3]), 2));
test("narrow eyes blink too", () => assert.equal(count([0.18, 15], [0.1, 4], [0.18, 3]), 1));
test("a still photo never blinks", () => assert.equal(count([0.3, 500]), 0));
test("small wobble is not a blink", () => assert.equal(count([0.3, 10], [0.26, 3], [0.31, 5], [0.25, 3], [0.3, 5]), 0));
test("a single bad frame is not a blink", () => {
  const b = new Blinks();
  for (let i = 0; i < 20; i++) b.add(0.3, i * 30);
  b.add(0.1, 600);
  b.add(0.3, 630);
  assert.equal(b.count, 0);
});
test("eyes shut for long, or covered, is not a blink", () => assert.equal(count([0.3, 15], [0.1, 60], [0.3, 5]), 0));
test("eyes closed but not opened again is not a blink", () => assert.equal(count([0.3, 15], [0.1, 10]), 0));
test("says open only once it knows, and not while shut", () => {
  const b = new Blinks();
  const seen = [0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.1, 0.3, 0.3].map((o, i) => b.add(o, 1000 + i * FRAME));
  assert.deepEqual(seen, [...Array(8).fill(false), true, false, true, true]);
});
test("reset forgets", () => {
  const b = new Blinks();
  for (let i = 0; i < 20; i++) b.add(0.3, i * FRAME);
  b.add(0.1, 1000); b.add(0.1, 1050); b.add(0.3, 1100);
  assert.equal(b.count, 1);
  b.reset();
  assert.equal(b.count, 0);
});
