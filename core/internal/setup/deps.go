package setup

import (
	"os/exec"
	"runtime"
	"strings"
)

// Dependency is a system tool Trimia runs.
type Dependency struct {
	Name    string
	Purpose string
	Path    string
}

func (d Dependency) Found() bool { return d.Path != "" }

// CheckDependencies reports which of Trimia's system tools are installed.
func CheckDependencies() []Dependency {
	deps := []Dependency{
		{Name: "ffmpeg", Purpose: "extracts audio and renders the trimmed video"},
		{Name: "ffprobe", Purpose: "reads video duration and streams"},
		{Name: "audiowaveform", Purpose: "draws the waveform in the Studio timeline"},
	}
	for i := range deps {
		if path, err := exec.LookPath(deps[i].Name); err == nil {
			deps[i].Path = path
		}
	}
	return deps
}

// InstallPlan is how to install missing dependencies on this system. Commands
// can run unattended (apart from a sudo password); Manual lists dependencies
// the package manager can't install, with instructions.
type InstallPlan struct {
	Manager  string
	Commands [][]string
	Manual   []string
}

const audiowaveformDocs = "see https://github.com/bbc/audiowaveform#installation"

// PlanInstall works out the commands that install missing on this system.
func PlanInstall(missing []Dependency) InstallPlan {
	needFFmpeg, needWaveform := false, false
	for _, dep := range missing {
		switch dep.Name {
		case "ffmpeg", "ffprobe":
			needFFmpeg = true
		case "audiowaveform":
			needWaveform = true
		}
	}
	return planInstall(runtime.GOOS, hasAny, needFFmpeg, needWaveform)
}

func planInstall(goos string, has func(...string) bool, needFFmpeg, needWaveform bool) InstallPlan {
	var plan InstallPlan
	if !needFFmpeg && !needWaveform {
		return plan
	}

	packages := func(ffmpeg, waveform string) []string {
		var names []string
		if needFFmpeg {
			names = append(names, ffmpeg)
		}
		if needWaveform && waveform != "" {
			names = append(names, waveform)
		}
		return names
	}

	switch {
	case goos == "darwin" && has("brew"):
		plan.Manager = "Homebrew"
		plan.Commands = append(plan.Commands, append([]string{"brew", "install"}, packages("ffmpeg", "audiowaveform")...))
	case goos == "windows" && has("winget"):
		plan.Manager = "winget"
		if needFFmpeg {
			plan.Commands = append(plan.Commands, []string{"winget", "install", "--id", "Gyan.FFmpeg", "-e"})
		}
		if needWaveform {
			plan.Manual = append(plan.Manual, "audiowaveform: "+audiowaveformDocs)
		}
	case goos == "windows" && has("choco"):
		plan.Manager = "Chocolatey"
		plan.Commands = append(plan.Commands, append([]string{"choco", "install", "-y"}, packages("ffmpeg", "audiowaveform")...))
	case goos == "linux" && has("pacman"):
		plan.Manager = "pacman"
		if needFFmpeg {
			plan.Commands = append(plan.Commands, []string{"sudo", "pacman", "-S", "--needed", "--noconfirm", "ffmpeg"})
		}
		if needWaveform {
			// audiowaveform lives in the AUR.
			switch {
			case has("yay"):
				plan.Commands = append(plan.Commands, []string{"yay", "-S", "--needed", "--noconfirm", "audiowaveform"})
			case has("paru"):
				plan.Commands = append(plan.Commands, []string{"paru", "-S", "--needed", "--noconfirm", "audiowaveform"})
			default:
				plan.Manual = append(plan.Manual, "audiowaveform: install it from the AUR (for example with yay or paru)")
			}
		}
	case goos == "linux" && has("apt-get"):
		plan.Manager = "apt"
		if needFFmpeg {
			plan.Commands = append(plan.Commands, []string{"sudo", "apt-get", "install", "-y", "ffmpeg"})
		}
		if needWaveform {
			plan.Manual = append(plan.Manual, "audiowaveform: add the BBC package repository, "+audiowaveformDocs)
		}
	case goos == "linux" && has("dnf"):
		plan.Manager = "dnf"
		if needFFmpeg {
			plan.Commands = append(plan.Commands, []string{"sudo", "dnf", "install", "-y", "ffmpeg"})
		}
		if needWaveform {
			plan.Commands = append(plan.Commands, []string{"sudo", "dnf", "install", "-y", "audiowaveform"})
		}
	default:
		if needFFmpeg {
			plan.Manual = append(plan.Manual, "ffmpeg and ffprobe: see https://ffmpeg.org/download.html")
		}
		if needWaveform {
			plan.Manual = append(plan.Manual, "audiowaveform: "+audiowaveformDocs)
		}
	}
	return plan
}

// CommandString renders a command for display.
func CommandString(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		if strings.ContainsAny(arg, " \t\"'") {
			arg = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		quoted[i] = arg
	}
	return strings.Join(quoted, " ")
}
