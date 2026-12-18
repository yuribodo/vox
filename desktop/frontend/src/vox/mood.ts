/**
 * How you are speaking, from what Vox already has: the words of the live transcript and the mic level.
 * Words decide anger and praise; loudness decides shouting and whispering. All local, no model.
 * shortcut: a keyword lexicon (en + pt) on the last few words; upgrade to a local speech-emotion model
 * (prosody: pitch, energy contour) in the daemon if the lexicon misreads too often.
 */
export type VoiceMood = "neutral" | "shout" | "whisper" | "angry" | "praise"

const fold = (s: string) => s.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "")

const ANGRY = [
  "damn", "dammit", "shit", "fuck", "fucking", "wtf", "hate", "stupid", "useless", "annoying", "terrible", "awful", "ridiculous", "broken again",
  "merda", "porra", "droga", "caralho", "raiva", "odeio", "que saco", "saco", "inferno", "idiota", "lixo", "bosta", "pqp", "palhacada", "ridiculo",
].map(fold)

const PRAISE = [
  "thanks", "thank you", "amazing", "awesome", "great job", "great work", "love it", "love this", "beautiful", "perfect", "nailed it", "brilliant", "well done", "fantastic",
  "obrigado", "obrigada", "valeu", "incrivel", "perfeito", "perfeita", "lindo", "linda", "maravilha", "maravilhoso", "parabens", "excelente", "adorei", "amei", "mandou bem", "muito bom", "sensacional",
].map(fold)

/** Hits in the last `window` words, matched on whole words (and phrases), accent-insensitive. */
function hits(words: string[], lexicon: string[]): number {
  const text = ` ${words.join(" ")} `
  return lexicon.reduce((n, w) => n + (text.includes(` ${w} `) ? 1 : 0), 0)
}

export function wordsMood(text: string, window = 10): "angry" | "praise" | null {
  const words = fold(text).replace(/[^\p{L}\p{N}\s]/gu, " ").split(/\s+/).filter(Boolean).slice(-window)
  const angry = hits(words, ANGRY)
  const praise = hits(words, PRAISE)
  if (angry > praise) return "angry"
  if (praise > angry) return "praise"
  return null
}

/** Words win over volume: an angry shout is angry, a loud "thank you!" is praise. */
export function voiceMood(words: "angry" | "praise" | null, loudness: number, speaking: boolean): VoiceMood {
  if (words) return words
  // The level is on a decibel scale (bridge loudness): speech ~0.5, a whisper under ~0.28, a shout over ~0.82.
  if (loudness > 0.82) return "shout"
  if (speaking && loudness < 0.28) return "whisper"
  return "neutral"
}
