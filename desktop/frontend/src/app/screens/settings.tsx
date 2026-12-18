import { useState, type ReactNode } from "react"
import { Kbd } from "@/components/kbd"
import { Switch } from "@/components/switch"
import { cn } from "@/lib/utils"
import type { Settings } from "@/vox/types"
import { useVox, vox } from "@/vox/use-vox"
import type { Route } from "../nav"
import { toast } from "../toast"
import { Page, Section } from "./page"

function Row({ label, hint, children }: { label: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex items-center gap-6 border-b border-line py-3.5">
      <div className="min-w-0 flex-1">
        <div className="text-[14px] text-ink">{label}</div>
        {hint && <div className="mt-0.5 text-[12.5px] text-muted">{hint}</div>}
      </div>
      <div className="flex shrink-0 items-center gap-2">{children}</div>
    </div>
  )
}

function Segmented<T extends string>({ value, options, onChange, label }: { value: T; options: Array<[T, string]>; onChange: (v: T) => void; label: string }) {
  return (
    <div role="radiogroup" aria-label={label} className="flex rounded-md border border-line bg-surface p-0.5 text-[12.5px]">
      {options.map(([v, text]) => (
        <button
          key={v}
          type="button"
          role="radio"
          aria-checked={value === v}
          onClick={() => onChange(v)}
          className="h-7 rounded-[5px] px-3 text-muted aria-checked:bg-raised aria-checked:text-ink aria-checked:shadow-[0_1px_2px_rgb(0_0_0/0.08)]"
        >
          {text}
        </button>
      ))}
    </div>
  )
}

const ghost = "h-8 rounded-md border border-line bg-raised px-3 text-[13px] text-ink-2 hover:border-line-strong"

export function SettingsScreen({ go }: { go: (r: Route) => void }) {
  const s = useVox()
  const set = <K extends keyof Settings>(k: K) => (v: Settings[K]) => vox.setSetting(k, v)
  return (
    <Page title="Settings" action={<button type="button" className={ghost} onClick={() => go({ screen: "welcome" })}>Run setup again</button>}>
      <Section title="Dictation">
        <Row label="Start and stop" hint={s.settings.holdToTalk ? "Hold to record, let go to paste. Works in any app." : "Press once to start, again to stop. Works in any app."}>
          <Kbd keys="Super V" />
          <button type="button" className={ghost} onClick={() => toast("Press the new shortcut…")}>Change</button>
        </Row>
        <Row label="Hold to talk" hint="Record only while the shortcut is held down.">
          <Switch checked={s.settings.holdToTalk} onChange={set("holdToTalk")} label="Hold to talk" />
        </Row>
        <Row label="Paste the last transcript again" hint="Into whatever window is focused now.">
          <Kbd keys="Super ⇧ V" />
        </Row>
        <Row label="Microphone" hint="Switching while recording restarts the take; the destination is kept.">
          <select
            aria-label="Microphone"
            value={s.micId}
            onChange={(e) => vox.setMic(e.target.value)}
            className="h-8 rounded-md border border-line bg-raised px-2 text-[13px] text-ink"
          >
            {s.mics.map((m) => (
              <option key={m.id} value={m.id}>{m.name}</option>
            ))}
          </select>
        </Row>
        <Row label="Language" hint="What you speak. Saved as VOX_LANGUAGE and read on every press.">
          <select
            aria-label="Language"
            value={s.settings.language}
            onChange={(e) => vox.setSetting("language", e.target.value)}
            className="h-8 rounded-md border border-line bg-raised px-2 text-[13px] text-ink"
          >
            {[["en", "English"], ["pt", "Portuguese"], ["es", "Spanish"], ["auto", "Detect each take"]].map(([v, l]) => (
              <option key={v} value={v}>{l}</option>
            ))}
          </select>
        </Row>
      </Section>

      <Section title="Speech engine" hint="Runs on this computer. Nothing is uploaded.">
        <Row label={s.engine.model} hint={s.engine.device}>
          <span className="flex items-center gap-1.5 text-[12.5px] text-muted">
            <span className={cn("size-1.5 rounded-full", s.engine.warm ? "bg-moss" : "bg-faint")} /> {s.engine.warm ? "Loaded" : "Not loaded"}
          </span>
        </Row>
        <Row label="Keep the model loaded" hint={s.settings.keepWarm ? "First words come out faster. Unloads after 10 idle minutes to free GPU memory." : "Loads on each press: the first take is slower, the GPU stays free."}>
          <Switch checked={s.settings.keepWarm} onChange={set("keepWarm")} label="Keep the model loaded" />
        </Row>
        <Row label="Clean up with S1-mini" hint="A small local model fixes punctuation and casing after Whisper. Adds a moment per take; VOX_POLISH=0 turns it off.">
          <Switch checked={s.settings.rewrite} onChange={set("rewrite")} label="Clean up with S1-mini" />
        </Row>
      </Section>

      <Section title="Appearance">
        <Row label="Theme">
          <Segmented label="Theme" value={s.settings.theme} onChange={set("theme")} options={[["system", "System"], ["light", "Light"], ["dark", "Dark"]]} />
        </Row>
        <Row label="Overlay position" hint="The recording window never takes focus from your app.">
          <Segmented label="Overlay position" value={s.settings.overlayPosition} onChange={set("overlayPosition")} options={[["bottom", "Bottom"], ["top", "Top"]]} />
        </Row>
      </Section>

      <Section title="Privacy">
        <Row label="Keep a history" hint={s.settings.keepHistory ? `The last ${s.settings.historyLimit} transcripts, stored only on this computer.` : "New takes are pasted and forgotten."}>
          <Switch checked={s.settings.keepHistory} onChange={set("keepHistory")} label="Keep a history" />
        </Row>
        <Row label="Delete all history" hint="Removes every saved transcript. This can’t be undone.">
          <DeleteAll />
        </Row>
      </Section>
    </Page>
  )
}

/** Two-step confirm in place: the first press arms it for 4 s and says exactly what will go. */
function DeleteAll() {
  const s = useVox()
  const [armed, setArmed] = useState(false)
  const n = s.history.length
  return (
    <button
      type="button"
      disabled={!n}
      onClick={() => {
        if (!armed) {
          setArmed(true)
          setTimeout(() => setArmed(false), 4000)
          return
        }
        vox.clearHistory()
        setArmed(false)
        toast(`Deleted ${n} transcript${n === 1 ? "" : "s"}`)
      }}
      className={cn(
        "h-8 rounded-md border px-3 text-[13px] disabled:opacity-40",
        armed ? "border-danger bg-danger text-white" : "border-line bg-raised text-danger hover:border-danger",
      )}
    >
      {!n ? "History is empty" : armed ? `Delete ${n} transcript${n === 1 ? "" : "s"}` : "Delete all…"}
    </button>
  )
}
