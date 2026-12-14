package asr

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/yuribodo/vox/internal/telemetry"
)

type fakeTranscriber struct {
	result Result
	err    error
}

func (f fakeTranscriber) Transcribe(context.Context, Request) (Result, error) {
	return f.result, f.err
}

func recordSpans(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return exporter
}

func attributes(span tracetest.SpanStub) map[attribute.Key]attribute.Value {
	values := map[attribute.Key]attribute.Value{}
	for _, kv := range span.Attributes {
		values[kv.Key] = kv.Value
	}
	return values
}

func TestWhisperModelInfo(t *testing.T) {
	info := DefaultWhisperCPPConfig("/vox").ModelInfo()
	want := ModelInfo{Provider: "whisper.cpp", Model: "large-v3-turbo-q8_0", Language: "en", VAD: true}
	if info != want {
		t.Fatalf("got %+v, want %+v", info, want)
	}
}

func TestInstrumentRecordsMetricsWithoutContentByDefault(t *testing.T) {
	exporter := recordSpans(t)
	result := Result{
		Text:             "Review this function.",
		AudioDuration:    2 * time.Second,
		Latency:          900 * time.Millisecond,
		ModelLoadLatency: 300 * time.Millisecond,
		InferenceLatency: 600 * time.Millisecond,
		RealTimeFactor:   0.3,
	}
	transcriber := Instrument(fakeTranscriber{result: result}, ModelInfo{Provider: "whisper.cpp", Model: "large-v3-turbo-q8_0", Language: "en", VAD: true})
	got, err := transcriber.Transcribe(context.Background(), Request{AudioPath: "a.wav", HotwordsPath: "terms.txt"})
	if err != nil || got != result {
		t.Fatalf("wrapper changed the result: %+v, %v", got, err)
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("got %d spans", len(spans))
	}
	if spans[0].Name != "generate_content large-v3-turbo-q8_0" {
		t.Fatalf("span name %q", spans[0].Name)
	}
	values := attributes(spans[0])
	for key, want := range map[string]any{
		telemetry.AttrGenAIOperationName: "generate_content",
		telemetry.AttrGenAIProviderName:  "whisper.cpp",
		telemetry.AttrGenAIRequestModel:  "large-v3-turbo-q8_0",
		telemetry.AttrASRContextPrompt:   true,
		telemetry.AttrAudioDurationMS:    2000.0,
		telemetry.AttrASRInferenceMS:     600.0,
		telemetry.AttrASRRealTimeFactor:  0.3,
		telemetry.AttrTranscriptWords:    int64(3),
		telemetry.AttrTranscriptChars:    int64(21),
	} {
		if got := values[attribute.Key(key)].AsInterface(); got != want {
			t.Errorf("%s = %#v, want %#v", key, got, want)
		}
	}
	if _, ok := values[telemetry.AttrGenAIOutputMessages]; ok {
		t.Fatal("transcript exported without content capture")
	}
}

func TestInstrumentCapturesContentOnlyWhenEnabled(t *testing.T) {
	exporter := recordSpans(t)
	transcriber := Instrument(fakeTranscriber{result: Result{Text: `Say "hi"`}}, ModelInfo{Model: "m"})
	ctx := telemetry.WithContentCapture(context.Background(), true)
	if _, err := transcriber.Transcribe(ctx, Request{}); err != nil {
		t.Fatal(err)
	}
	got := attributes(exporter.GetSpans()[0])[telemetry.AttrGenAIOutputMessages].AsString()
	want := `[{"role":"assistant","parts":[{"type":"text","content":"Say \"hi\""}],"finish_reason":"stop"}]`
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestInstrumentRecordsFailureWithoutMessage(t *testing.T) {
	exporter := recordSpans(t)
	transcriber := Instrument(fakeTranscriber{err: errors.New("whisper.cpp failed: /home/someone/secret.wav")}, ModelInfo{})
	if _, err := transcriber.Transcribe(context.Background(), Request{}); err == nil {
		t.Fatal("expected error")
	}
	span := exporter.GetSpans()[0]
	if got := attributes(span)[telemetry.AttrErrorType].AsString(); got != "asr_failed" {
		t.Fatalf("error.type = %q", got)
	}
	if span.Status.Description != "asr_failed" || len(span.Events) != 0 {
		t.Fatalf("failure leaked detail: %+v %+v", span.Status, span.Events)
	}
	for _, kv := range span.Attributes {
		if strings.Contains(kv.Value.Emit(), "secret") {
			t.Fatalf("attribute %s leaked the error message", kv.Key)
		}
	}
}
