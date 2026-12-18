import { AnimatePresence, motion, useReducedMotion, type HTMLMotionProps } from "motion/react"
import { Check, ChevronDown, Mic } from "lucide-react"
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react"
import { DitherBot, DitherFace, DitherOrb, DitherWave, type Mood, type Tone } from "@/components/dither"
import { Kbd } from "@/components/kbd"
import { ShimmeringText } from "@/components/ui/shimmering-text"
import { cn } from "@/lib/utils"
import { wordsMood } from "@/vox/mood"
import { cleanText, duration, rawText, wordCount } from "@/vox/text"
import type { VoxSnapshot } from "@/vox/types"
import { useVox, vox } from "@/vox/use-vox"
import { LiveText } from "./live-text"

export type Variant = "strip" | "bot" | "face" | "pill"
export const VARIANTS: Array<{ id: Variant; name: string; note: string }> = [
  { id: "strip", name: "A · Dither strip", note: "Wide voice field on top, your words under it." },
  { id: "bot", name: "B · Companion", note: "The libraries.dev bot in 1-bit, listening beside your words." },
  { id: "face", name: "D · Vox face", note: "Our own LED face: eyes open as you speak, smiles when it pastes." },
  { id: "pill", name: "C · Orb pill", note: "One line while you talk. Grows into a card only to show the result." },
]

const MORPH = { duration: 0.42, ease: [0.32, 0.72, 0, 1] } as const
const ENTER = { duration: 0.2, ease: [0.23, 1, 0.32, 1] } as const
const SNAP = [0.23, 1, 0.32, 1] as const
// Companion window unfolds from, and folds back into, the 84px square around the avatar (12px inset + 60px avatar).
const FULL = "inset(0px 0px 0px 0px round 16px)"
const fold = (w: number, h: number) => `inset(0px ${w - 84}px ${h - 84}px 0px round 16px)`
const SHIMMER = { duration: 1.4, startOnView: false, color: "#6b7079", shimmerColor: "#ededef" } as const

// The app's overlay window can't show an exit: WebKitGTK never clears what turns transparent there, so a card fading
// or folding out stays on screen until the window hides (overlay.go). In the app the card leaves at once.
const IN_APP = location.protocol === "wails:"

const TONE: Record<VoxSnapshot["state"], Tone> = { idle: "ink", listening: "ink", transcribing: "ink", pasted: "moss", error: "rec" }

/**
 * The recording window. Always dark so it reads over any app, never takes focus, shows every shortcut as a keycap.
 * Every state change keeps the same window and morphs it; dots dissolve in Bayer order instead of cross-fading.
 */
