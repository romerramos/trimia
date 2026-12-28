package setup

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// whisper.cpp publishes no Linux or macOS binaries, so whisper-cli comes from
// Homebrew, an existing install, or a build from source.
const (
	whisperCPPVersion  = "v1.9.5"
	whisperCPPRepo     = "https://github.com/ggml-org/whisper.cpp.git"
	whisperCPPModelURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"
)

var WhisperModels = []Model{
	{ID: "base", File: "ggml-base.bin", Size: 147951465, SHA256: "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe", Description: "fastest, lowest accuracy"},
	{ID: "small", File: "ggml-small.bin", Size: 487601967, SHA256: "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b", Description: "recommended starting point, good for Spanish"},
	{ID: "large-v3-turbo-q5_0", File: "ggml-large-v3-turbo-q5_0.bin", Size: 574041195, SHA256: "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2", Description: "near-large accuracy in a small download"},
	{ID: "medium", File: "ggml-medium.bin", Size: 1533763059, SHA256: "6c14d5adee5f86394037b4e4e8b59f1673b6cee10e3cf0b11bbdbee79c156208", Description: "more accurate, slower"},
	{ID: "large-v3-turbo", File: "ggml-large-v3-turbo.bin", Size: 1624555275, SHA256: "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69", Description: "near-large accuracy, full precision"},
}

// FindWhisperCLI looks for whisper-cli built by Trimia, then on PATH.
func FindWhisperCLI() (string, bool) {
	if dir, err := Dir("whispercpp", "bin"); err == nil {
		path := filepath.Join(dir, whisperBinaryName())
		if fileExists(path) {
			return path, true
		}
	}
	if path, err := exec.LookPath(whisperBinaryName()); err == nil {
		return path, true
	}
	return "", false
}

// CanBrewInstallWhisperCPP reports whether Homebrew can install whisper.cpp here.
func CanBrewInstallWhisperCPP() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	_, err := exec.LookPath("brew")
	return err == nil
}

// BrewInstallWhisperCPP installs whisper.cpp with Homebrew, streaming its output.
func BrewInstallWhisperCPP(ctx context.Context, out io.Writer) (string, error) {
	cmd := exec.CommandContext(ctx, "brew", "install", "whisper-cpp")
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("brew install whisper-cpp: %w", err)
	}
	path, ok := FindWhisperCLI()
	if !ok {
		return "", fmt.Errorf("brew installed whisper-cpp but whisper-cli is not on PATH")
	}
	return path, nil
}

// MissingWhisperBuildTools lists the tools needed to build whisper.cpp that
// are not installed.
func MissingWhisperBuildTools() []string {
	var missing []string
	for _, tool := range []string{"git", "cmake"} {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if !hasAny("c++", "g++", "clang++") {
		missing = append(missing, "a C++ compiler (g++ or clang++)")
	}
	return missing
}

// BuildWhisperCPP clones whisper.cpp, builds a static whisper-cli and installs
// it in ~/.trimia/whispercpp/bin. With cuda it builds the NVIDIA GPU backend,
// which needs the CUDA toolkit (nvcc).
func BuildWhisperCPP(ctx context.Context, cuda bool, out io.Writer) (string, error) {
	root, err := Dir("whispercpp")
	if err != nil {
		return "", err
	}
	source := filepath.Join(root, "src")
	if err := os.RemoveAll(source); err != nil {
		return "", err
	}

	configure := []string{"-S", source, "-B", filepath.Join(source, "build"), "-DCMAKE_BUILD_TYPE=Release", "-DBUILD_SHARED_LIBS=OFF", "-DWHISPER_BUILD_TESTS=OFF"}
	if cuda {
		configure = append(configure, "-DGGML_CUDA=ON")
	}
	steps := [][]string{
		{"git", "clone", "--depth", "1", "--branch", whisperCPPVersion, whisperCPPRepo, source},
		append([]string{"cmake"}, configure...),
		{"cmake", "--build", filepath.Join(source, "build"), "--config", "Release", "--target", "whisper-cli", "--parallel"},
	}
	if err := runSteps(ctx, steps, nil, out); err != nil {
		return "", err
	}

	built, err := findFile(filepath.Join(source, "build"), whisperBinaryName())
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, "bin", whisperBinaryName())
	if err := installBinary(built, target); err != nil {
		return "", err
	}
	os.RemoveAll(source)
	return target, nil
}

// IsDownloaded reports whether path holds a downloaded file.
func IsDownloaded(path string) bool { return fileExists(path) }

// HasCUDAToolkit reports whether nvcc is available for a GPU build.
func HasCUDAToolkit() bool {
	return hasAny("nvcc")
}

// WhisperModelPath is where a whisper.cpp model is stored once downloaded.
func WhisperModelPath(model Model) (string, error) {
	dir, err := Dir("whispercpp", "models")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, model.File), nil
}

// InstallWhisperModel downloads a whisper.cpp model and returns its path.
func InstallWhisperModel(ctx context.Context, model Model, progress Progress) (string, error) {
	path, err := WhisperModelPath(model)
	if err != nil {
		return "", err
	}
	if fileExists(path) {
		return path, nil
	}
	if err := Download(ctx, whisperCPPModelURL+model.File, path, model.SHA256, progress); err != nil {
		return "", err
	}
	return path, nil
}

func whisperBinaryName() string {
	if runtime.GOOS == "windows" {
		return "whisper-cli.exe"
	}
	return "whisper-cli"
}

func hasAny(names ...string) bool {
	for _, name := range names {
		if _, err := exec.LookPath(name); err == nil {
			return true
		}
	}
	return false
}

// runSteps runs commands one after the other, printing each one and its output
// to out. env is the environment, or nil for the current one.
func runSteps(ctx context.Context, steps [][]string, env []string, out io.Writer) error {
	for _, step := range steps {
		fmt.Fprintf(out, "$ %s\n", CommandString(step))
		cmd := exec.CommandContext(ctx, step[0], step[1:]...)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(step[0]), err)
		}
	}
	return nil
}

// installBinary copies an executable to target, creating its directory.
func installBinary(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeFile(target, in, 0o755)
}
