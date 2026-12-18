import { BOT_AVATAR_OVERSCAN, BotAvatar, type BotAvatarState, type BotAvatarType } from "bot-avatars"
import { useEffect, useRef, useState } from "react"
import { voiceMood, type VoiceMood } from "@/vox/mood"

// 8x8 Bayer matrix, normalised to (0,1). Dots appear and disappear in this order, so fades read as a dissolve.
const BAYER = (() => {
  const m = [0, 32, 8, 40, 2, 34, 10, 42, 48, 16, 56, 24, 50, 18, 58, 26, 12, 44, 4, 36, 14, 46, 6, 38, 60, 28, 52, 20, 62, 30, 54, 22, 3, 35, 11, 43, 1, 33, 9, 41, 51, 19, 59, 27, 49, 17, 57, 25, 15, 47, 7, 39, 13, 45, 5, 37, 63, 31, 55, 23, 61, 29, 53, 21]
  return m.map((v) => (v + 0.5) / 64)
})()

/** `text` follows the element's CSS colour, for use on the light theme. */
export type Tone = "ink" | "dim" | "moss" | "rec" | "ember" | "blush" | "text"
const TONES: Record<Exclude<Tone, "text">, string> = { ink: "#ededef", dim: "#6b7079", moss: "#86c9a0", rec: "#ff5a4f", ember: "#ff8a4c", blush: "#ff9cc8" }

type Field = (x: number, y: number, cols: number, rows: number, t: number) => number

/**
 * Runs a 1-bit ordered-dither renderer on a canvas: `field` returns 0..1 per cell, a dot is drawn where it beats the matrix.
 * `presence` (0..1) eases toward `visible` and multiplies every cell, which turns enters and exits into a Bayer dissolve.
 */
function useDither(
  ref: React.RefObject<HTMLCanvasElement | null>,
  field: React.RefObject<Field>,
  opts: { cell: number; dot: number; tone: Tone; visible: boolean; round?: boolean; grid?: boolean },
) {
  const o = useRef(opts)
  o.current = opts
  useEffect(() => {
    const canvas = ref.current
    const ctx = canvas?.getContext("2d")
    if (!canvas || !ctx) return
    const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches
    let presence = 0
    const toneColor = (t: Tone) => (t === "text" ? getComputedStyle(canvas).color : TONES[t])
    let color = toneColor(o.current.tone)
    // A tone change sweeps down the dots in Bayer order (a dithered wipe) instead of swapping in one frame.
    let from = color
    let wipe = 1
    let raf = 0
    let last = performance.now()
    const draw = (now: number) => {
      const dt = Math.min(64, now - last) / 1000
      last = now
      const { cell, dot, tone, visible, round, grid } = o.current
      presence += ((visible ? 1 : 0) - presence) * (reduce ? 1 : 1 - Math.exp(-dt * 9))
      const want = toneColor(tone)
      if (want !== color) {
        from = wipe < 1 ? from : color
        color = want
        wipe = 0
      }
      wipe = reduce ? 1 : Math.min(1, wipe + dt / 0.4)
      const dpr = devicePixelRatio || 1
      const w = canvas.clientWidth
      const h = canvas.clientHeight
      if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
        canvas.width = Math.round(w * dpr)
        canvas.height = Math.round(h * dpr)
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      ctx.clearRect(0, 0, w, h)
      const cols = Math.floor(w / cell)
      const rows = Math.floor(h / cell)
      const ox = (w - cols * cell) / 2
      const oy = (h - rows * cell) / 2
      const t = reduce ? 0 : now / 1000
      const f = field.current
      if (grid) {
        // The unlit LEDs: makes the face read as a display, not a drawing.
        ctx.fillStyle = color
        ctx.globalAlpha = 0.09 * presence
        ctx.beginPath()
        for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) ctx.roundRect(ox + x * cell + (cell - dot) / 2, oy + y * cell + (cell - dot) / 2, dot, dot, dot / 2)
        ctx.fill()
        ctx.globalAlpha = 1
      }
      const lit = new Path2D()
      const old = new Path2D()
      // Snapped to device pixels so every dot is the same crisp size at 1x and 2x.
      const snap = (v: number) => Math.round(v * dpr) / dpr
      const ds = Math.max(1 / dpr, snap(dot))
      for (let y = 0; y < rows; y++)
        for (let x = 0; x < cols; x++) {
          const b = BAYER[(x & 7) + (y & 7) * 8]
          const v = f(x, y, cols, rows, t) * presence
          if (v > b) {
            const p = (b + y / rows) / 2 < wipe ? lit : old
            const px = snap(ox + x * cell + (cell - dot) / 2)
            const py = snap(oy + y * cell + (cell - dot) / 2)
            if (round) p.roundRect(px, py, ds, ds, ds / 2)
            else p.rect(px, py, ds, ds)
          }
        }
      ctx.fillStyle = color
      ctx.fill(lit)
      if (wipe < 1) {
        ctx.fillStyle = from
        ctx.fill(old)
      }
      raf = requestAnimationFrame(draw)
    }
    raf = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(raf)
  }, [ref, field])
}

