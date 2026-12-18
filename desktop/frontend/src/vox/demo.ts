import type { DictationState, ModeId, Segment, Transcript, VoxSnapshot } from "./types.ts"

// shortcut: in-browser simulation of the Go daemon (state, level, history), swap for Wails bindings + events when cmd/vox-desktop lands.

const iso = (daysAgo: number, h: number, m: number) => {
  const d = new Date()
  d.setDate(d.getDate() - daysAgo)
  d.setHours(h, m, 0, 0)
  return d.toISOString()
}

const k = (t: string): Segment => ({ k: "keep", t })
const d = (t: string): Segment => ({ k: "drop", t })
const f = (t: string, was: string): Segment => ({ k: "fix", t, was })

const HISTORY: Transcript[] = [
  { id: "t9", at: iso(0, 9, 42), app: "Slack", mode: "message", mic: "Blue Yeti", seconds: 11,
    segments: [k("Hey team, "), d("um "), k("the build is green again. I moved the flaky test behind a retry and opened a follow-up issue for the real fix")] },
  { id: "t8", at: iso(0, 9, 15), app: "kitty", mode: "terminal", mic: "Blue Yeti", seconds: 6,
    segments: [k("git commit -m \"fix(warm): stop servers before falling back to "), f("whisper-cli", "whisper CLI"), k("\"")] },
  { id: "t7", at: iso(0, 8, 51), app: "Thunderbird", mode: "email", mic: "Blue Yeti", seconds: 19,
    segments: [k("Hi Ana, thanks for the quick review. "), d("Uh, "), k("I'll address the overlay comments this afternoon and send a new build before Friday. "), d("I'll address the overlay comments this afternoon. "), k("Best, M.")] },
  { id: "t6", at: iso(1, 18, 3), app: "VS Code", mode: "code", mic: "Blue Yeti", seconds: 9,
    segments: [k("// The daemon owns recording, "), f("polish", "Polish"), k(" and paste; the overlay only renders state from "), f("WirePlumber", "wire plumber"), k(" events.")] },
  { id: "t5", at: iso(1, 16, 40), app: "Firefox", mode: "raw", mic: "Built-in", seconds: 8,
    segments: [k("find a portable way to insert text on "), f("Wayland", "way land"), k(" without asking for root")] },
  { id: "t4", at: iso(1, 11, 12), app: "Signal", mode: "message", mic: "Built-in", seconds: 4,
    segments: [d("So "), k("running ten minutes late, start without me")] },
  { id: "t3", at: iso(3, 15, 20), app: "Linear", mode: "raw", mic: "Blue Yeti", seconds: 22,
    segments: [k("The overlay should never take focus. "), d("Um, like, "), k("when it appears the caret has to stay in the editor, otherwise paste goes to the wrong window on "), f("Cinnamon", "cinema on"), k(".")] },
  { id: "t2", at: iso(3, 10, 2), app: "kitty", mode: "terminal", mic: "Blue Yeti", seconds: 5,
    segments: [k("tmux send-keys -t vox:0 "), f("PipeWire", "pipe wire"), k(" status")] },
]

const SAMPLES: Array<Pick<Transcript, "app" | "mode" | "segments">> = [
  { app: "Slack", mode: "message", segments: [k("Quick heads up, "), d("uh "), k("the release candidate is on "), f("staging", "stage in"), k(". Give it a spin before lunch if you can")] },
  { app: "Thunderbird", mode: "email", segments: [k("Hi Ana, the contract looks good. "), d("Um, "), k("two small notes on section four below.")] },
  { app: "VS Code", mode: "code", segments: [k("// Retry the paste once when "), f("xdotool", "X do tool"), k(" reports the window lost focus")] },
]

/** Demo lines for each way of speaking, with how loud they are said. */
export type Script = "neutral" | "shout" | "whisper" | "angry" | "praise"
const SCRIPTED: Record<Exclude<Script, "neutral">, { gain: number; sample: (typeof SAMPLES)[number] }> = {
  shout: { gain: 1.9, sample: { app: "Slack", mode: "message", segments: [k("Everyone, the demo starts in five minutes, join the call now")] } },
  whisper: { gain: 0.3, sample: { app: "Signal", mode: "message", segments: [k("In the meeting, I’ll call you right after")] } },
  angry: { gain: 1.3, sample: { app: "Slack", mode: "message", segments: [k("The build is broken again, "), d("like, "), k("damn it, who merged this without running the tests")] } },
  praise: { gain: 1, sample: { app: "Slack", mode: "message", segments: [k("Thank you Ana, "), d("um, "), k("this is amazing work, you nailed the "), f("onboarding", "on boarding"), k(" flow")] } },
}

