import { AnimatePresence, motion } from "motion/react"
import { useEffect, useState } from "react"

type Undo = () => void
type Toast = { id: number; text: string; undo?: Undo }
let push: (text: string, undo?: Undo) => void = () => {}

/** Confirmation, Sonner-style: enters from below, leaves after 2.4s (5s when it offers Undo). */
export function toast(text: string, undo?: Undo) {
  push(text, undo)
}

export function Toaster() {
  const [items, setItems] = useState<Toast[]>([])
  useEffect(() => {
    push = (text, undo) => {
      const id = Date.now() + Math.random()
      setItems((x) => [...x.filter((t) => t.text !== text || t.undo).slice(-2), { id, text, undo }])
      setTimeout(() => setItems((x) => x.filter((t) => t.id !== id)), undo ? 5000 : 2400)
    }
  }, [])
  return (
    <div className="pointer-events-none fixed right-4 bottom-4 z-50 flex flex-col items-end gap-2 [&>*]:pointer-events-auto" role="status" aria-live="polite">
      <AnimatePresence initial={false}>
        {items.map((t) => (
          <motion.div
            key={t.id}
            layout
            initial={{ opacity: 0, y: 12 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, transition: { duration: 0.12 } }}
            transition={{ duration: 0.2, ease: [0.23, 1, 0.32, 1] }}
            className="rounded-lg border border-line bg-raised px-3.5 py-2 text-[13px] text-ink shadow-[0_8px_24px_-8px_rgb(0_0_0/0.25)]"
          >
            {t.text}
            {t.undo && (
              <button
                type="button"
                onClick={() => {
                  t.undo!()
                  setItems((x) => x.filter((i) => i.id !== t.id))
                }}
                className="-my-1 ml-3 rounded px-1.5 py-1 font-medium text-moss hover:bg-moss-soft"
              >
                Undo
              </button>
            )}
          </motion.div>
        ))}
      </AnimatePresence>
    </div>
  )
}
