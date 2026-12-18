import { cn } from "@/lib/utils"

/** A keycap. Shortcuts are shown in the UI itself, never only in docs. */
export function Kbd({ keys, className }: { keys: string; className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-0.5", className)}>
      {keys.split(" ").map((key) => (
        <kbd
          key={key}
          className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-[4px] border border-b-2 border-[var(--kbd-line)] bg-[var(--kbd-bg)] px-1 font-mono text-[10.5px] leading-none font-medium text-ink-2"
        >
          {key}
        </kbd>
      ))}
    </span>
  )
}
