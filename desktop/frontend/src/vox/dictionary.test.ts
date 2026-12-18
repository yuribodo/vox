import assert from "node:assert/strict"
import { test } from "node:test"
import { replacementProblem, squash } from "./dictionary.ts"

const existing = [{ heard: "git hub", wanted: "GitHub" }]

test("squash collapses whitespace like strings.Fields", () => {
  assert.equal(squash("  clock \t code "), "clock code")
})

test("replacementProblem accepts what ParseRules accepts", () => {
  assert.equal(replacementProblem({ heard: "cube control", wanted: "kubectl" }, existing), undefined)
  assert.equal(replacementProblem({ heard: "arrow", wanted: "=>" }, existing), undefined)
})

test("replacementProblem refuses lines ParseRules would reject or skip", () => {
  for (const r of [
    { heard: "", wanted: "x" },
    { heard: "x", wanted: "" },
    { heard: "a => b", wanted: "c" },
    { heard: "#hash", wanted: "hash" },
    { heard: "Git Hub", wanted: "GitHub" },
  ]) assert.ok(replacementProblem(r, existing), JSON.stringify(r))
})
