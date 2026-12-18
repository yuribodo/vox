/**
 * Vox's blob is a small pet: it gets sleepy when you haven't dictated for a while and falls asleep.
 * 0 = awake, up to ~0.8 = drowsy (lids drop, breathing slows), 1 = asleep (eyes shut, Zzz).
 */
export const DROWSY_AFTER_MIN = 3
export const ASLEEP_AFTER_MIN = 15

export function sleepiness(idleMs: number): number {
  const min = idleMs / 60000
  if (min < DROWSY_AFTER_MIN) return 0
  if (min >= ASLEEP_AFTER_MIN) return 1
  return ((min - DROWSY_AFTER_MIN) / (ASLEEP_AFTER_MIN - DROWSY_AFTER_MIN)) * 0.8
}

export function petStatus(sleep: number): string {
  if (sleep >= 1) return "Asleep"
  if (sleep > 0.4) return "Getting sleepy…"
  if (sleep > 0) return "A little drowsy"
  return "Awake"
}
