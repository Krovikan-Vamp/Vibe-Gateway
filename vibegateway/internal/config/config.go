package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	DefaultModel            = "@cf/openai/whisper-large-v3-turbo"
	FallbackModel           = "@cf/openai/whisper"
	DefaultTapThresholdMS   = 180
	DefaultMaxRecordSeconds = 180
	DefaultAudioPreset      = "balanced"
	DefaultInsertMode       = "auto"
	DefaultLanguage         = "auto"
)

// Config holds all non-secret application settings.
type Config struct {
	GatewayURL       string `json:"gateway_url"`
	TokenRef         string `json:"token_ref"`
	Model            string `json:"model"`
	Language         string `json:"language"`
	InsertMode       string `json:"insert_mode"`
	AlwaysCopy       bool   `json:"always_copy"`
	TapThresholdMS   int    `json:"tap_threshold_ms"`
	MaxRecordSeconds int    `json:"max_record_seconds"`
	AudioPreset      string `json:"audio_preset"`
	InputDeviceID    string `json:"input_device_id"`
	PlaySounds       bool   `json:"play_sounds"`
	DebugLogging     bool   `json:"debug_logging"`
}

// Defaults returns a Config populated with safe defaults.
func Defaults() Config {
	return Config{
		Model:            DefaultModel,
		Language:         DefaultLanguage,
		InsertMode:       DefaultInsertMode,
		AlwaysCopy:       true,
		TapThresholdMS:   DefaultTapThresholdMS,
		MaxRecordSeconds: DefaultMaxRecordSeconds,
		AudioPreset:      DefaultAudioPreset,
		PlaySounds:       true,
		DebugLogging:     false,
	}
}

// Validate returns an error if required fields are missing or invalid.
func (c *Config) Validate() error {
	if c.GatewayURL == "" {
		return errors.New("gateway_url is required")
	}
	if c.Model == "" {
		c.Model = DefaultModel
	}
	if c.TapThresholdMS <= 0 {
		c.TapThresholdMS = DefaultTapThresholdMS
	}
	if c.MaxRecordSeconds <= 0 {
		c.MaxRecordSeconds = DefaultMaxRecordSeconds
	}
	switch c.InsertMode {
	case "auto", "paste", "sendinput":
	default:
		c.InsertMode = DefaultInsertMode
	}
	switch c.AudioPreset {
	case "fast", "balanced", "accurate":
	default:
		c.AudioPreset = DefaultAudioPreset
	}
	return nil
}

// configPath returns the path to the config file in the user's app data dir.
func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vibegateway", "config.json"), nil
}

// Load reads the config file and returns the config, falling back to defaults on any error.
func Load() (Config, error) {
	cfg := Defaults()
	path, err := configPath()
	if err != nil {
		return cfg, nil // safe default
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil // first run
		}
		return cfg, nil // safe default on corruption
	}
	if jsonErr := json.Unmarshal(data, &cfg); jsonErr != nil {
		return Defaults(), nil // corrupted config – return defaults
	}
	return cfg, nil
}

// Save persists cfg to disk.
func Save(cfg Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if mkErr := os.MkdirAll(filepath.Dir(path), 0700); mkErr != nil {
		return mkErr
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
