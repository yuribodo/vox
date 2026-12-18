import assert from "node:assert/strict"
import { test } from "node:test"
import { petStatus, sleepiness } from "./pet.ts"

const min = (m: number) => m * 60000

test("sleepiness: awake, drowsy ramp, asleep", () => {
  assert.equal(sleepiness(0), 0)
  assert.equal(sleepiness(min(2.9)), 0)
  assert.equal(sleepiness(min(3)), 0)
  assert.ok(Math.abs(sleepiness(min(9)) - 0.4) < 1e-9)
  assert.ok(sleepiness(min(14.9)) < 0.8)
  assert.equal(sleepiness(min(15)), 1)
  assert.equal(sleepiness(min(600)), 1)
})

test("status line follows the stage", () => {
  assert.match(petStatus(0), /Awake/)
  assert.match(petStatus(0.6), /sleepy/)
  assert.match(petStatus(1), /Asleep/)
})
