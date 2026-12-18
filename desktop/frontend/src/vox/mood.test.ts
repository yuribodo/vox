import assert from "node:assert/strict"
import { test } from "node:test"
import { voiceMood, wordsMood } from "./mood.ts"

test("words: anger and praise in English and Portuguese, accents ignored", () => {
  assert.equal(wordsMood("this build is broken again, damn it"), "angry")
  assert.equal(wordsMood("que droga, quebrou de novo"), "angry")
  assert.equal(wordsMood("thank you, this is amazing work"), "praise")
  assert.equal(wordsMood("Parabéns, ficou incrível!"), "praise")
  assert.equal(wordsMood("the release candidate is on staging"), null)
})

test("words: whole words only, and only the recent ones count", () => {
  assert.equal(wordsMood("the hatemail folder"), null)
  assert.equal(wordsMood("damn " + "word ".repeat(12)), null)
})

test("voice: words win over volume; loudness decides the rest", () => {
  assert.equal(voiceMood("angry", 0.9, true), "angry")
  assert.equal(voiceMood("praise", 0.9, true), "praise")
  assert.equal(voiceMood(null, 0.9, true), "shout")
  assert.equal(voiceMood(null, 0.1, true), "whisper")
  assert.equal(voiceMood(null, 0.1, false), "neutral")
  assert.equal(voiceMood(null, 0.5, true), "neutral")
  assert.equal(voiceMood(null, 0.75, true), "neutral")
})
