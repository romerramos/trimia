package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"romerramos/trimia/internal/setup"
	"romerramos/trimia/internal/transcription"

	"charm.land/huh/v2"
	"charm.land/huh/v2/spinner"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// errBack means the user left a step to return to the menu.
var errBack = errors.New("back")

func newSetupCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Set up dependencies and transcription providers interactively",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isInteractive() {
				return errors.New("trimia setup needs an interactive terminal")
			}
			return runSetupWizard(cmd.Context(), cmd.OutOrStdout())
		},
	}
}

func isInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

type wizard struct {
	ctx  context.Context
	stop context.CancelFunc
	out  io.Writer
}

func runSetupWizard(ctx context.Context, out io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	w := &wizard{out: out}
	w.armInterrupt(ctx)
	defer func() { w.stop() }()

	fmt.Fprintln(out, "Trimia setup")
	fmt.Fprintln(out, "Use the arrow keys and Enter to choose. Esc goes back.")
	w.checkDependencies()
	return w.menu()
}

// ask runs a single prompt. Esc or Ctrl+C returns errBack.
func ask(field huh.Field) error {
	if err := huh.Run(field); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return errBack
		}
		return err
	}
	return nil
}

// checkDependencies shows which system tools are missing and offers to
// install them, until everything is found or the user moves on.
func (w *wizard) checkDependencies() {
	for {
		var missing []setup.Dependency
		fmt.Fprintln(w.out)
		fmt.Fprintln(w.out, "System dependencies:")
		for _, dep := range setup.CheckDependencies() {
			if dep.Found() {
				fmt.Fprintf(w.out, "  ✓ %-14s %s\n", dep.Name, dep.Path)
				continue
			}
			fmt.Fprintf(w.out, "  ✗ %-14s missing (%s)\n", dep.Name, dep.Purpose)
			missing = append(missing, dep)
		}
		if len(missing) == 0 {
			return
		}

		plan := setup.PlanInstall(missing)
		var lines []string
		for _, command := range plan.Commands {
			lines = append(lines, "  $ "+setup.CommandString(command))
		}
		for _, note := range plan.Manual {
			lines = append(lines, "  • "+note)
		}

		var options []huh.Option[string]
		if len(plan.Commands) > 0 {
			options = append(options, huh.NewOption("Install them now with "+plan.Manager, "install"))
		}
		options = append(options,
			huh.NewOption("Check again (I installed them myself)", "recheck"),
			huh.NewOption("Skip for now", "skip"),
		)

		choice := ""
		err := ask(huh.NewSelect[string]().
			Title("Some dependencies are missing").
			Description(strings.Join(lines, "\n")).
			Options(options...).
			Value(&choice))
		if err != nil || choice == "skip" {
			return
		}
		if choice == "install" {
			for _, command := range plan.Commands {
				fmt.Fprintf(w.out, "$ %s\n", setup.CommandString(command))
				if err := runAttached(w.ctx, command); err != nil {
					fmt.Fprintf(w.out, "✗ %v\n", err)
					break
				}
			}
		}
	}
}

