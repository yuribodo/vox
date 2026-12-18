import { BookA, History, House, Settings2, type LucideIcon } from "lucide-react"

export type Screen = "home" | "history" | "dictionary" | "settings" | "welcome"

export const NAV: Array<{ id: Screen; label: string; icon: LucideIcon; key: string }> = [
  { id: "home", label: "Home", icon: House, key: "1" },
  { id: "history", label: "History", icon: History, key: "2" },
  { id: "dictionary", label: "Dictionary", icon: BookA, key: "3" },
  { id: "settings", label: "Settings", icon: Settings2, key: "4" },
]

/** Where the app is and what is selected. One object so the palette can jump anywhere. */
export type Route = { screen: Screen; selected?: string }
