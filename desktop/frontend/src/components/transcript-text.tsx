import { cn } from "@/lib/utils"
import type { Segment } from "@/vox/types"

/**
 * Notebook's signature: show what Vox did to your words.
 * "changes" strikes the fillers Vox removed and highlights dictionary fixes; "pasted" is exactly what landed.
 */
export function TranscriptText({ segments, view, className }: { segments: Segment[]; view: "changes" | "pasted"; className?: string }) {
  return (
    <p className={cn("font-slab whitespace-pre-line text-ink", className)}>
      {segments.map((s, i) => {
        if (s.k === "keep") return <span key={i}>{s.t}</span>
        if (s.k === "drop")
          return view === "changes" ? (
            <s key={i} className="text-struck decoration-1">
              <span className="sr-only">(removed: </span>
              {s.t}
              <span className="sr-only">)</span>
            </s>
          ) : null
        return view === "changes" ? (
          <mark key={i} title={`Heard “${s.was}”`} className="rounded-[3px] bg-mark px-0.5 text-mark-ink shadow-[inset_0_-1px_0_rgb(0_0_0/0.12)]">
            {s.t}
            <span className="sr-only"> (heard as “{s.was}”)</span>
          </mark>
        ) : (
          <span key={i}>{s.t}</span>
        )
      })}
    </p>
  )
}
