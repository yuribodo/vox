import { ArrowRight, Sparkles } from "lucide-react"
import { useState } from "react"
import { Kbd } from "@/components/kbd"
import { cleanText, clock, dayLabel, droppedCount, fixedCount, words } from "@/vox/text"
import { useVox, vox } from "@/vox/use-vox"
import type { Route } from "../nav"
import { toast } from "../toast"

// Typing speed used for "time you didn't type". shortcut: fixed 40 wpm, measure the user's own speed once onboarding has a typing test.
const TYPING_WPM = 40
const plural = (n: number, w: string) => `${n} ${w}${n === 1 ? "" : "s"}`

export function HomeScreen({ go }: { go: (r: Route) => void }) {
  const s = useVox()
  const [hideTip, setHideTip] = useState(false)
  const today = s.history.filter((t) => dayLabel(t.at) === "Today")
  const spoken = today.reduce((n, t) => n + words(t), 0)
  const seconds = today.reduce((n, t) => n + t.seconds, 0)
  const edits = today.reduce((n, t) => n + droppedCount(t.segments) + fixedCount(t.segments), 0)
  const saved = Math.max(0, Math.round(spoken / TYPING_WPM - seconds / 60))
  const wpm = seconds ? Math.round(spoken / (seconds / 60)) : 0
  const learned = s.words.filter((w) => w.source === "learned").at(-1)
  const date = new Date().toLocaleDateString("en-US", { weekday: "long", day: "numeric", month: "long" })

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-[760px] px-8 pt-10 pb-16">
        <p className="text-[13px] text-muted">{date}</p>
        <h1 className="mt-1 text-[28px] leading-tight font-semibold">Today</h1>

        {today.length ? (
          <p className="mt-4 max-w-[56ch] font-slab text-[21px] leading-[1.5] text-ink-2">
            You dictated <b className="font-semibold text-ink">{plural(spoken, "word")}</b> in {plural(today.length, "take")}.{" "}
            {saved > 0 ? `That’s about ${saved > 1 ? `${saved} minutes` : "a minute"} of typing saved.` : "Faster than typing them."}{" "}
            {edits > 0 && (
              <>
                Vox cleaned up <span className="rounded-[3px] bg-mark px-1 text-mark-ink">{plural(edits, "thing")}</span> along the way.
              </>
            )}
          </p>
        ) : (
          <p className="mt-4 max-w-[56ch] font-slab text-[21px] leading-[1.5] text-ink-2">
            Nothing dictated yet today. Put your cursor anywhere and press <Kbd keys="Super V" className="align-middle" />.
          </p>
        )}

        <dl className="mt-6 flex flex-wrap gap-x-8 gap-y-2 text-[12.5px] text-muted">
          {[
            ["Your pace", wpm ? `${wpm} wpm` : "–", true],
            ["Typing", `${TYPING_WPM} wpm`, true],
            ["Mode", s.modes.find((m) => m.id === s.mode)?.name, false],
          ].map(([k, v, num]) => (
            <div key={String(k)}>
              <dt>{k}</dt>
              <dd className={num ? "font-mono text-[14px] text-ink tabular-nums" : "text-[14px] text-ink"}>{v}</dd>
            </div>
          ))}
        </dl>

        {learned && !hideTip && (
          <div className="mt-8 flex items-start gap-3 rounded-[10px] border border-line bg-surface p-4">
            <Sparkles className="mt-0.5 size-4 shrink-0 text-moss" aria-hidden />
            <div className="min-w-0 flex-1 text-[13.5px]">
              <p className="text-ink">
                You corrected <span className="font-slab text-[15px] text-muted line-through">{learned.heard}</span> to{" "}
                <span className="font-slab text-[15px]">{learned.word}</span> {learned.uses} times. Vox now writes it that way.
              </p>
              <p className="mt-0.5 text-muted">Learned words live in your dictionary, on this computer only.</p>
            </div>
            <button type="button" onClick={() => go({ screen: "dictionary" })} className="h-8 shrink-0 rounded-md px-2.5 text-[13px] text-ink-2 hover:bg-black/[0.04] dark:hover:bg-white/[0.05]">
              Review
            </button>
            <button type="button" onClick={() => setHideTip(true)} className="h-8 shrink-0 rounded-md px-2.5 text-[13px] text-muted hover:bg-black/[0.04] dark:hover:bg-white/[0.05]">
              Got it
            </button>
          </div>
        )}

        <div className="mt-10 flex items-baseline justify-between">
          <h2 className="text-[13px] font-medium text-muted">Recent</h2>
          <button type="button" onClick={() => go({ screen: "history" })} className="flex items-center gap-1 text-[13px] text-muted hover:text-ink">
            All history <ArrowRight className="size-3.5" aria-hidden />
          </button>
        </div>
        <ul className="mt-2 border-t border-line">
          {s.history.slice(0, 5).map((t) => (
            <li key={t.id} className="group border-b border-line">
              <div className="relative grid grid-cols-[4.5rem_minmax(0,1fr)] items-start gap-4 py-3.5">
                <span className="pt-1 font-mono text-[12px] text-muted tabular-nums">{dayLabel(t.at) === "Today" ? clock(t.at) : dayLabel(t.at) === "Yesterday" ? "Yesterday" : dayLabel(t.at).split(", ")[1]}</span>
                <button type="button" onClick={() => go({ screen: "history", selected: t.id })} className="min-w-0 text-left">
                  <span className="line-clamp-2 font-slab text-[16.5px] leading-[1.45] text-ink">{cleanText(t.segments)}</span>
                  <span className="mt-1 block text-[12px] text-muted">
                    {t.app} · {s.modes.find((m) => m.id === t.mode)?.name}
                  </span>
                </button>
                <button
                  type="button"
                  onClick={() => toast("Pasted again into the focused window")}
                  className="absolute top-3 right-0 h-7 rounded-md bg-bg px-2 text-[12.5px] text-muted opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-black/[0.04] hover:text-ink dark:hover:bg-white/[0.05]"
                >
                  Paste again
                </button>
              </div>
            </li>
          ))}
        </ul>
        {!s.history.length && (
          <p className="py-10 text-center text-[13px] text-muted">
            Your first dictation will show up here. <button className="text-moss underline" type="button" onClick={vox.toggle}>Try one now</button>
          </p>
        )}
      </div>
    </div>
  )
}