const clamp = (v: number) => (v < 0 ? 0 : v > 1 ? 1 : v)

type Common = { level: () => number; tone?: Tone; visible?: boolean; className?: string; style?: React.CSSProperties }

/**
 * Scrolling voice field: mirrored columns with soft dithered shoulders.
 * `frozen` keeps the last take on screen and runs a scan band across it while Whisper works.
 */
export function DitherWave({ level, frozen = false, tone = "ink", visible = true, cell = 3, className, style }: Common & { frozen?: boolean; cell?: number }) {
  const ref = useRef<HTMLCanvasElement>(null)
  const state = useRef({ samples: [] as number[], smooth: 0, last: 0, frozen })
  state.current.frozen = frozen
  const field = useRef<Field>(() => 0)
  field.current = (x, y, cols, rows, t) => {
    const s = state.current
    if (x === 0 && y === 0 && !s.frozen && t * 1000 - s.last > 40) {
      s.last = t * 1000
      const target = level()
      s.smooth += (target - s.smooth) * (target > s.smooth ? 0.6 : 0.14)
      s.samples.push(s.smooth)
      if (s.samples.length > cols) s.samples.splice(0, s.samples.length - cols)
    }
    const i = x - (cols - s.samples.length)
    const a = i < 0 ? 0 : s.samples[i]
    const cy = (rows - 1) / 2
    const d = Math.abs(y - cy) / (rows / 2)
    const amp = 0.06 + a * 0.94
    let v = clamp((amp - d) / 0.22 + 0.35) * (0.25 + 0.75 * (x / cols))
    if (s.frozen) {
      const band = Math.exp(-(((x / cols) - ((t * 0.55) % 1.3) + 0.15) ** 2) / 0.006)
      v = v * 0.32 + band * clamp(1 - d * 1.4) * 0.75
    }
    return v
  }
  useDither(ref, field, { cell, dot: cell - 1, tone, visible })
  return <canvas ref={ref} aria-hidden="true" className={className} style={style} />
}

