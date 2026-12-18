import assert from "node:assert/strict"
import { test } from "node:test"
import { cleanText, dayLabel, droppedCount, duration, rawText, wordCount } from "./text.ts"
import type { Segment } from "./types.ts"

const segs: Segment[] = [
  { k: "drop", t: "um " },
  { k: "keep", t: "deploy to " },
  { k: "fix", t: "Kubernetes", was: "cooper Nettie's" },
  { k: "drop", t: " uh" },
  { k: "keep", t: " , then ping the team." },
]

test("clean text drops fillers and applies fixes", () => {
  assert.equal(cleanText(segs), "deploy to Kubernetes, then ping the team.")
})

test("raw text keeps fillers and reverts fixes", () => {
  assert.equal(rawText(segs), "um deploy to cooper Nettie's uh, then ping the team.")
})

test("counts", () => {
  assert.equal(droppedCount(segs), 2)
  assert.equal(wordCount("  one two  three "), 3)
  assert.equal(wordCount("   "), 0)
  assert.equal(duration(67.9), "1:07")
})

test("day labels", () => {
  const now = new Date(2026, 11, 17, 10)
  assert.equal(dayLabel(new Date(2026, 11, 17, 0, 5).toISOString(), now), "Today")
  assert.equal(dayLabel(new Date(2026, 11, 16, 23, 59).toISOString(), now), "Yesterday")
})

test("text inside a segment is never rewritten", () => {
  assert.equal(cleanText([{ k: "keep", t: "git add ." }]), "git add .")
  assert.equal(cleanText([{ k: "keep", t: "Best,\nM." }]), "Best,\nM.")
  assert.equal(cleanText([{ k: "keep", t: "ship it " }, { k: "drop", t: "uh" }, { k: "keep", t: " today" }]), "ship it today")
})
