import type { Script } from "./demo.ts"
import { hear, type Heard } from "./text.ts"
import type { DictationState, Mic, Replacement, Settings, Transcript, VoxSnapshot } from "./types.ts"

// The real engine: the same API as demo.ts on top of the Go bridge (desktop/bridge) bound in the Wails app.

/** The two Wails runtime calls the engine needs; data is the event payload. */
export type Runtime = {
  call: (method: string, ...args: unknown[]) => Promise<unknown>
  on: (event: string, listener: (data: never) => void) => unknown
}

/** bridge.Dictionary as JSON: both files in file order. */
type Dictionary = { vocabulary: string[] | null; replacements: Replacement[] | null }

/** bridge.Snapshot as JSON. Go sends null for an empty slice or map. */
type BridgeSnapshot = Dictionary & {
  state: DictationState
  startedAt: number
  error?: string
  micId: string
  mics: Mic[] | null
  history: Transcript[] | null
  config: Record<string, string> | null
  /** desktop-partial.json's text for this take, "" when there is none. */
  live: string
}

/** Settings that are VOX_* keys in ~/.config/vox/env. A boolean is on unless its key is "0". */
const KEYS = { language: "VOX_LANGUAGE", keepHistory: "VOX_HISTORY", keepWarm: "VOX_WARM", rewrite: "VOX_POLISH" } as const

/** As long as the Undo toast for a deleted transcript stays up (toast.tsx). */
export const UNDO_MS = 5000

export class EngineVox {
  private snap: VoxSnapshot = {
    state: "idle",
    startedAt: Date.now(),
    micId: "",
    mics: [],
    history: [],
    vocabulary: [],
    replacements: [],
    settings: { keepWarm: true, rewrite: true, keepHistory: true, historyLimit: 50, language: "en", theme: "system" },
    engine: { model: "Whisper large-v3-turbo · Q8_0", device: "", warm: true },
  }
  private listeners = new Set<() => void>()
  private micLevel = 0
  private heard: Heard = { done: [], tail: [] }
  private engineHistory: Transcript[] = []
  /** Deleted here but not yet in the engine (Undo is still possible), or practice takes on their way out. */
  private hidden = new Set<string>()
  private pending = new Map<string, ReturnType<typeof setTimeout>>()
  private practiceKnown: Set<string> | null = null
  private rt: Runtime

  private constructor(rt: Runtime) {
    this.rt = rt
  }

  /** Subscribes before reading the snapshot, so no change falls between the two. */
  static async connect(rt: Runtime) {
    const v = new EngineVox(rt)
    rt.on("state", (e: Pick<BridgeSnapshot, "state" | "startedAt" | "error">) => v.onState(e))
    rt.on("level", (level: number) => (v.micLevel = level))
    rt.on("history", (h: Transcript[] | null) => v.onHistory(h ?? []))
    rt.on("config", (c: Record<string, string> | null) => v.onConfig(c ?? {}))
    rt.on("mic", (m: { micId: string; mics: Mic[] | null }) => v.set({ micId: m.micId, mics: m.mics ?? [] }))
    rt.on("dictionary", (d: Dictionary) => v.onDictionary(d))
    rt.on("live", (text: string) => v.onLive(text))
    const s = (await rt.call("Snapshot")) as BridgeSnapshot
    v.onConfig(s.config ?? {})
    v.onHistory(s.history ?? [])
    v.onDictionary(s)
    v.set({ micId: s.micId, mics: s.mics ?? [] })
    v.onState(s)
    v.onLive(s.live)
    return v
  }

  subscribe = (l: () => void) => {
    this.listeners.add(l)
    return () => this.listeners.delete(l)
  }
  get = () => this.snap
  level = () => (this.snap.state === "listening" ? this.micLevel : 0)

  private set(patch: Partial<VoxSnapshot>) {
    this.snap = { ...this.snap, ...patch }
    this.listeners.forEach((l) => l())
  }

  private act(method: string, ...args: unknown[]) {
    // Bridge errors carry no transcript text; the effect of a success arrives as events.
    this.rt.call(method, ...args).catch((e: unknown) => console.error(`vox: ${method} failed`, e))
  }

  private onState(e: Pick<BridgeSnapshot, "state" | "startedAt" | "error">) {
    this.set({ state: e.state, startedAt: e.startedAt || Date.now(), error: e.error || undefined, last: e.state === "pasted" ? this.snap.history[0] : this.snap.last })
  }

