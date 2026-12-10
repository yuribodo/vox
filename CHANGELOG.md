# Changelog

All notable changes follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Developer-tuned dictation: a developer initial prompt, user vocabulary and
  replacement files, deterministic filler and repetition cleanup, optional
  local polish with S1-mini by Superwhisper (`make fetch-llm`), and an optional
  developer fine-tune (`make finetune`).
- Warm models: `vox warm` keeps whisper-server and llama-server loaded between
  dictations and stops them after `VOX_WARM_IDLE` idle minutes. Whisper stays
  warm when llama-server fails to load, supervisor errors go to `warm.log`, and
  a failed supervisor is not relaunched for 10 minutes.
- Optional OpenTelemetry tracing. `VOX_TELEMETRY=otlp` exports one trace per
  dictation over OTLP/HTTP to the endpoint you choose, with whisper.cpp
  inference described by the GenAI semantic conventions and benchmark
  results as `gen_ai.evaluation.result` events. The S1-mini polish gets its
  own `chat` span with the guard's verdict, and both inference spans say
  whether a warm server did the work. Off by default; transcript
  text and the destination window are a separate opt-in
  (`VOX_TELEMETRY_CAPTURE_CONTENT=true`). `vox doctor` reports the setting.

### Security

- Warm servers use a validated private runtime directory, a loopback port
  behind a random token, and a private Unix socket; warm state is validated
  instead of trusted, server URLs are redacted from logs, and server process
  groups are always reaped.
- The polish prompt is passed in a private file instead of process arguments,
  and server and polish output are reduced to a single line before insertion.

### Fixed

- Desktop paste into terminals (kitty, Alacritty, GNOME Terminal, Konsole, and
  others) now uses `Ctrl+Shift+V` and flattens the transcript to a single line
  so it can never submit the shell prompt.

## [0.1.0] - 2026-08-23

### Added

- Local Whisper large-v3-turbo dictation with Silero VAD.
- Cinnamon/X11 global shortcut, Flow Bar, microphone selection, and safe live
  source switching.
- Exact review-before-submit insertion for X11 and tmux.
- Private runtime state, reproducible pinned downloads, benchmarks, tests, and
  security documentation.

### Security

- Isolated recorder and Whisper outputs in private temporary directories.
- Bound recorder state to Linux process start time to prevent stale-PID signals.
- Removed clipboard persistence requests and limited untrusted input sizes.
- Hardened WAV parsing, runtime-directory validation, CI permissions, and
  dependency pinning.

[0.1.0]: https://github.com/yuribodo/vox/releases/tag/v0.1.0
