import { Plus, X } from "lucide-react"
import { useState, type ReactNode } from "react"
import { useVox, vox } from "@/vox/use-vox"
import { toast } from "../toast"
import { Page, Section } from "./page"

const input = "h-9 min-w-0 flex-1 rounded-md border border-line bg-raised px-3 text-[14px] outline-none placeholder:text-faint focus:border-moss"

function AddButton() {
  return (
    <button type="submit" className="flex h-9 items-center gap-1.5 rounded-md bg-moss px-3 text-[13px] font-medium text-moss-ink">
      <Plus className="size-3.5" aria-hidden /> Add
    </button>
  )
}

function Remove({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className="rounded p-1 text-faint opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 hover:text-danger"
    >
      <X className="size-3.5" aria-hidden />
    </button>
  )
}

function Empty({ children }: { children: ReactNode }) {
  return <p className="py-8 text-center text-[13px] text-muted">{children}</p>
}

export function DictionaryScreen() {
  const s = useVox()
  const [word, setWord] = useState("")
  const [heard, setHeard] = useState("")
  const [wanted, setWanted] = useState("")

  const addWord = (e: React.FormEvent) => {
    e.preventDefault()
    const w = word.trim()
    if (!w) return
    const dup = s.vocabulary.find((x) => x.toLowerCase() === w.toLowerCase())
    if (dup) return toast(`“${dup}” is already in your vocabulary`)
    vox.addWord(w)
    setWord("")
    toast(`Whisper will be primed with “${w}”`)
  }

  const addReplacement = (e: React.FormEvent) => {
    e.preventDefault()
    // Same shape polish.ParseRules accepts: a non-empty `heard => wanted`; the first "=>" splits the line.
    const r = { heard: heard.trim().replace(/\s+/g, " "), wanted: wanted.trim() }
    if (!r.heard || !r.wanted) return
    if (r.heard.includes("=>")) return toast("“=>” can’t be part of what Whisper hears")
    const dup = s.replacements.find((x) => x.heard.toLowerCase() === r.heard.toLowerCase())
    if (dup) return toast(`“${dup.heard}” already becomes “${dup.wanted}”`)
    vox.addReplacement(r)
    setHeard("")
    setWanted("")
    toast(`“${r.heard}” will be written “${r.wanted}”`)
  }

  return (
    <Page title="Dictionary" lede="Names and terms Whisper should hear right. Stored on this computer in ~/.config/vox, read on every dictation.">
      <Section title={`Vocabulary · ${s.vocabulary.length}`} hint="Added to Whisper’s prompt so it leans toward these spellings. Saved in vocabulary.txt.">
        <form onSubmit={addWord} className="mb-3 flex gap-2">
          <label htmlFor="new-word" className="sr-only">New word</label>
          <input id="new-word" value={word} onChange={(e) => setWord(e.target.value)} placeholder="Add a word, name or identifier" className={input} />
          <AddButton />
        </form>
        <ul className="border-t border-line text-[13.5px]">
          {s.vocabulary.map((w, i) => (
            <li key={w} className="group flex items-center border-b border-line py-2.5">
              <span className="flex-1 font-slab text-[16px] text-ink">{w}</span>
              <Remove
                label={`Remove ${w}`}
                onClick={() => {
                  vox.removeWord(w)
                  document.getElementById("new-word")?.focus()
                  toast(`Removed “${w}”`, () => vox.restoreWord(w, i))
                }}
              />
            </li>
          ))}
        </ul>
        {!s.vocabulary.length && <Empty>No words yet. Add the names and terms Whisper gets wrong.</Empty>}
      </Section>

      <Section title={`Replacements · ${s.replacements.length}`} hint="When Whisper writes the first, Vox pastes the second. Case and hyphens are ignored. Saved in replacements.txt.">
        <form onSubmit={addReplacement} className="mb-3 flex gap-2">
          <label htmlFor="new-heard" className="sr-only">Heard as</label>
          <input id="new-heard" value={heard} onChange={(e) => setHeard(e.target.value)} placeholder="Heard as, e.g. git hub" className={input} />
          <label htmlFor="new-wanted" className="sr-only">Write as</label>
          <input id="new-wanted" value={wanted} onChange={(e) => setWanted(e.target.value)} placeholder="Write as, e.g. GitHub" className={input} />
          <AddButton />
        </form>
        <ul className="border-t border-line text-[13.5px]">
          {s.replacements.map((r, i) => (
            <li key={r.heard} className="group flex items-center gap-3 border-b border-line py-2.5">
              <s className="text-struck">{r.heard}</s>
              <span className="text-faint" aria-label="becomes">→</span>
              <span className="flex-1 font-slab text-[16px] text-ink">{r.wanted}</span>
              <Remove
                label={`Remove ${r.heard}`}
                onClick={() => {
                  vox.removeReplacement(r.heard)
                  document.getElementById("new-heard")?.focus()
                  toast(`Removed “${r.heard}”`, () => vox.restoreReplacement(r, i))
                }}
              />
            </li>
          ))}
        </ul>
        {!s.replacements.length && <Empty>No replacements yet. Add a word Whisper keeps mishearing.</Empty>}
      </Section>
    </Page>
  )
}
