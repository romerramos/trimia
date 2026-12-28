package api

import "strings"

// Statuses of jobs and renders.
const (
	statusQueued    = "queued"
	statusRunning   = "running"
	statusCompleted = "completed"
	statusFailed    = "failed"
	// Only jobs have these.
	statusAwaitingConfirmation = "awaiting_confirmation"
	statusRendering            = "rendering"
)

const (
	phaseWaiting          = "waiting"
	phaseProbingInput     = "probing_input"
	phaseAnalysisComplete = "analysis_complete"
	phaseRenderingVideo   = "rendering_video"
	phaseComplete         = "complete"
	phaseFailed           = "failed"
)

// Statuses of the files made from an upload.
const (
	mediaReady         = "ready"
	previewSkipped     = "skipped"
	previewProxying    = "proxying"
	previewReady       = "preview_ready"
	previewFailed      = "preview_failed"
	audioExtracting    = "extracting"
	audioReady         = "audio_ready"
	audioFailed        = "audio_failed"
	waveformGenerating = "generating"
	waveformReady      = "waveform_ready"
	waveformFailed     = "waveform_failed"
)

// apiPhase turns a pipeline phase such as "Extracting audio" into "extracting_audio".
func apiPhase(phase string) string {
	return strings.ToLower(strings.ReplaceAll(phase, " ", "_"))
}
