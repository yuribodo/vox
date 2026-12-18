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
