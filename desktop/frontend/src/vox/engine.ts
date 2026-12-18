import type { Script } from "./demo.ts"
import type { DictationState, Mic, ModeId, Settings, Transcript, VoxSnapshot, Word } from "./types.ts"

// The real engine: the same API as demo.ts on top of the Go bridge (desktop/bridge) bound in the Wails app.
// What the engine does not have yet (modes, dictionary, snippets, live words) stays local to the window.

/** The two Wails runtime calls the engine needs; data is the event payload. */
export type Runtime = {
  call: (method: string, ...args: unknown[]) => Promise<unknown>
  on: (event: string, listener: (data: never) => void) => unknown
}

/** bridge.Snapshot as JSON. Go sends null for an empty slice or map. */
type BridgeSnapshot = {
  state: DictationState
  startedAt: number
  error?: string
  micId: string
  mics: Mic[] | null
  history: Transcript[] | null
  config: Record<string, string> | null
}

/** Settings that are VOX_* keys in ~/.config/vox/env. A boolean is on unless its key is "0". */
const KEYS = { language: "VOX_LANGUAGE", keepHistory: "VOX_HISTORY", keepWarm: "VOX_WARM", rewrite: "VOX_POLISH" } as const

/** As long as the Undo toast for a deleted transcript stays up (toast.tsx). */
export const UNDO_MS = 5000

export class EngineVox {
  private snap: VoxSnapshot = {
    state: "idle",
    startedAt: Date.now(),
    mode: "raw",
    micId: "",
    mics: [],
    modes: [{ id: "raw", name: "Raw", apps: ["Every app"], does: "Your words with light punctuation.", auto: true }],
    history: [],
    words: [],
    snippets: [],
    settings: { holdToTalk: false, keepWarm: true, rewrite: true, keepHistory: true, historyLimit: 50, language: "en", overlayPosition: "bottom", theme: "system" },
    engine: { model: "Whisper large-v3-turbo · Q8_0", device: "", warm: true },
  }
  private listeners = new Set<() => void>()
  private micLevel = 0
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
    const s = (await rt.call("Snapshot")) as BridgeSnapshot
    v.onConfig(s.config ?? {})
    v.onHistory(s.history ?? [])
    v.set({ micId: s.micId, mics: s.mics ?? [] })
    v.onState(s)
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

  private onConfig(c: Record<string, string>) {
    const on = (key: string) => c[key] !== "0"
    const settings = { ...this.snap.settings, language: c[KEYS.language] || "en", keepHistory: on(KEYS.keepHistory), keepWarm: on(KEYS.keepWarm), rewrite: on(KEYS.rewrite) }
    const model = c.VOX_WHISPER_MODEL?.split("/").pop()
    this.set({ settings, engine: { ...this.snap.engine, warm: settings.keepWarm, ...(model ? { model } : {}) } })
  }

  mic = (): Mic => this.snap.mics.find((m) => m.id === this.snap.micId) ?? this.snap.mics[0] ?? { id: "", name: "Default microphone" }

  toggle = () => this.act("Toggle")
  cancel = () => this.act("Cancel")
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
  dismiss = () => this.set({ state: "idle", startedAt: Date.now() })
  setMode = (mode: ModeId) => this.set({ mode })
  cycleMode = () => {}
  toggleModeAuto = (id: ModeId) => this.set({ modes: this.snap.modes.map((m) => (m.id === id ? { ...m, auto: !m.auto } : m)) })
  addWord = (word: string) => this.set({ words: [{ word, source: "added", uses: 0 }, ...this.snap.words] })
  removeWord = (word: string) => this.set({ words: this.snap.words.filter((w) => w.word !== word) })
  restoreWord = (w: Word, index: number) => this.set({ words: this.snap.words.toSpliced(index, 0, w) })

  // Demo controls: nothing to simulate against the real engine.
  say = (_script: Script) => {}
  fail = (_error?: string) => {}
}
