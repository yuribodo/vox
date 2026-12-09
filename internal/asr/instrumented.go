package asr

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/yuribodo/vox/internal/telemetry"
)

// ModelInfo describes a transcriber for telemetry.
type ModelInfo struct {
	Provider string
	Model    string
	Language string
	VAD      bool
}

// ModelInfo describes this whisper.cpp configuration for telemetry.
func (c WhisperCPPConfig) ModelInfo() ModelInfo {
	model := strings.TrimSuffix(filepath.Base(c.Model), ".bin")
	model = strings.TrimPrefix(model, "ggml-")
	language := c.Language
	if language == "" {
		language = "en"
	}
	return ModelInfo{Provider: "whisper.cpp", Model: model, Language: language, VAD: c.VADModel != ""}
}

// Instrument wraps a transcriber with an OpenTelemetry span per call. With
// telemetry off the span is a no-op and the wrapper adds no measurable cost.
func Instrument(next Transcriber, info ModelInfo) Transcriber {
	return instrumented{next: next, info: info}
}

type instrumented struct {
	next Transcriber
	info ModelInfo
}

func (i instrumented) Transcribe(ctx context.Context, request Request) (Result, error) {
	name := "generate_content"
	if i.info.Model != "" {
		name += " " + i.info.Model
	}
	ctx, span := telemetry.Tracer().Start(ctx, name,
		// whisper.cpp runs on this machine, so this is not a CLIENT span.
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String(telemetry.AttrGenAIOperationName, "generate_content"),
			attribute.String(telemetry.AttrGenAIProviderName, i.info.Provider),
			attribute.String(telemetry.AttrGenAIRequestModel, i.info.Model),
			attribute.String(telemetry.AttrGenAIOutputType, "text"),
			attribute.String(telemetry.AttrASRLanguage, i.info.Language),
			attribute.Bool(telemetry.AttrASRVAD, i.info.VAD),
			attribute.Bool(telemetry.AttrASRContextPrompt, request.HotwordsPath != ""),
		),
	)
	defer span.End()

	result, err := i.next.Transcribe(ctx, request)
	if err != nil {
		telemetry.Fail(ctx, span, "asr_failed", err)
		return result, err
	}
	span.SetAttributes(
		attribute.Float64(telemetry.AttrAudioDurationMS, milliseconds(result.AudioDuration)),
		attribute.Float64(telemetry.AttrASRLatencyMS, milliseconds(result.Latency)),
		attribute.Float64(telemetry.AttrASRModelLoadMS, milliseconds(result.ModelLoadLatency)),
		attribute.Float64(telemetry.AttrASRInferenceMS, milliseconds(result.InferenceLatency)),
		attribute.Float64(telemetry.AttrASRRealTimeFactor, result.RealTimeFactor),
		attribute.Int(telemetry.AttrTranscriptChars, len([]rune(result.Text))),
		attribute.Int(telemetry.AttrTranscriptWords, len(strings.Fields(result.Text))),
	)
	if telemetry.CaptureContent(ctx) {
		span.SetAttributes(attribute.String(telemetry.AttrGenAIOutputMessages, outputMessages(result.Text)))
	}
	return result, nil
}

// outputMessages renders the transcript in the gen_ai.output.messages shape.
func outputMessages(text string) string {
	type part struct {
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	type message struct {
		Role         string `json:"role"`
		Parts        []part `json:"parts"`
		FinishReason string `json:"finish_reason"`
	}
	data, _ := json.Marshal([]message{{Role: "assistant", Parts: []part{{Type: "text", Content: text}}, FinishReason: "stop"}})
	return string(data)
}

func milliseconds(duration time.Duration) float64 {
	return float64(duration.Microseconds()) / 1000
}
