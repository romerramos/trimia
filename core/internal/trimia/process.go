package trimia

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"romerramos/trimia/internal/transcription"
)

type ProcessOptions struct {
	InputPath  string
	OutputPath string

	Transcriber         transcription.Transcriber
	TranscriberProvider transcription.Provider

	RemoveSilence     bool
	RemoveFillerWords bool

	Language       string
	DetectLanguage bool

	// Cuts defaults to the DefaultCutStyle settings.
	Cuts *CutSettings

	Overwrite     bool
	KeepTempFiles bool
	LogDir        string
	Progress      ProgressFunc
	RenderMode    string
	VideoEncoder  string
	VideoPreset   string
	VideoCRF      int
	MaxHeight     int
	AudioRate     string
}

type ProgressFunc func(phase string, percent float64)

type Segment struct {
	ID       string
	Start    float64
	End      float64
	Text     string
	Included bool
	Words    []transcription.Word
}

type AnalyzeOptions struct {
	InputPath string
	AudioPath string

	Transcriber         transcription.Transcriber
	TranscriberProvider transcription.Provider

	RemoveSilence     bool
	RemoveFillerWords bool

	Language       string
	DetectLanguage bool

	// Cuts defaults to the DefaultCutStyle settings.
	Cuts *CutSettings

	KeepTempFiles bool
	LogDir        string
	Progress      ProgressFunc
}

type AnalysisResult struct {
	InputPath           string
	AudioPath           string
	TranscriberProvider transcription.Provider

	OriginalTranscript string
	CleanTranscript    string

	FillerWords []transcription.Word
	Segments    []Segment

	InputDurationSeconds           float64
	EstimatedOutputDurationSeconds float64
	EstimatedRemovedSeconds        float64
	EstimatedRemovedPercent        float64
}

type RenderOptions struct {
	InputPath  string
	OutputPath string
	Segments   []Segment

	// Cuts defaults to the DefaultCutStyle settings.
	Cuts *CutSettings

	Overwrite bool
	LogDir    string
	Progress  ProgressFunc

	RenderMode   string
	VideoEncoder string
	VideoPreset  string
	VideoCRF     int
	MaxHeight    int
	AudioRate    string
}

type RenderResult struct {
	InputPath  string
	OutputPath string

	InputDurationSeconds  float64
	OutputDurationSeconds float64
	RemovedSeconds        float64
	RemovedPercent        float64
}

type ProcessResult struct {
	InputPath           string
	OutputPath          string
	AudioPath           string
	TranscriberProvider transcription.Provider

	OriginalTranscript string
	CleanTranscript    string

	FillerWords []transcription.Word
	Segments    []Segment

	InputDurationSeconds  float64
	OutputDurationSeconds float64
	RemovedSeconds        float64
	RemovedPercent        float64
}

func Process(ctx context.Context, opts ProcessOptions) (*ProcessResult, error) {
	return newPipeline(opts.Transcriber).Run(ctx, opts)
}

func Analyze(ctx context.Context, opts AnalyzeOptions) (*AnalysisResult, error) {
	return newPipeline(opts.Transcriber).Analyze(ctx, opts)
}

func Render(ctx context.Context, opts RenderOptions) (*RenderResult, error) {
	return newPipeline(nil).Render(ctx, opts)
}

func validateProcessOptions(opts ProcessOptions) error {
	if opts.OutputPath == "" {
		return errors.New("output path is required")
	}
	return validateAnalyzeOptions(processToAnalyzeOptions(opts))
}

func validateAnalyzeOptions(opts AnalyzeOptions) error {
	if opts.Transcriber == nil {
		return errors.New("transcriber is required")
	}
	return validateInputPath(opts.InputPath)
}

func validateRenderOptions(opts RenderOptions) error {
	if opts.OutputPath == "" {
		return errors.New("output path is required")
	}
	if len(toFFmpegSegments(opts.Segments)) == 0 {
		return errors.New("at least one included segment is required")
	}
	return validateInputPath(opts.InputPath)
}

func validateInputPath(path string) error {
	if path == "" {
		return errors.New("input path is required")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("input file: %w", err)
	}
	return nil
}

func processToAnalyzeOptions(opts ProcessOptions) AnalyzeOptions {
	return AnalyzeOptions{
		InputPath:           opts.InputPath,
		Transcriber:         opts.Transcriber,
		TranscriberProvider: opts.TranscriberProvider,
		RemoveSilence:       opts.RemoveSilence,
		RemoveFillerWords:   opts.RemoveFillerWords,
		Language:            opts.Language,
		DetectLanguage:      opts.DetectLanguage,
		Cuts:                opts.Cuts,
		KeepTempFiles:       opts.KeepTempFiles,
		LogDir:              opts.LogDir,
		Progress:            opts.Progress,
	}
}

func processToRenderOptions(opts ProcessOptions, segments []Segment) RenderOptions {
	return RenderOptions{
		InputPath:    opts.InputPath,
		OutputPath:   opts.OutputPath,
		Segments:     segments,
		Cuts:         opts.Cuts,
		Overwrite:    opts.Overwrite,
		LogDir:       opts.LogDir,
		Progress:     opts.Progress,
		RenderMode:   opts.RenderMode,
		VideoEncoder: opts.VideoEncoder,
		VideoPreset:  opts.VideoPreset,
		VideoCRF:     opts.VideoCRF,
		MaxHeight:    opts.MaxHeight,
		AudioRate:    opts.AudioRate,
	}
}

func applyDefaults(opts AnalyzeOptions) AnalyzeOptions {
	opts.TranscriberProvider = transcription.ProviderOrDefault(opts.TranscriberProvider)

	if !opts.RemoveSilence && !opts.RemoveFillerWords {
		opts.RemoveSilence = true
		opts.RemoveFillerWords = true
	}

	// An explicit language always wins over detection.
	opts.DetectLanguage = opts.Language == ""

	return opts
}

func createTempAudioPath() (string, error) {
	file, err := os.CreateTemp("", "trimia-audio-*.wav")
	if err != nil {
		return "", fmt.Errorf("create temp audio file: %w", err)
	}

	path := file.Name()
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close temp audio file: %w", err)
	}

	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("remove temp audio placeholder: %w", err)
	}

	return path, nil
}

// Removed returns how much shorter the output is than the input, in seconds
// and as a percentage of the input.
func Removed(inputSeconds, outputSeconds float64) (seconds, percent float64) {
	seconds = inputSeconds - outputSeconds
	if inputSeconds > 0 {
		percent = seconds / inputSeconds * 100
	}
	return seconds, percent
}

func DefaultOutputPath(inputPath string) string {
	ext := filepath.Ext(inputPath)
	base := strings.TrimSuffix(filepath.Base(inputPath), ext)
	return filepath.Join(filepath.Dir(inputPath), base+"_trimia.mp4")
}