type Listener = () => void

function level(t: number): number {
  const s = Math.max(0, Math.sin(t * 5.1)) ** 2.4 * 0.7 + Math.max(0, Math.sin(t * 2.7 + 0.9)) ** 3.1 * 0.45
  const pause = Math.sin(t * 1.35) > -0.5 ? 1 : 0.06
  return Math.min(1, 0.05 + s * (0.45 + 0.55 * Math.sin(t * 0.7) ** 2) * pause)
}

/** Words as spoken: fixes count as what was heard. */
export function spokenWords(segments: Segment[]) {
  return segments.reduce((n, s) => n + (s.k === "fix" ? s.was : s.t).split(/\s+/).filter(Boolean).length, 0)
}

class DemoVox {
  private snap: VoxSnapshot = {
    state: "idle",
    startedAt: Date.now(),
    mode: "message",
    micId: "yeti",
    mics: [
      { id: "yeti", name: "Blue Yeti" },
      { id: "builtin", name: "Built-in · ALC1220" },
      { id: "headset", name: "USB headset" },
    ],
    modes: [
      { id: "raw", name: "Raw", apps: ["Everything else"], does: "Your words with light punctuation. Nothing rewritten.", auto: true },
      { id: "message", name: "Message", apps: ["Slack", "Discord", "Signal"], does: "Casual. No trailing period, emoji names kept.", auto: true },
      { id: "email", name: "Email", apps: ["Thunderbird", "Gmail"], does: "Full sentences, greeting and sign-off kept.", auto: true },
      { id: "code", name: "Code", apps: ["VS Code", "Zed", "Neovim"], does: "Identifiers from the open repository, fillers removed.", auto: true },
      { id: "terminal", name: "Terminal", apps: ["kitty", "Alacritty", "tmux"], does: "Shell-aware and lowercase. Never presses Enter.", auto: false },
    ],
    history: HISTORY,
    words: [
      { word: "PipeWire", source: "added", uses: 14 },
      { word: "WirePlumber", source: "added", uses: 6, heard: "wire plumber" },
      { word: "whisper.cpp", source: "added", uses: 9 },
      { word: "Wayland", source: "learned", uses: 4, heard: "way land" },
      { word: "Cinnamon", source: "learned", uses: 3, heard: "cinema on" },
      { word: "xdotool", source: "learned", uses: 2, heard: "X do tool" },
    ],
    snippets: [
      { trigger: "my signature", text: "Best,\nM." },
      { trigger: "standup", text: "Yesterday: …\nToday: …\nBlockers: …" },
      { trigger: "meeting link", text: "https://meet.example.com/vox-sync" },
    ],
    settings: { holdToTalk: false, keepWarm: true, rewrite: true, keepHistory: true, historyLimit: 50, language: "en", overlayPosition: "bottom", theme: "system" },
    engine: { model: "Whisper large-v3-turbo · Q8_0", device: "CUDA · RTX 3060", warm: true },
  }
  private listeners = new Set<Listener>()
  private timer = 0
  private words = 0
  private sample = 0
  private script: Script = "neutral"
  private practice = false
  private channel = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("vox-demo")

  constructor() {
    // The window that starts a step owns its timers; a window that hears about a change drops its own.
    // shortcut: two windows can still both own timers if they act at the same instant; the Go daemon owns all of this for real.
    this.channel?.addEventListener("message", (e) => {
      if (e.data === "hello") return this.channel?.postMessage(this.snap)
      clearTimeout(this.timer)
      clearInterval(this.words)
      this.set(e.data, false)
    })
    this.channel?.postMessage("hello")
  }

  subscribe = (l: Listener) => {
    this.listeners.add(l)
    return () => this.listeners.delete(l)
  }
  get = () => this.snap
  /** Live mic level 0..1. Read per frame, never stored in React state. */
  level = () => {
    if (this.snap.state !== "listening") return 0
    const v = level((Date.now() - this.snap.startedAt) / 1000)
    return this.script === "neutral" ? v : Math.min(1, v * SCRIPTED[this.script].gain + (this.script === "shout" ? 0.25 : 0))
  }
  private pick = () => (this.script === "neutral" ? SAMPLES[this.sample % SAMPLES.length] : SCRIPTED[this.script].sample)
  /** Demo only: start a take spoken a certain way. */
  say = (script: Script) => {
    this.script = script
    this.go("listening", { error: undefined })
  }

