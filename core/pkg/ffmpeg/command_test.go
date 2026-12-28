package ffmpeg

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFFmpegReportsWhyItFailed(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	err := runFFmpeg(context.Background(), []string{"-i", "missing-input.mp4", "-f", "null", "-"}, nil, func(float64) {}, 1)
	if err == nil || !strings.Contains(err.Error(), "missing-input.mp4") {
		t.Fatalf("err = %v, want ffmpeg's own message", err)
	}
}

func TestErrorLinesDropsStatistics(t *testing.T) {
	got := errorLines("frame=  1 fps=0\rframe=  2 fps=0\nInvalid data found\n")
	if got != "Invalid data found" {
		t.Fatalf("errorLines = %q", got)
	}
}

func TestUsesFilterScriptOption(t *testing.T) {
	tests := map[string]bool{
		"ffmpeg version 4.4.2-0ubuntu0.22.04.1 Copyright": true,
		"ffmpeg version 6.1.1 Copyright":                  true,
		"ffmpeg version 7.0 Copyright":                    false,
		"ffmpeg version n9.1 Copyright":                   false,
		"ffmpeg version N-117000-gabcdef Copyright":       false,
	}
	for output, want := range tests {
		if got := usesFilterScriptOption(output); got != want {
			t.Errorf("usesFilterScriptOption(%q) = %v, want %v", output, got, want)
		}
	}
}

func TestCutVideoFilterMode(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "input.mp4")
	if output, err := exec.Command("ffmpeg", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=d=3:s=160x120:r=10", "-f", "lavfi", "-i", "sine=d=3",
		"-pix_fmt", "yuv420p", input).CombinedOutput(); err != nil {
		t.Fatalf("create input: %v %s", err, output)
	}

	output := filepath.Join(dir, "output.mp4")
	err := NewClient().CutVideo(context.Background(), CutVideoOptions{
		InputPath:  input,
		OutputPath: output,
		Segments:   []Segment{{Start: 0, End: 1}, {Start: 2, End: 3}},
		RenderMode: renderModeFilter,
		Encoder:    EncoderX264,
	})
	if err != nil {
		t.Fatal(err)
	}
	duration, err := ProbeDuration(context.Background(), output)
	if err != nil {
		t.Fatal(err)
	}
	if duration < 1.8 || duration > 2.3 {
		t.Fatalf("duration = %.2f, want about 2", duration)
	}
}
