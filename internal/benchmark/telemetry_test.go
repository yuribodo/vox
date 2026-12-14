package benchmark

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/yuribodo/vox/internal/asr"
	"github.com/yuribodo/vox/internal/telemetry"
)

type fixedTranscriber string

func (f fixedTranscriber) Transcribe(context.Context, asr.Request) (asr.Result, error) {
	return asr.Result{Text: string(f)}, nil
}

func TestRunRecordsEvaluationEvents(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	audio := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(audio, []byte("not inspected by the fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{Samples: []Sample{{ID: "private-name", Category: "code", Audio: audio, Expected: "run go test", RequiredTerms: []string{"go"}}}}
	Run(context.Background(), fixedTranscriber("run go tests"), nil, manifest)

	var sample tracetest.SpanStub
	for _, span := range exporter.GetSpans() {
		if span.Name == "vox.benchmark.sample" {
			sample = span
		}
	}
	scores := map[string]string{}
	for _, event := range sample.Events {
		if event.Name != telemetry.EventGenAIEvaluationResult {
			continue
		}
		var name, label string
		for _, kv := range event.Attributes {
			switch string(kv.Key) {
			case telemetry.AttrGenAIEvaluationName:
				name = kv.Value.AsString()
			case telemetry.AttrGenAIEvaluationScoreLabel:
				label = kv.Value.AsString()
			}
		}
		scores[name] = label
	}
	want := map[string]string{"vox.word_error_rate": "fail", "vox.term_recall": "pass", "vox.identifier_accuracy": "pass", "vox.hallucination": "pass"}
	for name, label := range want {
		if scores[name] != label {
			t.Errorf("%s = %q, want %q (all: %v)", name, scores[name], label, scores)
		}
	}
	for _, kv := range sample.Attributes {
		if string(kv.Key) == telemetry.AttrBenchmarkSampleID {
			t.Fatal("sample ID exported without content capture")
		}
	}
}
