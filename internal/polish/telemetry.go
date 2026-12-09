package polish

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/yuribodo/vox/internal/telemetry"
)

// modelName is the GGUF file name without its extension, so a trace tells the
// developer fine-tune (s1-mini-vox-q4_k_m) from the base model.
func modelName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".gguf")
}

// tracedPolish runs the LLM pass inside a GenAI chat span. With telemetry off
// the span is a no-op.
func (t Transcriber) tracedPolish(ctx context.Context, text string) (string, error) {
	model := modelName(t.LLM.Model)
	ctx, span := telemetry.Tracer().Start(ctx, "chat "+model,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String(telemetry.AttrGenAIOperationName, "chat"),
			attribute.String(telemetry.AttrGenAIProviderName, "llama.cpp"),
			attribute.String(telemetry.AttrGenAIRequestModel, model),
			attribute.String(telemetry.AttrGenAIOutputType, "text"),
			attribute.Int(telemetry.AttrPolishInputWords, len(strings.Fields(text))),
		),
	)
	defer span.End()
	capture := telemetry.CaptureContent(ctx)
	if capture {
		span.SetAttributes(attribute.String(telemetry.AttrGenAIInputMessages, telemetry.Messages("user", text, "")))
	}

	started := time.Now()
	polished, err := t.LLM.Polish(ctx, text)
	span.SetAttributes(
		attribute.Float64(telemetry.AttrPolishLatencyMS, telemetry.Milliseconds(time.Since(started))),
		attribute.Bool(telemetry.AttrPolishAccepted, err == nil),
	)
	if err != nil {
		telemetry.Fail(ctx, span, polishErrorType(err), err)
		return "", err
	}
	span.SetAttributes(attribute.Int(telemetry.AttrPolishOutputWords, len(strings.Fields(polished))))
	if capture {
		span.SetAttributes(attribute.String(telemetry.AttrGenAIOutputMessages, telemetry.Messages("assistant", polished, "stop")))
	}
	return polished, nil
}

// polishErrorType is a low-cardinality error.type for a failed polish. The
// guard's rejections are the ones worth counting: they say the model invented
// or dropped words.
func polishErrorType(err error) string {
	message := err.Error()
	switch {
	case strings.Contains(message, "invented"):
		return "guard_invented_words"
	case strings.Contains(message, "dropped"):
		return "guard_dropped_words"
	case strings.Contains(message, "returned nothing"):
		return "empty_output"
	case strings.Contains(message, "deadline exceeded"):
		return "timeout"
	default:
		return "llm_failed"
	}
}
