// Package telemetry wires Vox's optional OpenTelemetry tracing.
//
// Telemetry is off unless VOX_TELEMETRY is set. While it is off, Vox installs
// no SDK, opens no network connection, and every span is a no-op. When it is
// on, Vox emits standard OTLP traces to the destination the user configures
// with the usual OTEL_* environment variables, so any OpenTelemetry backend
// (an OpenTelemetry Collector, Jaeger, Grafana Tempo, Arize Phoenix,
// Langfuse, ...) can receive them. Vox never chooses a vendor.
//
// Instrumented packages depend only on the OpenTelemetry API and read the
// global tracer provider through Tracer; only this file touches the SDK.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// ScopeName is the instrumentation scope of every Vox span.
const ScopeName = "github.com/yuribodo/vox"

// Environment variables owned by Vox. Every other setting uses the standard
// OpenTelemetry names (OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_SERVICE_NAME, ...).
const (
	EnvTelemetry         = "VOX_TELEMETRY"
	EnvCaptureContent    = "VOX_TELEMETRY_CAPTURE_CONTENT"
	EnvDestinationApp    = "VOX_TELEMETRY_DESTINATION_APP"
	EnvDestinationTitle  = "VOX_TELEMETRY_DESTINATION_TITLE"
	DefaultTraceEndpoint = "http://localhost:4318/v1/traces"
)

// FlushTimeout bounds how long a Vox command waits for the exporter at exit.
// The desktop controller pastes only after Vox exits, so a slow or missing
// backend must never hold a dictation for long.
const FlushTimeout = time.Second

// Exporter names where spans go.
type Exporter string

const (
	ExporterNone    Exporter = ""
	ExporterOTLP    Exporter = "otlp"
	ExporterConsole Exporter = "console"
)

// Config is the resolved telemetry configuration of one Vox process.
type Config struct {
	Exporter Exporter
	// Endpoint overrides the OTLP traces URL. It is set only when the user
	// configured no OTEL_EXPORTER_OTLP_*ENDPOINT, so data stays on this machine
	// by default.
	Endpoint string
	// CaptureContent adds transcript text and destination window details to
	// spans. It is off by default because both are personal data.
	CaptureContent bool
}

// Enabled reports whether this process exports spans.
func (c Config) Enabled() bool { return c.Exporter != ExporterNone }

// ConfigFromEnv resolves the configuration. An error means the variables are
// invalid; the returned Config is then disabled and Vox keeps working.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	if strings.EqualFold(strings.TrimSpace(getenv("OTEL_SDK_DISABLED")), "true") {
		return Config{}, nil
	}
	var config Config
	switch value := strings.ToLower(strings.TrimSpace(getenv(EnvTelemetry))); value {
	case "", "0", "false", "off", "none":
		return Config{}, nil
	case "1", "true", "on", "otlp":
		config.Exporter = ExporterOTLP
	case "console":
		config.Exporter = ExporterConsole
	default:
		return Config{}, fmt.Errorf("%s=%q is not otlp, console, or off; telemetry stays off", EnvTelemetry, value)
	}
	if config.Exporter == ExporterOTLP {
		protocol := strings.TrimSpace(getenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"))
		if protocol == "" {
			protocol = strings.TrimSpace(getenv("OTEL_EXPORTER_OTLP_PROTOCOL"))
		}
		if protocol != "" && protocol != "http/protobuf" {
			return Config{}, fmt.Errorf("OTLP protocol %q is not supported; Vox sends http/protobuf (use an OpenTelemetry Collector to convert); telemetry stays off", protocol)
		}
		if getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
			config.Endpoint = DefaultTraceEndpoint
		}
	}
	config.CaptureContent = truthy(getenv(EnvCaptureContent))
	return config, nil
}

// Describe summarizes the configuration for `vox doctor` without revealing
// credentials from the endpoint URL or headers.
func (c Config) Describe(getenv func(string) string) string {
	if !c.Enabled() {
		return "off"
	}
	content := "content capture off"
	if c.CaptureContent {
		content = "content capture on"
	}
	if c.Exporter == ExporterConsole {
		return "console (stderr), " + content + describeParent(getenv)
	}
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")
	}
	if endpoint != "" {
		endpoint = redactURL(endpoint)
	} else {
		// The SDK appends the signal path to the base endpoint.
		endpoint = strings.TrimRight(redactURL(getenv("OTEL_EXPORTER_OTLP_ENDPOINT")), "/") + "/v1/traces"
	}
	return "otlp http/protobuf to " + endpoint + ", " + content + describeParent(getenv)
}

// describeParent explains an inherited TRACEPARENT. The SDK follows the
// parent's sampling decision, so an unsampled parent (a shell started by
// another instrumented tool, for example) silently drops every Vox span.
func describeParent(getenv func(string) string) string {
	parent := strings.TrimSpace(getenv("TRACEPARENT"))
	if parent == "" {
		return ""
	}
	note := ", continues the trace in TRACEPARENT"
	if strings.HasSuffix(parent, "-00") && strings.TrimSpace(getenv("OTEL_TRACES_SAMPLER")) == "" {
		note += " (not sampled there, so no spans are recorded; unset TRACEPARENT or set OTEL_TRACES_SAMPLER=always_on)"
	}
	return note
}

