import { botAvatarTypes } from "bot-avatars"
import { StrictMode, useEffect, useRef, useState } from "react"
import { createRoot } from "react-dom/client"
import "@/index.css"
import { DitherBot, DitherFace } from "@/components/dither"
import { useVox, vox } from "@/vox/use-vox"
import { Overlay, VARIANTS, type Variant } from "./overlay"

// In Wails the overlay window is transparent and shows only <Overlay/>.
// overlay.html?demo adds a fake desktop with every variant and state controls; ?bots shows every avatar shape dithered.
const params = new URLSearchParams(location.search)
const only = params.get("v") as Variant | null

function useDemoKeys() {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "v" || e.key === "V") vox.toggle()
      if (e.key === "e" || e.key === "E") vox.fail()
      if (e.key === "Escape") (vox.get().state === "error" ? vox.dismiss : vox.cancel)()
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [])
}

const btn = "rounded-md border border-black/15 px-3 py-1.5 dark:border-white/15"

function Demo() {
  const s = useVox()
  const [backdrop, setBackdrop] = useState<"light" | "dark">("dark")
  useDemoKeys()
  useEffect(() => {
    if (vox.get().state === "idle") vox.toggle()
  }, [])
  const light = backdrop === "light"
  const shown = only ? VARIANTS.filter((v) => v.id === only) : VARIANTS
  return (
    <div data-theme={backdrop} className="relative flex min-h-full flex-col bg-[#d9d6ce] font-sans dark:bg-[#1c1d21]">
      <div className="flex flex-wrap items-center gap-2 border-b border-black/10 bg-white/60 px-4 py-2.5 text-[13px] text-[#333] backdrop-blur dark:border-white/10 dark:bg-black/40 dark:text-[#ccc]">
        <b className="mr-2 font-semibold">Overlay versions</b>
        <button type="button" className="rounded-md bg-[#1c1c19] px-3 py-1.5 text-white dark:bg-white dark:text-black" onClick={vox.toggle}>
          {s.state === "listening" ? "Stop" : "Start"} · V
        </button>
        <button type="button" className={btn} onClick={() => vox.fail()}>
          Error · E
        </button>
        <button type="button" className={btn} onClick={vox.cancel}>
          Cancel · Esc
        </button>
        <button type="button" className={btn} onClick={() => setBackdrop(light ? "dark" : "light")}>
          {light ? "Dark" : "Light"} app behind
        </button>
        <span className="ml-2 opacity-60">Say it:</span>
        {(["neutral", "shout", "whisper", "angry", "praise"] as const).map((k) => (
          <button key={k} type="button" className={btn} onClick={() => vox.say(k)}>
            {k}
          </button>
        ))}
        <a className={btn} href="?bots">
          All avatar shapes
        </a>
        <span className="ml-auto font-mono text-[12px] opacity-60">state: {s.state}</span>
      </div>
      <div className="grid flex-1 gap-x-8 gap-y-10 px-8 py-10 [grid-template-columns:repeat(auto-fit,minmax(460px,1fr))]">
        {shown.map((v) => (
          <section key={v.id} className="flex min-h-[260px] flex-col">
            <h2 className="text-[13px] font-semibold text-[#222] dark:text-[#e6e6e6]">{v.name}</h2>
            <p className="text-[12.5px] text-[#555] dark:text-[#9a9a9a]">{v.note}</p>
            <div className="flex flex-1 items-end justify-center pt-6">
              <Overlay variant={v.id} />
            </div>
          </section>
        ))}
      </div>
      {s.state === "idle" && <p className="pb-6 text-center text-[13px] text-[#555] dark:text-[#999]">Hidden while idle. Press V.</p>}
    </div>
  )
}

/** Every bot-avatars shape through the dither, all listening to the same voice, to pick a mascot. */
function Bots() {
  useDemoKeys()
  useEffect(() => {
    if (vox.get().state === "idle") vox.toggle()
  }, [])
  return (
    <div data-theme="dark" className="min-h-full bg-[#0f1012] p-8 font-sans text-[#ededef]">
      <h1 className="text-[15px] font-semibold">Avatar shapes · dithered</h1>
      <p className="mt-1 text-[12.5px] text-[#8a8f98]">bot-avatars (libraries.dev, MIT) rendered as 1-bit dots, driven by the simulated voice. Press V to stop or start.</p>
      <h2 className="mt-8 text-[13px] font-semibold">Vox face · our own, one per state</h2>
      <div className="mt-4 flex flex-wrap gap-6">
        {(["listening", "thinking", "happy", "sad"] as const).map((mood) => (
          <figure key={mood} className="flex w-[140px] flex-col items-center gap-2 rounded-xl border border-[#222428] bg-[#141518] py-5">
            <DitherFace level={vox.level} mood={mood} tone={mood === "happy" ? "moss" : mood === "sad" ? "rec" : "ink"} size={90} />
            <figcaption className="font-mono text-[11.5px] text-[#8a8f98]">{mood}</figcaption>
          </figure>
        ))}
      </div>
      <h2 className="mt-10 text-[13px] font-semibold">bot-avatars · 18 shapes</h2>
      <div className="mt-4 grid grid-cols-[repeat(auto-fill,minmax(120px,1fr))] gap-6">
        {botAvatarTypes.map((type) => (
          <figure key={type} className="flex flex-col items-center gap-2 rounded-xl border border-[#222428] bg-[#141518] py-5">
            <DitherBot level={vox.level} type={type} size={96} />
            <figcaption className="font-mono text-[11.5px] text-[#8a8f98]">{type}</figcaption>
          </figure>
        ))}
      </div>
    </div>
  )
}

function Bare() {
  useDemoKeys()
  const ref = useRef<HTMLDivElement>(null)
  // The window follows the card's height (overlay.go fit): WebKitGTK leaves whatever the card stops covering on screen.
  useEffect(() => {
    const card = ref.current!
    const fit = new ResizeObserver(() => card.offsetHeight > 0 && vox.fitOverlay(card.offsetHeight))
    fit.observe(card)
    return () => fit.disconnect()
  }, [])
  return (
    <div className="flex min-h-full items-end justify-center">
      <div ref={ref}>
        <Overlay variant={only ?? "bot"} />
      </div>
    </div>
  )
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>{params.has("bots") ? <Bots /> : params.has("demo") ? <Demo /> : <Bare />}</StrictMode>,
)
