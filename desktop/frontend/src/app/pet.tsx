import { useEffect, useRef, useState } from "react"
import { DitherBot } from "@/components/dither"
import { petStatus, sleepiness } from "@/vox/pet"
import { useVox, vox } from "@/vox/use-vox"

// Demo: ?nap makes a minute pass in a second, so the nap shows up in 3 s (drowsy) and 15 s (asleep).
const NAP = new URLSearchParams(location.search).has("nap") ? 60 : 1

/** Vox's blob as a small companion: it listens with you, gets sleepy when you don't dictate, and likes a pat. */
export function Pet({ size = 60 }: { size?: number }) {
  const s = useVox()
  const busy = s.state === "listening" || s.state === "transcribing"
  const [now, setNow] = useState(Date.now)
  const [woke, setWoke] = useState(0)
  const [feel, setFeel] = useState<"happy" | "love" | null>(null)
  const loveTimer = useRef(0)
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => {
      clearInterval(id)
      clearTimeout(loveTimer.current)
    }
  }, [])
  const sleep = busy ? 0 : sleepiness((now - Math.max(s.startedAt, woke)) * NAP)

  const pat = () => {
    // A tap on a sleeping blob wakes it; on an awake one it is a bit of love.
    if (sleep > 0) setWoke(Date.now())
    else {
      setFeel("love")
      clearTimeout(loveTimer.current)
      loveTimer.current = window.setTimeout(() => setFeel("happy"), 1600)
    }
  }

  return (
    <div className="flex items-center gap-3">
      <button
        type="button"
        onClick={pat}
        onPointerEnter={() => setFeel((f) => f ?? "happy")}
        onPointerLeave={() => setFeel(null)}
        aria-label={sleep >= 1 ? "Wake Vox" : "Pet Vox"}
        className="-m-1 shrink-0 rounded-md p-1 text-ink"
      >
        <DitherBot
          level={vox.level}
          type="blob"
          tone="text"
          size={size}
          sleep={sleep}
          feel={busy || sleep > 0 ? null : feel}
          burst={s.state === "pasted" ? s.startedAt : 0}
          thinking={s.state === "transcribing"}
        />
      </button>
      <p className="text-[12.5px] leading-snug text-muted" aria-live="polite">
        {s.state === "listening" ? "Listening…" : s.state === "transcribing" ? "Writing it down…" : petStatus(sleep)}
      </p>
    </div>
  )
}
