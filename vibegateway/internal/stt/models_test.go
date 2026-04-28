package stt_test

import (
	"testing"

	"github.com/zaxx/vibegateway/internal/stt"
)

func TestPresetOptions_Fast(t *testing.T) {
	opts := stt.PresetOptions("fast", "@cf/openai/whisper", "en", false)
	if opts.BeamSize != 1 {
		t.Errorf("fast preset: expected beam size 1, got %d", opts.BeamSize)
	}
	if opts.VADFilter {
		t.Error("fast preset with hold: expected VADFilter=false")
	}
}

func TestPresetOptions_FastToggle(t *testing.T) {
	opts := stt.PresetOptions("fast", "@cf/openai/whisper", "en", true)
	if !opts.VADFilter {
		t.Error("fast preset with toggle: expected VADFilter=true")
	}
}

func TestPresetOptions_Balanced(t *testing.T) {
	opts := stt.PresetOptions("balanced", "@cf/openai/whisper", "auto", false)
	if opts.BeamSize != 2 {
		t.Errorf("expected beam size 2, got %d", opts.BeamSize)
	}
}

func TestPresetOptions_Accurate(t *testing.T) {
	opts := stt.PresetOptions("accurate", "@cf/openai/whisper", "", false)
	if opts.BeamSize != 4 {
		t.Errorf("expected beam size 4, got %d", opts.BeamSize)
	}
	if !opts.VADFilter {
		t.Error("accurate preset: expected VADFilter=true")
	}
}

func TestPresetOptions_ConditionOnPreviousText(t *testing.T) {
	for _, preset := range []string{"fast", "balanced", "accurate"} {
		opts := stt.PresetOptions(preset, "", "", false)
		if opts.ConditionOnPreviousText {
			t.Errorf("preset %q: expected ConditionOnPreviousText=false", preset)
		}
	}
}
