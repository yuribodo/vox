package asr

import (
	"context"
	"strings"
	"time"
	"unicode"
)

type Request struct {
	AudioPath    string
	HotwordsPath string
	// Prompt is literal initial context; Whisper imitates its style and spelling.
	Prompt         string
	DecodingMethod string
}

type Result struct {
	Text string `json:"text"`
	// Language is the language Whisper transcribed in: an ISO code from the
	// CLI, a lowercase name ("portuguese") from whisper-server.
	Language         string        `json:"language,omitempty"`
	AudioDuration    time.Duration `json:"audio_duration"`
	Latency          time.Duration `json:"latency"`
	ModelLoadLatency time.Duration `json:"model_load_latency,omitempty"`
	InferenceLatency time.Duration `json:"inference_latency,omitempty"`
	RealTimeFactor   float64       `json:"real_time_factor"`
}

type Transcriber interface {
	Transcribe(ctx context.Context, request Request) (Result, error)
}

// SingleLine collapses every whitespace run, line breaks included, to one
// space and turns control characters into spaces, so inserted text can never
// contain a newline or carriage return that would submit it.
func SingleLine(text string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)), " ")
}
