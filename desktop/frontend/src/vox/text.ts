import type { Segment, Transcript } from "./types.ts"

/** What Vox pasted: kept and fixed pieces. */
export function cleanText(segments: Segment[]): string {
  return join(segments.filter((s) => s.k !== "drop").map((s) => s.t))
}

/** What Whisper heard before polish: everything, with fixes reverted. */
export function rawText(segments: Segment[]): string {
  return join(segments.map((s) => (s.k === "fix" ? s.was : s.t)))
}

export function wordCount(text: string): number {
  return text.trim() ? text.trim().split(/\s+/).length : 0
}

export function droppedCount(segments: Segment[]): number {
  return segments.filter((s) => s.k === "drop").length
}

export function fixedCount(segments: Segment[]): number {
  return segments.filter((s) => s.k === "fix").length
}

export function words(t: Transcript): number {
  return wordCount(cleanText(t.segments))
}

/** Join segment pieces, tidying spaces only where a dropped piece left a seam; text inside a piece is never rewritten. */
function join(parts: string[]): string {
  let out = ""
  for (let p of parts) {
    if (!p) continue
    if (/^[ \t]*[,.!?;:]/.test(p)) {
      out = out.replace(/[ \t]+$/, "")
      p = p.replace(/^[ \t]+/, "")
    } else if (/[ \t]$/.test(out)) p = p.replace(/^[ \t]+/, "")
    out += p
  }
  return out.trim()
}

/** "Today", "Yesterday", or "Monday, Dec 14"; app copy is English, so the labels are too. */
export function dayLabel(iso: string, now = new Date()): string {
  const d = new Date(iso)
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const days = Math.round((start(now) - start(d)) / 86_400_000)
  if (days === 0) return "Today"
  if (days === 1) return "Yesterday"
  return d.toLocaleDateString("en-US", { weekday: "long", day: "numeric", month: "short" })
}

export function clock(iso: string): string {
  return new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })
}

export function duration(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`
}

/** The live transcript as it settles: `done` words never change again, `tail` may still be rewritten. */
export type Heard = { done: string[]; tail: string[] }

const norm = (w: string) => w.toLowerCase().replace(/[^\p{L}\p{N}]/gu, "")

/** Where `done` ends inside a pass: the pass covers only the last ~15 s, so it can start after the take's first words. */
function resume(done: string[], words: string[]): number {
  if (!done.length) return 0
  // Match the last few settled words, allowing Whisper to have rewritten the very last one or two.
  for (let skip = 0; skip <= 2; skip++)
    for (let m = Math.min(3, done.length - skip); m >= 1; m--) {
      const want = done.slice(done.length - skip - m, done.length - skip).map(norm)
      // The pass never holds more settled words than were said, so the match ends at or before done.length.
      for (let end = Math.min(words.length, done.length - skip); end >= m; end--)
        if (want.every((w, i) => w === norm(words[end - m + i]))) return Math.min(words.length, end + skip)
    }
  // shortcut: no anchor at all (Whisper rewrote the whole overlap); show the newest words as tail. The pasted text is a separate full pass.
  return Math.max(0, words.length - 4)
}

/**
 * Feeds one partial pass into what is on screen. A word settles once two passes in a row agree on it
 * (LocalAgreement, as in whisper_streaming), so settled words stop jumping around; the newest word always stays tentative.
 */
export function hear(prev: Heard, text: string): Heard {
  const words = text.split(/\s+/).filter(Boolean)
  const next = words.slice(resume(prev.done, words))
  let k = 0
  while (k < next.length - 1 && k < prev.tail.length && norm(next[k]) === norm(prev.tail[k])) k++
  return { done: [...prev.done, ...next.slice(0, k)], tail: next.slice(k) }
}
