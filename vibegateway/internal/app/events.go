package app

// EventType identifies what happened.
type EventType int

const (
	EventHotkeyTap  EventType = iota // short press -> toggle
	EventHotkeyHold                  // held past threshold -> hold mode
	EventStopHold                    // key released during hold
	EventStopToggle                  // second tap while in toggle mode
	EventRecordDone                  // recording finalized
	EventTranscribeDone              // transcription complete
	EventInsertDone                  // insertion complete
	EventError                       // any recoverable error
	EventRecover                     // acknowledge error, return to idle
)

// AppEvent carries an event and optional payload.
type AppEvent struct {
	Type    EventType
	Payload interface{}
}

// TranscribePayload carries transcription result.
type TranscribePayload struct {
	Text      string
	LatencyMS int
}

// ErrorPayload carries error details.
type ErrorPayload struct {
	Err     error
	Message string
}
