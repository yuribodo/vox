// The UI's view of Vox. Shapes mirror what the Go daemon will emit over Wails
// bindings; today src/vox/demo.ts fakes them in the browser.

export type DictationState = "idle" | "listening" | "transcribing" | "pasted" | "error"

/**
 * One piece of a transcript as polish.Clean saw it.
 * keep: spoken and kept · drop: removed (filler, repeated sentence) · fix: dictionary rule, `was` is what Whisper heard.
 */
export type Segment = { k: "keep"; t: string } | { k: "drop"; t: string } | { k: "fix"; t: string; was: string }

export type ModeId = "raw" | "message" | "email" | "code" | "terminal"

export type Mode = {
  id: ModeId
  name: string
  apps: string[]
  does: string
  auto: boolean
}

export type Transcript = {
  id: string
  at: string // ISO timestamp with offset, as vox_history.py writes it
  app: string
  mode: ModeId
  mic: string
  seconds: number
  segments: Segment[]
}

export type Word = { word: string; source: "added" | "learned"; uses: number; heard?: string }
export type Snippet = { trigger: string; text: string }

export type Mic = { id: string; name: string }

export type Settings = {
  holdToTalk: boolean
  keepWarm: boolean
  rewrite: boolean
  keepHistory: boolean
  historyLimit: number
  language: string
  overlayPosition: "bottom" | "top"
  theme: "system" | "light" | "dark"
}

export type VoxSnapshot = {
  state: DictationState
  startedAt: number // epoch ms when the current state began (same clock in every window and in Go)
  mode: ModeId
  micId: string
  mics: Mic[]
  modes: Mode[]
  history: Transcript[]
  words: Word[]
  snippets: Snippet[]
  settings: Settings
  error?: string
  last?: Transcript
  /** While listening: what Whisper has heard so far. `segments` are as spoken; only the first `shown` words are on screen.
   *  The daemon fills it from the warm supervisor's desktop-partial.json (`{started_at, text}`, last ~15 s of audio):
   *  `{ segments: [{ k: "keep", t: text }], shown: <word count> }`, ignoring a file whose started_at is not this take's.
   *  The demo knows the final segments up front and reveals them word by word instead. */
  live?: { segments: Segment[]; shown: number }
  engine: { model: string; device: string; warm: boolean }
}