// runAttached runs a command connected to the terminal, so package managers
// can ask for a sudo password or confirmation.
func runAttached(ctx context.Context, args []string) error {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (w *wizard) menu() error {
	for {
		if w.ctx.Err() != nil {
			w.armInterrupt(context.Background())
		}
		selected, _ := loadSelectedProvider()
		label := func(name string, availability providerAvailability) string {
			status := "not set up"
			if availability.Available {
				status = "ready"
			}
			if availability.Provider == selected {
				status += ", default"
			}
			return fmt.Sprintf("%-34s %s", name, status)
		}

		defaultLabel := "none"
		if selected != "" {
			defaultLabel = providerLabel(selected)
		}

		choice := ""
		err := ask(huh.NewSelect[string]().
			Title("What do you want to set up?").
			Options(
				huh.NewOption(label("whisper.cpp (local)", inspectWhisperCPPAvailability()), "whispercpp"),
				huh.NewOption(label("CrisperWhisper (local, verbatim)", inspectCrisperWhisperAvailability()), "crisperwhisper"),
				huh.NewOption(label("Deepgram (cloud)", inspectDeepgramAvailability()), "deepgram"),
				huh.NewOption(fmt.Sprintf("%-34s %s", "Default provider", defaultLabel), "default"),
				huh.NewOption("System dependencies", "dependencies"),
				huh.NewOption("Done", "done"),
			).
			Value(&choice))
		if errors.Is(err, errBack) || choice == "done" {
			w.summary()
			return nil
		}
		if err != nil {
			return err
		}

		var stepErr error
		switch choice {
		case "whispercpp":
			stepErr = w.setupWhisperCPP()
		case "crisperwhisper":
			stepErr = w.setupCrisperWhisper()
		case "deepgram":
			stepErr = w.setupDeepgram()
		case "default":
			stepErr = w.chooseDefaultProvider()
		case "dependencies":
			w.checkDependencies()
		}
		switch {
		case stepErr == nil, errors.Is(stepErr, errBack):
		case errors.Is(stepErr, context.Canceled):
			fmt.Fprintln(w.out, "✗ Cancelled.")
		default:
			fmt.Fprintf(w.out, "✗ %v\n", stepErr)
		}
	}
}

// armInterrupt makes Ctrl+C cancel the running download, build or install
// instead of killing the wizard. It is re-armed after each cancellation.
func (w *wizard) armInterrupt(parent context.Context) {
	if w.stop != nil {
		w.stop()
	}
	w.ctx, w.stop = signal.NotifyContext(parent, os.Interrupt)
}

func (w *wizard) summary() {
	fmt.Fprintln(w.out)
	for _, availability := range inspectProviderAvailability() {
		mark := "✗"
		if availability.Available {
			mark = "✓"
		}
		fmt.Fprintf(w.out, "  %s %-16s %s\n", mark, providerLabel(availability.Provider), availability.Message)
	}
	if selected, err := loadSelectedProvider(); err == nil {
		fmt.Fprintf(w.out, "Default provider: %s\n", providerLabel(selected))
		fmt.Fprintln(w.out, "You're set. Run: trimia your-video.mp4")
	} else {
		fmt.Fprintln(w.out, "No default provider yet. Run `trimia setup` again when you're ready.")
	}
}

func (w *wizard) setupWhisperCPP() error {
	settings := loadLocalSettings()

	binary := settings.WhisperCPPBinary
	if binary == "" || !isExecutable(binary) {
		var err error
		if binary, err = w.installWhisperCLI(); err != nil {
			return err
		}
	} else {
		keep := true
		err := ask(huh.NewSelect[bool]().
			Title("whisper-cli").
			Description("Found at "+binary).
			Options(huh.NewOption("Keep it", true), huh.NewOption("Install a different one", false)).
			Value(&keep))
		if err != nil {
			return err
		}
		if !keep {
			if binary, err = w.installWhisperCLI(); err != nil {
				return err
			}
		}
	}

	model, err := w.chooseWhisperModel(settings.WhisperCPPModel)
	if err != nil {
		return err
	}

	if _, err := updateConfig(func(config *storedConfig) {
		config.WhisperCPPBinary = binary
		config.WhisperCPPModel = model
	}); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	fmt.Fprintln(w.out, "✓ whisper.cpp is ready.")
	return w.offerDefault(transcription.ProviderWhisperCPP)
}

func (w *wizard) installWhisperCLI() (string, error) {
	missingTools := setup.MissingWhisperBuildTools()

	var options []huh.Option[string]
	if setup.CanBrewInstallWhisperCPP() {
		options = append(options, huh.NewOption("Install with Homebrew (brew install whisper-cpp)", "brew"))
	}
	description := "whisper.cpp has no prebuilt download for this system, so Trimia builds it for you."
	if len(missingTools) == 0 {
		options = append(options, huh.NewOption("Build from source (takes a few minutes)", "build"))
	} else {
		description = "Building whisper.cpp from source needs: " + strings.Join(missingTools, ", ") + ". Install them and come back, or use an existing whisper-cli."
	}
	options = append(options,
		huh.NewOption("Use a whisper-cli I already have", "path"),
		huh.NewOption("Back", "back"),
	)

	choice := ""
	if err := ask(huh.NewSelect[string]().Title("Install whisper-cli").Description(description).Options(options...).Value(&choice)); err != nil {
		return "", err
	}

	switch choice {
	case "brew":
		fmt.Fprintln(w.out, "$ brew install whisper-cpp")
		return setup.BrewInstallWhisperCPP(w.ctx, os.Stdout)
	case "build":
		return w.buildWhisperCPP()
	case "path":
		return askExecutablePath("Path to whisper-cli")
	default:
		return "", errBack
	}
}

func (w *wizard) buildWhisperCPP() (string, error) {
	cuda := false
	if gpu, ok := setup.DetectNVIDIAGPU(); ok && setup.HasCUDAToolkit() {
		err := ask(huh.NewConfirm().
			Title("Build with NVIDIA GPU support?").
			Description(gpu.Name + " detected. GPU transcription is much faster, but the build takes longer.").
			Affirmative("Yes, use the GPU").
			Negative("No, CPU only").
			Value(&cuda))
		if err != nil {
			return "", err
		}
	}

	logPath, err := setup.Dir("whispercpp", "build.log")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return "", err
	}
	logFile, err := os.Create(logPath)
	if err != nil {
		return "", err
	}
	defer logFile.Close()

	var binary string
	buildErr := spinner.New().
		Title("Building whisper.cpp (log: " + logPath + ")").
		Context(w.ctx).
		ActionWithErr(func(ctx context.Context) error {
			var err error
			binary, err = setup.BuildWhisperCPP(ctx, cuda, logFile)
			return err
		}).
		Run()
	if buildErr != nil {
		return "", fmt.Errorf("build whisper.cpp: %w (see %s)", buildErr, logPath)
	}
	fmt.Fprintf(w.out, "✓ Built whisper-cli: %s\n", binary)
	return binary, nil
}