  private set(patch: Partial<VoxSnapshot>, broadcast = true) {
    this.snap = { ...this.snap, ...patch }
    if (broadcast) {
      this.channel?.postMessage(this.snap)
    }
    this.listeners.forEach((l) => l())
  }

  private go(state: DictationState, extra: Partial<VoxSnapshot> = {}) {
    clearTimeout(this.timer)
    clearInterval(this.words)
    this.set({ state, startedAt: Date.now(), ...extra })
    if (state === "listening") this.listen()
    if (state === "transcribing") {
      const live = this.snap.live
      if (live) this.set({ live: { ...live, shown: spokenWords(live.segments) } })
      this.timer = window.setTimeout(() => this.finish(), 1400)
    }
    if (state === "pasted") this.timer = window.setTimeout(() => this.go("idle"), 3600)
  }

  /** Reveal a heard word for every ~260 ms of voiced audio, like a partial re-transcription would. */
  private listen() {
    const segments = this.pick().segments
    let voiced = 0
    this.set({ live: { segments, shown: 0 } })
    this.words = window.setInterval(() => {
      if (this.level() > 0.12) voiced += 90
      const shown = Math.min(spokenWords(segments), Math.floor(voiced / 260))
      if (this.snap.live && shown !== this.snap.live.shown) this.set({ live: { segments, shown } })
    }, 90)
  }

  private finish() {
    const s = this.pick()
    if (this.script === "neutral") this.sample++
    const t: Transcript = {
      ...s,
      id: `n${Date.now()}`,
      at: new Date().toISOString(),
      mic: this.mic().name,
      seconds: Math.round((Date.now() - this.snap.startedAt) / 1000) + 6,
    }
    const keep = this.snap.settings.keepHistory && !this.practice
    this.go("pasted", { last: t, history: keep ? [t, ...this.snap.history].slice(0, this.snap.settings.historyLimit) : this.snap.history })
  }

  mic = () => this.snap.mics.find((m) => m.id === this.snap.micId) ?? this.snap.mics[0]

  toggle = () => {
    const s = this.snap.state
    if (s === "listening") this.go("transcribing")
    else if (s !== "transcribing") this.go("listening", { error: undefined })
  }
  cancel = () => {
    if (this.snap.state === "listening") this.go("idle", { live: undefined })
  }
  /** Setup's practice takes are pasted but not kept. */
  clearHistory = () => this.set({ history: [] })
  setPractice = (on: boolean) => {
    this.practice = on
  }
  fail = (error = "No speech detected. Nothing was pasted.") => this.go("error", { error })
  dismiss = () => this.go("idle", { live: undefined })
  setMode = (mode: ModeId) => this.set({ mode })
  cycleMode = () => {
    const ids = this.snap.modes.map((m) => m.id)
    this.setMode(ids[(ids.indexOf(this.snap.mode) + 1) % ids.length])
  }
  /** Switching mid-recording discards partial audio and restarts on the new source, as vox-overlay.py does. */
  setMic = (micId: string) => this.set(this.snap.state === "listening" ? { micId, startedAt: Date.now() } : { micId })
  remove = (id: string) => this.set({ history: this.snap.history.filter((t) => t.id !== id) })
  restore = (t: Transcript) => this.set({ history: [...this.snap.history, t].sort((a, b) => b.at.localeCompare(a.at)) })
  restoreWord = (w: VoxSnapshot["words"][number], index: number) => this.set({ words: this.snap.words.toSpliced(index, 0, w) })
  toggleModeAuto = (id: ModeId) => this.set({ modes: this.snap.modes.map((m) => (m.id === id ? { ...m, auto: !m.auto } : m)) })
  addWord = (word: string) => this.set({ words: [{ word, source: "added", uses: 0 }, ...this.snap.words] })
  removeWord = (word: string) => this.set({ words: this.snap.words.filter((w) => w.word !== word) })
  setSetting = <K extends keyof VoxSnapshot["settings"]>(key: K, value: VoxSnapshot["settings"][K]) =>
    this.set({ settings: { ...this.snap.settings, [key]: value } })
}

export const vox = new DemoVox()
