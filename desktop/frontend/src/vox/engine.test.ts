import assert from "node:assert/strict"
import { test } from "node:test"
import { EngineVox, UNDO_MS } from "./engine.ts"
import type { Transcript } from "./types.ts"

const take = (id: string): Transcript => ({ id, at: "2026-01-01T00:00:00+00:00", app: "", mic: "", seconds: 0, segments: [{ k: "keep", t: id }] })

async function fake(snapshot: object = {}) {
  const calls: unknown[][] = []
  const listeners = new Map<string, (data: never) => void>()
  const vox = await EngineVox.connect({
    call: async (method, ...args) => {
      if (method === "Snapshot") return { state: "idle", startedAt: 0, micId: "", mics: null, history: null, config: null, vocabulary: null, replacements: null, live: "", ...snapshot }
      calls.push([method, ...args])
    },
    on: (event, listener) => listeners.set(event, listener),
  })
  const emit = (event: string, data: unknown) => listeners.get(event)!(data as never)
  return { vox, calls, emit }
}

test("engine: snapshot, null slices and settings from the env file", async () => {
  const { vox } = await fake({ config: { VOX_HISTORY: "0", VOX_LANGUAGE: "pt", VOX_WHISPER_MODEL: "/m/ggml-small.bin" } })
  const s = vox.get()
  assert.deepEqual([s.history, s.mics], [[], []])
  assert.equal(s.settings.keepHistory, false)
  assert.equal(s.settings.keepWarm, true)
  assert.equal(s.settings.language, "pt")
  assert.equal(s.engine.model, "ggml-small.bin")
  assert.equal(vox.mic().name, "Default microphone")
})

test("engine: settings write VOX_ keys; a setting on is the key removed", async () => {
  const { vox, calls } = await fake()
  vox.setSetting("keepWarm", false)
  vox.setSetting("rewrite", true)
  vox.setSetting("language", "auto")
  vox.setSetting("theme", "dark")
  assert.deepEqual(calls, [["SetConfig", "VOX_WARM", "0"], ["UnsetConfig", "VOX_POLISH"], ["SetConfig", "VOX_LANGUAGE", "auto"]])
  assert.equal(vox.get().settings.theme, "dark")
})

test("engine: a delete reaches the engine only after Undo is gone", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] })
  const { vox, calls, emit } = await fake({ history: [take("a"), take("b")] })
  vox.remove("a")
  assert.deepEqual(vox.get().history.map((x) => x.id), ["b"])
  emit("history", [take("a"), take("b")])
  assert.deepEqual(vox.get().history.map((x) => x.id), ["b"])
  vox.restore(take("a"))
  t.mock.timers.tick(UNDO_MS)
  assert.deepEqual(calls, [])
  assert.deepEqual(vox.get().history.map((x) => x.id), ["a", "b"])
  vox.remove("b")
  t.mock.timers.tick(UNDO_MS)
  assert.deepEqual(calls, [["DeleteHistory", "b"]])
})

test("engine: practice takes are deleted as they arrive", async () => {
  const { vox, calls, emit } = await fake({ history: [take("old")] })
  vox.setPractice(true)
  emit("history", [take("new"), take("old")])
  assert.deepEqual(vox.get().history.map((x) => x.id), ["old"])
  vox.setPractice(false)
  emit("history", [take("later"), take("old")])
  assert.deepEqual(calls, [["DeleteHistory", "new"]])
  assert.deepEqual(vox.get().history.map((x) => x.id), ["later", "old"])
})

test("engine: a paste shows the newest transcript; level only while listening", async () => {
  const { vox, emit } = await fake({ history: [take("a")] })
  emit("state", { state: "listening", startedAt: 5 })
  emit("level", 0.4)
  assert.equal(vox.level(), 0.4)
  emit("state", { state: "pasted", startedAt: 9 })
  assert.equal(vox.level(), 0)
  assert.equal(vox.get().last?.id, "a")
  emit("state", { state: "error", startedAt: 10, error: "No speech" })
  assert.equal(vox.get().error, "No speech")
})

test("engine: the dictionary comes from the files, newest first; edits go to the bridge", async () => {
  const { vox, calls, emit } = await fake({ vocabulary: ["PipeWire", "xdotool"], replacements: [{ heard: "way land", wanted: "Wayland" }] })
  assert.deepEqual(vox.get().vocabulary, ["xdotool", "PipeWire"])
  assert.deepEqual(vox.get().replacements, [{ heard: "way land", wanted: "Wayland" }])
  vox.addWord("Cinnamon")
  vox.removeWord("PipeWire")
  vox.restoreWord("PipeWire", 1)
  vox.addReplacement({ heard: "git hub", wanted: "GitHub" })
  vox.removeReplacement("way land")
  vox.restoreReplacement({ heard: "way land", wanted: "Wayland" }, 0)
  assert.deepEqual(calls, [
    ["AddWord", "Cinnamon"],
    ["RemoveWord", "PipeWire"],
    ["AddWord", "PipeWire"],
    ["AddReplacement", "git hub", "GitHub"],
    ["RemoveReplacement", "way land"],
    ["AddReplacement", "way land", "Wayland"],
  ])
  emit("dictionary", { vocabulary: null, replacements: null })
  assert.deepEqual([vox.get().vocabulary, vox.get().replacements], [[], []])
})

test("engine: live words are all shown; the ones two passes agree on are settled", async () => {
  const { vox, emit } = await fake({ live: "hello" })
  assert.deepEqual(vox.get().live, { segments: [{ k: "keep", t: "hello" }], shown: 1, settled: 0 })
  emit("live", "hello there  friend ")
  assert.deepEqual(vox.get().live, { segments: [{ k: "keep", t: "hello there friend" }], shown: 3, settled: 1 })
  emit("live", "")
  assert.equal(vox.get().live, undefined)
  emit("live", "next take")
  assert.equal(vox.get().live?.settled, 0) // a new take starts from nothing
})

test("engine: dictating pastes elsewhere, except during setup practice", async () => {
  const { vox, calls } = await fake()
  vox.toggle()
  vox.setPractice(true)
  vox.toggle()
  vox.setPractice(false)
  assert.deepEqual(calls, [["Toggle", false], ["Toggle", true]])
})