  private onHistory(list: Transcript[]) {
    if (this.practiceKnown) {
      for (const t of list) {
        if (this.practiceKnown.has(t.id) || this.hidden.has(t.id)) continue
        this.hidden.add(t.id)
        this.act("DeleteHistory", t.id)
      }
    }
    this.engineHistory = list
    const history = list.filter((t) => !this.hidden.has(t.id))
    this.set({ history, last: this.snap.state === "pasted" ? history[0] : this.snap.last })
  }

  /** Newest first, like the demo: the bridge appends to the files. */
  private onDictionary(d: Dictionary) {
    this.set({ vocabulary: (d.vocabulary ?? []).toReversed(), replacements: (d.replacements ?? []).toReversed() })
  }

  /** Each partial re-reads the last ~15 s; words settle once two passes agree, so they stop changing on screen. */
  private onLive(text: string) {
    // "" comes between takes (bridge readLive): the next take starts from nothing.
    this.heard = text ? hear(this.heard, text) : { done: [], tail: [] }
    const words = [...this.heard.done, ...this.heard.tail]
    this.set({ live: words.length ? { segments: [{ k: "keep", t: words.join(" ") }], shown: words.length, settled: this.heard.done.length } : undefined })
  }

  private onConfig(c: Record<string, string>) {
    const on = (key: string) => c[key] !== "0"
    const settings = { ...this.snap.settings, language: c[KEYS.language] || "en", keepHistory: on(KEYS.keepHistory), keepWarm: on(KEYS.keepWarm), rewrite: on(KEYS.rewrite) }
    const model = c.VOX_WHISPER_MODEL?.split("/").pop()
    this.set({ settings, engine: { ...this.snap.engine, warm: settings.keepWarm, ...(model ? { model } : {}) } })
  }

  mic = (): Mic => this.snap.mics.find((m) => m.id === this.snap.micId) ?? this.snap.mics[0] ?? { id: "", name: "Default microphone" }

  /** Pastes where the user was before the app, except setup's practice, which pastes into its own text area. */
  toggle = () => this.act("Toggle", this.practiceKnown !== null)
  cancel = () => this.act("Cancel")
  /** The overlay window takes the card's height (overlay.go fit). */
  fitOverlay = (height: number) => this.act("FitOverlay", Math.ceil(height))
  /** Into the window the user was in before the app, which hides first, like toggle. */
  pasteAgain = (id: string) => this.act("PasteAgain", id)
  setMic = (micId: string) => this.act("SetMic", micId)
  clearHistory = () => this.act("ClearHistory")
  /** The engine forgets a deleted transcript only once Undo is no longer offered. */
  remove = (id: string) => {
    this.hidden.add(id)
    this.pending.set(
      id,
      setTimeout(() => {
        this.pending.delete(id)
        this.act("DeleteHistory", id)
      }, UNDO_MS),
    )
    this.onHistory(this.engineHistory)
  }
  restore = (t: Transcript) => {
    clearTimeout(this.pending.get(t.id))
    this.pending.delete(t.id)
    this.hidden.delete(t.id)
    this.onHistory(this.engineHistory)
  }
  /** Setup's practice takes are pasted, then deleted from the history as they arrive. */
  setPractice = (on: boolean) => {
    this.practiceKnown = on ? new Set(this.engineHistory.map((t) => t.id)) : null
  }
  setSetting = <K extends keyof Settings>(key: K, value: Settings[K]) => {
    this.set({ settings: { ...this.snap.settings, [key]: value } })
    const name = KEYS[key as keyof typeof KEYS]
    if (!name) return
    if (value === true) this.act("UnsetConfig", name)
    else this.act("SetConfig", name, value === false ? "0" : String(value))
  }

  /** The error and done states clear themselves in the engine; this only hides one sooner. */
  dismiss = () => this.set({ state: "idle", startedAt: Date.now(), live: undefined })
  // The files change through the bridge and come back as a dictionary event. Undo adds the entry again, as the newest.
  addWord = (word: string) => this.act("AddWord", word)
  removeWord = (word: string) => this.act("RemoveWord", word)
  restoreWord = (word: string, _index: number) => this.act("AddWord", word)
  addReplacement = (r: Replacement) => this.act("AddReplacement", r.heard, r.wanted)
  removeReplacement = (heard: string) => this.act("RemoveReplacement", heard)
  restoreReplacement = (r: Replacement, _index: number) => this.act("AddReplacement", r.heard, r.wanted)

  // Demo controls: nothing to simulate against the real engine.
  say = (_script: Script) => {}
  fail = (_error?: string) => {}
}
