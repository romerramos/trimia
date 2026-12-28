package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"romerramos/trimia/internal/setup"
	"romerramos/trimia/internal/transcription"

	"github.com/zalando/go-keyring"
	"golang.org/x/term"
)

const (
	deepgramEnvVar      = "DEEPGRAM_API_KEY"
	whisperCPPBinaryEnv = "TRIMIA_WHISPER_CPP_BINARY"
	whisperCPPModelEnv  = "TRIMIA_WHISPER_CPP_MODEL"
	whisperCPPPromptEnv = "TRIMIA_WHISPER_CPP_PROMPT"
	crisperPythonEnv    = "TRIMIA_CRISPERWHISPER_PYTHON"
	crisperModelEnv     = "TRIMIA_CRISPERWHISPER_MODEL"
	crisperDeviceEnv    = "TRIMIA_CRISPERWHISPER_DEVICE"
	deepgramKeyService  = "trimia"
	deepgramKeyUsername = "deepgram-api-key"
	configDirName       = ".trimia"
	configFileName      = "config.json"
)

type credentialSource string

const (
	credentialSourceNone     credentialSource = "none"
	credentialSourceEnv      credentialSource = "environment variable"
	credentialSourceKeyring  credentialSource = "OS secure store"
	credentialSourceFallback credentialSource = "fallback file"
)

type credentialMetadata struct {
	Source              credentialSource
	EnvironmentVariable string
	Provider            string
	Service             string
	Username            string
	FallbackPath        string
	FallbackExists      bool
	FallbackMode        os.FileMode
	KeyringAvailable    bool
	KeyringError        error
}

type storedConfig struct {
	SelectedProvider     string `json:"selected_provider,omitempty"`
	DeepgramAPIKey       string `json:"deepgram_api_key,omitempty"`
	WhisperCPPBinary     string `json:"whisper_cpp_binary,omitempty"`
	WhisperCPPModel      string `json:"whisper_cpp_model,omitempty"`
	CrisperWhisperPython string `json:"crisperwhisper_python,omitempty"`
	CrisperWhisperModel  string `json:"crisperwhisper_model,omitempty"`
	CrisperWhisperDevice string `json:"crisperwhisper_device,omitempty"`
}

// localSettings are the paths and options for the local providers. Each one
// comes from its environment variable, else from the config file written by
// `trimia setup`.
type localSettings struct {
	WhisperCPPBinary     string
	WhisperCPPModel      string
	WhisperCPPPrompt     string
	CrisperWhisperPython string
	CrisperWhisperModel  string
	CrisperWhisperDevice string
}

func loadLocalSettings() localSettings {
	config, _, _ := loadFallbackConfig()
	pick := func(env, configured string) string {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value
		}
		return strings.TrimSpace(configured)
	}

	settings := localSettings{
		WhisperCPPBinary:     pick(whisperCPPBinaryEnv, config.WhisperCPPBinary),
		WhisperCPPModel:      pick(whisperCPPModelEnv, config.WhisperCPPModel),
		WhisperCPPPrompt:     os.Getenv(whisperCPPPromptEnv),
		CrisperWhisperPython: pick(crisperPythonEnv, config.CrisperWhisperPython),
		CrisperWhisperModel:  pick(crisperModelEnv, config.CrisperWhisperModel),
		CrisperWhisperDevice: pick(crisperDeviceEnv, config.CrisperWhisperDevice),
	}
	if settings.WhisperCPPBinary == "" {
		settings.WhisperCPPBinary, _ = setup.FindWhisperCLI()
	}
	return settings
}

// updateConfig loads the config file, applies change and saves it.
func updateConfig(change func(*storedConfig)) (string, error) {
	config, _, err := loadFallbackConfig()
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return "", err
	}
	change(&config)
	return saveFallbackConfig(config)
}

type providerAvailability struct {
	Provider  transcription.Provider
	Available bool
	Message   string
}