export function Overlay({ variant }: { variant: Variant }) {
  const s = useVox()
  const reduce = useReducedMotion()
  const visible = s.state !== "idle"
  const pill = variant === "pill" && (s.state === "listening" || s.state === "transcribing")
  // While the window leaves, keep drawing the state it left from instead of an empty idle card.
  const last = useRef(s)
  if (visible) last.current = s
  const view = visible ? s : last.current
  const unfold = (variant === "bot" || variant === "face") && !reduce
  const win = useRef<HTMLDivElement>(null)
  // After a paste the card folds into the avatar first; the avatar dissolves once that is done.
  const [gone, setGone] = useState(false)
  useEffect(() => {
    if (visible) return setGone(false)
    const id = setTimeout(() => setGone(true), last.current.state === "pasted" && unfold ? 260 : 0)
    return () => clearTimeout(id)
  }, [visible, unfold])
  const exit = (from: VoxSnapshot["state"]) =>
    IN_APP
      ? { opacity: 0, transition: { duration: 0 } }
      : reduce
      ? { opacity: 0, transition: { duration: 0.14 } }
      : from === "pasted" && unfold && win.current
        ? {
            clipPath: [FULL, fold(win.current.offsetWidth, win.current.offsetHeight)],
            opacity: [1, 1, 0],
            transition: { clipPath: { ...MORPH, duration: 0.3 }, opacity: { duration: 0.44, times: [0, 0.7, 1] } },
          }
        : { opacity: 0, y: 6, scale: 0.98, transition: { duration: 0.14, ease: SNAP } }

  return (
    // No shadow: in the transparent overlay window WebKitGTK cuts a box-shadow at the window and draws a drop-shadow in blocks.
    <div data-theme="dark" className="flex flex-col items-center">
      <AnimatePresence custom={last.current.state}>
        {visible && (
          <motion.div
            key="window"
            ref={win}
            role="status"
            aria-live="polite"
            initial={reduce ? { opacity: 0 } : unfold ? { opacity: 0, clipPath: fold(440, 124) } : { opacity: 0, y: 10, scale: 0.96, filter: "blur(6px)" }}
            // The clip stays on: WebKit does not clip a composited child (the avatar canvas) to border-radius with overflow alone.
            animate={unfold ? { opacity: 1, clipPath: FULL } : { opacity: 1, y: 0, scale: 1, filter: "blur(0px)" }}
            exit="exit"
            variants={{ exit }}
            custom={last.current.state}
            transition={unfold ? { opacity: { duration: 0.12 }, clipPath: { ...MORPH, duration: 0.38, delay: 0.06 } } : ENTER}
            // Unfolding variants animate their clip; the others hold one that matches the radius.
            style={{ borderRadius: pill ? 26 : 16, ...(unfold ? {} : { clipPath: `inset(0px round ${pill ? 26 : 16}px)` }) }}
            className={cn(
              "relative max-w-[calc(100vw-24px)] overflow-hidden border text-ink transition-colors duration-300",
              view.state === "error" ? "border-[#4a2422] bg-[#1a1213]" : "border-[#2a2c31] bg-[#141518]",
              pill ? "w-[400px]" : "w-[440px]",
            )}
          >
            {variant === "strip" && <Strip s={view} />}
            {variant === "bot" && <Companion s={view} avatar="bot" gone={gone} />}
            {variant === "face" && <Companion s={view} avatar="face" gone={gone} />}
            {variant === "pill" && <Pill s={view} pill={pill} />}
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

function Words({ s, lines, className, empty }: { s: VoxSnapshot; lines: number; className?: string; empty: ReactNode }) {
  if (s.state === "error") return <p className={cn("text-[14px] text-ink", className)}>{s.error ?? "Didn’t catch that. Nothing was pasted."}</p>
  const resolved = s.state === "pasted" && !!s.last
  const segments = resolved ? s.last!.segments : s.live?.segments
  if (!segments || (!resolved && !s.live?.shown)) return <p className={cn("text-[14px] text-faint", className)}>{empty}</p>
  return <LiveText segments={segments} shown={s.live?.shown ?? 0} settled={s.live?.settled} resolved={resolved} lines={resolved ? 4 : lines} className={className} />
}

/* A ---------------------------------------------------------------------------------------- */

function Strip({ s }: { s: VoxSnapshot }) {
  const live = s.state === "listening" || s.state === "transcribing"
  return (
    <>
      <motion.div
        initial={false}
        animate={{ height: live ? 52 : 0 }}
        transition={{ ...MORPH, delay: live ? 0 : 0.22 }}
        className="flex items-center gap-3 overflow-hidden px-4"
      >
        <DitherWave level={vox.level} frozen={s.state === "transcribing"} tone={TONE[s.state]} visible={live} className="h-10 min-w-0 flex-1" />
        <Elapsed since={s.startedAt} running={s.state === "listening"} />
      </motion.div>
      <motion.div layout="position" className={cn("px-4 pb-3", live ? "pt-0.5" : "pt-3.5")}>
        <Words s={s} lines={2} className="text-[16px]" empty="Listening. Start talking whenever you’re ready." />
      </motion.div>
      <Footer s={s} />
    </>
  )
}

/* B ---------------------------------------------------------------------------------------- */

const BOT_STATE = { idle: "default", listening: "default", transcribing: "default", pasted: "default", error: "sleeping" } as const

const MOOD: Record<VoxSnapshot["state"], Mood> = { idle: "listening", listening: "listening", transcribing: "thinking", pasted: "happy", error: "sad" }

/** Per state, what the avatar itself does: paste = one hop. Thinking is drawn by the avatar itself, at full strength. */
function avatarMotion(state: VoxSnapshot["state"], reduce: boolean): Pick<HTMLMotionProps<"div">, "animate" | "transition"> {
  if (reduce) return { animate: { opacity: 1 }, transition: { duration: 0.2 } }
  if (state === "pasted") return { animate: { y: [0, -6, 0], scale: 1, opacity: 1 }, transition: { duration: 0.5, ease: [0.34, 1.56, 0.64, 1] as const } }
  return { animate: { y: 0, scale: 1, opacity: 1 }, transition: { duration: 0.24, ease: SNAP } }
}

/** The mood of what has been heard so far: live words while speaking, the final text once pasted. */
function heardMood(s: VoxSnapshot) {
  if (s.state === "error") return null
  if (s.state === "pasted" && s.last) return wordsMood(rawText(s.last.segments))
  return s.live ? wordsMood(rawText(s.live.segments).split(/\s+/).slice(0, s.live.shown).join(" ")) : null
}

function Companion({ s, avatar, gone }: { s: VoxSnapshot; avatar: "bot" | "face"; gone: boolean }) {
  const reduce = !!useReducedMotion()
  const err = s.state === "error"
  return (
    <>
      <motion.div
        className="flex gap-3 px-3 pt-3 pb-3"
        animate={err && !reduce ? { x: [0, -5, 4, -2, 0] } : { x: 0 }}
        transition={{ duration: 0.32, ease: "easeOut" }}
      >
        <motion.div className="shrink-0" {...avatarMotion(s.state, reduce)}>
          {avatar === "bot" ? (
            // The library's "working" hops and squashes the blob out of shape; DitherBot draws its own thinking instead.
            <DitherBot
              level={vox.level}
              type="blob"
              state={BOT_STATE[s.state]}
              tone={TONE[s.state]}
              size={60}
              burst={s.state === "pasted" ? s.startedAt : 0}
              visible={!gone}
              words={heardMood(s)}
              thinking={s.state === "transcribing"}
            />
          ) : (
            <DitherFace level={vox.level} mood={MOOD[s.state]} tone={TONE[s.state]} size={60} visible={!gone} />
          )}
        </motion.div>
        <motion.div
          className="min-w-0 flex-1 pt-0.5"
          initial={reduce ? false : { opacity: 0, x: -6 }}
          animate={{ opacity: 1, x: 0 }}
          transition={{ ...ENTER, delay: 0.14 }}
        >
          <div className="mb-1 flex h-4 items-center gap-1.5 text-[11.5px] text-muted">
            <motion.span
              key={s.state}
              className="flex items-center gap-1.5"
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              transition={{ duration: 0.16, delay: s.state === "pasted" ? 0.08 : 0 }}
            >
              <StateLabel s={s} />
            </motion.span>
            {/* How much it hears, over the last ~2 s: the old Flow Bar's bars, in dots. */}
            {(s.state === "listening" || s.state === "transcribing") && (
              <DitherWave level={vox.level} frozen={s.state === "transcribing"} tone="ink" cell={2} className="mx-2 h-4 min-w-0 flex-1" />
            )}
            <span className="flex-1" />
            <Elapsed since={s.startedAt} running={s.state === "listening"} hidden={s.state === "pasted" || err} />
          </div>
          <motion.div key={err ? "error" : "words"} initial={{ opacity: 0, y: reduce ? 0 : 3 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.18, ease: SNAP }}>
            <Words s={s} lines={2} className="text-[15.5px]" empty="I’m listening." />
          </motion.div>
        </motion.div>
      </motion.div>
      <Footer s={s} compact />
    </>
  )
}

/* C ---------------------------------------------------------------------------------------- */

function Pill({ s, pill }: { s: VoxSnapshot; pill: boolean }) {
  const mode = s.state === "listening" ? "listening" : s.state === "transcribing" ? "thinking" : "rest"
  if (pill)
    return (
      <motion.div layout="position" className="flex h-[52px] items-center gap-2.5 pr-3 pl-2">
        <DitherOrb level={vox.level} mode={mode} tone={TONE[s.state]} className="size-9 shrink-0" />
        <div className="min-w-0 flex-1 [mask-image:linear-gradient(to_right,transparent,black_22%)]">
          {/* Your words stay put while Whisper works; they dim instead of being swapped for a label. */}
          <Words
            s={s}
            lines={1}
            className={cn("items-end text-[15px] transition-opacity duration-300 [&_p]:whitespace-nowrap", s.state === "transcribing" && "opacity-45")}
            empty={<span className="block text-right">Listening…</span>}
          />
        </div>
        <Elapsed since={s.startedAt} running={s.state === "listening"} />
        <Kbd keys="Esc" />
      </motion.div>
    )
  return (
    <>
      <motion.div layout="position" className="flex gap-3 px-3.5 pt-3.5 pb-3">
        <DitherOrb level={vox.level} mode="rest" tone={TONE[s.state]} className="mt-0.5 size-7 shrink-0" />
        <Words s={s} lines={4} className="min-w-0 flex-1 text-[15.5px]" empty="" />
      </motion.div>
      <Footer s={s} compact />
    </>
  )
}

/* shared ----------------------------------------------------------------------------------- */

function StateLabel({ s }: { s: VoxSnapshot }) {
  if (s.state === "listening")
    return (
      <>
        <span className="size-1.5 rounded-full bg-rec shadow-[0_0_6px_var(--rec)]" /> Listening
      </>
    )
  if (s.state === "transcribing") return <ShimmeringText text="Transcribing" {...SHIMMER} />
  if (s.state === "pasted") return <span className="text-moss">{s.last?.app ? `Pasted in ${s.last.app}` : "Pasted"}</span>
  return <span className="text-danger">Didn’t catch that</span>
}

function Footer({ s, compact = false }: { s: VoxSnapshot; compact?: boolean }) {
  const reduce = useReducedMotion()
  return (
    <motion.div layout="position" className="flex h-10 items-center border-t border-[#222428] bg-[#101113] px-2.5 text-[12.5px] text-muted">
      {/* One footer at a time: the old one leaves before the new one lands, so the two never overlap. Paste lands last. */}
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={s.state}
          initial={{ opacity: 0, y: reduce ? 0 : 4 }}
          animate={{ opacity: 1, y: 0, transition: { duration: 0.18, ease: SNAP, delay: s.state === "pasted" ? 0.12 : 0 } }}
          exit={{ opacity: 0, transition: { duration: 0.1 } }}
          className="flex min-w-0 flex-1 items-center gap-2"
        >
          {s.state === "listening" && (
            <>
              {!compact && <span className="ml-1.5 size-[7px] shrink-0 rounded-full bg-rec shadow-[0_0_8px_var(--rec)]" aria-label="Recording" />}
              <MicMenu />
              <span className="flex-1" />
              Stop <Kbd keys="Super V" />
              <span className="w-1" />
              Cancel <Kbd keys="Esc" />
            </>
          )}
          {s.state === "transcribing" && (
            <>
              <span className="ml-1.5 truncate">{compact ? "Cleaning up your words" : <ShimmeringText text="Transcribing on your GPU" {...SHIMMER} />}</span>
              <span className="flex-1" />
            </>
          )}
          {s.state === "pasted" && s.last && (
            <>
              <Check className="ml-1 size-3.5 shrink-0 text-moss" aria-hidden />
              <span className="whitespace-nowrap text-ink-2">{s.last.app ? `Pasted in ${s.last.app}` : "Pasted"}</span>
              <span className="truncate text-faint">· not sent · {wordCount(cleanText(s.last.segments))} words</span>
              <span className="flex-1" />
              Again <Kbd keys="Super ⇧ V" />
            </>
          )}
          {s.state === "error" && (
            <>
              <span className="ml-1 truncate text-faint">Audio kept for one retry</span>
              <span className="flex-1" />
              <button type="button" onClick={vox.toggle} className="rounded-md px-2 py-1 text-ink hover:bg-white/5">
                Retry
              </button>
              <button type="button" onClick={vox.dismiss} className="flex items-center gap-1.5 rounded-md px-1.5 py-1 hover:bg-white/5">
                Dismiss
              </button>
            </>
          )}
        </motion.div>
      </AnimatePresence>
    </motion.div>
  )
}

function MicMenu() {
  const s = useVox()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const close = (e: PointerEvent) => !ref.current?.contains(e.target as Node) && setOpen(false)
    addEventListener("pointerdown", close)
    return () => removeEventListener("pointerdown", close)
  }, [open])
  return (
    <div ref={ref} className="relative min-w-0">
      <button type="button" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} className="flex max-w-[120px] items-center gap-1 rounded-md px-1.5 py-1 hover:bg-white/5">
        <Mic className="size-3 shrink-0" aria-hidden />
        <span className="truncate">{vox.mic().name}</span>
        <ChevronDown className="size-3 shrink-0" aria-hidden />
      </button>
      {open && (
        <div role="menu" className="absolute bottom-[calc(100%+8px)] left-0 z-10 w-52 rounded-lg border border-[#2a2c31] bg-[#1b1c20] p-1 shadow-xl">
          {s.mics.map((m) => (
            <button
              key={m.id}
              role="menuitemradio"
              aria-checked={m.id === s.micId}
              type="button"
              onClick={() => {
                vox.setMic(m.id)
                setOpen(false)
              }}
              className="flex w-full items-center justify-between rounded-md px-2 py-1.5 text-left text-[13px] text-ink-2 hover:bg-white/5"
            >
              {m.name}
              {m.id === s.micId && <Check className="size-3.5 text-moss" aria-hidden />}
            </button>
          ))}
          <p className="px-2 pt-1 pb-1.5 text-[11.5px] text-faint">Switching restarts this recording. The destination stays the same.</p>
        </div>
      )}
    </div>
  )
}

/** Recording time, ticking twice a second; holds the recorded length once you stop. */
function Elapsed({ since, running, hidden = false }: { since: number; running: boolean; hidden?: boolean }) {
  const [shown, setShown] = useState(0)
  // Layout effect: a restarted timer must not paint the previous take's time for a frame.
  useLayoutEffect(() => {
    if (!running) return
    const tick = () => setShown((Date.now() - since) / 1000)
    tick()
    const id = setInterval(tick, 500)
    return () => clearInterval(id)
  }, [running, since])
  if (hidden) return null
  return <span className="w-9 shrink-0 text-right font-mono text-[12px] tabular-nums text-faint">{duration(shown)}</span>
}
