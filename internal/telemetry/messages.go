package telemetry

import (
	"context"
	"encoding/json"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Messages renders one text message in the gen_ai.input.messages /
// gen_ai.output.messages JSON shape. finishReason is set only for output.
func Messages(role, text, finishReason string) string {
	type part struct {
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	type message struct {
		Role         string `json:"role"`
		Parts        []part `json:"parts"`
		FinishReason string `json:"finish_reason,omitempty"`
	}
	data, _ := json.Marshal([]message{{Role: role, Parts: []part{{Type: "text", Content: text}}, FinishReason: finishReason}})
	return string(data)
}

// RecordWarm notes on the current span whether a warm server answered and how
// long Vox waited for it. Waiting happens when a short recording stops before
// the servers have finished loading.
func RecordWarm(ctx context.Context, used bool, wait time.Duration) {
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.Bool(AttrWarmUsed, used),
		attribute.Float64(AttrWarmWaitMS, Milliseconds(wait)),
	)
}

// RecordWarmFallback corrects vox.warm.used after a warm server was ready but
// failed, so the work ran in a one-shot process instead.
func RecordWarmFallback(ctx context.Context) {
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.Bool(AttrWarmUsed, false),
		attribute.Bool(AttrWarmFallback, true),
	)
}

// Milliseconds converts a duration to fractional milliseconds.
func Milliseconds(duration time.Duration) float64 {
	return float64(duration.Microseconds()) / 1000
}