type saveCredentialResult struct {
	Source       credentialSource
	FallbackPath string
}

type removedCredentials struct {
	Keyring            bool
	KeyringUnavailable bool
	Fallback           bool
	FallbackPath       string
}

func resolveDeepgramAPIKey() (string, error) {
	if key := strings.TrimSpace(os.Getenv(deepgramEnvVar)); key != "" {
		return key, nil
	}

	key, err := loadDeepgramAPIKey()
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, keyring.ErrNotFound) {
		return "", err
	}

	key, err = promptDeepgramAPIKey()
	if err != nil {
		return "", err
	}

	if _, err := saveDeepgramAPIKey(key); err != nil {
		return "", fmt.Errorf("save Deepgram API key: %w", err)
	}

	return key, nil
}

func loadDeepgramAPIKey() (string, error) {
	key, err := loadKeyringDeepgramAPIKey()
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, keyring.ErrNotFound) && !isKeyringUnavailable(err) {
		return "", err
	}

	return loadFallbackDeepgramAPIKey()
}

func loadKeyringDeepgramAPIKey() (string, error) {
	key, err := keyring.Get(deepgramKeyService, deepgramKeyUsername)
	if err != nil {
		return "", err
	}

	key = strings.TrimSpace(key)
	if key == "" {
		return "", keyring.ErrNotFound
	}

	return key, nil
}

func saveDeepgramAPIKey(key string) (saveCredentialResult, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return saveCredentialResult{}, errors.New("Deepgram API key cannot be empty")
	}

	err := keyring.Set(deepgramKeyService, deepgramKeyUsername, key)
	if err == nil {
		return saveCredentialResult{Source: credentialSourceKeyring}, nil
	}
	if !isKeyringUnavailable(err) {
		return saveCredentialResult{}, err
	}

	path, err := saveFallbackDeepgramAPIKey(key)
	if err != nil {
		return saveCredentialResult{}, err
	}

	return saveCredentialResult{Source: credentialSourceFallback, FallbackPath: path}, nil
}

func fallbackConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home directory: %w", err)
	}

	return filepath.Join(home, configDirName, configFileName), nil
}

func loadFallbackConfig() (storedConfig, string, error) {
	path, err := fallbackConfigPath()
	if err != nil {
		return storedConfig{}, "", err
	}

	bytes, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return storedConfig{}, path, keyring.ErrNotFound
		}
		return storedConfig{}, path, err
	}

	var config storedConfig
	if err := json.Unmarshal(bytes, &config); err != nil {
		return storedConfig{}, path, fmt.Errorf("read %s: %w", path, err)
	}

	return config, path, nil
}

func saveFallbackConfig(config storedConfig) (string, error) {
	path, err := fallbackConfigPath()
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}

	bytes, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	bytes = append(bytes, '\n')

	if err := os.WriteFile(path, bytes, 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}

	return path, nil
}

func loadSelectedProvider() (transcription.Provider, error) {
	config, _, err := loadFallbackConfig()
	if err != nil {
		return "", err
	}

	provider := transcription.Provider(strings.TrimSpace(config.SelectedProvider))
	if provider == "" {
		return "", keyring.ErrNotFound
	}
	if !isSupportedProvider(provider) {
		return "", fmt.Errorf("unsupported selected provider %q", provider)
	}

	return provider, nil
}

func saveSelectedProvider(provider transcription.Provider) (string, error) {
	if !isSupportedProvider(provider) {
		return "", fmt.Errorf("unsupported provider %q", provider)
	}

	return updateConfig(func(config *storedConfig) { config.SelectedProvider = string(provider) })
}

func isSupportedProvider(provider transcription.Provider) bool {
	switch provider {
	case transcription.ProviderWhisperCPP, transcription.ProviderCrisperWhisper, transcription.ProviderDeepgram:
		return true
	default:
		return false
	}
}

