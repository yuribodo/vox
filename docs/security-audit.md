# Security audit and threat model

Audit date: 2026-08-23

Version reviewed: 0.1.0 pre-release

## Scope and method

This review covered every tracked Go, Python, shell, workflow, and documentation
file; the 46-commit private development history; runtime state and process
signaling; recording and paste paths; benchmark handling; external downloads;
and CI permissions. The public repository begins with a separate sanitized root
commit. Dependency copyright and licenses are documented separately in
[`licensing-audit.md`](licensing-audit.md). This review combined manual data-flow
analysis with:

- `make verify` (race-enabled Go tests, Python tests, `go vet`, syntax checks);
- the official Go vulnerability scanner, `govulncheck` v1.7.0;
- Gitleaks v8.30.1 with redaction across the complete Git history;
- targeted searches for credentials, private keys, unsafe subprocess use,
  shell evaluation, unbounded reads, personal paths, and generated recordings.

The audit is not a formal proof or a substitute for review after future
changes. Results describe this repository at the version and date above.

## Security properties

- Dictation inference is local. Network access occurs only when the user
  explicitly prepares dependencies, runs the optional fine-tune, or opts in to
  OpenTelemetry export (`VOX_TELEMETRY`) to an endpoint they choose. Exported spans carry no
  transcript, window title, audio source or error message unless
  `VOX_TELEMETRY_CAPTURE_CONTENT=true`; values taken from window titles are
  length-limited and stripped of control characters, and `vox doctor` redacts
  credentials in the endpoint URL. See [telemetry](telemetry.md).
- Transcript text is data, never a shell command, and no insertion path sends
  Enter.
- Runtime state is private, owned by the current user, and rejects a symlinked
  runtime directory or state file.
- Output files use exclusive creation. Existing recordings and transcripts are
  not overwritten.
- Recorder signals are sent only after checking the PID's Linux start time and
  process-group identity.
- Whisper and recorder temporary outputs are hidden behind `0700` directories.
- The transcript history is a `0600` file in a `0700` directory owned by the
  user, refuses symlinks, is written atomically under an exclusive lock file
  (also `0600`, `O_NOFOLLOW`, owner-checked), keeps only the last 50
  entries, stores no window titles, and is disabled by `VOX_HISTORY=0`. The
  history window deletes entries by ID and validates the target window ID
  before pasting through the same helper.
- Live partial transcripts are written by the warm supervisor only while a
  recording runs, atomically to `desktop-partial.json` (`0600`) in the private
  runtime directory, and deleted when the recorder stops or the supervisor
  exits. The audio sent for them goes only to the warm whisper-server.
- Warm model servers (`vox warm`) run only after the runtime directory passes
  the same owner, type, and `0700` checks. whisper-server listens on
  `127.0.0.1` behind a random 128-bit path token. The supervisor sends the
  token only after `/proc` shows that every listener on that port is a socket
  of the whisper-server process it started, so another local user who binds
  the port first while the model loads gets nothing from the health poll.
  The token is still passed to whisper-server as `--request-path`, so it is
  readable in `/proc/<pid>/cmdline` by other local users unless `/proc` is
  mounted with `hidepid=2` (see residual risk 8); llama-server listens on
  `llm.sock` inside the private runtime directory. `warm.json` (`0600`) stores
  only the supervisor PID, port, and token: clients rebuild the loopback URL,
  require a 32-hex-digit token and the fixed socket path, reject symlinked
  or non-private state, and trust it only while the supervisor holds its
  `warm.lock` file lock, never because its recorded PID, which the kernel may
  have reused, is alive. Server stderr goes to `warm.log` (`0600`, truncated on
  each start, opened with `O_NOFOLLOW`), followed by any supervisor error;
  stdout is discarded. A failed supervisor writes a private `warm.failed`
  marker, and clients skip the warm servers for 10 minutes after it. Each
  server runs in its own process group, which the supervisor terminates
  (SIGKILL after 5 seconds) when it exits or idles out, and the kernel
  signals it if the supervisor dies. The moment a server's leader exits, for
  any reason, its reaper sends SIGKILL to its group right after reaping it, and
  nothing signals that group once the reaper has finished. A stop that checks
  the server just before then can still send one more signal within
  microseconds of the reap; since the kernel hands out PIDs cyclically, the
  group ID being reused inside that window is very unlikely, not impossible. Transport errors are logged without the token URL, and every
  transcript is reduced to a single line before insertion.
