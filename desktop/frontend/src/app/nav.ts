import { BookA, History, House, Layers, Settings2, type LucideIcon } from "lucide-react"

export type Screen = "home" | "history" | "modes" | "dictionary" | "settings" | "welcome"

export const NAV: Array<{ id: Screen; label: string; icon: LucideIcon; key: string }> = [
  { id: "home", label: "Home", icon: House, key: "1" },
  { id: "history", label: "History", icon: History, key: "2" },
  { id: "modes", label: "Modes", icon: Layers, key: "3" },
  { id: "dictionary", label: "Dictionary", icon: BookA, key: "4" },
  { id: "settings", label: "Settings", icon: Settings2, key: "5" },
]

/** Where the app is and what is selected. One object so the palette can jump anywhere. */
export type Route = { screen: Screen; selected?: string }