func loadFallbackDeepgramAPIKey() (string, error) {
	config, _, err := loadFallbackConfig()
	if err != nil {
		return "", err
	}

	key := strings.TrimSpace(config.DeepgramAPIKey)
	if key == "" {
		return "", keyring.ErrNotFound
	}

	return key, nil
}

func saveFallbackDeepgramAPIKey(key string) (string, error) {
	return updateConfig(func(config *storedConfig) { config.DeepgramAPIKey = key })
}

func deleteFallbackDeepgramAPIKey() (bool, string, error) {
	path, err := fallbackConfigPath()
	if err != nil {
		return false, "", err
	}

	config, _, err := loadFallbackConfig()
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return false, path, nil
		}
		return false, path, err
	}
	if strings.TrimSpace(config.DeepgramAPIKey) == "" {
		return false, path, nil
	}
	config.DeepgramAPIKey = ""

	if config == (storedConfig{}) {
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				return false, path, nil
			}
			return false, path, err
		}
		return true, path, nil
	}

	if _, err := saveFallbackConfig(config); err != nil {
		if os.IsNotExist(err) {
			return false, path, nil
		}
		return false, path, err
	}

	return true, path, nil
}

func inspectProviderAvailability() []providerAvailability {
	return []providerAvailability{inspectWhisperCPPAvailability(), inspectCrisperWhisperAvailability(), inspectDeepgramAvailability()}
}

func inspectWhisperCPPAvailability() providerAvailability {
	settings := loadLocalSettings()
	unavailable := func(format string, args ...any) providerAvailability {
		return providerAvailability{Provider: transcription.ProviderWhisperCPP, Message: fmt.Sprintf(format, args...)}
	}

	if settings.WhisperCPPBinary == "" {
		return unavailable("whisper.cpp is not installed; run `trimia setup`")
	}
	if !isExecutable(settings.WhisperCPPBinary) {
		return unavailable("whisper.cpp executable not found: %s", settings.WhisperCPPBinary)
	}
	if settings.WhisperCPPModel == "" {
		return unavailable("no whisper.cpp model downloaded; run `trimia setup`")
	}
	if !setup.IsDownloaded(settings.WhisperCPPModel) {
		return unavailable("whisper.cpp model file not found: %s", settings.WhisperCPPModel)
	}

	return providerAvailability{Provider: transcription.ProviderWhisperCPP, Available: true, Message: "available"}
}

func inspectCrisperWhisperAvailability() providerAvailability {
	settings := loadLocalSettings()
	provider := transcription.ProviderCrisperWhisper
	if settings.CrisperWhisperPython == "" {
		return providerAvailability{Provider: provider, Message: "CrisperWhisper is not installed; run `trimia setup`"}
	}
	if !isExecutable(settings.CrisperWhisperPython) {
		return providerAvailability{Provider: provider, Message: "CrisperWhisper Python not found: " + settings.CrisperWhisperPython}
	}
	return providerAvailability{Provider: provider, Available: true, Message: "available"}
}

func inspectDeepgramAvailability() providerAvailability {
	if strings.TrimSpace(os.Getenv(deepgramEnvVar)) != "" {
		return providerAvailability{Provider: transcription.ProviderDeepgram, Available: true, Message: fmt.Sprintf("available through %s", deepgramEnvVar)}
	}
	if _, err := loadDeepgramAPIKey(); err == nil {
		return providerAvailability{Provider: transcription.ProviderDeepgram, Available: true, Message: "available through saved API key"}
	} else if !errors.Is(err, keyring.ErrNotFound) {
		return providerAvailability{Provider: transcription.ProviderDeepgram, Message: err.Error()}
	}

	return providerAvailability{Provider: transcription.ProviderDeepgram, Message: "Deepgram API key is not configured"}
}

func deleteKeyringDeepgramAPIKey() (bool, error) {
	err := keyring.Delete(deepgramKeyService, deepgramKeyUsername)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, keyring.ErrNotFound) {
		return false, nil
	}
	return false, err
}

