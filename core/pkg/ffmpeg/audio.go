package ffmpeg

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Pauses between words are often only 0.15-0.3 s; shorter detections would
// count the gaps inside words as silence.
const (
	defaultSilenceNoiseDB         = -40
	defaultMinimumSilenceDuration = 0.15
)

var (
	silenceStartPattern = regexp.MustCompile(`silence_start:\s*([0-9.]+)`)
	silenceEndPattern   = regexp.MustCompile(`silence_end:\s*([0-9.]+)`)
)

type ExtractAudioOptions struct {
	InputPath  string
	OutputPath string
	Overwrite  bool
	LogWriter  io.Writer
	Progress   ProgressFunc
	Duration   float64
}

type DetectSilenceOptions struct {
	AudioPath          string
	NoiseDB            float64
	MinSilenceDuration float64
	LogWriter          io.Writer
}

type SilenceRange struct {
	Start float64
	End   float64
}

func ExtractAudio(ctx context.Context, opts ExtractAudioOptions) error {
	return NewClient().ExtractAudio(ctx, opts)
}

func (*Client) ExtractAudio(ctx context.Context, opts ExtractAudioOptions) error {
	args, err := extractAudioArgs(opts)
	if err != nil {
		return err
	}

	if err := runFFmpeg(ctx, args, opts.LogWriter, opts.Progress, opts.Duration); err != nil {
		return fmt.Errorf("extract audio: %w", err)
	}
	return nil
}

func (*Client) DetectSilence(ctx context.Context, opts DetectSilenceOptions) ([]SilenceRange, error) {
	args, err := detectSilenceArgs(opts)
	if err != nil {
		return nil, err
	}

	output, err := runTool(ctx, "ffmpeg", args...)
	if opts.LogWriter != nil && len(output) > 0 {
		_, _ = opts.LogWriter.Write(output)
	}
	if err != nil {
		return nil, fmt.Errorf("detect silence: %w", err)
	}

	return parseSilenceRanges(string(output)), nil
}

func detectSilenceArgs(opts DetectSilenceOptions) ([]string, error) {
	if err := requireFile("audio", opts.AudioPath); err != nil {
		return nil, err
	}

	noiseDB := opts.NoiseDB
	if noiseDB == 0 {
		noiseDB = defaultSilenceNoiseDB
	}
	minDuration := opts.MinSilenceDuration
	if minDuration <= 0 {
		minDuration = defaultMinimumSilenceDuration
	}

	return []string{
		"-hide_banner",
		"-nostdin",
		"-i", opts.AudioPath,
		"-af", fmt.Sprintf("silencedetect=noise=%.0fdB:d=%.3f", noiseDB, minDuration),
		"-f", "null",
		"-",
	}, nil
}

func parseSilenceRanges(output string) []SilenceRange {
	ranges := make([]SilenceRange, 0)
	start := -1.0
	for _, line := range strings.Split(output, "\n") {
		if match := silenceStartPattern.FindStringSubmatch(line); len(match) == 2 {
			if parsed, err := strconv.ParseFloat(match[1], 64); err == nil {
				start = parsed
			}
			continue
		}

		if match := silenceEndPattern.FindStringSubmatch(line); len(match) == 2 && start >= 0 {
			if end, err := strconv.ParseFloat(match[1], 64); err == nil && end > start {
				ranges = append(ranges, SilenceRange{Start: start, End: end})
			}
			start = -1
		}
	}

	return ranges
}

func extractAudioArgs(opts ExtractAudioOptions) ([]string, error) {
	if err := prepareInputOutput(opts.InputPath, opts.OutputPath, opts.Overwrite); err != nil {
		return nil, err
	}

	return []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		overwriteFlag(opts.Overwrite),
		"-i", opts.InputPath,
		"-vn",
		"-map", "a:0",
		"-ac", "1",
		"-ar", "16000",
		"-c:a", "pcm_s16le",
		opts.OutputPath,
	}, nil
}