func (w *wizard) setupCrisperWhisper() error {
	settings := loadLocalSettings()

	if settings.CrisperWhisperPython == "" {
		accepted := true
		err := ask(huh.NewConfirm().
			Title("About CrisperWhisper").
			Description("CrisperWhisper writes down every \"um\", \"eh\" and false start, so Trimia can cut them.\n" +
				"Trimia installs it with its own private copy of Python in ~/.trimia, so you don't need Python installed.\n\n" +
				"Its models are licensed for non-commercial research use only.").
			Affirmative("Continue").
			Negative("Back").
			Value(&accepted))
		if err != nil {
			return err
		}
		if !accepted {
			return errBack
		}
	}

	python, device, err := w.chooseCrisperVariant(settings)
	if err != nil {
		return err
	}
	model, err := w.chooseCrisperModel(python, device, settings.CrisperWhisperModel)
	if err != nil {
		return err
	}
	if _, err := updateConfig(func(config *storedConfig) {
		config.CrisperWhisperPython = python
		config.CrisperWhisperDevice = device
		config.CrisperWhisperModel = model
	}); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	fmt.Fprintln(w.out, "✓ CrisperWhisper is ready.")
	return w.offerDefault(transcription.ProviderCrisperWhisper)
}

// chooseCrisperVariant installs CrisperWhisper for the CPU or an NVIDIA GPU,
// or keeps the current install. It returns the interpreter and device.
func (w *wizard) chooseCrisperVariant(settings localSettings) (string, string, error) {
	var options []huh.Option[string]
	if settings.CrisperWhisperPython != "" && isExecutable(settings.CrisperWhisperPython) {
		options = append(options, huh.NewOption("Keep the current install", "keep"))
	}
	variants := setup.CrisperVariants()
	for _, variant := range variants {
		status := variant.Size + " download"
		if _, ok := setup.CrisperPython(variant); ok {
			status = "installed"
		}
		options = append(options, huh.NewOption(fmt.Sprintf("%s · %s", variant.Description, status), variant.Device))
	}
	options = append(options, huh.NewOption("Back", "back"))

	description := "Runs on the CPU."
	if gpu, ok := setup.DetectNVIDIAGPU(); ok && len(variants) > 1 {
		description = gpu.Name + " detected. The GPU version is much faster but a bigger download."
	}

	choice := ""
	if err := ask(huh.NewSelect[string]().Title("Install CrisperWhisper").Description(description).Options(options...).Value(&choice)); err != nil {
		return "", "", err
	}
	switch choice {
	case "keep":
		return settings.CrisperWhisperPython, settings.CrisperWhisperDevice, nil
	case "back":
		return "", "", errBack
	}

	variant := setup.VariantForDevice(choice)
	if python, ok := setup.CrisperPython(variant); ok {
		return python, variant.Device, nil
	}

	var python string
	err := w.runLogged("Installing CrisperWhisper ("+variant.Size+", this can take a few minutes)", "install.log", func(ctx context.Context, log io.Writer) error {
		var err error
		python, err = setup.InstallCrisperWhisper(ctx, variant, log)
		return err
	})
	if err != nil {
		return "", "", err
	}
	fmt.Fprintln(w.out, "✓ CrisperWhisper installed.")
	return python, variant.Device, nil
}