// removeDeepgramAPIKey removes the saved key wherever it is.
func removeDeepgramAPIKey() (removedCredentials, error) {
	var removed removedCredentials
	var err error
	removed.Keyring, err = deleteKeyringDeepgramAPIKey()
	if err != nil {
		if !isKeyringUnavailable(err) {
			return removed, fmt.Errorf("delete OS secure store credential: %w", err)
		}
		removed.KeyringUnavailable = true
	}
	removed.Fallback, removed.FallbackPath, err = deleteFallbackDeepgramAPIKey()
	if err != nil {
		return removed, fmt.Errorf("delete fallback config file: %w", err)
	}
	return removed, nil
}

func inspectCredentialMetadata() credentialMetadata {
	metadata := credentialMetadata{
		Source:              credentialSourceNone,
		EnvironmentVariable: deepgramEnvVar,
		Provider:            keyringProviderName(),
		Service:             deepgramKeyService,
		Username:            deepgramKeyUsername,
	}
	if path, err := fallbackConfigPath(); err == nil {
		metadata.FallbackPath = path
	} else {
		metadata.KeyringError = err
	}

	if strings.TrimSpace(os.Getenv(deepgramEnvVar)) != "" {
		metadata.Source = credentialSourceEnv
		return metadata
	}

	if _, err := loadKeyringDeepgramAPIKey(); err == nil {
		metadata.Source = credentialSourceKeyring
		metadata.KeyringAvailable = true
		return metadata
	} else if isKeyringUnavailable(err) {
		metadata.KeyringError = err
	} else if !errors.Is(err, keyring.ErrNotFound) {
		metadata.KeyringAvailable = true
		metadata.KeyringError = err
	} else {
		metadata.KeyringAvailable = true
	}

	if metadata.FallbackPath == "" {
		return metadata
	}

	info, err := os.Stat(metadata.FallbackPath)
	if err == nil {
		metadata.FallbackExists = true
		metadata.FallbackMode = info.Mode().Perm()
		if _, loadErr := loadFallbackDeepgramAPIKey(); loadErr == nil {
			metadata.Source = credentialSourceFallback
		}
	}

	return metadata
}

// isKeyringUnavailable reports whether err means that there is no secure
// store here, such as on a server without a desktop session, rather than that
// the store refused the request.
func isKeyringUnavailable(err error) bool {
	if err == nil {
		return false
	}
	// No D-Bus session: its socket can't be reached or dbus-launch is missing.
	var netErr *net.OpError
	if errors.As(err, &netErr) || errors.Is(err, exec.ErrNotFound) || errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return true
	}

	message := err.Error()
	return strings.Contains(message, "org.freedesktop.secrets") ||
		strings.Contains(message, "No such interface") ||
		strings.Contains(message, "The name is not activatable") ||
		strings.Contains(message, "dbus-launch")
}

func keyringProviderName() string {
	return "Linux Secret Service, macOS Keychain, or Windows Credential Manager"
}

func promptDeepgramAPIKey() (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf("Trimia needs a Deepgram API key to process videos. Create a Deepgram account, then run `trimia connect` to save your key. For scripts or CI, set %s. Learn more: https://deepgram.com/", deepgramEnvVar)
	}

	printDeepgramConnectMessage()
	fmt.Fprint(os.Stderr, "Deepgram API key: ")
	bytes, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("read Deepgram API key: %w", err)
	}

	key := strings.TrimSpace(string(bytes))
	if key == "" {
		return "", errors.New("Deepgram API key cannot be empty")
	}

	return key, nil
}

func printDeepgramConnectMessage() {
	fmt.Fprintln(os.Stderr, "Trimia needs a Deepgram API key for transcription.")
	fmt.Fprintln(os.Stderr, "Create a Deepgram account and get your first $200 in credits for free:")
	fmt.Fprintln(os.Stderr, "https://deepgram.com/")
	fmt.Fprintln(os.Stderr)
}
