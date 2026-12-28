package cli

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"romerramos/trimia/internal/api"
	"romerramos/trimia/internal/transcription"
	"romerramos/trimia/internal/trimia"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type options struct {
	inputPath      string
	outputPath     string
	overwrite      bool
	language       string
	detectLanguage bool
	cutStyle       string
	cuts           trimia.CutSettings
	keepTempFiles  bool
	logDir         string
	renderMode     string
	videoEncoder   string
	videoPreset    string
	videoCRF       int
	maxHeight      int
	audioRate      string
}

func Execute() error {
	return newRootCommand().Execute()
}

func newRootCommand() *cobra.Command {
	opts := options{}

	cmd := &cobra.Command{
		Use:           "trimia [input]",
		Short:         "Remove silence and filler words from videos",
		Version:       versionString(),
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				if cmd.Flags().Changed("input") {
					return fmt.Errorf("use either positional input or --input, not both")
				}
				opts.inputPath = args[0]
			}

			cuts, err := resolveCuts(cmd.Flags(), opts.cutStyle)
			if err != nil {
				return err
			}
			opts.cuts = cuts

			return run(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.inputPath, "input", "", "input video path")
	cmd.Flags().StringVar(&opts.outputPath, "output", "", "output video path")
	cmd.Flags().BoolVar(&opts.overwrite, "overwrite", true, "overwrite output file")
	cmd.Flags().StringVar(&opts.language, "language", "", "transcription language code; empty enables language detection")
	cmd.Flags().BoolVar(&opts.detectLanguage, "detect-language", true, "ask the transcriber to detect the spoken language")
	cmd.Flags().StringVar(&opts.cutStyle, "cuts", trimia.DefaultCutStyle, "cut style: "+cutStylesHelp())
	cmd.Flags().Float64("pre-roll", 0, "override the cut style: seconds kept before each speech segment")
	cmd.Flags().Float64("post-roll", 0, "override the cut style: seconds kept after each speech segment")
	cmd.Flags().Float64("merge-gap", 0, "override the cut style: keep pauses up to this many seconds (after pre/post-roll)")
	cmd.Flags().Float64("min-piece", 0, "override the cut style: join kept pieces shorter than this many seconds to a neighbour")
	cmd.Flags().BoolVar(&opts.keepTempFiles, "keep-temp-files", false, "keep intermediate extracted audio file")
	cmd.Flags().StringVar(&opts.logDir, "log-dir", "", "directory for a timestamped run log; try tmp and tail -f the printed file")
	cmd.Flags().StringVar(&opts.renderMode, "render-mode", "segments", "video render mode: segments or filter")
	cmd.Flags().StringVar(&opts.videoEncoder, "encoder", "auto", "video encoder: auto (NVIDIA GPU when available, else CPU), nvenc or x264")
	cmd.Flags().StringVar(&opts.videoPreset, "preset", "veryfast", "encoding speed preset (x264 names); slower presets compress better but take longer")
	cmd.Flags().IntVar(&opts.videoCRF, "crf", 18, "video quality; lower is higher quality")
	cmd.Flags().IntVar(&opts.maxHeight, "max-height", 0, "limit the output height in pixels, e.g. 1080; 0 keeps the input size")
	cmd.Flags().StringVar(&opts.audioRate, "audio-rate", "320k", "output audio bitrate")
	cmd.AddCommand(newConnectCommand())
	cmd.AddCommand(newDisconnectCommand())
	cmd.AddCommand(newConfigCommand())
	cmd.AddCommand(newProviderCommand())
	cmd.AddCommand(newSetupCommand())
	cmd.AddCommand(newServeCommand())

	return cmd
}

