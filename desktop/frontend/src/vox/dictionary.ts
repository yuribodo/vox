import type { Replacement } from "./types.ts"

/** Collapses runs of whitespace the way the engine reads both files (strings.Fields). */
export const squash = (s: string) => s.trim().replace(/\s+/g, " ")

/**
 * Why `r` can't become a line of replacements.txt, or undefined if it can.
 * Mirrors polish.ParseRules: the first "=>" splits the line and a leading "#" makes it a comment.
 */
export function replacementProblem(r: Replacement, existing: Replacement[]): string | undefined {
  if (!r.heard || !r.wanted) return "Fill in both what Whisper hears and what to write"
  if (r.heard.includes("=>")) return "“=>” can’t be part of what Whisper hears"
  if (r.heard.startsWith("#")) return "What Whisper hears can’t start with “#”"
  const dup = existing.find((x) => x.heard.toLowerCase() === r.heard.toLowerCase())
  if (dup) return `“${dup.heard}” already becomes “${dup.wanted}”`
}
