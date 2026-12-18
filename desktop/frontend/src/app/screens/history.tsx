import { Copy, CornerDownLeft, Search, Trash2 } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { Kbd } from "@/components/kbd"
import { TranscriptText } from "@/components/transcript-text"
import { cn } from "@/lib/utils"
import { cleanText, clock, dayLabel, droppedCount, duration, fixedCount, rawText, words } from "@/vox/text"
import type { Transcript } from "@/vox/types"
import { useVox, vox } from "@/vox/use-vox"
import type { Route } from "../nav"
import { toast } from "../toast"

export function HistoryScreen({ route, go }: { route: Route; go: (r: Route) => void }) {
  const s = useVox()
  const [q, setQ] = useState("")
  const [view, setView] = useState<"changes" | "pasted">("changes")
  const search = useRef<HTMLInputElement>(null)
  const list = useMemo(() => {
    // Fold punctuation so "follow up" finds "follow-up".
    const fold = (x: string) => x.toLowerCase().replace(/[-_.,!?'"]+/g, " ").replace(/\s+/g, " ")
    const needle = fold(q).trim()
    return needle ? s.history.filter((t) => fold(`${rawText(t.segments)} ${cleanText(t.segments)} ${t.app}`).includes(needle)) : s.history
  }, [s.history, q])
  const selected = list.find((t) => t.id === route.selected) ?? list[0]

  const select = (t?: Transcript) => t && go({ screen: "history", selected: t.id })
  const paste = () => selected && vox.pasteAgain(selected.id)
  const copy = () => {
    if (!selected) return
    void navigator.clipboard?.writeText(cleanText(selected.segments)).catch(() => {})
    toast("Copied")
  }
  const remove = () => {
    if (!selected) return
    const gone = selected
    const i = list.indexOf(gone)
    vox.remove(gone.id)
    select(list[i + 1] ?? list[i - 1])
    toast("Deleted from history", () => {
      vox.restore(gone)
      select(gone)
    })
  }

  useEffect(() => {
    document.querySelector('[role="option"][aria-selected="true"]')?.scrollIntoView({ block: "nearest" })
  }, [selected?.id])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement
      const typing = el.matches("input, textarea, select, [contenteditable]")
      // Buttons keep Enter/Space for themselves; list options are buttons too but Enter there means paste.
      const control = !typing && !!el.closest("button, a, [role=tab], [role=radio]") && !el.closest('[role="option"]')
      if (e.key === "Escape" && typing) {
        el.blur()
        return
      }
      if (e.key === "/" && !typing) {
        e.preventDefault()
        search.current?.focus()
        return
      }
      if (document.querySelector("[cmdk-dialog]")) return
      const i = selected ? list.indexOf(selected) : -1
      if (e.key === "ArrowDown") (e.preventDefault(), select(list[Math.min(list.length - 1, i + 1)]))
      else if (e.key === "ArrowUp") (e.preventDefault(), select(list[Math.max(0, i - 1)]))
      else if (typing || control) return
      else if (e.key === "Enter") paste()
      else if (e.key === "c" && e.ctrlKey && !getSelection()?.toString()) copy()
      else if (e.key === "Delete") remove()
      else if (e.key.toLowerCase() === "s" && !e.ctrlKey && !e.metaKey && !e.altKey) setView((v) => (v === "changes" ? "pasted" : "changes"))
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  })

  let lastDay = ""
  return (
    <div className="grid h-full min-h-0 grid-cols-[minmax(240px,340px)_minmax(0,1fr)] max-md:grid-cols-[minmax(200px,40%)_minmax(0,1fr)]">
      <section aria-label="Transcripts" className="flex min-h-0 flex-col border-r border-line">
        <div className="flex h-12 items-center gap-2 border-b border-line px-3">
          <Search className="size-4 text-muted" aria-hidden />
          <input
            ref={search}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search what you said"
            aria-label="Search history"
            className="h-full min-w-0 flex-1 bg-transparent text-[14px] outline-none placeholder:text-faint"
          />
          {!q && <Kbd keys="/" />}
        </div>
        <ul className="min-h-0 flex-1 overflow-y-auto p-1.5" role="listbox" aria-label="Transcripts">
          {list.map((t) => {
            const day = dayLabel(t.at)
            const head = day !== lastDay ? ((lastDay = day), day) : null
            const on = t.id === selected?.id
            return (
              <li key={t.id} role="presentation">
                {head && <div role="presentation" className="px-2.5 pt-3 pb-1 text-[11.5px] font-medium text-muted">{head}</div>}
                <button
                  type="button"
                  role="option"
                  aria-selected={on}
                  onClick={() => select(t)}
                  className={cn("w-full rounded-lg px-2.5 py-2 text-left", on ? "bg-black/[0.055] dark:bg-white/[0.07]" : "hover:bg-black/[0.03] dark:hover:bg-white/[0.035]")}
                >
                  <span className="line-clamp-2 font-slab text-[15px] leading-[1.35] text-ink">{cleanText(t.segments)}</span>
                  <span className="mt-1 flex items-center gap-1.5 text-[12px] text-muted">
                    <span className="font-mono tabular-nums">{clock(t.at)}</span>·<span>{t.app}</span>
                    {fixedCount(t.segments) > 0 && (
                      <span className="ml-auto rounded bg-mark px-1 text-[11px] text-mark-ink">{fixedCount(t.segments)} fixed</span>
                    )}
                  </span>
                </button>
              </li>
            )
          })}
          {!list.length && <li role="presentation" className="px-3 py-10 text-center text-[13px] text-muted">{q ? `Nothing you said matches “${q}”.` : "Your transcripts will appear here."}</li>}
        </ul>
      </section>

      {selected ? (
        <section aria-label="Transcript" className="flex min-h-0 flex-col">
          <header className="flex h-12 items-center gap-3 border-b border-line px-6">
            <span className="truncate text-[13px] text-muted">
              {dayLabel(selected.at)} at <span className="font-mono tabular-nums">{clock(selected.at)}</span>
            </span>
            <div role="radiogroup" aria-label="Show transcript" className="ml-auto flex rounded-md border border-line bg-surface p-0.5 text-[12.5px]">
              {(["changes", "pasted"] as const).map((v) => (
                <button
                  key={v}
                  type="button"
                  role="radio"
                  aria-checked={view === v}
                  onClick={() => setView(v)}
                  className="h-6 rounded-[5px] px-2.5 text-muted aria-checked:bg-raised aria-checked:text-ink aria-checked:shadow-[0_0_0_1px_var(--line-strong)]"
                >
                  {v === "changes" ? "Changes" : "As pasted"}
                </button>
              ))}
            </div>
            <Kbd keys="S" />
          </header>

          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-7">
            <div className="mx-auto max-w-[62ch]">
              <TranscriptText segments={selected.segments} view={view} className="text-[21px] leading-[1.55]" />
              <Summary t={selected} />
              <dl className="mt-8 grid grid-cols-[8.5rem_minmax(0,1fr)] border-t border-line text-[13px]">
                {[
                  ["Pasted into", selected.app],
                  ["Length", selected.seconds ? `${duration(selected.seconds)} · ${words(selected)} words` : `${words(selected)} words`],
                  ["Microphone", selected.mic],
                  ["Model", s.engine.model],
                  // The engine's history keeps only the text and the time; rows it has no value for stay out.
                ].filter(([, v]) => v).map(([k, v]) => (
                  <div key={k} className="contents">
                    <dt className="border-b border-line py-2 text-muted">{k}</dt>
                    <dd className="border-b border-line py-2 text-ink-2">{v}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </div>

          <footer className="flex h-12 items-center gap-1 border-t border-line bg-surface px-3">
            <button type="button" onClick={paste} className="flex h-8 items-center gap-2 whitespace-nowrap rounded-md bg-moss px-3 text-[13px] font-medium text-moss-ink">
              <CornerDownLeft className="size-3.5" aria-hidden /> Paste again <Kbd keys="↵" className="max-md:hidden" />
            </button>
            <button type="button" onClick={copy} className="flex h-8 items-center gap-2 whitespace-nowrap rounded-md px-3 text-[13px] text-ink-2 hover:bg-black/[0.04] dark:hover:bg-white/[0.05]">
              <Copy className="size-3.5" aria-hidden /> Copy <Kbd keys="Ctrl C" className="max-md:hidden" />
            </button>
            <span className="flex-1" />
            <button type="button" onClick={remove} className="flex h-8 items-center gap-2 whitespace-nowrap rounded-md px-3 text-[13px] text-muted hover:bg-black/[0.04] hover:text-danger dark:hover:bg-white/[0.05]">
              <Trash2 className="size-3.5" aria-hidden /> Delete <Kbd keys="Del" className="max-md:hidden" />
            </button>
          </footer>
        </section>
      ) : (
        <div className="grid place-items-center p-6 text-center text-[13px] text-muted">
          {q ? `No transcript matches “${q}”.` : s.history.length ? "Select a transcript." : (
            <span>
              Nothing dictated yet.{" "}
              <button type="button" onClick={vox.toggle} className="text-moss underline underline-offset-4">Dictate now</button>
            </span>
          )}
        </div>
      )}
    </div>
  )
}

function Summary({ t }: { t: Transcript }) {
  const dropped = droppedCount(t.segments)
  const fixed = fixedCount(t.segments)
  if (!dropped && !fixed) return <p className="mt-4 text-[13px] text-muted">Pasted exactly as you said it.</p>
  const parts = [dropped && `removed ${dropped} filler${dropped > 1 ? "s" : ""}`, fixed && `fixed ${fixed} word${fixed > 1 ? "s" : ""} from your dictionary`].filter(Boolean)
  return (
    <p className="mt-4 text-[13px] text-muted">
      Vox {parts.join(" and ")}.{" "}

    </p>
  )
}
