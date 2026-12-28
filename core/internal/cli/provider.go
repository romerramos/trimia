package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"romerramos/trimia/internal/crisperwhisper"
	"romerramos/trimia/internal/deepgram"
	"romerramos/trimia/internal/setup"
	"romerramos/trimia/internal/transcription"
	"romerramos/trimia/internal/whispercpp"

	"charm.land/huh/v2"
	"github.com/zalando/go-keyring"
)

type resolvedProvider struct {
	Provider    transcription.Provider
	Transcriber transcription.Transcriber
}

func resolveTranscriber() (resolvedProvider, error) {
	provider, err := loadSelectedProvider()
	if err == nil {
		return transcriberForProvider(provider)
	}
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return resolvedProvider{}, err
	}

	if provider, ok := firstAvailableProvider(); ok {
		return transcriberForProvider(provider)
	}

	if !isInteractive() {
		return resolvedProvider{}, fmt.Errorf("no transcription provider is set up: run `trimia setup`, or set %s for Deepgram", deepgramEnvVar)
	}
	openWizard := true
	if err := ask(huh.NewConfirm().
		Title("No transcription provider is set up yet").
		Description("The setup wizard installs a local provider or connects Deepgram.").
		Affirmative("Open setup").
		Negative("Cancel").
		Value(&openWizard)); err != nil || !openWizard {
		return resolvedProvider{}, errors.New("no transcription provider is set up: run `trimia setup`")
	}
	if err := runSetupWizard(context.Background(), os.Stdout); err != nil {
		return resolvedProvider{}, err
	}

	provider, err = loadSelectedProvider()
	if err != nil {
		return resolvedProvider{}, errors.New("no transcription provider is set up: run `trimia setup`")
	}
	return transcriberForProvider(provider)
}

func crisperDataDir() string {
	dir, _ := setup.CrisperDataDir()
	return dir
}

// firstAvailableProvider picks a provider when none is selected, preferring
// local ones.
func firstAvailableProvider() (transcription.Provider, bool) {
	for _, availability := range inspectProviderAvailability() {
		if availability.Available {
			return availability.Provider, true
		}
	}
	return "", false
}

func transcriberForProvider(provider transcription.Provider) (resolvedProvider, error) {
	settings := loadLocalSettings()
	switch provider {
	case transcription.ProviderWhisperCPP:
		availability := inspectWhisperCPPAvailability()
		if !availability.Available {
			return resolvedProvider{}, fmt.Errorf("whisper.cpp is not available on this computer/server: %s", availability.Message)
		}
		return resolvedProvider{
			Provider: provider,
			Transcriber: whispercpp.NewTranscriber(whispercpp.Options{
				BinaryPath: settings.WhisperCPPBinary,
				ModelPath:  settings.WhisperCPPModel,
				Prompt:     settings.WhisperCPPPrompt,
			}),
		}, nil
	case transcription.ProviderCrisperWhisper:
		availability := inspectCrisperWhisperAvailability()
		if !availability.Available {
			return resolvedProvider{}, fmt.Errorf("CrisperWhisper is not available on this computer/server: %s", availability.Message)
		}
		return resolvedProvider{
			Provider: provider,
			Transcriber: crisperwhisper.NewTranscriber(crisperwhisper.Options{
				PythonPath: settings.CrisperWhisperPython,
				Model:      settings.CrisperWhisperModel,
				Device:     settings.CrisperWhisperDevice,
				DataDir:    crisperDataDir(),
			}),
		}, nil
	case transcription.ProviderDeepgram:
		key := strings.TrimSpace(os.Getenv(deepgramEnvVar))
		if key == "" {
			var err error
			if key, err = loadDeepgramAPIKey(); err != nil {
				if errors.Is(err, keyring.ErrNotFound) {
					return resolvedProvider{}, errors.New("no Deepgram API key is saved: run `trimia setup` or `trimia connect`")
				}
				return resolvedProvider{}, err
			}
		}
		return resolvedProvider{Provider: provider, Transcriber: deepgram.NewTranscriber(key)}, nil
	default:
		return resolvedProvider{}, fmt.Errorf("unsupported provider %q", provider)
	}
}