func newServeCommand() *cobra.Command {
	var addr string
	var dataDir string
	var uploadTokenSecret string
	var allowedOrigin string
	var maxUploadBytes int64
	var logFormat string

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the Trimia HTTP API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			envFile, err := loadLocalEnv()
			if err != nil {
				return err
			}

			if uploadTokenSecret == "" {
				uploadTokenSecret = os.Getenv("TRIMIA_UPLOAD_TOKEN_SECRET")
			}
			if allowedOrigin == "" {
				allowedOrigin = os.Getenv("TRIMIA_ALLOWED_ORIGIN")
			}
			if maxUploadBytes == 0 {
				parsed, err := parseOptionalInt64Env("TRIMIA_MAX_UPLOAD_BYTES")
				if err != nil {
					return err
				}
				maxUploadBytes = parsed
			}
			if logFormat == "" {
				logFormat = os.Getenv("TRIMIA_LOG_FORMAT")
			}
			parsedLogFormat, err := api.ParseLogFormat(logFormat)
			if err != nil {
				return err
			}

			resolved, err := resolveTranscriber()
			if err != nil {
				return err
			}

			server, err := api.NewServer(api.Options{
				Transcriber:         resolved.Transcriber,
				TranscriberProvider: resolved.Provider,
				DataDir:             dataDir,
				UploadTokenSecret:   uploadTokenSecret,
				AllowedOrigin:       allowedOrigin,
				MaxUploadBytes:      maxUploadBytes,
				LogFormat:           parsedLogFormat,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Trimia API listening on http://%s\n", addr)
			fmt.Fprintf(out, "Env file: %s\n", displayEnvFile(envFile))
			fmt.Fprintf(out, "Data dir: %s\n", server.DataDir())
			fmt.Fprintf(out, "Uploads dir: %s\n", server.UploadsDir())
			fmt.Fprintf(out, "Upload auth: %s\n", enabledText(server.UploadAuthEnabled()))
			fmt.Fprintf(out, "Allowed origin: %s\n", server.AllowedOrigin())
			fmt.Fprintf(out, "Max upload bytes: %d\n", server.MaxUploadBytes())
			fmt.Fprintf(out, "Log format: %s\n", parsedLogFormat)
			fmt.Fprintf(out, "Transcriber: %s\n", resolved.Provider)
			return http.ListenAndServe(addr, server.Handler())
		},
	}

	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:3333", "HTTP API listen address")
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "directory for uploaded and rendered media")
	cmd.Flags().StringVar(&uploadTokenSecret, "upload-token-secret", "", "secret used to validate browser upload tokens; falls back to TRIMIA_UPLOAD_TOKEN_SECRET")
	cmd.Flags().StringVar(&allowedOrigin, "allowed-origin", "", "allowed browser origin for media uploads; falls back to TRIMIA_ALLOWED_ORIGIN")
	cmd.Flags().Int64Var(&maxUploadBytes, "max-upload-bytes", 0, "maximum upload size in bytes; falls back to TRIMIA_MAX_UPLOAD_BYTES or 5 GiB")
	cmd.Flags().StringVar(&logFormat, "log-format", "", "log format: human or json; falls back to TRIMIA_LOG_FORMAT")

	return cmd
}

func loadLocalEnv() (string, error) {
	for _, path := range []string{".env", "../.env"} {
		if _, err := os.Stat(path); err == nil {
			if err := godotenv.Load(path); err != nil {
				return "", fmt.Errorf("load %s: %w", path, err)
			}
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("check %s: %w", path, err)
		}
	}

	return "", nil
}

func displayEnvFile(path string) string {
	if path == "" {
		return "not found"
	}
	return path
}

func enabledText(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

func parseOptionalInt64Env(name string) (int64, error) {
	value := os.Getenv(name)
	if value == "" {
		return 0, nil
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}

func newConnectCommand() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "connect",
		Short: "Save your Deepgram API key",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				if _, err := loadDeepgramAPIKey(); err == nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "A Deepgram API key is already saved. Use --force to replace it.")
					return nil
				}
			}

			key, err := promptDeepgramAPIKey()
			if err != nil {
				return err
			}
			result, err := saveDeepgramAPIKey(key)
			if err != nil {
				return fmt.Errorf("save Deepgram API key: %w", err)
			}

			printCredentialSaveResult(cmd, result)
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "replace an existing saved Deepgram API key")

	return cmd
}

func newDisconnectCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "disconnect",
		Short: "Remove saved Deepgram API credentials",
		RunE: func(cmd *cobra.Command, args []string) error {
			removedKeyring, keyringErr := deleteKeyringDeepgramAPIKey()
			if keyringErr != nil && !isKeyringUnavailable(keyringErr) {
				return fmt.Errorf("delete OS secure store credential: %w", keyringErr)
			}

			removedFallback, fallbackPath, err := deleteFallbackDeepgramAPIKey()
			if err != nil {
				return fmt.Errorf("delete fallback config file: %w", err)
			}

			if removedKeyring {
				fmt.Fprintln(cmd.OutOrStdout(), "Removed Deepgram API key from OS secure store.")
			}
			if removedFallback {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed fallback config file: %s\n", fallbackPath)
			}
			if !removedKeyring && !removedFallback {
				fmt.Fprintln(cmd.OutOrStdout(), "No saved Deepgram API key was found.")
			}
			if keyringErr != nil && isKeyringUnavailable(keyringErr) {
				fmt.Fprintln(cmd.ErrOrStderr(), "OS secure store was unavailable; checked fallback file only.")
			}

			return nil
		},
	}

	return cmd
}

func newConfigCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show credential storage metadata",
		Run: func(cmd *cobra.Command, args []string) {
			metadata := inspectCredentialMetadata()
			selectedProvider, providerErr := loadSelectedProvider()
			out := cmd.OutOrStdout()

			if providerErr == nil {
				fmt.Fprintf(out, "Selected provider: %s\n", selectedProvider)
			} else {
				fmt.Fprintln(out, "Selected provider: not set")
			}
			for _, availability := range inspectProviderAvailability() {
				fmt.Fprintf(out, "Provider %s: %s\n", availability.Provider, availability.Message)
			}
			fmt.Fprintf(out, "Credential source: %s\n", metadata.Source)
			fmt.Fprintf(out, "Environment variable: %s\n", metadata.EnvironmentVariable)
			fmt.Fprintf(out, "OS secure store provider: %s\n", metadata.Provider)
			fmt.Fprintf(out, "OS secure store service: %s\n", metadata.Service)
			fmt.Fprintf(out, "OS secure store username: %s\n", metadata.Username)
			if metadata.KeyringAvailable {
				fmt.Fprintln(out, "OS secure store status: available")
			} else {
				fmt.Fprintln(out, "OS secure store status: unavailable")
			}
			if metadata.KeyringError != nil {
				fmt.Fprintf(out, "OS secure store error: %v\n", metadata.KeyringError)
			}
			fmt.Fprintf(out, "Fallback config file: %s\n", metadata.FallbackPath)
			fmt.Fprintln(out, "Fallback config encrypted: no")
			if metadata.FallbackExists {
				fmt.Fprintf(out, "Fallback config permissions: %04o\n", metadata.FallbackMode)
			} else {
				fmt.Fprintln(out, "Fallback config exists: no")
			}
		},
	}

	return cmd
}

func newProviderCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "provider",
		Short: "Choose the transcription provider",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProviderSelector(cmd)
		},
	}

	return cmd
}

func runProviderSelector(cmd *cobra.Command) error {
	availability := inspectProviderAvailability()
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Select transcription provider:")
	fmt.Fprintln(out)

	defaultChoice := 0
	for i, option := range availability {
		status := "available"
		if !option.Available {
			status = "unavailable - " + option.Message
		}
		fmt.Fprintf(out, "%d. %s %s\n", i+1, providerLabel(option.Provider), status)
		if defaultChoice == 0 && option.Available {
			defaultChoice = i + 1
		}
	}
	if defaultChoice == 0 {
		for i, option := range availability {
			if option.Provider == transcription.ProviderDeepgram {
				defaultChoice = i + 1
			}
		}
	}

	fmt.Fprintln(out)
	fmt.Fprintf(out, "Choose provider [%d]: ", defaultChoice)
	reader := bufio.NewReader(cmd.InOrStdin())
	input, err := reader.ReadString('\n')
	if err != nil && strings.TrimSpace(input) == "" {
		return fmt.Errorf("read provider choice: %w", err)
	}
	input = strings.TrimSpace(input)
	choice := defaultChoice
	if input != "" {
		parsed, err := strconv.Atoi(input)
		if err != nil {
			return fmt.Errorf("invalid provider choice %q", input)
		}
		choice = parsed
	}
	if choice < 1 || choice > len(availability) {
		return fmt.Errorf("provider choice must be between 1 and %d", len(availability))
	}

	selected := availability[choice-1]
	if !selected.Available && selected.Provider != transcription.ProviderDeepgram {
		return fmt.Errorf("%s is not available on this computer/server: %s", selected.Provider, selected.Message)
	}
	if selected.Provider == transcription.ProviderDeepgram && !selected.Available {
		if _, err := resolveDeepgramAPIKey(); err != nil {
			return err
		}
	}

	path, err := saveSelectedProvider(selected.Provider)
	if err != nil {
		return fmt.Errorf("save selected provider: %w", err)
	}
	fmt.Fprintf(out, "Selected provider saved: %s\n", selected.Provider)
	fmt.Fprintf(out, "Config file: %s\n", path)
	return nil
}