/** A breathing dithered sphere; its radius and edge noise follow the voice. Thinking makes it orbit. */
export function DitherOrb({ level, mode, tone = "ink", visible = true, className, style }: Common & { mode: "listening" | "thinking" | "rest" }) {
  const ref = useRef<HTMLCanvasElement>(null)
  const s = useRef({ l: 0 })
  const m = useRef(mode)
  m.current = mode
  const field = useRef<Field>(() => 0)
  field.current = (x, y, cols, rows, t) => {
    if (x === 0 && y === 0) {
      const target = m.current === "listening" ? level() : m.current === "thinking" ? 0.35 : 0.12
      s.current.l += (target - s.current.l) * 0.25
    }
    const l = s.current.l
    const cx = (cols - 1) / 2
    const cy = (rows - 1) / 2
    let dx = (x - cx) / (cols / 2)
    let dy = (y - cy) / (rows / 2)
    if (m.current === "thinking") {
      dx -= Math.cos(t * 4) * 0.18
      dy -= Math.sin(t * 4) * 0.18
    }
    const r = Math.hypot(dx, dy)
    const wobble = 0.05 * Math.sin(Math.atan2(dy, dx) * 3 + t * 3) * (0.4 + l)
    const radius = 0.42 + l * 0.42 + wobble
    // Lit from the top left, like a sphere: dense highlight, sparse terminator.
    const light = clamp(1.05 - Math.hypot(dx + 0.3, dy + 0.35) * 0.9)
    return clamp((radius - r) / 0.18) * (0.35 + 0.65 * light)
  }
  useDither(ref, field, { cell: 2, dot: 1.5, tone, visible, round: true })
  return <canvas ref={ref} aria-hidden="true" className={className} style={style} />
}

const ZED = ["xxxx", "..x.", ".x..", "xxxx"]

/** Eye sprites (holes) that replace the library's eyes for some moods: [left, right]. */
const EYES: Partial<Record<VoiceMood | "happy" | "sleep", [string[], string[]]>> = {
  happy: [[".xxx.", "xx.xx", "x...x"], [".xxx.", "xx.xx", "x...x"]],
  sleep: [["x...x", ".xxx."], ["x...x", ".xxx."]],
  praise: [[".x.x.", "xxxxx", ".xxx.", "..x.."], [".x.x.", "xxxxx", ".xxx.", "..x.."]],
  shout: [["xx...", ".xxx.", "xx..."], ["...xx", ".xxx.", "...xx"]],
}

/**
 * The libraries.dev bot (bot-avatars, MIT), re-rendered as 1-bit dots, and it is the level meter too:
 * its outline swells with your voice and a slow wave travels around it, each syllable pops it on a spring,
 * and after a second of silence it settles back to breathing. The face never moves, so it stays readable.
 * `burst` changing sends one echo of the outline out (the paste). `thinking` (Whisper at work) gathers the body in,
 * chews with a slow wobble, sweeps the eyes as if reading, and orbits three dots. The source canvas stays in the DOM,
 * invisible, because the library pauses itself when offscreen.
 */
