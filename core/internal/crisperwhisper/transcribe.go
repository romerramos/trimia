package crisperwhisper

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	DeviceCPU    = "cpu"
	DeviceCUDA   = "cuda"
	defaultModel = "small"
)

//go:embed runner.py
var runnerScript []byte

// Options configures the official CrisperWhisper Python package.
type Options struct {
	// PythonPath is an interpreter with the crisperwhisper package installed.
	PythonPath string
	// Model is a CrisperWhisper size (small, medium, turbo, large) or a Hugging Face model id.
	Model string
	// Device is DeviceCPU or DeviceCUDA.
	Device string
	// DataDir, when set, holds downloaded models and converted GPU models.
	DataDir string
}

type Client struct {
	opts Options
}

type TranscribeOptions struct {
	AudioPath      string
	Language       string
	DetectLanguage bool
}

type TranscriptionResponse struct {
	Duration float64 `json:"duration"`
	Words    []Word  `json:"words"`
}

type Word struct {
	Word  string  `json:"word"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

func NewClient(opts Options) Client {
	if strings.TrimSpace(opts.Model) == "" {
		opts.Model = defaultModel
	}
	if opts.Device != DeviceCUDA {
		opts.Device = DeviceCPU
	}
	return Client{opts: opts}
}

func (c Client) Transcribe(ctx context.Context, opts TranscribeOptions) (*TranscriptionResponse, error) {
	if opts.AudioPath == "" {
		return nil, errors.New("audio path is required")
	}
	if _, err := os.Stat(opts.AudioPath); err != nil {
		return nil, fmt.Errorf("audio file: %w", err)
	}
	workDir, err := os.MkdirTemp("", "trimia-crisperwhisper-*")
	if err != nil {
		return nil, fmt.Errorf("create CrisperWhisper work directory: %w", err)
	}
	defer os.RemoveAll(workDir)

	outputPath := filepath.Join(workDir, "transcription.json")
	if err := c.run(ctx, workDir, transcribeArgs(c.opts, opts, outputPath), nil); err != nil {
		return nil, err
	}

	contents, err := os.ReadFile(outputPath)
	if err != nil {
		return nil, fmt.Errorf("read CrisperWhisper json output: %w", err)
	}
	var response TranscriptionResponse
	if err := json.Unmarshal(contents, &response); err != nil {
		return nil, fmt.Errorf("decode CrisperWhisper json output: %w", err)
	}
	return &response, nil
}

// Prefetch loads the model once so it is downloaded before first use.
func (c Client) Prefetch(ctx context.Context, out io.Writer) error {
	workDir, err := os.MkdirTemp("", "trimia-crisperwhisper-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)
	return c.run(ctx, workDir, []string{"--model", c.opts.Model, "--device", c.opts.Device, "--prefetch"}, out)
}

// run writes the runner script to workDir and runs it. Output goes to out
// when set; otherwise it is kept for the error message.
func (c Client) run(ctx context.Context, workDir string, args []string, out io.Writer) error {
	if c.opts.PythonPath == "" {
		return errors.New("CrisperWhisper is not installed: run `trimia setup`")
	}
	python, err := exec.LookPath(c.opts.PythonPath)
	if err != nil {
		return fmt.Errorf("CrisperWhisper Python not found: %w", err)
	}

	script := filepath.Join(workDir, "runner.py")
	if err := os.WriteFile(script, runnerScript, 0o600); err != nil {
		return fmt.Errorf("write CrisperWhisper runner: %w", err)
	}

	cmd := exec.CommandContext(ctx, python, append([]string{"-I", script}, args...)...)
	cmd.Env = c.env()
	var logs strings.Builder
	if out != nil {
		cmd.Stdout, cmd.Stderr = out, out
	} else {
		cmd.Stdout, cmd.Stderr = &logs, &logs
	}
	if err := cmd.Run(); err != nil {
		if message := lastLines(logs.String(), 10); message != "" {
			return fmt.Errorf("run CrisperWhisper: %w: %s", err, message)
		}
		return fmt.Errorf("run CrisperWhisper: %w", err)
	}
	return nil
}

func (c Client) env() []string {
	env := os.Environ()
	if c.opts.DataDir != "" {
		env = append(env,
			"HF_HOME="+filepath.Join(c.opts.DataDir, "huggingface"),
			"CRISPERWHISPER_CACHE="+filepath.Join(c.opts.DataDir, "ct2"),
		)
	}
	return append(env, "TRANSFORMERS_VERBOSITY=error", "HF_HUB_DISABLE_PROGRESS_BARS=1")
}

// transcribeArgs passes the language only when it is known; otherwise the
// runner detects it from the audio.
func transcribeArgs(opts Options, transcribe TranscribeOptions, outputPath string) []string {
	args := []string{
		"--model", opts.Model,
		"--device", opts.Device,
		"--audio", transcribe.AudioPath,
		"--output", outputPath,
	}
	if language := strings.TrimSpace(transcribe.Language); language != "" && !transcribe.DetectLanguage {
		args = append(args, "--language", language)
	}
	return args
}

// lastLines keeps the tail of the log, where Python prints errors.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