- External downloads use HTTPS-only redirects, immutable revisions or commits,
  and pinned SHA-256 digests. A dirty whisper.cpp source tree is rejected.
  The optional developer fine-tune (`make finetune`) is the exception: see
  residual risk 11.
- CI has read-only repository permissions, no persisted checkout credential,
  fixed action commit SHAs, a timeout, tests, syntax checks, and `govulncheck`.

## Findings remediated for 0.1.0

| Severity | Finding | Resolution |
| --- | --- | --- |
| High | A stale or edited recorder PID could target a reused process group | State now records `/proc` start ticks and verifies start time plus process-group leadership before signaling |
| Medium | whisper.cpp could create transcript JSON with a permissive mode under shared `/tmp` | Output now lives in a new private `0700` temporary directory |
| Medium | `pw-record` could briefly create audio with a permissive mode in an existing public output directory | Recording now occurs inside a private sibling directory and is linked only after mode `0600` is applied |
| Medium | `clipboard.store()` asked clipboard managers to persist the transient transcript | The transcript is never stored; only the user's original clipboard is persisted again after restoration |
| Medium | A crafted WAV chunk could request a multi-gigabyte allocation or claim bytes beyond EOF | Parsing uses a fixed-size format buffer and validates every chunk against the regular file size |
| Medium | Resolving the runtime beside the current working directory could execute a lookalike inference binary from another Go project | Runtime discovery is anchored beside the resolved Vox executable |
| Medium | Predictable fallback runtime paths did not consistently reject symlinks, foreign ownership, or broad modes | Go, shell, and overlay paths validate ownership/type and enforce mode `0700`; fallback paths are now consistent |
| Low | CLI/paste reads and inference JSON were unbounded | Inputs are capped at 1 MiB for insertion/paste and 8 MiB for inference JSON |
| Low | Rejected experiments and internal project records expanded maintenance and exposed private project process | Unused implementation paths, stale reports, internal requirements and decisions, and the machine inventory were removed |

## Automated scan results

- `govulncheck`: no reachable vulnerabilities found at the audit date, before
  the OpenTelemetry modules were added. The result for the telemetry change is
  pending the CI `govulncheck` run on its pull request.
- Gitleaks: the 46-commit private development history and the public snapshot
  were scanned; no leaks found.
- Current tracked tree: no recordings, private benchmark manifest, model weights,
  private keys, environment files, tokens, or generated transcript results.