export function DitherBot({
  level,
  type = "blob",
  state = "default",
  tone = "ink",
  visible = true,
  size = 64,
  cell = 3,
  reactive = true,
  burst = 0,
  words = null,
  sleep = 0,
  feel = null,
  thinking = false,
  className,
}: Common & {
  type?: BotAvatarType
  state?: BotAvatarState
  size?: number
  cell?: number
  reactive?: boolean
  burst?: number
  /** What the live words sound like (from wordsMood); loudness adds shouting and whispering. */
  words?: "angry" | "praise" | null
  /** 0 awake, up to 0.8 drowsy (lids drop), 1 asleep (eyes shut, slow breath, Zzz). Dropping back to 0 startles it awake. */
  sleep?: number
  /** Being touched: `happy` while the pointer rests on it, `love` for a click. */
  feel?: "happy" | "love" | null
  thinking?: boolean
}) {
  // The mood only reaches React when it changes (tone, headphones); everything per frame stays in the ref.
  const [mood, setMood] = useState<VoiceMood>("neutral")
  const wordsRef = useRef(words)
  wordsRef.current = words
  const life = useRef({ sleep, feel, thinking })
  life.current = { sleep, feel, thinking }
  const src = useRef<HTMLCanvasElement>(null)
  const ref = useRef<HTMLCanvasElement>(null)
  // Room for the swell and the echo: 4 cells, which is the gap to the text and the card's padding, so nothing spills.
  const pad = reactive ? 4 * cell : 0
  const outer = size + pad * 2
  const s = useRef({
    data: null as Uint8ClampedArray | null,
    bw: 0,
    now: 0,
    l: 0,
    slow: 0,
    awake: 0,
    voiced: -9,
    step: 0,
    prev: 0,
    emitted: -9,
    pop: 0,
    vel: 0,
    echo: -9,
    burst,
    mood: "neutral" as VoiceMood,
    candidate: "neutral" as VoiceMood,
    candidateAt: 0,
    moodAt: 0,
    m: 0,
    eyes: { top: 0, l: 0, r: 0, ly: 0, ry: 0, ok: false },
    sleep: 0,
    think: 0,
    feel: null as "happy" | "love" | null,
    zeds: [] as number[],
    zedAt: 0,
    sample: document.createElement("canvas"),
  })
  // Reduced motion: no wave, pop or echo; the body steps between three sizes.
  const reduce = useRef(matchMedia("(prefers-reduced-motion: reduce)").matches)

  const field = useRef<Field>(() => 0)
  field.current = (x, y) => {
    const st = s.current
    const pc = pad / cell
    const bc = Math.round(size / cell)
    if (x === 0 && y === 0) {
      // Own clock: the renderer passes t = 0 under reduced motion, but the meter still has to follow the voice.
      const t = performance.now() / 1000
      const dt = Math.min(0.064, t - (st.now || t))
      st.now = t
      const target = level()
      st.l += (target - st.l) * (1 - Math.exp(-dt / (target > st.l ? 0.03 : 0.16)))
      st.slow += (target - st.slow) * (1 - Math.exp(-dt / 0.4))
      if (target > 0.14) st.voiced = t
      const talking = t - st.voiced < 1 ? 1 : 0
      st.awake += (talking - st.awake) * (1 - Math.exp(-dt / (talking ? 0.1 : 0.5)))
      if (st.step < 2 && st.slow > [0.18, 0.4][st.step]) st.step++
      else if (st.step > 0 && st.slow < [0.12, 0.32][st.step - 1]) st.step--
      // A syllable: a rising edge above speaking level kicks a spring (ω 26 rad/s, ζ 0.35: one soft overshoot).
      if (st.l > 0.3 && st.l - st.prev > 0.6 * dt && t - st.emitted > 0.18) {
        st.vel += 9 * Math.min(1, st.l)
        st.emitted = t
      }
      st.prev = st.l
      st.vel += (-26 * 26 * st.pop - 2 * 0.35 * 26 * st.vel) * dt
      st.pop += st.vel * dt
      if (st.burst !== burst) {
        // The paste: a satisfied pop out of the gathered-in thinking shape, and an echo.
        if (burst) {
          st.echo = t
          st.vel += 8
        }
        st.burst = burst
      }
      // Mood: a new reading must last 0.5 s to take over, and a mood holds at least 1.2 s, so it never flickers.
      // Thinking clears it at once, so the reading face is never a dim whisper or a scowl.
      const thinking = life.current.thinking ? 1 : 0
      const next = reactive && !thinking ? voiceMood(wordsRef.current, st.slow, st.awake > 0.5) : "neutral"
      if (next !== st.candidate) {
        st.candidate = next
        st.candidateAt = t
      }
      if (st.candidate !== st.mood && (thinking || (t - st.candidateAt > 0.5 && t - st.moodAt > 1.2))) {
        st.mood = st.candidate
        st.moodAt = t
        st.m = 0
        setMood(st.mood)
      }
      st.m += (1 - st.m) * (1 - Math.exp(-dt / 0.25))
      st.think = reduce.current ? thinking : st.think + (thinking - st.think) * (1 - Math.exp(-dt / 0.3))
      // Sleep eases in slowly and snaps out: waking from a nap is a startle (a big pop and an echo).
      const want = life.current.sleep
      if (want === 0 && st.sleep > 0.5) {
        st.vel += 14
        st.echo = t
        st.zeds = []
      }
      st.sleep += (want - st.sleep) * (1 - Math.exp(-dt / (want < st.sleep ? 0.08 : 1.2)))
      if (life.current.feel !== st.feel) {
        if (life.current.feel === "love") st.vel += 10
        st.feel = life.current.feel
      }
      if (st.sleep > 0.98 && !reduce.current && t - st.zedAt > 1.4) {
        st.zedAt = t
        st.zeds.push(t)
      }
      st.zeds = st.zeds.filter((z) => t - z < 2.4)
      if (!reduce.current) {
        // Shouting sends a shockwave out every 0.45 s.
        if (st.mood === "shout" && t - st.echo > 0.45) st.echo = t
      }
      const img = src.current
      const sctx = st.sample.getContext("2d", { willReadFrequently: true })
      if (img && sctx && img.width) {
        st.sample.width = bc
        st.sample.height = bc
        sctx.clearRect(0, 0, bc, bc)
        // Mipmapped downscale: the eyes survive as area averages instead of aliasing in and out.
        sctx.imageSmoothingQuality = "high"
        // The library draws into an overscanned canvas (room for hops); crop back to the body box.
        const sw = img.width / BOT_AVATAR_OVERSCAN
        const sh = img.height / BOT_AVATAR_OVERSCAN
        sctx.drawImage(img, (img.width - sw) / 2, (img.height - sh) / 2, sw, sh, 0, 0, bc, bc)
        st.data = sctx.getImageData(0, 0, bc, bc).data
        st.bw = bc
        // Where the eyes are this frame, for the angry brows.
        let top = bc
        let l = 0
        let ln = 0
        let rr = 0
        let rn = 0
        let ly = 0
        let ry = 0
        for (let v = 0; v < bc; v++)
          for (let u = 0; u < bc; u++) {
            const j = (v * bc + u) * 4
            if (st.data[j + 3] > 128 && st.data[j + 1] - st.data[j] > 18) {
              top = Math.min(top, v)
              if (u < bc / 2) (l += u, ly += v, ln++)
              else (rr += u, ry += v, rn++)
            }
          }
        st.eyes = { top, l: ln ? l / ln : bc * 0.35, r: rn ? rr / rn : bc * 0.65, ly: ln ? ly / ln : bc * 0.5, ry: rn ? ry / rn : bc * 0.5, ok: ln > 0 && rn > 0 }
      }
    }
    const d = st.data
    if (!d) return 0
    const t = st.now
    const cx = (bc - 1) / 2
    const cy = bc * 0.55
    const asleep = st.sleep > 0.98
    const mood: VoiceMood = reduce.current || asleep ? "neutral" : st.feel === "love" ? "praise" : st.mood
    const m = st.feel === "love" ? 1 : st.m
    const look = asleep ? "sleep" : st.feel === "happy" ? "happy" : mood
    // Asleep it sinks a cell and breathes slow and deep.
    const sink = reduce.current ? 0 : Math.round(st.sleep * 1.2)
    // Shake (shout hard, angry a low rumble) and a happy bounce for praise, all in cells.
    const jolt = mood === "shout" ? 0.9 * st.slow : mood === "angry" ? 0.45 : 0
    const sh = Math.floor(t * 30)
    const jx = jolt ? Math.round(Math.sin(sh * 12.9898) * 43758.5453 % 1) * jolt * m : 0
    const jy = jolt ? Math.round(Math.sin(sh * 78.233) * 12543.123 % 1) * jolt * m : 0
    const hop = mood === "praise" ? -Math.abs(Math.sin(t * 6)) * 1.4 * m : 0
    const dx = x - pc - cx - jx
    const dy = y - pc - cy - jy - hop - sink
    const r = Math.hypot(dx, dy)
    const R = bc * 0.45
    const th = st.think
    // Reading what you said: eyes drop a cell and sweep left to right along a line, then return. Static under reduced motion.
    const read = reduce.current ? 0.9 : (t * 0.75) % 1
    const gazeX = th > 0.5 ? Math.round((read - 0.5) * 2.9) : 0
    const gazeY = th > 0.5 ? 1 : 0
    const alpha = (k: number) => {
      const sx = Math.round(cx + dx * k)
      const sy = Math.round(cy + dy * k)
      return sx >= 0 && sy >= 0 && sx < st.bw && sy < st.bw ? d[(sy * st.bw + sx) * 4 + 3] : 0
    }
    // Inverse warp, edge only: cells past 50% of the radius sample nearer the centre, so the outline grows by `push` cells.
    let push = 0
    if (reactive && reduce.current) push = st.step * 0.9 - th * 0.9
    else if (reactive) {
      const a = Math.atan2(dy, dx)
      const swell = (st.l * st.awake + st.pop) * 2.8 * (0.6 + 0.4 * Math.sin(a * 2 - t * 5.5))
      push = swell + Math.sin(t * 2.1) * 0.35 * (1 - st.awake)
      // Thinking: gathered in by a cell, chewing (a slow in-out) with a lump rolling around the outline.
      if (th > 0) push = push * (1 - th) + th * (-0.9 + 0.35 * Math.sin(t * 4.2) + 0.35 * Math.sin(a * 2 - t * 2.4))
      if (mood === "shout") push *= 1 + 0.6 * m
      // Angry: the outline bristles into spikes; whisper: the body draws in.
      if (mood === "angry") push += Math.max(0, Math.sin(a * 9 + t * 14)) * 1.3 * m
      if (mood === "praise") push = push * (1 - 0.5 * m) + 0.6 * m
      if (mood === "whisper") push -= 0.9 * m
      if (st.sleep > 0) push = push * (1 - st.sleep) + (Math.sin(t * 1.3) * 0.7 - 0.3) * st.sleep
    }
    const k = r > 0.01 ? Math.max(0, r - push * clamp((r / R - 0.5) / 0.4)) / r : 1
    const sx = Math.round(cx + dx * k)
    const sy = Math.round(cy + dy * k)
    if (sx >= 0 && sy >= 0 && sx < st.bw && sy < st.bw) {
      const i = (sy * st.bw + sx) * 4
      if (d[i + 3] > 128) {
        // The face is drawn in pure green ink, so (g - r) is a face mask on the warm grey body.
        const face = (u: number, v: number) => (u < 0 || v < 0 || u >= st.bw || v >= st.bw ? 0 : d[(v * st.bw + u) * 4 + 1] - d[(v * st.bw + u) * 4])
        const al = (u: number, v: number) => (u < 0 || v < 0 || u >= st.bw || v >= st.bw ? 0 : d[(v * st.bw + u) * 4 + 3])
        // Mood eyes: hearts when praised, > < when shouted at, half-closed when whispering.
        const sprite = EYES[look]
        const hole = (u: number, v: number) => {
          if (sprite && st.eyes.ok && (look !== mood || m > 0.3)) {
            for (const [side, ex, ey] of [[0, st.eyes.l, st.eyes.ly], [1, st.eyes.r, st.eyes.ry]] as const) {
              const rows = sprite[side]
              const a = u - Math.round(ex - 2)
              const b = v - Math.round(ey - (rows.length - 1) / 2)
              if (b >= 0 && b < rows.length && rows[b][a] === "x") return true
            }
            return false
          }
          if (face(u, v) <= 18) return false
          // Lids: half shut when whispering, drooping as it gets sleepy.
          const lid = Math.max(mood === "whisper" && m > 0.3 ? 0.5 : 0, st.sleep * 0.85, th * 0.35)
          if (!lid || !st.eyes.ok) return true
          const ey = u < bc / 2 ? st.eyes.ly : st.eyes.ry
          const h = Math.max(1, ey - st.eyes.top)
          return v >= ey - h + lid * 2 * h
        }
        const eyeHole = (u: number, v: number) => hole(u - gazeX, v - gazeY)
        // Eyes are hard holes, framed by one ring of solid dots so dither never eats them.
        if (eyeHole(sx, sy)) return 0
        // Angry brows: two holes slanting down toward the nose, just above the eyes.
        if (mood === "angry" && st.eyes.ok && m > 0.3) {
          const by = st.eyes.top - 1.4
          for (const [ex, dir] of [[st.eyes.l, 1], [st.eyes.r, -1]] as const) {
            const u = (sx - ex) * dir
            if (u > -2.2 && u < 1.8 && Math.abs(sy - (by + u * 0.5)) < 0.75) return 0
          }
        }
        if (eyeHole(sx - 1, sy) || eyeHole(sx + 1, sy) || eyeHole(sx, sy - 1) || eyeHole(sx, sy + 1)) return 1
        // A solid one-dot outline keeps the silhouette crisp where the shadow side thins out.
        if (al(sx - 1, sy) < 128 || al(sx + 1, sy) < 128 || al(sx, sy - 1) < 128 || al(sx, sy + 1) < 128) return 1
        // Shading becomes dot density: lit side near solid, shadow side never below ~half, so the form stays one mass.
        const lum = (0.3 * d[i] + 0.59 * d[i + 1] + 0.11 * d[i + 2]) / 255
        const v = 0.45 + 0.55 * clamp((lum - 0.18) * 1.7) ** 1.4
        // Whispering thins the body out: it gets quieter, like you.
        return mood === "whisper" ? v * (1 - 0.3 * m) : v
      }
    }
    // Thinking: three dots orbit just outside the body, like a loader that circles the blob.
    if (th > 0.02 && reactive)
      for (let i = 0; i < 3; i++) {
        const ang = (reduce.current ? -0.6 : t * 2.6) - i * 0.5
        if (x - pc === Math.round(cx + Math.cos(ang) * (R + 1.8)) && y - pc === Math.round(cy + Math.sin(ang) * (R + 1.8))) return th
      }
    // Zzz: small pixel Zs drifting up and to the right while it sleeps.
    for (const z of st.zeds) {
      const age = (t - z) / 2.4
      const u = x - Math.round(pc + bc * 0.72 + age * 3)
      const v = y - Math.round(pc + bc * 0.3 - age * (bc * 0.45 + pc))
      if (u >= 0 && u < 4 && v >= 0 && v < 4 && ZED[v][u] === "x") return Math.sin(age * Math.PI) ** 0.6
    }
    // The paste echo: the silhouette grown by 1 to 3.5 cells, drawn as a 2-cell band, fading over 0.7 s.
    const age = (t - st.echo) / 0.7
    if (age < 0 || age >= 1 || reduce.current || x - pc > bc + 1) return 0
    const off = 1 + age * 2.5
    return r > 0.01 && alpha((r - off) / r) > 90 && alpha((r - off + 2) / r) <= 90 ? (1 - age) ** 1.2 : 0
  }
  const moodTone: Partial<Record<VoiceMood, Tone>> = { angry: "ember", praise: "blush", whisper: "dim" }
  const shown: VoiceMood = feel === "love" ? "praise" : mood
  const asleep = sleep >= 1
  // State tones (pasted, error) win; otherwise the mood colours the body, and the lights go low while it sleeps.
  const plain = tone === "ink" || tone === "text"
  useDither(ref, field, { cell, dot: cell - 0.8, tone: plain ? (asleep ? "dim" : (moodTone[shown] ?? tone)) : tone, visible })
  return (
    <span className={className} style={{ position: "relative", display: "inline-block", width: size, height: size }}>
      <BotAvatar
        ref={src}
        type={type}
        state={state}
        size={size}
        shading="smooth"
        color="#9c9c9c"
        ink="#00ff00"
        // Our deformation is the motion; the library keeps only small glances, and faces front when a mood draws on the face.
        turn={0.35}
        jumpEvery={0}
        interactive={false}
        pose={shown !== "neutral" || feel || sleep > 0 || thinking ? { yaw: 0, pitch: 0, roll: 0 } : undefined}
        highlight={1.6}
        shadow={0.9}
        theme="dark"
        aria-hidden="true"
        style={{ position: "absolute", inset: 0, opacity: 0, pointerEvents: "none" }}
      />
      <canvas ref={ref} aria-hidden="true" style={{ position: "absolute", left: -pad, top: -pad, width: outer, height: outer, pointerEvents: "none" }} />
    </span>
  )
}

