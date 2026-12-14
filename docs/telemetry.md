# Telemetry (OpenTelemetry)

Vox can describe each dictation as an OpenTelemetry trace. It is **off by
default**. When you turn it on, you choose where the spans go: a local
collector, Jaeger, Arize Phoenix, Langfuse, LangSmith or anything else that accepts
OTLP. Vox ships no backend and sends nothing anywhere on its own.

Transcript text and window titles are a second, separate opt-in.

## Turn it on

```bash
export VOX_TELEMETRY=otlp                                 # or console
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318  # optional
vox doctor                                                # shows the result
```

For the desktop shortcut, put the `VOX_` variables in `~/.config/vox/env`, one
`NAME=value` per line. The shortcut reads that file on every press, so a change
applies to the next dictation without logging out. It does not read your shell
profile, and Cinnamon only picks up session files such as `~/.xprofile` at
login. `OTEL_*` variables are not read from that file; Vox's default endpoint
is `http://localhost:4318`.

| Variable | Default | Effect |
| --- | --- | --- |
| `VOX_TELEMETRY` | off | `otlp` exports over OTLP/HTTP protobuf; `console` prints spans to stderr; `off` disables |
| `OTEL_TRACES_EXPORTER` | | Read only when `VOX_TELEMETRY` is on: `none` turns telemetry off; `otlp` or `console` picks the exporter when `VOX_TELEMETRY` is just `true`/`on`/`1` (an explicit `VOX_TELEMETRY=otlp` or `console` wins); any other value is an error and telemetry stays off |
| `VOX_TELEMETRY_CAPTURE_CONTENT` | off | `true` adds transcript text, the destination app and window title, the audio source name and full error messages |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://localhost:4318` | Base URL; Vox appends `/v1/traces` |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | | Full traces URL, used as is |
| `OTEL_EXPORTER_OTLP_HEADERS` | | Authentication headers, for example `Authorization=Basic ...` |
| `OTEL_EXPORTER_OTLP_TIMEOUT`, `_COMPRESSION`, `_CERTIFICATE` | SDK defaults | Read by the OpenTelemetry SDK |
| `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SERVICE_NAME` | `service.name=vox` | Extra resource attributes, such as `deployment.environment.name=personal` |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | always on, even under an unsampled parent | Standard sampler settings; setting one replaces Vox's default |
| `OTEL_SDK_DISABLED` | | `true` turns telemetry off whatever else is set |
| `TRACEPARENT`, `TRACESTATE`, `BAGGAGE` | | A parent process's W3C trace context; `vox transcribe` and `vox benchmark` continue that trace |
| `VOX_TELEMETRY_PROPAGATE` | off | `true` makes every command, including `toggle` and `cancel`, continue the trace in `TRACEPARENT` |

A global `OTEL_EXPORTER_OTLP_ENDPOINT` alone never turns Vox telemetry on, so
a variable meant for another tool cannot start exporting your dictations.

