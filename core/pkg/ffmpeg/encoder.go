package ffmpeg

import (
	"fmt"
	"os/exec"
	"sync"
)

// Video encoders for rendering. EncoderAuto picks NVENC when an NVIDIA GPU
// can use it and falls back to x264 on the CPU.
const (
	EncoderAuto  = "auto"
	EncoderNVENC = "nvenc"
	EncoderX264  = "x264"
)

var (
	nvencOnce      sync.Once
	nvencAvailable bool
)

// resolveEncoder turns EncoderAuto (or "") into a concrete encoder.
func resolveEncoder(encoder string) (string, error) {
	switch encoder {
	case "", EncoderAuto:
		if hasNVENC() {
			return EncoderNVENC, nil
		}
		return EncoderX264, nil
	case EncoderNVENC, EncoderX264:
		return encoder, nil
	default:
		return "", fmt.Errorf("unsupported encoder %q: use auto, nvenc or x264", encoder)
	}
}

// hasNVENC test-encodes a few frames, because ffmpeg lists h264_nvenc even
// without a usable NVIDIA GPU or driver.
func hasNVENC() bool {
	nvencOnce.Do(func() {
		cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", "color=size=256x256:duration=0.1",
			"-c:v", "h264_nvenc", "-f", "null", "-")
		nvencAvailable = cmd.Run() == nil
	})
	return nvencAvailable
}

// nvencCQOffset converts x264's -crf to NVENC's -cq. At the same number NVENC
// spends about twice the bits; 5 higher still matches x264's quality (by SSIM)
// at a file about 1.5x the size.
const nvencCQOffset = 5

// videoEncodeArgs selects the encoder and its quality settings.
func videoEncodeArgs(settings encodingSettings) []string {
	if settings.encoder == EncoderNVENC {
		return []string{
			"-c:v", "h264_nvenc",
			"-preset", nvencPreset(settings.preset),
			"-tune", "hq",
			"-rc", "vbr",
			"-cq", fmt.Sprintf("%d", settings.crf+nvencCQOffset),
			"-b:v", "0",
			"-pix_fmt", "yuv420p",
		}
	}
	return []string{
		"-c:v", "libx264",
		"-preset", settings.preset,
		"-crf", fmt.Sprintf("%d", settings.crf),
		"-pix_fmt", "yuv420p",
	}
}

// nvencPreset maps an x264 speed preset to the closest NVENC preset (p1
// fastest to p7 slowest).
func nvencPreset(x264Preset string) string {
	switch x264Preset {
	case "ultrafast", "superfast", "veryfast":
		return "p3"
	case "faster", "fast", "medium":
		return "p5"
	default:
		return "p7"
	}
}

// scaleFilter limits the output height, keeping the aspect ratio and never
// upscaling. It returns "" when there is no limit.
func scaleFilter(maxHeight int) string {
	if maxHeight <= 0 {
		return ""
	}
	return fmt.Sprintf("scale=-2:'min(ih,%d)'", maxHeight)
}
