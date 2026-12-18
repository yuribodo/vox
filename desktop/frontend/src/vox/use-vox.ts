import { useSyncExternalStore } from "react"
import { vox } from "./demo.ts"

export function useVox() {
  return useSyncExternalStore(vox.subscribe, vox.get)
}

export { vox }
