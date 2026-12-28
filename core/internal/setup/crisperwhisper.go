package setup

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"romerramos/trimia/internal/crisperwhisper"
)

// CrisperWhisper runs as the official Python package
// (github.com/nyrahealth/CrisperWhisper). Trimia keeps everything it needs in
// ~/.trimia/crisperwhisper: uv installs a private Python and a virtual
// environment there, so users never install Python themselves.
const (
	crisperVersion       = "2.0.3"
	crisperPythonVersion = "3.12"
	pytorchCPUIndex      = "https://download.pytorch.org/whl/cpu"
	installedMarker      = ".trimia-installed"
)

// CrisperVariant is a way to run CrisperWhisper: on the CPU, or on an NVIDIA
// GPU with the faster CTranslate2 backend.
type CrisperVariant struct {
	Device      string
	Extras      string
	Size        string
	Description string
}

var (
	crisperCPU  = CrisperVariant{Device: crisperwhisper.DeviceCPU, Extras: "transformers", Size: "about 1 GB", Description: "CPU, works everywhere"}
	crisperCUDA = CrisperVariant{Device: crisperwhisper.DeviceCUDA, Extras: "ct2,convert", Size: "about 4 GB", Description: "NVIDIA GPU, much faster"}
)

// Model sizes are approximate for CrisperWhisper, which downloads from
// Hugging Face on first use.
var CrisperModels = []Model{
	{ID: "small", Size: 487670130, Description: "fastest, good for a first try"},
	{ID: "medium", Size: 1533847094, Description: "more accurate, slower"},
	{ID: "turbo", Size: 1624655191, Description: "near-large accuracy, much faster than large (best with a GPU)"},
	{ID: "large", Size: 3094723598, Description: "most accurate, slowest"},
}

// GPU describes the first NVIDIA GPU found with nvidia-smi.
type GPU struct {
	Name   string
	Driver int
}

// DetectNVIDIAGPU returns the first NVIDIA GPU, if nvidia-smi can see one.
func DetectNVIDIAGPU() (GPU, bool) {
	output, err := exec.Command("nvidia-smi", "--query-gpu=name,driver_version", "--format=csv,noheader").Output()
	if err != nil {
		return GPU{}, false
	}
	return parseGPU(string(output))
}

func parseGPU(output string) (GPU, bool) {
	line := strings.TrimSpace(strings.SplitN(output, "\n", 2)[0])
	fields := strings.Split(line, ",")
	if len(fields) != 2 {
		return GPU{}, false
	}
	driver, _ := strconv.Atoi(strings.SplitN(strings.TrimSpace(fields[1]), ".", 2)[0])
	return GPU{Name: strings.TrimSpace(fields[0]), Driver: driver}, true
}

// CrisperVariants lists the ways CrisperWhisper can run here, fastest first.
func CrisperVariants() []CrisperVariant {
	variants := []CrisperVariant{crisperCPU}
	// The GPU backend ships Linux and Windows CUDA libraries.
	if runtime.GOOS != "darwin" {
		if _, ok := DetectNVIDIAGPU(); ok {
			variants = append([]CrisperVariant{crisperCUDA}, variants...)
		}
	}
	return variants
}

// CrisperDataDir holds CrisperWhisper's environment, models and caches.
func CrisperDataDir() (string, error) {
	return Dir("crisperwhisper")
}

// InstallCrisperWhisper creates a private Python environment with
// CrisperWhisper installed and returns its interpreter. Output from uv goes to out.
func InstallCrisperWhisper(ctx context.Context, variant CrisperVariant, out io.Writer) (string, error) {
	uv, err := EnsureUV(ctx)
	if err != nil {
		return "", err
	}
	dataDir, err := CrisperDataDir()
	if err != nil {
		return "", err
	}
	venv := filepath.Join(dataDir, "venv-"+variant.Device)
	cacheDir := filepath.Join(dataDir, "uv-cache")
	defer os.RemoveAll(cacheDir)

	pythonDir, err := Dir("python")
	if err != nil {
		return "", err
	}
	env := append(os.Environ(),
		"UV_PYTHON_INSTALL_DIR="+pythonDir,
		"UV_CACHE_DIR="+cacheDir,
		"UV_PYTHON_DOWNLOADS=automatic",
	)

	install := []string{uv, "pip", "install", "--python", venvPython(venv), "crisperwhisper[" + variant.Extras + "]==" + crisperVersion}
	if variant.Device == crisperwhisper.DeviceCPU && runtime.GOOS != "darwin" {
		// The default PyTorch wheels bundle CUDA; the CPU build is a fraction of the size.
		install = append(install, "--index-url", pytorchCPUIndex, "--extra-index-url", "https://pypi.org/simple", "--index-strategy", "unsafe-best-match")
	}
	steps := [][]string{
		{uv, "venv", "--clear", "--python", crisperPythonVersion, venv},
		install,
	}
	for _, step := range steps {
		fmt.Fprintf(out, "$ %s\n", CommandString(step))
		cmd := exec.CommandContext(ctx, step[0], step[1:]...)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("%s: %w", filepath.Base(step[0]), err)
		}
	}
	// Marks the environment complete, so an interrupted install is redone.
	if err := os.WriteFile(filepath.Join(venv, installedMarker), []byte(crisperVersion+"\n"), 0o644); err != nil {
		return "", err
	}
	return venvPython(venv), nil
}

// CrisperPython returns the interpreter of an installed environment.
func CrisperPython(variant CrisperVariant) (string, bool) {
	dataDir, err := CrisperDataDir()
	if err != nil {
		return "", false
	}
	venv := filepath.Join(dataDir, "venv-"+variant.Device)
	marker, err := os.ReadFile(filepath.Join(venv, installedMarker))
	if err != nil || strings.TrimSpace(string(marker)) != crisperVersion {
		return "", false
	}
	return venvPython(venv), true
}

// VariantForDevice returns the variant that runs on device.
func VariantForDevice(device string) CrisperVariant {
	if device == crisperwhisper.DeviceCUDA {
		return crisperCUDA
	}
	return crisperCPU
}

// DownloadCrisperModel loads model once so its weights are downloaded (and,
// for the GPU backend, converted) before the first video is processed.
func DownloadCrisperModel(ctx context.Context, python, device string, model Model, out io.Writer) error {
	dataDir, err := CrisperDataDir()
	if err != nil {
		return err
	}
	client := crisperwhisper.NewClient(crisperwhisper.Options{PythonPath: python, Model: model.ID, Device: device, DataDir: dataDir})
	return client.Prefetch(ctx, out)
}

func venvPython(venv string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venv, "Scripts", "python.exe")
	}
	return filepath.Join(venv, "bin", "python")
}
