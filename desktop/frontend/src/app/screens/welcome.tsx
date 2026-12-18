import { Check } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { VoiceRing } from "voice-ring"
import { Kbd } from "@/components/kbd"
import { TranscriptText } from "@/components/transcript-text"
import { cleanText, droppedCount, fixedCount } from "@/vox/text"
import { cn } from "@/lib/utils"
import { useVox, vox } from "@/vox/use-vox"
import type { Route } from "../nav"

const STEPS = ["Microphone", "Shortcut", "First dictation"] as const

/** Setup: prove the mic works, teach the one shortcut, then land a real paste. */
export function WelcomeScreen({ go, theme }: { go: (r: Route) => void; theme: "light" | "dark" }) {
  const s = useVox()
  const [step, setStep] = useState(0)
  const [heard, setHeard] = useState(false)
  const [text, setText] = useState("")
  const [silent, setSilent] = useState(false)
  const voiced = useRef(0)
  const pastedId = useRef<string | undefined>(undefined)

  // Practice takes never reach History, and leaving setup never leaves the mic open.
  useEffect(() => {
    vox.setPractice(true)
    return () => {
      vox.setPractice(false)
      if (vox.get().state === "listening") vox.cancel()
    }
  }, [])

  // Mic test: needs ~300 ms of voice, not one click; after 6 s of silence, offer help.
  useEffect(() => {
    if (step !== 0 || heard) return
    if (vox.get().state === "idle") vox.toggle()
    const started = Date.now()
    const id = setInterval(() => {
      voiced.current = vox.level() > 0.3 ? voiced.current + 100 : Math.max(0, voiced.current - 50)
      if (voiced.current >= 300) setHeard(true)
      setSilent(Date.now() - started > 6000)
    }, 100)
    return () => clearInterval(id)
  }, [step, heard])
  useEffect(() => {
    if (heard && vox.get().state === "listening") vox.cancel()
  }, [heard])
  // The take lands where the caret is, like a real paste: after what you typed, not over it.
  useEffect(() => {
    if (step === 2 && s.state === "pasted" && s.last && s.last.id !== pastedId.current) {
      pastedId.current = s.last.id
      const add = cleanText(s.last.segments)
      setText((prev) => (prev.trim() ? `${prev.replace(/\s+$/, "")} ${add}` : add))
    }
  }, [step, s.state, s.last])
  const leave = () => {
    if (vox.get().state === "listening") vox.cancel()
    go({ screen: "home" })
  }

  return (
    <div className="grid h-full justify-items-center overflow-y-auto p-8 pt-[14vh]">
      <div className="w-full max-w-[520px]">
        <ol className="mb-10 flex items-center gap-2 text-[12.5px]" aria-label="Setup steps">
          {STEPS.map((name, i) => (
            <li key={name} className={cn("flex items-center gap-2", i === step ? "text-ink" : "text-muted")} aria-current={i === step ? "step" : undefined}>
              <span className={cn("grid size-5 place-items-center rounded-full border text-[11px]", i < step ? "border-moss bg-moss text-moss-ink" : i === step ? "border-ink" : "border-line-strong")}>
                {i < step ? <Check className="size-3" aria-hidden /> : i + 1}
              </span>
              {name}
              {i < STEPS.length - 1 && <span className="mx-1 h-px w-6 bg-line-strong" />}
            </li>
          ))}
        </ol>

        {step === 0 && (
          <div className="text-center">
            <div className="mx-auto grid size-[200px] place-items-center">
              <VoiceRing type="mono" size={200} theme={theme} state={heard ? "idle" : "listening"} level={vox.level} emotion={heard ? "positive" : undefined} />
            </div>
            <h1 className="mt-6 text-[26px] font-semibold">{heard ? "Vox can hear you" : "Say something"}</h1>
            <p className="mt-2 text-[14px] text-ink-2">
              {heard
                ? `${vox.mic().name} is working. Audio stays on this computer.`
                : silent
                  ? `Nothing from ${vox.mic().name} yet. Check it isn’t muted, or pick another microphone.`
                  : `Listening on ${vox.mic().name}. The ring moves when it hears you.`}
            </p>
            <div className="mt-6 flex justify-center gap-2">
              <select aria-label="Microphone" value={s.micId} onChange={(e) => vox.setMic(e.target.value)} className="h-9 rounded-md border border-line bg-raised px-2 text-[13px]">
                {s.mics.map((m) => (
                  <option key={m.id} value={m.id}>{m.name}</option>
                ))}
              </select>
              <button type="button" disabled={!heard} onClick={() => setStep(1)} className="h-9 rounded-md bg-moss px-4 text-[13.5px] font-medium text-moss-ink disabled:opacity-40">
                Continue
              </button>
            </div>
          </div>
        )}

        {step === 1 && (
          <div className="text-center">
            <div className="flex justify-center gap-2 text-[15px]">
              <Kbd keys="Super V" className="scale-[1.8] py-3" />
            </div>
            <h1 className="mt-8 text-[26px] font-semibold">One shortcut, any app</h1>
            <p className="mx-auto mt-2 max-w-[44ch] text-[14px] text-ink-2">
              Press <Kbd keys="Super V" /> to start, speak, press it again to stop. Vox pastes where your cursor was and <b className="font-medium text-ink">never presses Enter</b>: sending is always your call.
            </p>
            <div className="mt-6 flex justify-center gap-2">
              <button type="button" onClick={() => setStep(0)} className="h-9 rounded-md px-4 text-[13.5px] text-muted">Back</button>
              <button type="button" onClick={() => setStep(2)} className="h-9 rounded-md bg-moss px-4 text-[13.5px] font-medium text-moss-ink">Continue</button>
            </div>
          </div>
        )}

        {step === 2 && (
          <div>
            <h1 className="text-center text-[26px] font-semibold">Try it here</h1>
            <p className="mt-2 text-center text-[14px] text-ink-2">
              Click the box, press <Kbd keys="Super V" />, say a sentence, press it again.
            </p>
            <label htmlFor="try" className="sr-only">Practice field</label>
            <textarea
              id="try"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => e.key.toLowerCase() === "v" && e.metaKey && (e.preventDefault(), vox.toggle())}
              rows={4}
              placeholder="Your words land here."
              className="mt-6 w-full resize-none rounded-[10px] border border-line bg-raised p-4 font-slab text-[18px] leading-[1.5] outline-none placeholder:text-faint focus:border-moss"
            />
            {s.last && pastedId.current === s.last.id && (droppedCount(s.last.segments) + fixedCount(s.last.segments) > 0) && (
              <div className="mt-3 rounded-[10px] border border-line bg-surface px-4 py-3">
                <p className="mb-1 text-[12px] text-muted">
                  What Vox did: removed {droppedCount(s.last.segments)} filler{droppedCount(s.last.segments) === 1 ? "" : "s"}, fixed {fixedCount(s.last.segments)} word{fixedCount(s.last.segments) === 1 ? "" : "s"}.
                </p>
                <TranscriptText segments={s.last.segments} view="changes" className="text-[15.5px] leading-[1.5]" />
              </div>
            )}
            <div className="mt-4 flex items-center justify-between">
              <button type="button" onClick={vox.toggle} disabled={s.state === "transcribing"} className="text-[13px] text-muted underline underline-offset-4 disabled:no-underline">
                {s.state === "listening" ? "Listening… click to stop" : s.state === "transcribing" ? "Transcribing…" : "No Super key? Start from here"}
              </button>
              <button type="button" onClick={leave} className="h-9 rounded-md bg-moss px-4 text-[13.5px] font-medium text-moss-ink">
                {text ? "Finish" : "Skip for now"}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
