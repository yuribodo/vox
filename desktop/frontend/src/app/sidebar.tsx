import { Lock, Mic, Search } from "lucide-react"
import { Kbd } from "@/components/kbd"
import { cn } from "@/lib/utils"
import { useVox, vox } from "@/vox/use-vox"
import { NAV, type Route } from "./nav"
import { Pet } from "./pet"

export function Mark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 20 20" className={className} aria-hidden="true">
      {[
        [2, 8, 4],
        [6.5, 4, 12],
        [11, 6, 8],
        [15.5, 8.5, 3],
      ].map(([x, y, h]) => (
        <rect key={x} x={x} y={y} width="2.5" height={h} rx="1.25" fill="currentColor" />
      ))}
    </svg>
  )
}

export function Sidebar({ route, go, openPalette }: { route: Route; go: (r: Route) => void; openPalette: () => void }) {
  const s = useVox()
  const live = s.state === "listening"
  return (
    <aside className="flex w-[232px] shrink-0 flex-col max-lg:w-14 border-r border-line bg-side">
      <div className="flex h-12 items-center gap-2 px-4">
        <Mark className="size-[18px] text-ink" />
        <span className="text-[15px] font-semibold tracking-[-0.01em] max-lg:hidden">Vox</span>
        <span className="ml-auto flex items-center gap-1.5 text-[11.5px] text-muted max-lg:hidden" title={`${s.engine.model} · ${s.engine.device}`}>
          <span className={cn("size-1.5 rounded-full", s.engine.warm ? "bg-moss" : "bg-faint")} />
          {s.engine.warm ? "Ready" : "Cold"}
        </span>
      </div>

      <button
        type="button"
        onClick={openPalette}
        title="Search or jump · Ctrl K"
        className="mx-3 mb-3 flex h-8 items-center gap-2 rounded-md border border-line bg-surface px-2.5 text-[13px] text-muted hover:border-line-strong"
      >
        <Search className="size-3.5 shrink-0" aria-hidden />
        <span className="max-lg:sr-only">Search or jump</span>
        <Kbd keys="Ctrl K" className="ml-auto max-lg:hidden" />
      </button>

      <nav aria-label="Sections" className="flex flex-col gap-px px-2">
        {NAV.map(({ id, label, icon: Icon, key }) => {
          const on = route.screen === id
          return (
            <button
              key={id}
              type="button"
              aria-current={on ? "page" : undefined}
              title={`${label} · Ctrl ${key}`}
              onClick={() => go({ screen: id })}
              className={cn(
                "group flex h-8 items-center gap-2.5 rounded-md px-2.5 text-[13.5px] text-ink-2 hover:bg-black/[0.035] dark:hover:bg-white/[0.04]",
                on && "bg-black/[0.055] font-medium text-ink dark:bg-white/[0.07]",
              )}
            >
              <Icon className={cn("size-4 shrink-0 text-muted", on && "text-ink")} aria-hidden />
              <span className="max-lg:sr-only">{label}</span>
              {id === "history" && <span className="ml-auto font-mono text-[11px] text-faint max-lg:hidden">{s.history.length}</span>}
              <span className={cn("ml-auto hidden lg:group-hover:inline", id === "history" && "ml-2")}>
                <Kbd keys={`Ctrl ${key}`} />
              </span>
            </button>
          )
        })}
      </nav>

      <div className="flex-1" />

      <button
        type="button"
        onClick={vox.toggle}
        aria-label={live ? "Stop dictation" : "Dictate"}
        title={live ? "Stop · Super V" : "Dictate · Super V"}
        className={cn("m-2 grid size-10 place-items-center rounded-md lg:hidden", live ? "bg-rec text-white" : "bg-moss text-moss-ink")}
      >
        <Mic className="size-4" aria-hidden />
      </button>
      <div className="m-3 rounded-[10px] border border-line bg-surface p-3 max-lg:hidden">
        {/* The blob is the level meter now: it swells with your voice. */}
        <div className="mb-3 px-1">
          <Pet />
        </div>
        {live ? (
          <>
            <button type="button" onClick={vox.toggle} className=" flex h-8 w-full items-center justify-center gap-2 rounded-md bg-ink text-[13px] font-medium text-bg">
              Stop <Kbd keys="Super V" />
            </button>
          </>
        ) : (
          <>
            <button
              type="button"
              onClick={vox.toggle}
              disabled={s.state === "transcribing"}
              className="flex h-9 w-full items-center justify-center gap-2 rounded-md bg-moss text-[13.5px] font-medium text-moss-ink hover:opacity-95 disabled:opacity-60"
            >
              {s.state === "transcribing" ? "Transcribing…" : "Dictate"}
              {s.state !== "transcribing" && <Kbd keys="Super V" />}
            </button>
            <div className="mt-2.5 flex items-center gap-1.5 text-[12px] text-muted">
              <Mic className="size-3" aria-hidden />
              <span className="truncate">{vox.mic().name}</span>
            </div>
          </>
        )}
        <div className="mt-1.5 flex items-center gap-1.5 text-[12px] text-muted">
          <Lock className="size-3" aria-hidden />
          Stays on this computer
        </div>
      </div>
    </aside>
  )
}
