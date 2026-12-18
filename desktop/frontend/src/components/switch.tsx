export function Switch({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className="relative h-[22px] w-[38px] shrink-0 rounded-full border border-muted bg-line-strong transition-colors duration-150 aria-checked:border-moss aria-checked:bg-moss"
    >
      <span
        className="absolute top-[2px] left-[2px] size-4 rounded-full bg-raised shadow-[0_1px_2px_rgb(0_0_0/0.25)] transition-transform duration-150 ease-out-quint data-[on=true]:translate-x-4 data-[on=true]:bg-moss-ink"
        data-on={checked}
      />
    </button>
  )
}