func (w *wizard) chooseCrisperModel(python, device, current string) (string, error) {
	var options []huh.Option[string]
	for _, model := range setup.CrisperModels {
		label := fmt.Sprintf("%-8s ~%s · %s", model.ID, formatBytes(model.Size), model.Description)
		if model.ID == current {
			label = fmt.Sprintf("%-8s current · %s", model.ID, model.Description)
		}
		options = append(options, huh.NewOption(label, model.ID))
	}
	options = append(options, huh.NewOption("Back", "back"))

	choice := current
	if choice == "" {
		choice = "small"
		if device == "cuda" {
			choice = "turbo"
		}
	}
	if err := ask(huh.NewSelect[string]().Title("CrisperWhisper model").Description("Bigger models are more accurate but slower.").Options(options...).Value(&choice)); err != nil {
		return "", err
	}
	if choice == "back" {
		return "", errBack
	}

	for _, model := range setup.CrisperModels {
		if model.ID != choice {
			continue
		}
		err := w.runLogged("Downloading the "+model.ID+" model (~"+formatBytes(model.Size)+")", "model.log", func(ctx context.Context, log io.Writer) error {
			return setup.DownloadCrisperModel(ctx, python, device, model, log)
		})
		if err != nil {
			return "", err
		}
		return model.ID, nil
	}
	return "", errBack
}

// runLogged runs a long step behind a spinner, writing its output to a log
// file in ~/.trimia/crisperwhisper that is named in errors.
func (w *wizard) runLogged(title, logName string, action func(context.Context, io.Writer) error) error {
	dir, err := setup.CrisperDataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(dir, logName)
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()

	runErr := spinner.New().
		Title(title).
		Context(w.ctx).
		ActionWithErr(func(ctx context.Context) error { return action(ctx, logFile) }).
		Run()
	if runErr != nil {
		return fmt.Errorf("%w (log: %s)", runErr, logPath)
	}
	return nil
}

// chooseWhisperModel lets the user pick a model to download, keep the
// current one, or point at a file they already have. It returns the model path.
func (w *wizard) chooseWhisperModel(current string) (string, error) {
	var options []huh.Option[string]
	if current != "" && setup.IsDownloaded(current) {
		options = append(options, huh.NewOption("Keep "+filepath.Base(current), "keep"))
	}
	for _, model := range setup.WhisperModels {
		status := formatBytes(model.Size) + " download"
		if path, err := setup.WhisperModelPath(model); err == nil && setup.IsDownloaded(path) {
			status = "downloaded"
		}
		options = append(options, huh.NewOption(fmt.Sprintf("%-20s %s · %s", model.ID, status, model.Description), model.ID))
	}
	options = append(options,
		huh.NewOption("Use a model file I already have", "path"),
		huh.NewOption("Back", "back"),
	)

	choice := ""
	if err := ask(huh.NewSelect[string]().Title("whisper.cpp model").Description("Bigger models are more accurate but slower.").Options(options...).Value(&choice)); err != nil {
		return "", err
	}

	switch choice {
	case "keep":
		return current, nil
	case "path":
		return askFilePath("Path to the model file")
	case "back":
		return "", errBack
	}
	for _, model := range setup.WhisperModels {
		if model.ID == choice {
			done := w.progress("Downloading " + model.ID)
			path, err := setup.InstallWhisperModel(w.ctx, model, done.update)
			done.finish(err)
			return path, err
		}
	}
	return "", errBack
}

func (w *wizard) setupDeepgram() error {
	availability := inspectDeepgramAvailability()
	if availability.Available {
		if strings.TrimSpace(os.Getenv(deepgramEnvVar)) != "" {
			fmt.Fprintf(w.out, "Deepgram uses the key in %s. Unset it to manage the key here.\n", deepgramEnvVar)
			return w.offerDefault(transcription.ProviderDeepgram)
		}

		choice := ""
		err := ask(huh.NewSelect[string]().
			Title("Deepgram").
			Description("A Deepgram API key is saved.").
			Options(
				huh.NewOption("Keep it", "keep"),
				huh.NewOption("Replace the saved key", "replace"),
				huh.NewOption("Remove the saved key", "remove"),
			).
			Value(&choice))
		if err != nil {
			return err
		}
		switch choice {
		case "keep":
			return w.offerDefault(transcription.ProviderDeepgram)
		case "remove":
			if _, err := deleteKeyringDeepgramAPIKey(); err != nil && !isKeyringUnavailable(err) {
				return err
			}
			if _, _, err := deleteFallbackDeepgramAPIKey(); err != nil {
				return err
			}
			fmt.Fprintln(w.out, "✓ Deepgram API key removed.")
			return nil
		}
	}

	key := ""
	err := ask(huh.NewInput().
		Title("Deepgram API key").
		Description("Deepgram is a paid cloud service. New accounts get $200 in free credits: https://deepgram.com/").
		EchoMode(huh.EchoModePassword).
		Value(&key).
		Validate(func(value string) error {
			if strings.TrimSpace(value) == "" {
				return errors.New("enter your API key")
			}
			return nil
		}))
	if err != nil {
		return err
	}
	result, err := saveDeepgramAPIKey(key)
	if err != nil {
		return fmt.Errorf("save Deepgram API key: %w", err)
	}
	if result.Source == credentialSourceFallback {
		fmt.Fprintf(w.out, "✓ Deepgram API key saved to %s (not encrypted, permissions 0600).\n", result.FallbackPath)
	} else {
		fmt.Fprintln(w.out, "✓ Deepgram API key saved to the OS secure store.")
	}
	return w.offerDefault(transcription.ProviderDeepgram)
}

