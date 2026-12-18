# Vox

[![CI](https://github.com/yuribodo/vox/actions/workflows/ci.yml/badge.svg)](https://github.com/yuribodo/vox/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[Website](https://yuribodo.github.io/vox/) · [Install](#install-and-start-using-vox) · [Architecture](docs/architecture.md) · [Security](SECURITY.md)

**Private, local toggle-to-talk dictation for Linux. Speak, review, then send.**

Vox records from PipeWire, transcribes locally with Whisper, and pastes the
result into the text field you started from. A compact Flow Bar shows the live
microphone level, recording time, processing state, and friendly errors.

No cloud service is involved during dictation. Vox never presses Enter,
submits a prompt, or executes transcribed text.

> [!IMPORTANT]
> The current desktop build is an English-first, machine-targeted prototype for
> Cinnamon on X11 and an NVIDIA GPU with CUDA compute capability 8.6. See
> [Current limitations](#current-limitations) before installing it elsewhere.

## How it feels

1. Focus any text field.
2. Press and release `Super+V` to start recording.
3. Confirm the microphone shown in the Flow Bar; click its name to switch if
   needed.
4. Speak while the Flow Bar reacts to your voice.
5. Press and release `Super+V` again to stop and transcribe.
6. Review the pasted text and press Enter yourself when it is ready.

`Ctrl+Alt+Space` is installed as a fallback shortcut.

Text went to the wrong place, for example because you switched browser tabs
while speaking? Focus the right field and press `Super+Shift+V`: Vox pastes your
latest transcript again into the window that is focused now. Need an older one?
Press `Super+Alt+V` to search the history and paste, copy, or delete any entry.

## Features

- Global toggle-to-talk shortcut on Cinnamon/X11.
- Minimal Flow Bar with a `REC` indicator, live waveform, timer, and current
  microphone selector.
- Safe live microphone switching: partial audio is discarded and recording
  restarts on the selected PipeWire source without changing the destination.
- Fully local Whisper large-v3-turbo Q8_0 inference through whisper.cpp.
- Silero VAD to reject silence and reduce hallucinations.
- Exact Unicode and multiline paste into native X11 applications.
- Captured destination window: changing focus while speaking does not redirect
  the final text.
- Clipboard restoration after paste for existing text or image content.
- `Super+Shift+V` pastes the latest transcript again into the focused window,
  from a small private local history (last 50 transcripts).
- `Super+Alt+V` opens a searchable history window: paste, copy, or delete any
  saved transcript, keyboard-first.
- Direct tmux insertion path for terminal-native workflows.
- No automatic Enter under any insertion path.
- Reproducible, checksum-pinned model and runtime preparation.

## Requirements

The checked-in setup is intentionally narrow and matches the machine used to
benchmark the project.

| Area | Requirement |
| --- | --- |
| OS/session | Linux, Cinnamon desktop, X11 |
| Audio | PipeWire with `pw-record`/`pw-dump`; WirePlumber with `wpctl` |
| Desktop integration | Python 3, PyGObject, GTK 3, `xdotool`, `xprop`, `jq`, `flock`, `setsid` |
| Build | Go 1.26, Git, curl, tar, gzip, SHA-256 tools, Make |
| Inference | NVIDIA driver, CUDA toolkit, GCC/G++ 15 |
| GPU target | CUDA compute capability 8.6 |
| Optional terminal path | tmux |

The desktop integration has been tested only on Arch Linux and CachyOS. Install
the matching packages there with:

```bash
sudo pacman -S --needed \
  go git curl tar gzip make coreutils util-linux \
  pipewire-audio wireplumber tmux xdotool xorg-xprop jq python-gobject gtk3 \
  cuda gcc15
```

Users of another distribution need to translate those package names and must
still provide GCC/G++ 15, CUDA, Cinnamon/X11, and the commands in the table
above. The model preparation script downloads its own pinned CMake binary; it
does not use or install a system CMake package.

## Install and start using Vox

### 1. Download and build

```bash
git clone https://github.com/yuribodo/vox.git
cd vox

make build
./vox version
```

The version command should print `vox 0.1.0`.

### 2. Prepare the local inference runtime

```bash
make fetch-whisper
make doctor
```

`make fetch-whisper` downloads the pinned model, VAD model, source, tools, and
build artifacts, then compiles whisper.cpp locally. Expect roughly 1.3 GiB of
disk use and an 834 MiB model download. The first run can take several minutes,
depending on the connection and CPU.

`make doctor` prints a JSON report and exits nonzero when a required check
fails. The PipeWire and WirePlumber tools, the NVIDIA driver, and the Whisper
runtime/model files must be present. Missing tmux is non-blocking for desktop
dictation, but terminal-specific insertion commands still require it. The CUDA loader-cache
check is advisory because libraries can also be found through other runtime
search paths. A passing report does not validate audio capture, GPU inference,
Cinnamon/X11, GTK, or installed shortcuts: also check [Requirements](#requirements)
and complete the first-dictation test below. See the
[troubleshooting guide](docs/troubleshooting.md#first-checks) for report fields
and failure handling.

Optional: `make fetch-llm` adds the local transcript polish (llama.cpp and the
462 MiB S1-mini model by Superwhisper). Vox uses it automatically once installed; see
[Developer accuracy](#developer-accuracy).

### 3. Install the desktop shortcuts

Run this from a graphical Cinnamon/X11 session:

```bash
make desktop-shortcut
```

This installs `Super+V`, the fallback `Ctrl+Alt+Space`, `Super+Shift+V`
(paste the latest transcript again), and `Super+Alt+V` (history window) for
the current user.
The shortcuts store the absolute path to this checkout. If you need to move
it, wait until Vox is no longer recording or processing, then:

1. Verify the existing Vox entries as described in
   [Remove the desktop shortcuts](#remove-the-desktop-shortcuts).
2. Run `make remove-desktop-shortcut` from the old checkout, then move the folder.
3. From the new checkout, run `rm -rf .local/runtime` and then
   `make fetch-whisper`, plus any other `make fetch-*` step you had run. The
   compiled runtimes link their libraries by absolute path, so they must be
   rebuilt after a move; the downloaded models and sources are reused.
4. Run `make desktop-shortcut`. It rebuilds Vox and installs the shortcuts with
   the new path. Then make a test dictation.

If you already moved the checkout, reinstalling alone can fail because the
old entries still point to the previous path. Once you have verified that
those entries belong to the old checkout, run the removal command from the
new checkout, rebuild the Whisper runtime as in step 3, then run
`make desktop-shortcut` there.

### 4. Make the first dictation

1. Focus an editable text field.
2. Press and release `Super+V` and confirm that the Flow Bar says `REC`.
3. Speak in English.
4. Press and release `Super+V` again and wait for the text to be pasted.
5. Review the text and press Enter yourself only when it is ready.

Recording continues after you release the keys. After the shortcuts are
installed, `Ctrl+Alt+Space` provides the same start/stop behavior if another
application intercepts `Super+V`. The installer refuses conflicting custom
keybindings; resolve those conflicts before installing. Vox does not need a
login service; the only background process is the optional warm supervisor
described below, which exits after 10 idle minutes.

### Remove the desktop shortcuts

Wait until Vox is no longer recording or processing. From a terminal in the
same Cinnamon session and user account, inspect the shortcut list and all four
paths. These commands only read settings:

```bash
(
  gsettings get org.cinnamon.desktop.keybindings custom-list || exit 1
  for id in vox-toggle vox-toggle-fallback vox-paste-last vox-history; do
    printf '\n%s:\n' "$id"
    gsettings list-recursively \
      "org.cinnamon.desktop.keybindings.custom-keybinding:/org/cinnamon/desktop/keybindings/custom-keybindings/$id/" || exit 1
  done
)
```

An ID is unused only if it is not listed, `name` and `command` are empty
strings (`''`), and `binding` is an empty array (`[]` or `@as []`). Unlisted
IDs with other values still count. For every ID in use, verify that its
`command` points to the exact absolute path of the
expected checkout's `scripts/vox-desktop-toggle.sh` (the old path when moving).
It must have no arguments for `vox-toggle` or `vox-toggle-fallback`,
`--paste-last` for `vox-paste-last`, or `--history` for `vox-history`.
Read the stored values as text; do not run them.

**Do not remove anything if inspection fails, any field cannot be read, or
any ID in use has a missing or different command.** The remover resets all
four IDs without checking their commands. Once verified, run:

```bash
make remove-desktop-shortcut
```

The installer and remover are idempotent. They manage only the four Vox custom
keybindings, and the installer refuses to replace another custom shortcut
using the same keys.

### Desktop app (preview)

The desktop app is a main window (history, dictionary, settings, setup) and an
overlay that appears at the bottom of the screen while you dictate. It reads
the same runtime files and runs the same controller as the shortcuts, so
`Super+V` keeps working whether or not the app is open. It needs Node.js 24
with npm and WebKitGTK 4.1 (`sudo pacman -S --needed nodejs npm webkit2gtk-4.1`).

```bash
make desktop     # builds ./vox-desktop in the checkout
./vox-desktop
```

- Keep `vox-desktop` in the checkout: it runs the scripts next to it.
- Closing the window keeps the app and the overlay running. Open it again from
  the tray icon, or run `./vox-desktop` again: a second start only reopens the
  window, so you can bind that command to a Cinnamon custom shortcut. Quit
  from the tray menu.
- The overlay never takes focus and lets every click through to the window
  underneath. By default the GTK Flow Bar still appears next to it. Add
  `VOX_UI=app` to `~/.config/vox/env` to show only the app overlay; whenever
  the app is not running, the shortcuts fall back to the Flow Bar.
- To start the app with your session, run
  `./scripts/install-desktop-shortcut.py --autostart` after `make desktop`.
  `make remove-desktop-shortcut` removes that entry too.

To work on the interface without the engine, run `npm run dev` in
`desktop/frontend`: in a browser it runs on a simulation. In the app, adding
`?demo` to a page URL does the same.

## What happens during a dictation

```mermaid
flowchart LR
    A[Super+V] --> B[Desktop controller]
    B --> C[PipeWire recorder]
    C --> D[Mono 16 kHz PCM WAV]
    D --> E[Whisper + Silero VAD]
    E --> P[Developer cleanup + optional local LLM]
    P --> F[Private transcript file]
    F --> G[Captured X11 window]
    G --> H[Paste without Enter]
    B -. status .-> I[GTK Flow Bar]
    I --> K[PipeWire source picker]
    K --> C
    E -. optional .-> J[tmux buffer paste]
```

On the first shortcut press, the desktop controller captures the active X11
window and starts `pw-record`. The overlay observes private runtime state and
reads the tail of the growing WAV to render the real microphone level.

The microphone name on the right side of the Flow Bar is clickable. Choosing
another source updates PipeWire's default, safely cancels and discards the
partial recording, and immediately starts a new recording on that explicit
source. The timer restarts, while the originally captured destination window
is preserved. The discarded audio is never transcribed or pasted.

On the second press, Vox finalizes the WAV, runs local inference, writes the
exact transcript to a private file, reactivates the captured window, and sends
`Ctrl+V` (`Ctrl+Shift+V` when the window is a known terminal such as kitty,
Alacritty, or GNOME Terminal). Terminal pastes are flattened to one line, with
newlines and control characters replaced by spaces, so a shell without
bracketed paste can never treat the transcript as Enter. It temporarily owns the clipboard only for the paste and restores the
previous text or image afterward.

Before pasting, Vox appends the transcript to its local history, so a paste
into the wrong tab or a failed paste never loses the text. `Super+Shift+V`
pastes the newest history entry into the window focused at that moment. It is
ignored while Vox is recording or busy (transcribing or pasting), so it cannot
interrupt a dictation.

`Super+Alt+V` opens the history window over the window you were using. The
search box filters as you type, ignoring case and accents (`acao` finds
`ação`). `Up`/`Down` select an entry; `Enter` or a double-click pastes it into
the window that was focused before the history opened; `Ctrl+C` copies it;
`Delete` (with the search box empty) deletes it; `Limpar tudo` deletes the
whole history after an in-window confirmation; `Esc` closes. The window also
closes when you click or switch away, so the next `Super+Alt+V` targets the
window you moved to. Like `Super+Shift+V`, it
is ignored while Vox is recording or busy. Copied text survives closing the
window only when a clipboard manager is running (Cinnamon normally has one);
without one, paste it before closing.

Successful dictations delete their temporary audio, transcript, and state; a
copy of the text stays in the history unless `VOX_HISTORY=0`.
Failures preserve useful recovery artifacts and expose a short message in the
Flow Bar; technical detail stays in the runtime logs.

## Language behavior

Vox currently forces Whisper's decoder language to English with `-l en`. This
is deliberate: the accepted benchmark, context vocabulary, and target workflow
are all English coding prompts.

- Spoken English is transcribed as English.
- Spoken Portuguese may sometimes produce English-looking output because the
  decoder is being told to interpret the audio as English.
- That behavior is **not a translation mode** and is not reliable translation.
- There is currently no runtime language switch.

The English-first default remains enabled because it performs well for the
current workflow. Configurable transcription and explicit translation modes
are not supported by this release.

## Model provenance and research

The speech-recognition model behind Vox is **Whisper large-v3-turbo**, created
by [OpenAI](https://openai.com/index/whisper/). The Whisper family was
introduced in 2022 and trained from 680,000 hours of multilingual and
multitask audio supervision.

Its foundational paper is
[*Robust Speech Recognition via Large-Scale Weak Supervision*](https://cdn.openai.com/papers/whisper.pdf)
by Alec Radford, Jong Wook Kim, Tao Xu, Greg Brockman, Christine McLeavey, and
Ilya Sutskever. There is no separate research paper specifically for Turbo.

OpenAI [released large-v3-turbo in 2024](https://github.com/openai/whisper/discussions/2363)
as an optimized, fine-tuned version of large-v3. It reduces the decoder from 32
layers to 4, making inference substantially faster with a small expected
quality tradeoff. It was fine-tuned for transcription rather than translation;
the [official model card](https://huggingface.co/openai/whisper-large-v3-turbo)
describes the checkpoint and links back to the original Whisper paper.

Vox does not load OpenAI's full-precision PyTorch checkpoint directly. It uses
the official `large-v3-turbo` Q8_0 GGML conversion through the independent,
MIT-licensed [whisper.cpp](https://github.com/ggml-org/whisper.cpp) runtime.
Q8_0 reduces storage and working memory; it does not change the model's OpenAI
provenance. Silero VAD is a separate speech-activity detector used before
decoding to reject silence.

## Safety and privacy

Vox treats every transcript as untrusted text.

- It never sends Enter or appends a newline to submit content.
- The tmux path loads text through stdin into a named tmux buffer; transcript
  contents never become shell arguments.
- Runtime state lives under `${XDG_RUNTIME_DIR}/vox` (normally
  `/run/user/$UID/vox`, with `/tmp/vox-$UID` as fallback) in a private `0700`
  directory owned by the current user.
- Transcript and state files use `0600` permissions.
- Whisper's generated output stays inside a private temporary directory, and
  the paste helper never requests clipboard-manager persistence for a
  transcript.
- Recorder state is bound to the Linux process start time before Vox sends a
  signal, preventing a stale PID from targeting an unrelated process.
- Model inference is local. Network access is used only by the explicit model
  preparation scripts and, when you turn it on, by OpenTelemetry export to the
  endpoint you configure. Telemetry is off by default; transcripts and window
  titles are added only with `VOX_TELEMETRY_CAPTURE_CONTENT=true`. See
  [Telemetry](docs/telemetry.md).
- Private benchmark audio, manifests, generated transcripts, model weights,
  and local runtimes are gitignored.
- Failed audio is preserved so it can be inspected or recovered. The user
  runtime directory is normally cleared when the login session or machine ends.
- Transcript history: every transcript is saved, before it is pasted, to
  `${XDG_DATA_HOME:-~/.local/share}/vox/history.jsonl` with its timestamp
  and text (no window titles). The directory is `0700` and the file
  `0600`; only the last 50 entries are kept. This file survives reboots. Delete
  entries or clear it from the history window (`Super+Alt+V`), or run
  `scripts/vox_history.py clear`. Disable it by setting `VOX_HISTORY=0`
  in the environment of the shortcut (for example in `~/.xsessionrc`); then
  nothing is written, and `Super+Shift+V` and the history window report that
  history is disabled.

See [Architecture and safety invariants](docs/architecture.md) and the
[security audit](docs/security-audit.md) for the full state machine, threat
model, residual risks, and verification record.

## Command reference

```text
vox version
vox doctor
vox record --output <path> [--source <pipewire-node>]
vox transcribe [--hotwords <path>] <audio-path>
vox benchmark --manifest <path> [--report <path>]
vox insert --target <tmux-pane> [--text <text> | --stdin]
vox toggle (--target <tmux-pane> | --output <path>)
  [--source <pipewire-node>]
vox cancel
```

### Record and transcribe a WAV

```bash
./vox record --output prompt.wav
# Press Ctrl-C once after speaking.

./vox transcribe prompt.wav
```

`record` publishes a valid finalized WAV without overwriting an existing file.
`transcribe` uses Whisper by default and prints the recognized text to stdout;
timing metrics are written to stderr.

### Insert safely into tmux

```bash
printf '%s' 'Review this function.' | \
  ./vox insert --target "$TMUX_PANE" --stdin
```

The text appears in the pane's editable input but is not submitted.

### Toggle recording directly from tmux

Run the same command once to start and once to stop:

```bash
./vox toggle --target "$TMUX_PANE"
```

An optional tmux binding is:

```tmux
bind-key -n C-Space run-shell -b \
  'cd /absolute/path/to/vox && ./vox toggle --target "#{pane_id}"'
```

### Write a toggle transcript to a file

```bash
./vox toggle --output /absolute/path/to/transcript.txt
# Speak, then run the exact command again.
```

The destination must be absolute and must not already exist. Vox writes the
exact transcript with `0600` permissions and no trailing newline.

`vox cancel` stops and deletes the active partial recording without running
inference or changing the captured destination. The desktop uses it internally
when switching microphones.

## Developer accuracy

Every transcript passes through three steps tuned for programmers; an optional
fourth fine-tunes the step 3 model:

1. **Developer prompt.** Whisper starts from a short developer sentence
   (useEffect, GitHub, npm, kubectl, Claude Code, …), which biases spelling and
   punctuation toward code talk. Add your own names, one per line, to
   `~/.config/vox/vocabulary.txt`.
2. **Deterministic cleanup.** Fillers (`uh`, `um`) and Whisper repetition loops
   are removed, and known mishearings are replaced (`git hub` → `GitHub`,
   `clock code` → `Claude Code`). Add your own as `heard => wanted` lines in
   `~/.config/vox/replacements.txt`; if a line is malformed, Vox prints a
   warning and uses only the built-in replacements.
3. **Local LLM polish (optional).** After `make fetch-llm`, S1-mini by
   Superwhisper, a 0.6B model trained only to clean dictation, fixes
   punctuation and capitalization, drops fillers, and resolves
   self-corrections ("Jest, no, Vitest" becomes "Vitest"). It never sees
   anything but the transcript and has a 10 second limit for the warm server
   and another for the one-shot fallback. If it fails, times out, or changes
   more than 35% of the words, Vox pastes the step 2 text instead. Set `VOX_POLISH=0` to turn it off.
4. **Developer fine-tune (optional).** `make finetune` trains a LoRA of S1-mini
   by Superwhisper on about 4,000 generated developer dictations (misheard
   "quote" for "code", "Vitus" for "Vitest", spoken identifiers and paths) in
   about 15 minutes on the RTX 3050, and Vox then prefers it. Unfamiliar tool
   names are trained to stay as heard, so the model fixes known mishearings
   without "correcting" names it does not know. On the private benchmark it
   raised term recall from 79% to 83% at the same WER, and it fixes "quote" for
   "code" in real dictation. The benchmark's sentences and identifiers are kept
   out of the training data. The fine-tune is still "S1-mini" by "Superwhisper"
   under its license and is never redistributed by this repository.

### Warm models

Loading the models takes most of a short dictation's time. The first `Super+V`
therefore starts `vox warm` in the background, which loads Whisper and S1-mini
into `whisper-server` and `llama-server` while you speak. Later dictations
reuse them: about 0.4–0.5 s from stop to text instead of about 1.7 s. After 10
idle minutes both servers exit and release the GPU memory (about 1.9 GiB).

Both stay on this machine. whisper-server listens only on `127.0.0.1` behind
a random path token stored in the private runtime directory, because it has
permissive CORS and a model-loading route; llama-server uses a Unix socket in
the same `0700` directory. The token is also on whisper-server's command line,
so other users of the same machine can read it unless `/proc` is mounted with
`hidepid=2`, and could then transcribe with or swap your loaded model: on a
shared multi-user machine, set `VOX_WARM=0` (see residual risk 8 in
[the security audit](docs/security-audit.md)). If a server is unavailable,
Vox stops the warm servers first and then runs the one-shot binaries: on a
4 GiB GPU the one-shot Whisper does not fit beside them. If llama-server fails to load, whisper-server stays warm
and polish runs one-shot. If the warm servers fail, the reason is appended to
`warm.log` in the runtime directory, and Vox uses the one-shot binaries for
the next 10 minutes instead of retrying on every dictation (delete
`warm.failed` there to retry sooner). whisper-server is built by `make fetch-whisper`: if you
prepared Vox before warm models existed, run it again, otherwise Vox prints a
notice and keeps using the one-shot binaries.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `VOX_LANGUAGE` | `en` | Whisper language code (`pt`, `es`, ...) or `auto` to detect it per dictation; see [Languages](#languages) |
| `VOX_PROMPT_LANGUAGE` | none | With `VOX_LANGUAGE=auto`, which developer prompt to use (`en` or `pt`) |
| `VOX_THREADS` | `8` | Override Whisper inference thread count |
| `VOX_WHISPER_BIN` | Project-local binary | Override `whisper-cli` path |
| `VOX_WHISPER_MODEL` | Project-local Q8_0 model | Override Whisper model path |
| `VOX_WHISPER_VAD_MODEL` | Project-local Silero model | Override VAD model path |
| `VOX_POLISH` | On when installed | `0` disables the local LLM polish |
| `VOX_LLM_BIN` | Project-local binary | Override `llama-completion` path |
| `VOX_LLM_MODEL` | Project-local S1-mini | Override polish model path |
| `VOX_WARM` | On | `0` loads the models for every dictation instead of keeping them warm; warm servers already running are stopped first, so the one-shot Whisper has the GPU memory it needs |
| `VOX_WARM_IDLE` | `10` | Minutes without dictation before the warm servers exit |
| `VOX_TELEMETRY` | off | `otlp` or `console` turns on OpenTelemetry traces; see [Telemetry](docs/telemetry.md) |
| `VOX_TELEMETRY_CAPTURE_CONTENT` | off | `true` adds transcript text and the destination window to those traces |
| `VOX_UI` | Flow Bar | `app` shows the desktop app overlay instead of the GTK Flow Bar while `vox-desktop` runs; see [Desktop app](#desktop-app-preview) |

The desktop shortcut also reads `VOX_` variables from `~/.config/vox/env`, one
`NAME=value` per line, on every press: Cinnamon starts shortcuts with the
environment it had at login, so this is how a setting reaches `Super+V`
without logging out. The file is parsed, never executed; it must belong to you
and not be writable by others, and variables already set take precedence.

Vox follows the standard `OTEL_EXPORTER_OTLP_*` variables for where traces go. With `VOX_TELEMETRY` unset, it exports nothing.

### Languages

Vox transcribes English by default. Set `VOX_LANGUAGE` to another Whisper
language code, or to `auto` if you dictate in more than one language:

```sh
# ~/.config/vox/env, read by the desktop shortcut on every press
VOX_LANGUAGE=auto          # detect the language of each dictation
VOX_PROMPT_LANGUAGE=pt     # the language most of your dictations are in
```

Two things follow the language:

- **The developer prompt.** Whisper copies its prompt's language, so the
  English prompt turns Portuguese speech into an English translation, even
  with `VOX_LANGUAGE=pt`. Vox has prompts for `en` and `pt`; with `auto` it
  uses the one named by `VOX_PROMPT_LANGUAGE`, and no prompt if that is unset.
- **The S1-mini polish** runs only when Whisper transcribed English; it is an
  English normalizer and would rewrite other languages.

Measured on the target notebook (word error rate, required terms found):

| Setting | 30 English samples | 16 Portuguese samples | 107 s real Portuguese dictation |
| --- | ---: | ---: | ---: |
| default (`en`) | 16.3%, 20/24 | 72.6% (translated), 38/49 | 97% (translated) |
| `auto` + `VOX_PROMPT_LANGUAGE=pt` | 16.7%, 18/24 | 16.0%, 39/49 | 4.4% |
| `pt` | 13.3%\*, 18/24 | 16.6%, 40/49 | 4.8% |

\* Without the polish, which removes spoken self-corrections that these
references keep. The Portuguese samples are synthetic (Piper `pt_BR-faber`).

## Benchmarked configuration

Whisper large-v3-turbo Q8_0 is the supported inference configuration. It was
measured on the target notebook before the public release.

| Whisper gate | Result |
| --- | --- |
| Context-prompt technical-term recall | 95.8% |
| Exact identifier accuracy | 100% (6/6) |
| Silence/noise hallucinations | 0/3 |
| Median 20-second inference | 493 ms |
| Sequential personal runs | 47 without OOM |

The sanitized evidence is in
[the Whisper benchmark report](artifacts/whisper-benchmark-report.md).

## Performance and resource impact

Cinnamon stores the shortcut, but the recorder, Flow Bar and controller exist
only for an active dictation. With warm models on (the default when
whisper-server is built), `vox warm`, `whisper-server` and `llama-server` stay
loaded for 10 idle minutes after the last dictation and hold about 1.9 GiB of
VRAM; after that, or with `VOX_WARM=0`, nothing stays resident.

Measured on the target Ryzen 7 5800H / RTX 3050 Laptop GPU / 15.5 GiB RAM
notebook:

| Measurement | Result |
| --- | ---: |
| Idle Vox CPU/RAM/VRAM | Nothing resident; ~1.9 GiB VRAM for 10 minutes after a dictation with warm models |
| Active model file on disk | ~834 MiB |
| Isolated 20-second inference peak RSS | ~504 MiB |
| Isolated 20-second inference peak process VRAM | 1,230 MiB |
| Median 20-second inference | 493 ms |
| Sequential personal benchmark | 47/47 completed; no OOM |
| Current 12.86-second cold recheck | 1.44 s wall; 562 ms inference |
| Current recheck real-time factor | 0.044 (about 23x faster than real time) |
| Processes immediately after recheck | None remaining |

The Q8_0 quantization keeps the active model and its runtime memory footprint
smaller than a full-precision build. CUDA concentrates the expensive work into
a short burst after recording stops; the operating system and driver reclaim
the process RAM and VRAM when it finishes.

This means Vox should not reduce normal notebook performance between
dictations. During inference it can still briefly compete with another heavy
GPU/CPU workload, increase power draw, or cause a momentary stutter. The tests
establish bounded transient use and clean resource release on this notebook;
they are not a promise of zero contention on different hardware.

See [Performance evidence and interpretation](docs/performance.md) for the
method, limits, and practical guidance.

## Current limitations

- Desktop shortcut installation supports Cinnamon/X11 only.
- Wayland-native focus and paste are not implemented.
- English is hardcoded as the decoder language.
- The whisper.cpp build script targets NVIDIA compute capability 8.6 and
  explicitly uses GCC/G++ 15.
- Inference is record-then-transcribe, not streaming partial transcription.
- Without warm models (`VOX_WARM=0` or no whisper-server), the model starts for every completed dictation.
- There is no settings window, dictionary UI, or autostart service.
- Clipboard restoration covers prior text and image content.

## Troubleshooting

Start with:

```bash
make doctor
```

Runtime status and technical logs are private to the current user session:

```bash
runtime_dir="${XDG_RUNTIME_DIR:+${XDG_RUNTIME_DIR}/vox}"
runtime_dir="${runtime_dir:-/tmp/vox-$(id -u)}"
jq . "$runtime_dir/desktop-status.json"
tail -n 40 "$runtime_dir/desktop-command.log"
tail -n 40 "$runtime_dir/desktop-overlay.log"
```

See the [troubleshooting guide](docs/troubleshooting.md) for shortcut,
recording, overlay, paste, empty-audio, and model setup issues.

## Development

```bash
make test       # go test -race ./...
make verify     # tests plus go vet ./...
make build
```

The CI workflow runs the race-enabled Go tests and `go vet` on every push and
pull request.

### Landing page

The public website is a Next.js App Router project under `site/`. It requires
Node.js 20.9 or newer; CI and the checked-in `.nvmrc` use Node.js 24.

```bash
cd site
npm ci
npm run dev
```

Before publishing changes, run `npm run lint`, `npm run typecheck`, and
`npm run build`. The Pages workflow creates a static export and deploys it from
`site/out`; the landing page does not require a production Node.js server.

### Project map

| Path | Responsibility |
| --- | --- |
| `cmd/vox` | CLI commands and Whisper configuration |
| `internal/asr` | whisper.cpp adapter |
| `internal/record` | Safe PipeWire WAV recording |
| `internal/toggle` | Two-step recording state machine |
| `internal/tmux` | Exact no-submit tmux insertion |
| `scripts/vox-desktop-toggle.sh` | Desktop orchestration and friendly status |
| `scripts/vox-overlay.py` | GTK Flow Bar and live audio meter |
| `scripts/vox_audio_sources.py` | Enumerate and select PipeWire microphones |
| `scripts/paste-x11.py` | Captured-window paste and clipboard restoration |
| `scripts/vox_history.py` | Private transcript history with locking |
| `scripts/vox-history-window.py` | GTK history window: search, paste, copy, delete |
| `scripts/install-desktop-shortcut.py` | Idempotent Cinnamon shortcuts |
| `benchmarks` | Private-dataset harness and public example manifest |
| `artifacts` | Sanitized benchmark evidence |
| `site` | Next.js public landing page and static export configuration |

## Further documentation

- [Architecture and safety invariants](docs/architecture.md)
- [Security audit and threat model](docs/security-audit.md)
- [Copyright and license audit](docs/licensing-audit.md)
- [Third-party notices](THIRD_PARTY_NOTICES.md)
- [Performance evidence and interpretation](docs/performance.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Telemetry with OpenTelemetry](docs/telemetry.md)
- [Pinned dependencies and licenses](docs/dependencies.md)
- [Manual tmux integration checklist](docs/manual-integration.md)
- [Benchmark dataset and procedure](benchmarks/README.md)
- [Contributing](CONTRIBUTING.md)
- [Changelog](CHANGELOG.md)
- [Security policy](SECURITY.md)
