package ffmpeg

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func ProbeDuration(ctx context.Context, path string) (float64, error) {
	return NewClient().ProbeDuration(ctx, path)
}

func (*Client) ProbeDuration(ctx context.Context, path string) (float64, error) {
	if err := requireFile("media", path); err != nil {
		return 0, err
	}

	output, err := runTool(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	if err != nil {
		return 0, fmt.Errorf("probe duration: %w", err)
	}

	duration, err := strconv.ParseFloat(strings.TrimSpace(string(output)), 64)
	if err != nil {
		return 0, fmt.Errorf("parse duration: %w", err)
	}

	return duration, nil
}
