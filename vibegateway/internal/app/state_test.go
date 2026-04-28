package app_test

import (
	"testing"

	"github.com/zaxx/vibegateway/internal/app"
)

func TestStateString(t *testing.T) {
	tests := []struct {
		state    app.State
		expected string
	}{
		{app.StateIdle, "Idle"},
		{app.StateRecordingHold, "RecordingHold"},
		{app.StateRecordingToggle, "RecordingToggle"},
		{app.StateStopping, "Stopping"},
		{app.StateTranscribing, "Transcribing"},
		{app.StateInserting, "Inserting"},
		{app.StateErrorRecoverable, "Error"},
	}
	for _, tt := range tests {
		if got := tt.state.String(); got != tt.expected {
			t.Errorf("State(%d).String() = %q, want %q", tt.state, got, tt.expected)
		}
	}
}

func TestState_IsRecording(t *testing.T) {
	if !app.StateRecordingHold.IsRecording() {
		t.Error("StateRecordingHold should be recording")
	}
	if !app.StateRecordingToggle.IsRecording() {
		t.Error("StateRecordingToggle should be recording")
	}
	if app.StateIdle.IsRecording() {
		t.Error("StateIdle should not be recording")
	}
	if app.StateTranscribing.IsRecording() {
		t.Error("StateTranscribing should not be recording")
	}
}

func TestState_IsActive(t *testing.T) {
	if app.StateIdle.IsActive() {
		t.Error("StateIdle should not be active")
	}
	if app.StateErrorRecoverable.IsActive() {
		t.Error("StateErrorRecoverable should not be active")
	}
	if !app.StateRecordingHold.IsActive() {
		t.Error("StateRecordingHold should be active")
	}
	if !app.StateTranscribing.IsActive() {
		t.Error("StateTranscribing should be active")
	}
}