export type Mood = "listening" | "thinking" | "happy" | "sad"

const blob = (x: number, y: number, cx: number, cy: number, rx: number, ry: number) =>
  rx <= 0 || ry <= 0 ? 0 : clamp((1 - Math.hypot((x - cx) / rx, (y - cy) / ry)) * Math.min(rx, ry) * 1.6 + 0.5)
const line = (x: number, y: number, ax: number, ay: number, bx: number, by: number, w: number) => {
  const dx = bx - ax
  const dy = by - ay
  const k = clamp(((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy))
  return clamp((w - Math.hypot(x - ax - k * dx, y - ay - k * dy)) * 1.6 + 0.5)
}
const arc = (x: number, y: number, cx: number, cy: number, r: number, w: number, up: boolean) =>
  (up ? y < cy : y > cy) ? clamp((w - Math.abs(Math.hypot(x - cx, y - cy) - r)) * 1.6 + 0.5) : 0

/**
 * Vox's own face, drawn as an LED matrix: eyes widen and the mouth moves with your voice,
 * a three-dot loader while Whisper thinks, ^ ^ and a smile when pasted, X eyes when it failed.
 */
export function DitherFace({ level, mood, tone = "ink", visible = true, size = 60, className }: Common & { mood: Mood; size?: number }) {
  const ref = useRef<HTMLCanvasElement>(null)
  const st = useRef({ l: 0, blinkAt: 2.5 })
  const m = useRef(mood)
  m.current = mood
  const field = useRef<Field>(() => 0)
  field.current = (x, y, cols, rows, t) => {
    const s = st.current
    if (x === 0 && y === 0) s.l += ((m.current === "listening" ? level() : 0) - s.l) * 0.35
    const l = s.l
    const cx = (cols - 1) / 2
    const ey = rows * 0.4
    const gap = cols * 0.2
    const look = m.current === "thinking" ? 0.9 : Math.sin(t * 0.45) * 0.5
    let v = 0
    if (m.current === "listening" || m.current === "thinking") {
      if (t > s.blinkAt + 0.14) s.blinkAt = t + 2.5 + ((t * 7.3) % 2.5)
      const blink = t > s.blinkAt ? 0.25 : 1
      const eh = (1.7 + l * 1.3) * blink
      const lift = m.current === "thinking" ? -0.7 : 0
      v = Math.max(blob(x, y, cx - gap + look, ey + lift, 1.4, eh), blob(x, y, cx + gap + look, ey + lift, 1.4, eh))
      if (m.current === "listening") v = Math.max(v, blob(x, y, cx, rows * 0.74, 1.6 + l * 1.8, 0.55 + l * 1.9))
      else for (let i = -1; i <= 1; i++) v = Math.max(v, blob(x, y, cx + i * 2.3, rows * 0.74 - Math.max(0, Math.sin(t * 6 - i * 0.9)) * 1.1, 0.85, 0.85))
    } else if (m.current === "happy") {
      v = Math.max(arc(x, y, cx - gap, ey + 0.9, 1.6, 0.6, true), arc(x, y, cx + gap, ey + 0.9, 1.6, 0.6, true), arc(x, y, cx, rows * 0.56, 3, 0.6, false))
    } else {
      const e = 1.3
      for (const ex of [cx - gap, cx + gap]) v = Math.max(v, line(x, y, ex - e, ey - e, ex + e, ey + e, 0.55), line(x, y, ex - e, ey + e, ex + e, ey - e, 0.55))
      v = Math.max(v, line(x, y, cx - 2.2, rows * 0.76, cx + 2.2, rows * 0.76, 0.5))
    }
    return v
  }
  useDither(ref, field, { cell: size / 15, dot: (size / 15) * 0.72, tone, visible, round: true, grid: true })
  return <canvas ref={ref} aria-hidden="true" className={className} style={{ width: size, height: size }} />
}
