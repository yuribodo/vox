import { Command } from "cmdk"
import { useEffect } from "react"
import { Kbd } from "@/components/kbd"
import { cleanText, clock, dayLabel } from "@/vox/text"
import { useVox, vox } from "@/vox/use-vox"
import { NAV, type Route } from "./nav"
import { toast } from "./toast"

/** Ctrl K: every screen, action, mode, mic and transcript, one keystroke away (Raycast, Linear). */
export function Palette({ open, setOpen, go }: { open: boolean; setOpen: (v: boolean) => void; go: (r: Route) => void }) {
  const s = useVox()
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "k" && (e.ctrlKey || e.metaKey)) {
        e.preventDefault()
        setOpen(!open)
      }
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [open, setOpen])

  const run = (fn: () => void) => () => {
    fn()
    setOpen(false)
  }
  const last = s.history[0]
  const item = "flex h-9 cursor-default items-center gap-2.5 rounded-md px-2.5 text-[13.5px] text-ink-2 data-[selected=true]:bg-black/[0.055] data-[selected=true]:text-ink dark:data-[selected=true]:bg-white/[0.07]"
  const group = "px-1.5 pb-1 [&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pt-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:text-[11.5px] [&_[cmdk-group-heading]]:text-muted"

  return (
    <Command.Dialog
      open={open}
      // Substring and word-start matching; cmdk's fuzzy default matches unrelated transcripts.
      filter={(value, search) => {
        const v = value.toLowerCase()
        const q = search.toLowerCase().trim()
        return v.includes(q) ? (v.startsWith(q) || v.includes(` ${q}`) ? 1 : 0.5) : 0
      }}
      onOpenChange={setOpen}
      label="Search or jump"
      overlayClassName="fixed inset-0 z-40 bg-black/25 dark:bg-black/50"
      contentClassName="fixed top-[14vh] left-1/2 z-50 w-[min(620px,92vw)] -translate-x-1/2 overflow-hidden rounded-xl border border-line-strong bg-raised shadow-[0_30px_80px_-20px_rgb(0_0_0/0.45)]"
    >
      <Command.Input
        placeholder="Search transcripts, jump to a screen, run an action…"
        className="h-12 w-full border-b border-line bg-transparent px-4 text-[15px] text-ink outline-none placeholder:text-faint"
      />
      <Command.List className="max-h-[52vh] overflow-y-auto py-1">
        <Command.Empty className="px-4 py-8 text-center text-[13px] text-muted">Nothing matches. Try a word you said.</Command.Empty>
        <Command.Group heading="Actions" className={group}>
          <Command.Item className={item} onSelect={run(vox.toggle)}>
            {s.state === "listening" ? "Stop dictation" : "Start dictation"}
            <Kbd keys="Super V" className="ml-auto" />
          </Command.Item>
          {last && (
            <Command.Item className={item} onSelect={run(() => toast(`Pasted again into the focused window`))}>
              Paste last transcript again
              <Kbd keys="Super ⇧ V" className="ml-auto" />
            </Command.Item>
          )}
          {last && (
            <Command.Item className={item} onSelect={run(() => { void navigator.clipboard?.writeText(cleanText(last.segments)).catch(() => {}); toast("Copied the last transcript") })}>
              Copy last transcript
            </Command.Item>
          )}
        </Command.Group>
        <Command.Group heading="Go to" className={group}>
          {NAV.map((n) => (
            <Command.Item key={n.id} className={item} onSelect={run(() => go({ screen: n.id }))}>
              <n.icon className="size-4 text-muted" aria-hidden />
              {n.label}
              <Kbd keys={`Ctrl ${n.key}`} className="ml-auto" />
            </Command.Item>
          ))}
          <Command.Item className={item} onSelect={run(() => go({ screen: "welcome" }))}>
            Run setup again
          </Command.Item>
        </Command.Group>
        <Command.Group heading="Mode for the next dictation" className={group}>
          {s.modes.map((m) => (
            <Command.Item key={m.id} value={`mode ${m.name}`} className={item} onSelect={run(() => { vox.setMode(m.id); toast(`Next dictation uses ${m.name} mode`) })}>
              {m.name}
              {m.id === s.mode && <span className="ml-auto text-[12px] text-moss">Current</span>}
            </Command.Item>
          ))}
        </Command.Group>
        <Command.Group heading="Microphone" className={group}>
          {s.mics.map((m) => (
            <Command.Item key={m.id} value={`microphone ${m.name}`} className={item} onSelect={run(() => vox.setMic(m.id))}>
              {m.name}
              {m.id === s.micId && <span className="ml-auto text-[12px] text-moss">In use</span>}
            </Command.Item>
          ))}
        </Command.Group>
        <Command.Group heading="Transcripts" className={group}>
          {s.history.map((t) => (
            <Command.Item key={t.id} value={`${cleanText(t.segments)} ${t.app}`} className={item} onSelect={run(() => go({ screen: "history", selected: t.id }))}>
              <span className="truncate font-slab text-[14.5px] text-ink">{cleanText(t.segments)}</span>
              <span className="ml-auto shrink-0 text-[12px] text-muted">
                {t.app} · {dayLabel(t.at) === "Today" ? clock(t.at) : dayLabel(t.at)}
              </span>
            </Command.Item>
          ))}
        </Command.Group>
      </Command.List>
      <div className="flex items-center gap-3 border-t border-line px-4 py-2 text-[12px] text-muted">
        <span className="flex items-center gap-1.5"><Kbd keys="↑ ↓" /> move</span>
        <span className="flex items-center gap-1.5"><Kbd keys="↵" /> run</span>
        <span className="ml-auto flex items-center gap-1.5"><Kbd keys="Esc" /> close</span>
      </div>
    </Command.Dialog>
  )
}