func truthy(value string) bool {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, "true") || value == "1"
}

func redactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "a configured endpoint"
	}
	return parsed.Scheme + "://" + parsed.Host + parsed.Path
}

// Setup installs the global tracer provider and propagators when telemetry is
// enabled. The returned function flushes and stops the SDK within
// FlushTimeout; it is safe to call when telemetry is disabled.
func Setup(ctx context.Context, config Config, version string, diagnostics io.Writer) (func() error, error) {
	if !config.Enabled() {
		return func() error { return nil }, nil
	}
	exporter, err := newExporter(ctx, config, diagnostics)
	if err != nil {
		return func() error { return nil }, fmt.Errorf("create %s exporter: %w", config.Exporter, err)
	}
	// Host and process detectors are left out on purpose: they identify the
	// machine. Users add such attributes with OTEL_RESOURCE_ATTRIBUTES.
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", "vox"),
			attribute.String("service.version", version),
		),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
	)
	if err != nil && res == nil {
		return func() error { return nil }, fmt.Errorf("build telemetry resource: %w", err)
	}
	// The batch processor keeps exports off the dictation path; Shutdown
	// flushes them before the short-lived process exits.
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		fmt.Fprintf(diagnostics, "vox: telemetry: %v\n", err)
	}))
	return func() error {
		// A fresh context: the command context is cancelled by Ctrl-C, and
		// the spans describing that interruption should still be flushed.
		flushCtx, cancel := context.WithTimeout(context.Background(), FlushTimeout)
		defer cancel()
		return provider.Shutdown(flushCtx)
	}, nil
}

func newExporter(ctx context.Context, config Config, diagnostics io.Writer) (sdktrace.SpanExporter, error) {
	switch config.Exporter {
	case ExporterConsole:
		// stdout carries transcripts for `vox transcribe`; spans go to stderr.
		return stdouttrace.New(stdouttrace.WithWriter(diagnostics), stdouttrace.WithPrettyPrint())
	case ExporterOTLP:
		// otlptracehttp reads every OTEL_EXPORTER_OTLP_* variable itself
		// (endpoint, headers, timeout, compression, TLS certificates).
		var options []otlptracehttp.Option
		if config.Endpoint != "" {
			options = append(options, otlptracehttp.WithEndpointURL(config.Endpoint))
		}
		return otlptracehttp.New(ctx, options...)
	default:
		return nil, errors.New("unknown exporter")
	}
}

// Tracer returns Vox's tracer from the global provider: a no-op until Setup
// installs the SDK.
func Tracer() trace.Tracer {
	return otel.Tracer(ScopeName)
}

// ContextFromEnvironment continues a trace whose W3C context a parent process
// placed in TRACEPARENT/TRACESTATE/BAGGAGE, as described by the
// OpenTelemetry "environment variables as context propagation carriers"
// specification. Without Setup the global propagator is a no-op.
func ContextFromEnvironment(ctx context.Context, getenv func(string) string) context.Context {
	carrier := propagation.MapCarrier{}
	for key, name := range map[string]string{"traceparent": "TRACEPARENT", "tracestate": "TRACESTATE", "baggage": "BAGGAGE"} {
		if value := getenv(name); value != "" && len(value) <= 8192 {
			carrier[key] = value
		}
	}
	return otel.GetTextMapPropagator().Extract(ctx, carrier)
}

type captureContentKey struct{}

// WithContentCapture records in ctx whether spans may carry personal content.
func WithContentCapture(ctx context.Context, enabled bool) context.Context {
	return context.WithValue(ctx, captureContentKey{}, enabled)
}

// CaptureContent reports whether spans may carry personal content.
func CaptureContent(ctx context.Context) bool {
	enabled, _ := ctx.Value(captureContentKey{}).(bool)
	return enabled
}

// Fail marks span as failed with a low-cardinality error type. The full error
// message, which can contain local paths, becomes an exception event only
// when content capture is on.
func Fail(ctx context.Context, span trace.Span, errorType string, err error) {
	if err == nil {
		return
	}
	span.SetAttributes(attribute.String(AttrErrorType, errorType))
	span.SetStatus(codes.Error, errorType)
	if CaptureContent(ctx) {
		span.RecordError(err)
	}
}

// Label makes an untrusted short string safe to attach to a span: control
// characters are dropped, whitespace is collapsed, and it is capped at 256
// bytes on a rune boundary.
func Label(value string) string {
	var builder strings.Builder
	space := false
	for _, r := range strings.TrimSpace(value) {
		if unicode.IsSpace(r) {
			if !space {
				builder.WriteByte(' ')
			}
			space = true
			continue
		}
		if r == utf8.RuneError || unicode.IsControl(r) {
			continue
		}
		space = false
		builder.WriteRune(r)
	}
	label := builder.String()
	const maximum = 256
	if len(label) <= maximum {
		return label
	}
	cut := maximum
	for cut > 0 && !utf8.RuneStart(label[cut]) {
		cut--
	}
	return label[:cut]
}
