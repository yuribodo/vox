import type { ReactNode } from "react"

/** A single readable column: title, one sentence of why, then content. */
export function Page({ title, lede, action, children }: { title: string; lede?: string; action?: ReactNode; children: ReactNode }) {
  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-[760px] px-8 pt-10 pb-16">
        <div className="flex items-start gap-4">
          <div className="min-w-0 flex-1">
            <h1 className="text-[28px] leading-tight font-semibold">{title}</h1>
            {lede && <p className="mt-2 max-w-[60ch] text-[14px] text-ink-2">{lede}</p>}
          </div>
          {action}
        </div>
        <div className="mt-7">{children}</div>
      </div>
    </div>
  )
}

export function Section({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <section className="mb-10">
      <h2 className="text-[13px] font-medium text-muted">{title}</h2>
      {hint && <p className="mt-0.5 text-[12.5px] text-faint">{hint}</p>}
      <div className="mt-2">{children}</div>
    </section>
  )
}