- Go module graph: since the optional telemetry support, the `vox` binary links
  third-party modules: `go.opentelemetry.io/otel` and its `sdk`, `trace`,
  `metric`, `log`, `otlptrace`, `otlptracehttp` and `stdouttrace` modules
  (v1.48.0), `go.opentelemetry.io/auto/sdk`, `go.opentelemetry.io/proto/otlp`,
  `google.golang.org/protobuf`, `google.golang.org/grpc`,
  `google.golang.org/genproto/googleapis/api` and `rpc`,
  `github.com/grpc-ecosystem/grpc-gateway/v2`, `github.com/cenkalti/backoff/v7`,
  `github.com/cespare/xxhash/v2`, `github.com/go-logr/logr` and `stdr`,
  `github.com/google/uuid`, and `golang.org/x/net`, `x/sys` and `x/text`. Exact
  versions are pinned in `go.mod` and verified by `go.sum`; licenses are in
  [`THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md). They are linked even
  when telemetry is off, but no exporter is created and no connection is opened
  unless `VOX_TELEMETRY` is set.

## Residual risks

1. **X11 is not an isolation boundary.** Another client in the same X11 session
   can potentially observe windows, synthetic input, or clipboard ownership.
   Wayland support will require a different, permission-aware insertion design.
2. **Clipboard observers may still see changes.** Vox never calls
   `clipboard.store()` while a transcript is being pasted, but a
   clipboard-history tool may independently record any ownership change.
   Copy in the history window does call `clipboard.store()` on purpose, so a
   clipboard manager keeps the text the user explicitly copied.
   Disable clipboard history for highly sensitive dictation or use the tmux
   path.
3. **Failure artifacts are intentionally retained.** Audio or transcripts needed
   for recovery remain in the private runtime directory after some failures.
   Inspect and delete them after recovery; the login runtime is normally cleared
   at session end. Transcripts also persist outside the runtime directory in
   the transcript history (see 10).
4. **Pinned artifacts still require upstream trust.** Digests prevent unnoticed
   changes but do not prove that CMake, whisper.cpp, the models, CUDA, or drivers
   are free of malicious behavior or vulnerabilities.
5. **Explicit environment overrides are trusted.** `VOX_WHISPER_BIN` and model
   override variables deliberately allow the current user to select different
   local files. Do not set them from untrusted shell configuration.
6. **Context prompts appear in process arguments.** Hotword/context vocabulary is
   passed to whisper.cpp as an argument and may be visible to other processes
   with permission to inspect the user's process list. Do not put secrets in a
   hotword file. The warm whisper-server receives the same prompt over its
   loopback HTTP request instead. Transcripts themselves never appear in
   process arguments: the one-shot LLM polish reads its prompt from a `0600`
   file in a new private `0700` temporary directory that is removed after the
   run, and the warm llama-server receives it over its private Unix socket.
7. **Captured X11 IDs are best-effort.** Closing a destination window during a
   dictation can cause a safe paste failure; X11 cannot provide the stronger
   destination identity guarantees expected from a modern portal.
8. **Warm whisper-server is reachable by other local users.** Any process
   running as the same user can read the token in `warm.json` or connect to
   `llm.sock` while the servers are loaded. The pinned whisper-server accepts
   its path token only as the `--request-path` argument, so the token is also
   in its command line: unless `/proc` is mounted with `hidepid=2`, any other
   local user can read it from `/proc/<pid>/cmdline` (or `ps`) and then call
   `/<token>/inference` to transcribe audio with your loaded model and
   `/<token>/load` to replace that model with any file they can make readable
   to you, both as you; later dictations would then use their model. On a
   shared multi-user machine, set `VOX_WARM=0` to load the models only for
   each dictation. llama-server is not affected: its socket lives in the
   private `0700` runtime directory. The proper fix, left as future work, is
   a small patch to the pinned whisper-server so it reads the prefix from an
   owner-only source such as an environment variable.
9. **The local account is trusted.** Vox does not defend against malware already
   running as the same user, a compromised desktop session, kernel, or driver.
10. **Transcript history persists dictated text.** History is on by default.
    The last 50 transcripts are stored in plaintext in
    `${XDG_DATA_HOME:-~/.local/share}/vox/history.jsonl` (mode `0600`). The file
    survives reboots and ends up in home-directory backups. Delete entries or
    clear it in the history window (`Super+Alt+V`), or run
    `scripts/vox_history.py clear`. Disable it by setting `VOX_HISTORY=0` in the
    desktop session environment (for example `~/.xsessionrc`, then log in again);
    a variable exported in a terminal does not reach the shortcut.
11. **The developer fine-tune is not fully pinned.** `make finetune` is an
    optional developer step, never run by dictation or the other preparation
    scripts. It fetches the S1-mini base model from
    `superwhisper/s1-mini` at immutable revision
    `88f6b15896c73bbb13a3b596e0afe8ea0d5150b4` over HTTPS-only redirects, but
    only `model.safetensors` has a pinned SHA-256; the config, tokenizer, chat
    template, license, and notice files are pinned by that revision alone. Its
    Python packages (`torch`, `transformers`, `peft`, `accelerate`,
    `sentencepiece`, `gguf`) are installed from PyPI by `uv` at their latest
    versions, without version or hash pins, so they carry the trust and
    supply-chain risk of PyPI at the time you run it. Only prebuilt wheels are
    accepted, so no package build or setup script runs during the install, and
    the fine-tune helpers take no paths from the command line.
12. **Content capture sends personal text to the telemetry backend.** With
    `VOX_TELEMETRY` and `VOX_TELEMETRY_CAPTURE_CONTENT=true`, transcripts (the
    raw Whisper text and the S1-mini polish input and output), window titles,
    the destination application, the audio source name and full error messages
    (which can contain local paths) go to whatever OTLP endpoint
    is configured, which may be a hosted service outside the machine. Vox does
    not check where the endpoint is. Keep content capture off for hosted
    backends, or export to a local OpenTelemetry Collector that deletes those
    attributes before forwarding.

## Publication controls

- The public repository starts from a single sanitized root commit. The prior
  development history remains in a separate private repository.
- Public commits use the repository owner's GitHub `noreply` address.
- `main` requires a pull request, an up-to-date successful `test` check, linear
  history, and resolved conversations. The rule includes administrators and
  blocks force-pushes and branch deletion. No external approval is required so
  the solo maintainer can merge after CI passes.
- Private vulnerability reporting, secret scanning, push protection, Dependabot
  alerts, and automated security fixes are enabled.
- Merge commits are disabled and merged branches are deleted automatically.
- Create and sign the `v0.1.0` tag only after reviewing the final public diff.
