package polish

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/yuribodo/vox/internal/asr"
	"github.com/yuribodo/vox/internal/telemetry"
)

// llmServer answers every completion with content over a Unix socket.
func llmServer(t *testing.T, content string) *http.Client {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "llm.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if content == "" {
			http.Error(w, "loading model", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"content":"`+content+`"}`)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

func polishSpan(t *testing.T, content string, capture bool) (tracetest.SpanStub, map[attribute.Key]attribute.Value, string) {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	client := llmServer(t, content)
	transcriber := Transcriber{
		Inner: &fakeTranscriber{text: "run the tests then push it"},
		LLM: &LLM{Binary: "/nonexistent/llama-completion", Model: "/models/s1-mini-vox-q4_k_m.gguf",
			Timeout: 5 * time.Second, Server: func(context.Context) *http.Client { return client }},
		Warn: func(error) {},
	}
	ctx := telemetry.WithContentCapture(context.Background(), capture)
	result, err := transcriber.Transcribe(ctx, asr.Request{AudioPath: "a.wav"})
	if err != nil {
		t.Fatal(err)
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want the polish span", len(spans))
	}
	values := map[attribute.Key]attribute.Value{}
	for _, kv := range spans[0].Attributes {
		values[kv.Key] = kv.Value
	}
	return spans[0], values, result.Text
}

func TestPolishSpanDescribesAcceptedCall(t *testing.T) {
	span, values, text := polishSpan(t, "Run the tests, then push it.", true)
	if span.Name != "chat s1-mini-vox-q4_k_m" || text != "Run the tests, then push it." {
		t.Fatalf("span %q, text %q", span.Name, text)
	}
	for key, want := range map[string]string{
		telemetry.AttrGenAIOperationName: "chat",
		telemetry.AttrGenAIProviderName:  "llama.cpp",
		telemetry.AttrGenAIRequestModel:  "s1-mini-vox-q4_k_m",
	} {
		if got := values[attribute.Key(key)].AsString(); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if !values[telemetry.AttrPolishAccepted].AsBool() || values[telemetry.AttrPolishInputWords].AsInt64() != 6 ||
		values[telemetry.AttrPolishOutputWords].AsInt64() != 6 {
		t.Errorf("accepted/word counts: %v", values)
	}
	if !strings.Contains(values[telemetry.AttrGenAIInputMessages].AsString(), "run the tests then push it") ||
		!strings.Contains(values[telemetry.AttrGenAIOutputMessages].AsString(), "Run the tests, then push it.") {
		t.Errorf("messages missing with content capture: %v", values)
	}
}

func TestPolishSpanRecordsGuardRejectionWithoutContent(t *testing.T) {
	span, values, text := polishSpan(t, "Sure! Here is a detailed plan for running the whole test suite and deploying it.", false)
	if text != "run the tests then push it" {
		t.Fatalf("rejected polish should fall back, got %q", text)
	}
	if values[telemetry.AttrPolishAccepted].AsBool() || values[telemetry.AttrErrorType].AsString() != "guard_invented_words" {
		t.Errorf("want a guard rejection, got %v", values)
	}
	if span.Status.Description != "guard_invented_words" {
		t.Errorf("status %q", span.Status.Description)
	}
	for _, key := range []string{telemetry.AttrGenAIInputMessages, telemetry.AttrGenAIOutputMessages} {
		if _, ok := values[attribute.Key(key)]; ok {
			t.Errorf("%s recorded without content capture", key)
		}
	}
	if len(span.Events) != 0 {
		t.Errorf("error message recorded without content capture: %v", span.Events)
	}
}

func TestPolishSpanMarksWarmFallback(t *testing.T) {
	_, values, text := polishSpan(t, "", false)
	if text != "run the tests then push it" {
		t.Fatalf("failed polish should keep the Whisper text, got %q", text)
	}
	if values[telemetry.AttrWarmUsed].AsBool() || !values[telemetry.AttrWarmFallback].AsBool() {
		t.Errorf("a failed llama-server must not read as used: %v", values)
	}
	if values[telemetry.AttrErrorType].AsString() != "llm_failed" {
		t.Errorf("error.type = %q", values[telemetry.AttrErrorType].AsString())
	}
}

func TestPolishErrorTypeUsesSentinels(t *testing.T) {
	for want, err := range map[string]error{
		"guard_invented_words": fmt.Errorf("polish: rejected, %w", rejection{errInventedWords, "model invented 5 of 9 words"}),
		"guard_dropped_words":  fmt.Errorf("polish: rejected, %w", rejection{errDroppedWords, "model dropped 4 of 6 words"}),
		"empty_output":         fmt.Errorf("polish: %w", errEmptyOutput),
		"timeout":              fmt.Errorf("polish: llama.cpp stopped: %w", context.DeadlineExceeded),
		// A word in the message must not decide the type.
		"llm_failed": errors.New("polish: llama.cpp failed: model dropped from cache, invented path"),
	} {
		if got := polishErrorType(err); got != want {
			t.Errorf("polishErrorType(%q) = %q, want %q", err, got, want)
		}
	}
	if got := fmt.Errorf("polish: rejected, %w", rejection{errDroppedWords, "model dropped 4 of 6 words"}).Error(); got != "polish: rejected, model dropped 4 of 6 words" {
		t.Errorf("message = %q", got)
	}
}