func providerLabel(provider transcription.Provider) string {
	switch provider {
	case transcription.ProviderWhisperCPP:
		return "whisper.cpp"
	case transcription.ProviderCrisperWhisper:
		return "CrisperWhisper"
	case transcription.ProviderDeepgram:
		return "Deepgram"
	default:
		return string(provider)
	}
}

func printCredentialSaveResult(cmd *cobra.Command, result saveCredentialResult) {
	switch result.Source {
	case credentialSourceKeyring:
		fmt.Fprintln(cmd.OutOrStdout(), "Deepgram API key saved to OS secure store.")
	case credentialSourceFallback:
		fmt.Fprintf(cmd.OutOrStdout(), "Deepgram API key saved to fallback config file: %s\n", result.FallbackPath)
		fmt.Fprintln(cmd.ErrOrStderr(), "Warning: fallback config is not encrypted. File permissions were set to 0600.")
	default:
		fmt.Fprintln(cmd.OutOrStdout(), "Deepgram API key saved.")
	}
}

func run(ctx context.Context, opts options) error {
	if opts.inputPath == "" {
		return fmt.Errorf("input video path is required")
	}

	if _, err := os.Stat(".env"); err == nil {
		if err := godotenv.Load(); err != nil {
			return fmt.Errorf("load .env: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check .env: %w", err)
	}

	if opts.outputPath == "" {
		opts.outputPath = trimia.DefaultOutputPath(opts.inputPath)
	}

	resolved, err := resolveTranscriber()
	if err != nil {
		return err
	}

	progress := newProgressPrinter()
	result, err := trimia.Process(ctx, trimia.ProcessOptions{
		InputPath:           opts.inputPath,
		OutputPath:          opts.outputPath,
		Transcriber:         resolved.Transcriber,
		TranscriberProvider: resolved.Provider,
		RemoveSilence:       true,
		RemoveFillerWords:   true,
		Language:            opts.language,
		DetectLanguage:      opts.detectLanguage,
		Cuts:                &opts.cuts,
		Overwrite:           opts.overwrite,
		KeepTempFiles:       opts.keepTempFiles,
		LogDir:              opts.logDir,
		Progress:            progress.Update,
		RenderMode:          opts.renderMode,
		VideoEncoder:        opts.videoEncoder,
		VideoPreset:         opts.videoPreset,
		VideoCRF:            opts.videoCRF,
		MaxHeight:           opts.maxHeight,
		AudioRate:           opts.audioRate,
	})
	progress.Done()
	if err != nil {
		return err
	}

	fmt.Println("Result:")
	fmt.Printf("Input: %.2fs\n", result.InputDurationSeconds)
	fmt.Printf("Output: %.2fs\n", result.OutputDurationSeconds)
	fmt.Printf("Removed: %.2fs (%.1f%%)\n", result.RemovedSeconds, result.RemovedPercent)
	fmt.Printf("File: %s\n", result.OutputPath)

	return nil
}

func cutStylesHelp() string {
	parts := make([]string, 0, len(trimia.CutStyles))
	for _, style := range trimia.CutStyles {
		parts = append(parts, style.Name+" ("+style.Description+")")
	}
	return strings.Join(parts, ", ")
}

// resolveCuts starts from the named style and applies any of the detailed
// flags that were set.
func resolveCuts(flags *pflag.FlagSet, style string) (trimia.CutSettings, error) {
	cuts, err := trimia.CutStyleSettings(style)
	if err != nil {
		return cuts, err
	}
	overrides := map[string]*float64{
		"pre-roll":  &cuts.PreRoll,
		"post-roll": &cuts.PostRoll,
		"merge-gap": &cuts.MergeGap,
		"min-piece": &cuts.MinPiece,
	}
	for name, value := range overrides {
		if flags.Changed(name) {
			if *value, err = flags.GetFloat64(name); err != nil {
				return cuts, err
			}
		}
	}
	return cuts, nil
}
