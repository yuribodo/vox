import { Plus, X } from "lucide-react"
import { useState } from "react"
import { useVox, vox } from "@/vox/use-vox"
import { toast } from "../toast"
import { Page, Section } from "./page"

export function DictionaryScreen() {
  const s = useVox()
  const [word, setWord] = useState("")
  const add = (e: React.FormEvent) => {
    e.preventDefault()
    const w = word.trim()
    if (!w) return
    const dup = s.words.find((x) => x.word.toLowerCase() === w.toLowerCase())
    if (dup) return toast(`“${dup.word}” is already in your dictionary`)
    vox.addWord(w)
    setWord("")
    toast(`Vox will listen for “${w}”`)
  }

  return (
    <Page title="Dictionary" lede="Names and terms Whisper should hear right. Vox adds a word when you fix the same mistake twice; you can add your own.">
      <Section title={`Words · ${s.words.length}`}>
        <form onSubmit={add} className="mb-3 flex gap-2">
          <label htmlFor="new-word" className="sr-only">New word</label>
          <input
            id="new-word"
            value={word}
            onChange={(e) => setWord(e.target.value)}
            placeholder="Add a word, name or identifier"
            className="h-9 min-w-0 flex-1 rounded-md border border-line bg-raised px-3 text-[14px] outline-none placeholder:text-faint focus:border-moss"
          />
          <button type="submit" className="flex h-9 items-center gap-1.5 rounded-md bg-moss px-3 text-[13px] font-medium text-moss-ink">
            <Plus className="size-3.5" aria-hidden /> Add
          </button>
        </form>
        <table className="w-full border-t border-line text-[13.5px]">
          <thead className="sr-only">
            <tr><th>Word</th><th>Heard as</th><th>Source</th><th>Uses</th><th /></tr>
          </thead>
          <tbody>
            {s.words.map((w) => (
              <tr key={w.word} className="group border-b border-line">
                <td className="py-2.5 pr-3 font-slab text-[16px] text-ink">{w.word}</td>
                <td className="py-2.5 pr-3 text-muted">{w.heard ? <>was heard as <s className="text-struck">{w.heard}</s></> : ""}</td>
                <td className="py-2.5 pr-3">
                  {w.source === "learned" ? (
                    <span className="rounded bg-mark px-1.5 py-px text-[11.5px] text-mark-ink">Learned from your fixes</span>
                  ) : (
                    <span className="text-[12px] text-muted">Added by you</span>
                  )}
                </td>
                <td className="py-2.5 text-right font-mono text-[12px] text-muted tabular-nums">{w.uses ? `${w.uses}×` : ""}</td>
                <td className="w-8 py-2.5 text-right">
                  <button
                    type="button"
                    aria-label={`Remove ${w.word}`}
                    onClick={() => {
                      const i = s.words.indexOf(w)
                      vox.removeWord(w.word)
                      document.getElementById("new-word")?.focus()
                      toast(`Removed “${w.word}”`, () => vox.restoreWord(w, i))
                    }}
                    className="rounded p-1 text-faint opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 hover:text-danger"
                  >
                    <X className="size-3.5" aria-hidden />
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!s.words.length && <p className="py-8 text-center text-[13px] text-muted">No words yet. Add the names and terms Whisper gets wrong.</p>}
      </Section>

      <Section title="Snippets" hint="Say the phrase on its own and Vox pastes the text instead.">
        <ul className="grid gap-2">
          {s.snippets.map((sn) => (
            <li key={sn.trigger} className="grid grid-cols-[11rem_minmax(0,1fr)] gap-4 rounded-[10px] border border-line bg-surface px-4 py-3">
              <span className="text-[13px] text-muted">
                Say <span className="font-slab text-[15px] text-ink">“{sn.trigger}”</span>
              </span>
              <span className="font-mono text-[12.5px] whitespace-pre-line text-ink-2">{sn.text}</span>
            </li>
          ))}
        </ul>
      </Section>
    </Page>
  )
}
