package app

// State represents the current state of the app state machine.
type State int

const (
	StateIdle            State = iota
	StateRecordingHold
	StateRecordingToggle
	StateStopping
	StateTranscribing
	StateInserting
	StateErrorRecoverable
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "Idle"
	case StateRecordingHold:
		return "RecordingHold"
	case StateRecordingToggle:
		return "RecordingToggle"
	case StateStopping:
		return "Stopping"
	case StateTranscribing:
		return "Transcribing"
	case StateInserting:
		return "Inserting"
	case StateErrorRecoverable:
		return "Error"
	default:
		return "Unknown"
	}
}

// IsRecording returns true if in any recording state.
func (s State) IsRecording() bool {
	return s == StateRecordingHold || s == StateRecordingToggle
}

// IsActive returns true if the app is not idle or in error.
func (s State) IsActive() bool {
	return s != StateIdle && s != StateErrorRecoverable
}
