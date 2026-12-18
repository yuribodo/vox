import { useEffect, useState } from "react"
import { useVox, vox } from "@/vox/use-vox"
import { NAV, type Route } from "./nav"
import { Palette } from "./palette"
import { DictionaryScreen } from "./screens/dictionary"
import { HistoryScreen } from "./screens/history"
import { HomeScreen } from "./screens/home"
import { ModesScreen } from "./screens/modes"
import { SettingsScreen } from "./screens/settings"
import { WelcomeScreen } from "./screens/welcome"
import { Sidebar } from "./sidebar"
import { Toaster } from "./toast"

const SCREENS = ["home", "history", "modes", "dictionary", "settings", "welcome"]

function useTheme(pref: "system" | "light" | "dark") {
  const [system, setSystem] = useState(() => (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"))
  useEffect(() => {
    const mq = matchMedia("(prefers-color-scheme: dark)")
    const on = () => setSystem(mq.matches ? "dark" : "light")
    mq.addEventListener("change", on)
    return () => mq.removeEventListener("change", on)
  }, [])
  const theme = pref === "system" ? system : pref
  useEffect(() => {
    document.documentElement.dataset.theme = theme
  }, [theme])
  return theme as "light" | "dark"
}

export function App() {
  const s = useVox()
  const theme = useTheme(s.settings.theme)
  const [route, setRoute] = useState<Route>(() => {
    const h = location.hash.slice(1)
    return { screen: (SCREENS.includes(h) ? h : "home") as Route["screen"] }
  })
  const [palette, setPalette] = useState(false)
  const go = (r: Route) => {
    setRoute(r)
    history.replaceState(null, "", `#${r.screen}`)
  }

  useEffect(() => {
    const onHash = () => SCREENS.includes(location.hash.slice(1)) && setRoute({ screen: location.hash.slice(1) as Route["screen"] })
    addEventListener("hashchange", onHash)
    return () => removeEventListener("hashchange", onHash)
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (palette) return
      const n = NAV.find((x) => x.key === e.key)
      if (n && e.ctrlKey) (e.preventDefault(), go({ screen: n.id }))
      // In the real app Super V is a global shortcut owned by the daemon; in the browser, Ctrl+Shift+V stands in.
      if (e.key.toLowerCase() === "v" && e.ctrlKey && e.shiftKey) (e.preventDefault(), vox.toggle())
      const typing = (e.target as HTMLElement).matches("input, textarea, select")
      if (e.key === "Escape" && !typing && vox.get().state === "listening") vox.cancel()
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  })

  return (
    <div className="flex h-full min-h-0">
      {route.screen !== "welcome" && <Sidebar route={route} go={go} openPalette={() => setPalette(true)} />}
      <main className="min-w-0 flex-1 bg-bg">
        {route.screen === "home" && <HomeScreen go={go} />}
        {route.screen === "history" && <HistoryScreen route={route} go={go} />}
        {route.screen === "modes" && <ModesScreen />}
        {route.screen === "dictionary" && <DictionaryScreen />}
        {route.screen === "settings" && <SettingsScreen go={go} />}
        {route.screen === "welcome" && <WelcomeScreen go={go} theme={theme} />}
      </main>
      <Palette open={palette} setOpen={setPalette} go={go} />
      <Toaster />
    </div>
  )
}
