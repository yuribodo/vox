import { useSyncExternalStore } from "react"
import { DemoVox } from "./demo.ts"
import { EngineVox } from "./engine.ts"

/** The API both engines share: what the UI may call. */
export type Vox = Pick<DemoVox, keyof DemoVox>

// The app serves its pages from wails://; the dev server, or ?demo anywhere, gets the simulation.
const inApp = location.protocol === "wails:" && !new URLSearchParams(location.search).has("demo")

async function connect(): Promise<Vox> {
  const runtime = "/wails/runtime.js" // served by the app, not bundled
  const { Call, Events } = await import(/* @vite-ignore */ runtime)
  return EngineVox.connect({
    call: (method, ...args) => Call.ByName(`main.App.${method}`, ...args),
    on: (event, listener) => Events.On(event, (e: { data: never }) => listener(e.data)),
  })
}

export const vox: Vox = inApp ? await connect() : new DemoVox()

export function useVox() {
  return useSyncExternalStore(vox.subscribe, vox.get)
}
