package telemetry

// Attribute keys. Standard OpenTelemetry names are used where a convention
// exists (GenAI, error.type); Vox-specific facts use the vox.* namespace.
const (
	AttrErrorType = "error.type"

	// OpenTelemetry GenAI semantic conventions. Speech-to-text has no
	// dedicated operation yet; like Microsoft.Extensions.AI's speech-to-text
	// client, Vox reports it as generate_content with a text output.
	AttrGenAIOperationName  = "gen_ai.operation.name"
	AttrGenAIProviderName   = "gen_ai.provider.name"
	AttrGenAIRequestModel   = "gen_ai.request.model"
	AttrGenAIOutputType     = "gen_ai.output.type"
	AttrGenAIOutputMessages = "gen_ai.output.messages" // content capture only

	// gen_ai.evaluation.result events, emitted by `vox benchmark`.
	EventGenAIEvaluationResult     = "gen_ai.evaluation.result"
	AttrGenAIEvaluationName        = "gen_ai.evaluation.name"
	AttrGenAIEvaluationScoreValue  = "gen_ai.evaluation.score.value"
	AttrGenAIEvaluationScoreLabel  = "gen_ai.evaluation.score.label"
	AttrGenAIEvaluationExplanation = "gen_ai.evaluation.explanation"

	AttrDictationOutcome = "vox.dictation.outcome"
	AttrDestinationKind  = "vox.destination.kind"
	AttrDestinationApp   = "vox.destination.app"   // content capture only
	AttrDestinationTitle = "vox.destination.title" // content capture only
	AttrAudioSource      = "vox.audio.source"      // content capture only
	AttrAudioDurationMS  = "vox.audio.duration_ms"

	AttrASRLanguage       = "vox.asr.language"
	AttrASRVAD            = "vox.asr.vad"
	AttrASRContextPrompt  = "vox.asr.context_prompt"
	AttrASRLatencyMS      = "vox.asr.latency_ms"
	AttrASRModelLoadMS    = "vox.asr.model_load_ms"
	AttrASRInferenceMS    = "vox.asr.inference_ms"
	AttrASRRealTimeFactor = "vox.asr.real_time_factor"
	AttrTranscriptChars   = "vox.transcript.characters"
	AttrTranscriptWords   = "vox.transcript.words"

	AttrBenchmarkSamples  = "vox.benchmark.samples"
	AttrBenchmarkSampleID = "vox.benchmark.sample.id" // content capture only
	AttrBenchmarkCategory = "vox.benchmark.sample.category"
	AttrBenchmarkMode     = "vox.benchmark.mode"
)
