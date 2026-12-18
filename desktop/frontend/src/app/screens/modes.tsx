import { Switch } from "@/components/switch"
import { useVox, vox } from "@/vox/use-vox"
import type { ModeId } from "@/vox/types"
import { Page } from "./page"

// Same sentence through each mode, so the difference is visible, not described.
const EXAMPLE: Record<ModeId, string> = {
  raw: "ok so the deploy is done lets check the logs",
  message: "Ok so the deploy is done, let’s check the logs",
  email: "The deploy is done. Let’s check the logs.",
  code: "// deploy done, check the logs",
  terminal: "ok so the deploy is done lets check the logs",
}

export function ModesScreen() {
  const s = useVox()
  return (
    <Page title="Modes" lede="Vox looks at the window you start from and picks a mode. Switch auto-pick off to keep a mode out of rotation. You can always change mode from the overlay while you speak.">
      <ul className="border-t border-line">
        {s.modes.map((m) => (
          <li key={m.id} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-6 gap-y-3 border-b border-line py-5">
            <div className="min-w-0">
              <h2 className="flex items-center gap-2 text-[15px] font-semibold">
                {m.name}
                {m.id === s.mode && <span className="rounded bg-moss-soft px-1.5 py-px text-[11px] font-medium text-moss">Next dictation</span>}
              </h2>
              <p className="mt-0.5 text-[13.5px] text-ink-2">{m.does}</p>
              <p className="mt-1.5 flex flex-wrap gap-1.5">
                {m.apps.map((a) => (
                  <span key={a} className="rounded border border-line bg-surface px-1.5 py-px text-[12px] text-muted">
                    {a}
                  </span>
                ))}
              </p>
            </div>
            <label className="flex items-center gap-2.5 self-start text-[12.5px] text-muted">
              Auto-pick
              <Switch checked={m.auto} onChange={() => vox.toggleModeAuto(m.id)} label={`Auto-pick ${m.name} mode`} />
            </label>
            <p className="col-span-2 rounded-md bg-surface px-3 py-2 font-slab text-[15.5px] text-ink">
              <span className="mr-2 font-sans text-[11.5px] text-faint">Sounds like</span>
              {EXAMPLE[m.id]}
            </p>
          </li>
        ))}
      </ul>
    </Page>
  )
}