Only `http/protobuf` is supported. `grpc` or `http/json` in
`OTEL_EXPORTER_OTLP_PROTOCOL` is reported as an error and telemetry stays off;
put an [OpenTelemetry Collector](https://opentelemetry.io/docs/collector/) in
front of a backend that needs another protocol.

An invalid setting never stops a dictation. Vox prints one `vox: telemetry:`
line and keeps working. Spans are exported in a batch when the command ends,
with a 250 ms limit and no retries, so an unreachable backend delays the desktop
paste by at most a quarter of a second. When the limit is hit, Vox says that the export to the
endpoint (shown without credentials) did not finish and that the unsent spans
were dropped. A telemetry warning is printed before the command's own error,
so the Flow Bar still shows the real error.

`console` is meant for the command line, such as `vox transcribe` in a
terminal. The desktop shortcut sends stderr to its own log and shows only the
last line in the Flow Bar, so use `otlp` there.

A `TRACEPARENT` in the environment usually comes from an unrelated ancestor
process, such as a shell started by another instrumented tool or agent. So only
the scripted commands, `vox transcribe` and `vox benchmark`, continue it;
`vox toggle` and `vox cancel` start their own traces unless you set
`VOX_TELEMETRY_PROPAGATE=true`. Vox also records spans when that parent is not
sampled, because you opted in with `VOX_TELEMETRY`. If you set a
`parentbased_*` value in `OTEL_TRACES_SAMPLER`, the SDK follows the parent's
decision instead and may record nothing; `vox doctor` says so.

## What a dictation looks like

A desktop or `vox toggle` dictation runs as two processes, one per shortcut
press. The first records `vox.recording.start` and stores its span context in
`recording.json`. The second emits the dictation, linked back to the start:

```
vox.dictation                        root; starts when recording started
├── vox.recording                    how long you spoke
├── generate_content <model>         whisper.cpp inference (GenAI conventions)
├── chat <model>                     S1-mini polish, when installed
└── vox.output.write | vox.insert.tmux
```

`vox cancel` emits `vox.dictation` with outcome `cancelled`. `vox transcribe`
emits the two inference spans alone. `vox benchmark` emits `vox.benchmark`
with one `vox.benchmark.sample` per sample and mode, each holding its
inference span and evaluation events.

The X11 paste happens in the desktop scripts after `vox` exits, so it is not
part of the trace.

### Attributes

Always recorded, never personal:

| Attribute | Span | Meaning |
| --- | --- | --- |
| `vox.dictation.outcome` | `vox.dictation` | `written`, `inserted` or `cancelled` |
| `error.type` | any | Low-cardinality failure: `recording_start_failed`, `recording_stop_failed`, `recording_unusable`, `transcription_failed`, `transcription_empty`, `write_failed`, `insert_failed`, `cancel_failed`, `asr_failed`, `dictation_failed` (any other failure); on the polish span `guard_invented_words`, `guard_dropped_words`, `empty_output`, `timeout` or `llm_failed`, after which Vox keeps the Whisper text |
| `vox.destination.kind` | `vox.dictation` | `file` or `tmux` |
| `vox.audio.duration_ms` | `vox.recording`, inference | Audio length |
| `gen_ai.operation.name` | inference | `generate_content` for Whisper, `chat` for the polish |
| `gen_ai.provider.name` | inference | `whisper.cpp` or `llama.cpp` |
| `gen_ai.request.model` | inference | The model file name without its extension, for example `large-v3-turbo-q8_0`, or `s1-mini-vox-q4_k_m` for the fine-tune and `s1-mini-q4_k_m` for the base model. If you rename a model file, the new name is what gets recorded |
| `gen_ai.output.type` | inference | `text` |
| `vox.asr.language`, `vox.asr.vad`, `vox.asr.context_prompt`, `vox.asr.vocabulary` | Whisper | Decoder language, VAD on, any initial prompt used, user vocabulary used |
| `vox.asr.latency_ms`, `vox.asr.model_load_ms`, `vox.asr.inference_ms`, `vox.asr.real_time_factor` | inference | whisper.cpp timings |
| `vox.transcript.characters`, `vox.transcript.words` | Whisper | Raw transcript size, not its content |
| `vox.warm.used`, `vox.warm.wait_ms` | Whisper, polish | Whether a warm whisper-server or llama-server did the work, and how long Vox waited for it to finish loading |
| `vox.warm.fallback` | Whisper, polish | `true` when the warm server was ready but failed, so a one-shot process did the work; `vox.warm.used` is then `false` |
| `vox.polish.latency_ms`, `vox.polish.input_words`, `vox.polish.output_words` | polish | Polish time and text size before and after |
| `vox.polish.accepted` | polish | `false` when the guard or the model failed and the Whisper text was kept |
| `vox.benchmark.samples` | `vox.benchmark` | Number of samples in the manifest |
| `vox.benchmark.sample.category` | benchmark sample | The category from your manifest, such as `technical-vocabulary`; it is your own text, so keep it free of personal details |
| `vox.benchmark.mode` | benchmark sample | `greedy`, `polished` or `hotwords` |

Only with `VOX_TELEMETRY_CAPTURE_CONTENT=true`:

| Attribute | Span | Meaning |
| --- | --- | --- |
| `gen_ai.output.messages` | inference | The Whisper transcript, or the polished text, in the GenAI output-messages JSON shape |
| `gen_ai.input.messages` | polish | The cleaned Whisper text sent to S1-mini |
| `vox.destination.app` | `vox.dictation` | X11 window class of the target window, such as `firefox` |
| `vox.destination.title` | `vox.dictation` | Target window title, such as `Inbox - Gmail — Mozilla Firefox` |
| `vox.audio.source` | `vox.dictation` | PipeWire source name |
| `exception` event | any failed span | The full error message, which can contain local paths |
| `vox.benchmark.sample.id` | benchmark sample | The sample ID from your manifest |

Destination values are cut to 256 bytes with control characters removed. The
desktop controller reads the class with `xprop` when it is installed.

Benchmarks add `gen_ai.evaluation.result` events to each sample with
`gen_ai.evaluation.name` `vox.word_error_rate`, `vox.term_recall`,
`vox.identifier_accuracy` or `vox.hallucination`, plus `score.value` and
`score.label`. Backends that understand GenAI evaluations can chart them per
model and Vox version.

No host name, user name, process ID or file path is ever added. Add such
resource attributes yourself with `OTEL_RESOURCE_ATTRIBUTES` if you want them.

## Recipes

### Look at the spans

```bash
VOX_TELEMETRY=console vox transcribe sample.wav
```

### Jaeger

```bash
docker run --rm -p 127.0.0.1:16686:16686 -p 127.0.0.1:4318:4318 jaegertracing/jaeger:2.23.0
VOX_TELEMETRY=otlp vox ...
```

Traces appear at http://localhost:16686 under the service `vox`.

### OpenTelemetry Collector

Point Vox at a local collector and let it fan out, filter or redact before
anything leaves the machine:

```yaml
receivers:
  otlp:
    protocols:
      http:
        endpoint: 127.0.0.1:4318
processors:
  attributes/drop-content:
    actions:
      - { key: gen_ai.output.messages, action: delete }
      - { key: vox.destination.title, action: delete }
exporters:
  otlphttp:
    endpoint: https://your-backend.example.com
service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [attributes/drop-content]
      exporters: [otlphttp]
```

### Arize Phoenix

[Phoenix](https://github.com/Arize-ai/phoenix) reads the GenAI attributes and
shows the transcript as model output.

```bash
docker run --rm -p 127.0.0.1:6006:6006 arizephoenix/phoenix:version-22.3.0
export VOX_TELEMETRY=otlp
export OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://localhost:6006/v1/traces
```

### Langfuse

```bash
export VOX_TELEMETRY=otlp
export OTEL_EXPORTER_OTLP_ENDPOINT=https://cloud.langfuse.com/api/public/otel
export OTEL_EXPORTER_OTLP_HEADERS="Authorization=Basic $(printf '%s' "$LANGFUSE_PUBLIC_KEY:$LANGFUSE_SECRET_KEY" | base64 -w0)"
```

### LangSmith

LangSmith maps the `gen_ai.*` attributes to its run fields (model, output
messages, token usage).

```bash
export VOX_TELEMETRY=otlp
export OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=https://api.smith.langchain.com/otel/v1/traces
export OTEL_EXPORTER_OTLP_HEADERS="x-api-key=$LANGSMITH_API_KEY,Langsmith-Project=vox"
```

Use `https://eu.api.smith.langchain.com/otel/v1/traces` for the EU region.

Anything you send to a hosted backend leaves your machine. Leave
`VOX_TELEMETRY_CAPTURE_CONTENT` off unless you accept that your transcripts
and window titles are stored there.

## Design notes

- **Standard SDK, explicit opt-in.** Vox uses the official OpenTelemetry Go
  SDK and its OTLP/HTTP exporter, so every `OTEL_*` variable behaves as
  documented upstream. The instrumented packages use only the API; with
  telemetry off they get a no-op tracer.
- **GenAI semantic conventions.** Inference follows the OpenTelemetry GenAI
  conventions (`gen_ai.*`), which are still in development. Speech to text is
  recorded as `generate_content` with text output, the same choice as
  Microsoft.Extensions.AI's speech-to-text instrumentation.
- **Content off by default.** Like the OpenTelemetry GenAI instrumentations,
  OpenLLMetry, OpenInference and the Vercel AI SDK, Vox records message
  content only when asked.
- **A linked trace per dictation.** The stop process starts the
  `vox.dictation` root span at the recorded start time, in its own trace, and
  links it to the start process's `vox.recording.start` span, which is a
  separate trace, instead of forging span IDs across processes.
- **Environment propagation.** `TRACEPARENT` follows the OpenTelemetry
  environment-variable carrier specification, so a script that calls Vox can
  place it inside its own trace.

The SDK adds about 17 MB to the binary and about 2 ms to process start.
Measured with Go 1.26 on linux/amd64: `net/http` and TLS add about 2.5 MB,
the SDK and console exporter about 0.7 MB, the OTLP protobuf messages about
2.5 MB, and the gRPC, genproto and grpc-gateway packages that the upstream
OTLP/HTTP exporter imports for status and retry types about 7.5 MB, even
though Vox never speaks gRPC. The rest is exporter and SDK code that links
once Vox calls it. Building with `-ldflags="-s -w"` drops debug symbols and
shrinks the whole binary by about a third. There
are no metrics or logs signals yet.
