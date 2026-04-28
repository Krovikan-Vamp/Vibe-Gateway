package config_test

import (
	"testing"

	"github.com/zaxx/vibegateway/internal/config"
)

func TestDefaults(t *testing.T) {
	cfg := config.Defaults()
	if cfg.Model != config.DefaultModel {
		t.Errorf("expected model %q got %q", config.DefaultModel, cfg.Model)
	}
	if !cfg.AlwaysCopy {
		t.Error("expected AlwaysCopy true by default")
	}
	if cfg.TapThresholdMS != config.DefaultTapThresholdMS {
		t.Errorf("expected tap threshold %d got %d", config.DefaultTapThresholdMS, cfg.TapThresholdMS)
	}
}

func TestValidate_Defaults(t *testing.T) {
	cfg := config.Defaults()
	cfg.GatewayURL = "https://example.com"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_MissingGateway(t *testing.T) {
	cfg := config.Defaults()
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for missing gateway_url")
	}
}

func TestValidate_FixesBadValues(t *testing.T) {
	cfg := config.Config{
		GatewayURL:       "https://example.com",
		TapThresholdMS:   -1,
		MaxRecordSeconds: 0,
		InsertMode:       "unknown",
		AudioPreset:      "unknown",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.TapThresholdMS != config.DefaultTapThresholdMS {
		t.Errorf("expected tap threshold fixed to %d", config.DefaultTapThresholdMS)
	}
	if cfg.MaxRecordSeconds != config.DefaultMaxRecordSeconds {
		t.Errorf("expected max record seconds fixed to %d", config.DefaultMaxRecordSeconds)
	}
	if cfg.InsertMode != config.DefaultInsertMode {
		t.Errorf("expected insert mode fixed to %q", config.DefaultInsertMode)
	}
	if cfg.AudioPreset != config.DefaultAudioPreset {
		t.Errorf("expected audio preset fixed to %q", config.DefaultAudioPreset)
	}
}

func TestLoad_ReturnsDefaultsWhenNoFile(t *testing.T) {
	// This relies on the test environment not having a config file.
	// Primarily tests that Load doesn't crash.
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Model should always be set to something valid
	if cfg.Model == "" {
		t.Error("expected non-empty model after load")
	}
}