func (w *wizard) chooseDefaultProvider() error {
	selected, _ := loadSelectedProvider()

	var options []huh.Option[transcription.Provider]
	for _, availability := range inspectProviderAvailability() {
		if availability.Available {
			options = append(options, huh.NewOption(providerLabel(availability.Provider), availability.Provider))
		}
	}
	if len(options) == 0 {
		fmt.Fprintln(w.out, "Set up a provider first.")
		return nil
	}

	choice := selected
	if err := ask(huh.NewSelect[transcription.Provider]().Title("Default transcription provider").Options(options...).Value(&choice)); err != nil {
		return err
	}
	return w.saveDefault(choice)
}

// offerDefault makes provider the default when there is none (or the current
// one no longer works), and otherwise asks.
func (w *wizard) offerDefault(provider transcription.Provider) error {
	selected, err := loadSelectedProvider()
	if err == nil && selected == provider {
		return nil
	}
	if err != nil || !providerAvailable(selected) {
		return w.saveDefault(provider)
	}

	makeDefault := false
	if err := ask(huh.NewConfirm().
		Title(fmt.Sprintf("Use %s by default?", providerLabel(provider))).
		Description("Your default is " + providerLabel(selected) + ".").
		Value(&makeDefault)); err != nil {
		return err
	}
	if makeDefault {
		return w.saveDefault(provider)
	}
	return nil
}

func (w *wizard) saveDefault(provider transcription.Provider) error {
	if _, err := saveSelectedProvider(provider); err != nil {
		return fmt.Errorf("save default provider: %w", err)
	}
	fmt.Fprintf(w.out, "✓ %s is your default provider.\n", providerLabel(provider))
	return nil
}

func providerAvailable(provider transcription.Provider) bool {
	for _, availability := range inspectProviderAvailability() {
		if availability.Provider == provider {
			return availability.Available
		}
	}
	return false
}

func askExecutablePath(title string) (string, error) {
	path := ""
	err := ask(huh.NewInput().Title(title).Value(&path).Validate(func(value string) error {
		if !isExecutable(expandHome(value)) {
			return errors.New("not an executable file")
		}
		return nil
	}))
	return absPath(expandHome(path)), err
}

func askFilePath(title string) (string, error) {
	path := ""
	err := ask(huh.NewInput().Title(title).Value(&path).Validate(func(value string) error {
		if !setup.IsDownloaded(expandHome(value)) {
			return errors.New("file not found")
		}
		return nil
	}))
	return absPath(expandHome(path)), err
}

func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}

func absPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func isExecutable(path string) bool {
	resolved, err := exec.LookPath(path)
	if err != nil {
		return false
	}
	info, err := os.Stat(resolved)
	return err == nil && !info.IsDir() && info.Mode().Perm()&0o111 != 0
}

// downloadProgress prints a single updating progress line.
type downloadProgress struct {
	out   io.Writer
	label string
	last  time.Time
}

func (w *wizard) progress(label string) *downloadProgress {
	return &downloadProgress{out: w.out, label: label}
}

func (p *downloadProgress) update(done, total int64) {
	if time.Since(p.last) < 100*time.Millisecond && done != total {
		return
	}
	p.last = time.Now()
	if total > 0 {
		fmt.Fprintf(p.out, "\r  %s  %s / %s  %3d%%   ", p.label, formatBytes(done), formatBytes(total), done*100/total)
	} else {
		fmt.Fprintf(p.out, "\r  %s  %s   ", p.label, formatBytes(done))
	}
}

func (p *downloadProgress) finish(err error) {
	if p.last.IsZero() {
		return
	}
	if err == nil {
		fmt.Fprintln(p.out, "✓")
	} else {
		fmt.Fprintln(p.out)
	}
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
}
