# Third-party notices

The Vox source repository does not vendor third-party source, binaries, model
weights, fonts, icons, or media. The preparation script downloads the following
components into the gitignored `.local/` directory for local use.

## Downloaded components

| Component | Use | License and attribution |
| --- | --- | --- |
| [whisper.cpp 1.9.1](https://github.com/ggml-org/whisper.cpp/tree/v1.9.1) | Local Whisper inference | MIT; copyright 2023-2026 The ggml authors |
| [Whisper large-v3-turbo](https://huggingface.co/openai/whisper-large-v3-turbo) | Speech-recognition model | MIT; published by OpenAI |
| [whisper.cpp converted models](https://huggingface.co/ggerganov/whisper.cpp) | Q8_0 GGML conversion | MIT; published by the whisper.cpp maintainers |
| [Silero VAD 6.2.0](https://github.com/snakers4/silero-vad) | Voice-activity detection | MIT; copyright 2020-present Silero Team |
| [llama.cpp b11912](https://github.com/ggml-org/llama.cpp/tree/b11912) | Optional local transcript polish | MIT; copyright 2023-2026 The ggml authors |
| [S1-mini by Superwhisper](https://huggingface.co/superwhisper/s1-mini) | Optional transcript-polish model | Apache 2.0 plus a naming term (must be identified as "S1-mini" by "Superwhisper"); copyright 2026 Superwhisper; derived from Qwen3-0.6B, copyright 2024 Alibaba Cloud |
| [CMake 4.1.0](https://cmake.org/download/) | Local build tool | BSD 3-Clause; copyright 2000-2025 Kitware, Inc. and contributors |

The Vox application is written in Go. A distributed Vox executable contains
portions of the Go runtime and standard library under Go's BSD-style license
and must retain its license notice. See the [Go license](https://go.dev/LICENSE).

## Go modules compiled into Vox

The optional telemetry support links these modules into the `vox` executable.
Go downloads them from the module proxy at build time, verified by `go.sum`.
A distributed binary must retain their notices.

| Module | Use | License |
| --- | --- | --- |
| [go.opentelemetry.io/otel](https://github.com/open-telemetry/opentelemetry-go) and its `sdk`, `trace`, `metric`, `log`, `otlptrace`, `otlptracehttp` and `stdouttrace` modules | Tracing API, SDK and exporters | Apache-2.0; OpenTelemetry Authors |
| [go.opentelemetry.io/auto/sdk](https://github.com/open-telemetry/opentelemetry-go-instrumentation) | SDK used by the API for auto-instrumentation | Apache-2.0; OpenTelemetry Authors |
| [go.opentelemetry.io/proto/otlp](https://github.com/open-telemetry/opentelemetry-proto-go) | OTLP protobuf messages | Apache-2.0; OpenTelemetry Authors |
| [google.golang.org/protobuf](https://github.com/protocolbuffers/protobuf-go) | Protobuf encoding | BSD-3-Clause; Google LLC |
| [google.golang.org/grpc](https://github.com/grpc/grpc-go) | Status types used by the OTLP exporter | Apache-2.0; gRPC Authors |
| [google.golang.org/genproto/googleapis](https://github.com/googleapis/go-genproto) | Google API status messages | Apache-2.0; Google LLC |
| [github.com/grpc-ecosystem/grpc-gateway/v2](https://github.com/grpc-ecosystem/grpc-gateway) | OTLP JSON helpers | BSD-3-Clause; gRPC-Gateway Authors |
| [github.com/cenkalti/backoff/v7](https://github.com/cenkalti/backoff) | Export retry backoff | MIT; Cenk Altı |
| [github.com/cespare/xxhash/v2](https://github.com/cespare/xxhash) | Hashing | MIT; Caleb Spare |
| [github.com/go-logr/logr](https://github.com/go-logr/logr), [stdr](https://github.com/go-logr/stdr) | Internal SDK logging | Apache-2.0; logr Authors |
| [github.com/google/uuid](https://github.com/google/uuid) | Identifiers | BSD-3-Clause; Google Inc. |
| [golang.org/x/net](https://cs.opensource.google/go/x/net), [x/sys](https://cs.opensource.google/go/x/sys), [x/text](https://cs.opensource.google/go/x/text) | Networking, system and text support | BSD-3-Clause; The Go Authors |

## Public website

The landing page uses the following npm dependencies. `npm ci` downloads them
into the gitignored `site/node_modules/` directory; they are not committed to
the source repository.

| Component | Use | License and attribution |
| --- | --- | --- |
| [Next.js 16.3.2](https://github.com/vercel/next.js/tree/v16.3.2) | Static site framework and client runtime | MIT; copyright 2025 Vercel, Inc. |
| [React 19.2.8](https://github.com/facebook/react/tree/v19.2.8) | Interactive landing-page controls | MIT; copyright Meta Platforms, Inc. and affiliates |
| [React DOM 19.2.8](https://github.com/facebook/react/tree/v19.2.8) | Browser rendering | MIT; copyright Meta Platforms, Inc. and affiliates |
| [GSAP 3.15.0](https://github.com/greensock/GSAP/tree/3.15.0) | Scroll-linked signal-path animation | GSAP Standard no-charge license; GreenSock, Inc. |
| [Motion 13.1.1](https://github.com/motiondivision/motion/tree/v13.1.1) | Spring and pointer interactions | MIT; copyright Motion contributors |
| [Manrope 5.3.0](https://fontsource.org/fonts/manrope) | Variable interface typeface, self-hosted with Fontsource | SIL Open Font License 1.1; Manrope contributors |
| [IBM Plex Mono 5.3.0](https://fontsource.org/fonts/ibm-plex-mono) | Monospaced interface typeface, self-hosted with Fontsource | SIL Open Font License 1.1; copyright IBM Corp. |

The deployed static export includes compiled client code from those packages.
A source copy of the main runtime notices lives at
[`site/public/third-party-licenses.txt`](site/public/third-party-licenses.txt).
During the build, a license generator overwrites the exported copy with a
comprehensive file covering every production npm dependency. The notices are
linked from the website footer. TypeScript, ESLint, and their plugins are
development-only tools and are not part of the deployed site.

System components such as PipeWire, GTK, PyGObject, Cinnamon, X11, tmux, CUDA,
and NVIDIA drivers are invoked from the user's installation and are not bundled
with this repository. Their own terms apply independently.

## Distribution rule

The current application source release does not include the downloaded model
or inference components. The public website does include compiled client code
and self-hosted font files together with their required license notices. If a future
release bundles a binary, model, build tool, or more third-party source, it must
also bundle the exact license text and required notices from that pinned
version. This summary is informational; upstream license files control.

Third-party names and marks identify their respective projects and do not imply
endorsement.
