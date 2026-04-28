package hotkey

import (
	"sync"
	"time"
)

// Gesture represents the type of hotkey activation.
type Gesture int

const (
	GestureNone   Gesture = iota
	GestureTap            // short press, use toggle mode
	GestureHold           // key still down after threshold
)

// Event is emitted by the state machine when a gesture is determined.
type Event struct {
	Type      Gesture
	Timestamp time.Time
}

// StateMachine determines hold vs tap from raw key down/up events.
type StateMachine struct {
	mu           sync.Mutex
	thresholdMS  int
	downAt       time.Time
	down         bool
	inToggle     bool
	onGesture    func(Event)
}

// NewStateMachine creates a new gesture state machine.
// thresholdMS is the hold threshold in milliseconds.
// onGesture is called with each interpreted gesture event.
func NewStateMachine(thresholdMS int, onGesture func(Event)) *StateMachine {
	return &StateMachine{
		thresholdMS: thresholdMS,
		onGesture:   onGesture,
	}
}

// KeyDown handles a key-down event. It begins provisional recording immediately.
// Returns the Gesture determined so far (may be GestureNone if threshold not yet exceeded).
func (sm *StateMachine) KeyDown() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.down {
		return // debounce duplicate down events
	}

	now := time.Now()
	if sm.inToggle {
		// Second tap stops toggle recording
		sm.inToggle = false
		sm.down = false
		sm.onGesture(Event{Type: GestureTap, Timestamp: now})
		return
	}

	sm.down = true
	sm.downAt = now
}

// KeyUp handles a key-up event.
func (sm *StateMachine) KeyUp() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if !sm.down {
		return
	}

	elapsed := time.Since(sm.downAt)
	sm.down = false

	if elapsed < time.Duration(sm.thresholdMS)*time.Millisecond {
		// Short press → enter toggle mode
		sm.inToggle = true
		sm.onGesture(Event{Type: GestureTap, Timestamp: time.Now()})
	} else {
		// Long press → hold mode ends
		sm.onGesture(Event{Type: GestureHold, Timestamp: time.Now()})
	}
}

// IsHolding returns true if the key is currently held past the threshold.
func (sm *StateMachine) IsHolding() bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if !sm.down {
		return false
	}
	return time.Since(sm.downAt) >= time.Duration(sm.thresholdMS)*time.Millisecond
}

// IsInToggle returns whether the machine is currently in toggle-recording mode.
func (sm *StateMachine) IsInToggle() bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.inToggle
}

// Reset clears all state (e.g., on app resume or error recovery).
func (sm *StateMachine) Reset() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.down = false
	sm.inToggle = false
}
