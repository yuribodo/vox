package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestConfigFromEnvIsOffByDefault(t *testing.T) {
	config, err := ConfigFromEnv(env(map[string]string{
		// A collector configured for other programs must not enable Vox.
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled() || config.CaptureContent {
		t.Fatalf("telemetry enabled without opt-in: %+v", config)
	}
}

func TestConfigFromEnv(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{name: "otlp defaults to localhost", env: map[string]string{EnvTelemetry: "otlp"}, want: Config{Exporter: ExporterOTLP, Endpoint: DefaultTraceEndpoint}},
		{name: "true means otlp", env: map[string]string{EnvTelemetry: "TRUE"}, want: Config{Exporter: ExporterOTLP, Endpoint: DefaultTraceEndpoint}},
		{name: "user endpoint wins", env: map[string]string{EnvTelemetry: "otlp", "OTEL_EXPORTER_OTLP_ENDPOINT": "http://phoenix:6006"}, want: Config{Exporter: ExporterOTLP}},
		{name: "traces endpoint wins", env: map[string]string{EnvTelemetry: "otlp", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://phoenix:6006/v1/traces"}, want: Config{Exporter: ExporterOTLP}},
		{name: "console", env: map[string]string{EnvTelemetry: "console", EnvCaptureContent: "true"}, want: Config{Exporter: ExporterConsole, CaptureContent: true}},
		{name: "capture accepts 1", env: map[string]string{EnvTelemetry: "otlp", EnvCaptureContent: "1"}, want: Config{Exporter: ExporterOTLP, Endpoint: DefaultTraceEndpoint, CaptureContent: true}},
		{name: "capture rejects yes", env: map[string]string{EnvTelemetry: "otlp", EnvCaptureContent: "yes"}, want: Config{Exporter: ExporterOTLP, Endpoint: DefaultTraceEndpoint}},
		{name: "off", env: map[string]string{EnvTelemetry: "off", EnvCaptureContent: "true"}, want: Config{}},
		{name: "sdk disabled wins", env: map[string]string{EnvTelemetry: "otlp", "OTEL_SDK_DISABLED": "true"}, want: Config{}},
		{name: "unknown exporter", env: map[string]string{EnvTelemetry: "datadog"}, wantErr: true},
		{name: "grpc unsupported", env: map[string]string{EnvTelemetry: "otlp", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, wantErr: true},
		{name: "http protobuf accepted", env: map[string]string{EnvTelemetry: "otlp", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": "http/protobuf"}, want: Config{Exporter: ExporterOTLP, Endpoint: DefaultTraceEndpoint}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ConfigFromEnv(env(tc.env))
			if tc.wantErr {
				if err == nil || got.Enabled() {
					t.Fatalf("expected a disabled config and an error, got %+v, %v", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDescribeHidesCredentials(t *testing.T) {
	getenv := env(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "https://user:secret@example.com/api/public/otel?token=abc",
	})
	got := Config{Exporter: ExporterOTLP}.Describe(getenv)
	if strings.Contains(got, "secret") || strings.Contains(got, "token") {
		t.Fatalf("description leaks credentials: %q", got)
	}
	if !strings.Contains(got, "https://example.com/api/public/otel/v1/traces") {
		t.Fatalf("unexpected description: %q", got)
	}
	if got := (Config{}).Describe(getenv); got != "off" {
		t.Fatalf("got %q", got)
	}
}

func TestDescribeWarnsAboutUnsampledParent(t *testing.T) {
	unsampled := "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-00"
	got := Config{Exporter: ExporterConsole}.Describe(env(map[string]string{"TRACEPARENT": unsampled}))
	if !strings.Contains(got, "no spans are recorded") {
		t.Fatalf("missing warning: %q", got)
	}
	got = Config{Exporter: ExporterConsole}.Describe(env(map[string]string{
		"TRACEPARENT": unsampled, "OTEL_TRACES_SAMPLER": "always_on",
	}))
	if strings.Contains(got, "no spans") || !strings.Contains(got, "continues the trace") {
		t.Fatalf("unexpected description: %q", got)
	}
}

func TestLabel(t *testing.T) {
	cases := map[string]string{
		"  Firefox  ":               "Firefox",
		"line\nbreak\ttab":          "line break tab",
		"bell\a and \x1b[31mescape": "bell and [31mescape",
		strings.Repeat("é", 200):    strings.Repeat("é", 128),
	}
	for input, want := range cases {
		if got := Label(input); got != want {
			t.Errorf("Label(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestContentCaptureDefaultsOff(t *testing.T) {
	ctx := context.Background()
	if CaptureContent(ctx) {
		t.Fatal("content capture on without opt-in")
	}
	if !CaptureContent(WithContentCapture(ctx, true)) {
		t.Fatal("content capture not propagated")
	}
}

func TestSetupDisabledInstallsNothing(t *testing.T) {
	before := otel.GetTracerProvider()
	shutdown, err := Setup(context.Background(), Config{}, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(); err != nil {
		t.Fatal(err)
	}
	if otel.GetTracerProvider() != before {
		t.Fatal("disabled telemetry replaced the global tracer provider")
	}
	if _, span := Tracer().Start(context.Background(), "noop"); span.SpanContext().IsValid() {
		t.Fatal("disabled telemetry produced a recording span")
	}
}

func TestSetupExportsOTLPAndContinuesEnvironmentTrace(t *testing.T) {
	var mu sync.Mutex
	var requests []*collectortrace.ExportTraceServiceRequest
	var contentTypes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		request := &collectortrace.ExportTraceServiceRequest{}
		if err := proto.Unmarshal(body, request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, request)
		contentTypes = append(contentTypes, r.Header.Get("Content-Type"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(nil)
	}))
	defer server.Close()

	previousProvider := otel.GetTracerProvider()
	previousPropagator := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=test")

	shutdown, err := Setup(context.Background(), Config{Exporter: ExporterOTLP, Endpoint: server.URL + "/v1/traces"}, "9.9.9", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	const parentTrace = "4bf92f3577b34da6a3ce929d0e0e4736"
	ctx := ContextFromEnvironment(context.Background(), env(map[string]string{
		"TRACEPARENT": "00-" + parentTrace + "-00f067aa0ba902b7-01",
	}))
	_, span := Tracer().Start(ctx, "vox.test")
	span.End()
	if err := shutdown(); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 1 {
		t.Fatalf("got %d export requests", len(requests))
	}
	if contentTypes[0] != "application/x-protobuf" {
		t.Fatalf("content type %q", contentTypes[0])
	}
	resourceSpans := requests[0].GetResourceSpans()[0]
	resourceAttributes := map[string]string{}
	for _, attribute := range resourceSpans.GetResource().GetAttributes() {
		resourceAttributes[attribute.GetKey()] = attribute.GetValue().GetStringValue()
	}
	for key, want := range map[string]string{
		"service.name":                "vox",
		"service.version":             "9.9.9",
		"deployment.environment.name": "test",
	} {
		if got := resourceAttributes[key]; got != want {
			t.Errorf("resource %s = %q, want %q", key, got, want)
		}
	}
	if _, ok := resourceAttributes["host.name"]; ok {
		t.Error("host.name must not be exported by default")
	}
	scopeSpans := resourceSpans.GetScopeSpans()[0]
	if scopeSpans.GetScope().GetName() != ScopeName {
		t.Fatalf("scope %q", scopeSpans.GetScope().GetName())
	}
	exported := scopeSpans.GetSpans()[0]
	if exported.GetName() != "vox.test" {
		t.Fatalf("span %q", exported.GetName())
	}
	if got := strings.ToLower(hexString(exported.GetTraceId())); got != parentTrace {
		t.Fatalf("trace %s did not continue TRACEPARENT %s", got, parentTrace)
	}
}

func hexString(data []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(data)*2)
	for _, b := range data {
		out = append(out, digits[b>>4], digits[b&0x0f])
	}
	return string(out)
}
