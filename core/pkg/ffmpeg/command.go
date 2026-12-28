package ffmpeg

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// maxLoggedError is how much of a failed command's output is kept for its error.
const maxLoggedError = 4096

type ProgressFunc func(percent float64)

func lookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s executable not found in PATH", name)
	}
	return path, nil
}

// runTool runs a command and returns everything it printed.
func runTool(ctx context.Context, name string, args ...string) ([]byte, error) {
	path, err := lookPath(name)
	if err != nil {
		return nil, err
	}

	output, err := exec.CommandContext(ctx, path, args...).CombinedOutput()
	if err != nil {
		return output, commandError(err, string(output))
	}
	return output, nil
}

// runFFmpeg runs ffmpeg, copying its output to logWriter and reporting
// progress against the expected output duration. Both are optional; progress
// needs "-progress pipe:1" in args.
func runFFmpeg(ctx context.Context, args []string, logWriter io.Writer, progress ProgressFunc, duration float64) error {
	path, err := lookPath("ffmpeg")
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, path, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var logs tailBuffer
	cmd.Stderr = &logs
	if logWriter != nil {
		cmd.Stderr = io.MultiWriter(&logs, logWriter)
	}

	if err := cmd.Start(); err != nil {
		return err
	}
	// Wait closes the pipe, so everything must be read before calling it.
	scanProgress(stdout, logWriter, progress, duration)
	if err := cmd.Wait(); err != nil {
		return commandError(err, logs.String())
	}

	if progress != nil {
		progress(100)
	}
	return nil
}

func scanProgress(reader io.Reader, logWriter io.Writer, progress ProgressFunc, duration float64) {
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		if logWriter != nil {
			fmt.Fprintln(logWriter, line)
		}

		// Despite its name, out_time_ms is in microseconds.
		value, ok := strings.CutPrefix(line, "out_time_ms=")
		if !ok || progress == nil || duration <= 0 {
			continue
		}
		microseconds, err := strconv.ParseFloat(value, 64)
		if err != nil {
			continue
		}
		progress(min(microseconds/1_000_000/duration*100, 99.9))
	}
}

func commandError(err error, output string) error {
	if message := errorLines(output); message != "" {
		return fmt.Errorf("%w: %s", err, message)
	}
	return err
}

// errorLines drops ffmpeg's encoding statistics, which would bury the error.
func errorLines(output string) string {
	lines := strings.FieldsFunc(output, func(r rune) bool { return r == '\n' || r == '\r' })
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(line, "frame=") && !strings.HasPrefix(line, "size=") {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// tailBuffer keeps the last maxLoggedError bytes written to it.
type tailBuffer struct {
	data []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if extra := len(b.data) - maxLoggedError; extra > 0 {
		b.data = append(b.data[:0], b.data[extra:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string { return string(b.data) }

// requireFile checks that path, described by kind in errors, is a file.
func requireFile(kind, path string) error {
	if path == "" {
		return fmt.Errorf("%s path is required", kind)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%s file: %w", kind, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s path must be a file", kind)
	}
	return nil
}

// prepareOutput checks that path can be written and creates its directory.
func prepareOutput(path string, overwrite bool) error {
	if path == "" {
		return errors.New("output path is required")
	}
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return errors.New("output file already exists")
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("output file: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	return nil
}

func prepareInputOutput(inputPath, outputPath string, overwrite bool) error {
	if err := requireFile("input", inputPath); err != nil {
		return err
	}
	return prepareOutput(outputPath, overwrite)
}

func overwriteFlag(overwrite bool) string {
	if overwrite {
		return "-y"
	}
	return "-n"
}
