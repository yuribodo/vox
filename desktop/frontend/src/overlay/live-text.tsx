import { AnimatePresence, motion, useReducedMotion } from "motion/react"
import { cn } from "@/lib/utils"
import type { Segment } from "@/vox/types"

type Token = { text: string; word: boolean }

function spoken(segments: Segment[]): Token[] {
  return segments.flatMap((s) => (s.k === "fix" ? s.was : s.t).split(/(\s+)/).filter(Boolean).map((text) => ({ text, word: !/^\s+$/.test(text) })))
}

/**
 * What you are saying, as Whisper hears it. Words land as you speak; words a partial pass can still
 * change stay faint (`settled` counts the ones that can't; without it, the last two). On `resolved` the same line turns into what gets pasted:
 * fillers are struck and fold away, dictionary fixes swap in under the highlighter.
 */
export function LiveText({ segments, shown, settled, resolved, lines = 2, className }: { segments: Segment[]; shown: number; settled?: number; resolved: boolean; lines?: number; className?: string }) {
  const reduce = useReducedMotion()
  const tokens = spoken(segments)
  let words = 0
  const visible = tokens.filter((t) => (t.word ? ++words <= shown : words < shown))
  const tentative = settled ?? Math.max(0, shown - 2)
  let n = 0

  return (
    <div className={cn("flex flex-col justify-end overflow-hidden", className)} style={{ maxHeight: `${lines * 1.45}em`, lineHeight: 1.45 }}>
      <p className="font-slab text-ink">
        {resolved
          ? segments.map((s, i) =>
              // "r" keys: the resolved spans must mount fresh, not reuse the live word spans at the same index (their `initial` would be skipped).
              s.k === "keep" ? (
                <span key={`r${i}`}>{s.t}</span>
              ) : s.k === "drop" ? (
                <motion.span
                  key={`r${i}`}
                  className="inline-block overflow-hidden align-bottom whitespace-pre text-struck line-through"
                  initial={{ width: "auto", opacity: 1 }}
                  animate={{ width: 0, opacity: 0 }}
                  transition={
                    reduce
                      ? { opacity: { delay: 0.28, duration: 0.2 }, width: { delay: 0.48, duration: 0 } }
                      : { delay: 0.28, duration: 0.36, ease: [0.32, 0.72, 0, 1] }
                  }
                >
                  {s.t}
                </motion.span>
              ) : (
                <AnimatePresence key={`r${i}`} mode="wait" initial={false}>
                  <motion.mark
                    key="fix"
                    initial={{ opacity: 0, filter: reduce ? "blur(0px)" : "blur(3px)" }}
                    animate={{ opacity: 1, filter: "blur(0px)" }}
                    transition={{ delay: 0.12, duration: 0.24 }}
                    className="rounded-[3px] bg-mark px-0.5 text-mark-ink"
                  >
                    {s.t}
                  </motion.mark>
                </AnimatePresence>
              ),
            )
          : visible.map((t, i) => {
              if (t.word) n++
              return (
                <motion.span
                  key={i}
                  initial={reduce ? false : { opacity: 0, filter: "blur(4px)", y: 3 }}
                  animate={{ opacity: 1, filter: "blur(0px)", y: 0 }}
                  transition={{ duration: 0.18, ease: [0.23, 1, 0.32, 1] }}
                  className={cn("inline-block whitespace-pre transition-colors duration-300", t.word && n > tentative ? "text-muted" : "text-ink")}
                >
                  {t.text}
                </motion.span>
              )
            })}
      </p>
    </div>
  )
}
