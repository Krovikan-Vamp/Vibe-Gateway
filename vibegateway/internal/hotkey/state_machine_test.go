package hotkey_test

import (
	"testing"
	"time"

	"github.com/zaxx/vibegateway/internal/hotkey"
)

func TestStateMachine_HoldGesture(t *testing.T) {
	var events []hotkey.Event
	sm := hotkey.NewStateMachine(50, func(e hotkey.Event) {
		events = append(events, e)
	})

	sm.KeyDown()
	time.Sleep(80 * time.Millisecond) // exceed threshold
	sm.KeyUp()

	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Type != hotkey.GestureHold {
		t.Errorf("expected GestureHold, got %v", events[0].Type)
	}
}

func TestStateMachine_TapGesture(t *testing.T) {
	var events []hotkey.Event
	sm := hotkey.NewStateMachine(200, func(e hotkey.Event) {
		events = append(events, e)
	})

	sm.KeyDown()
	time.Sleep(10 * time.Millisecond) // well under threshold
	sm.KeyUp()

	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Type != hotkey.GestureTap {
		t.Errorf("expected GestureTap, got %v", events[0].Type)
	}
	if !sm.IsInToggle() {
		t.Error("expected IsInToggle true after tap")
	}
}

func TestStateMachine_ToggleStop(t *testing.T) {
	var events []hotkey.Event
	sm := hotkey.NewStateMachine(200, func(e hotkey.Event) {
		events = append(events, e)
	})

	// First tap starts toggle
	sm.KeyDown()
	time.Sleep(10 * time.Millisecond)
	sm.KeyUp()

	// Second tap stops toggle
	sm.KeyDown()

	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[1].Type != hotkey.GestureTap {
		t.Errorf("expected second event GestureTap, got %v", events[1].Type)
	}
	if sm.IsInToggle() {
		t.Error("expected IsInToggle false after second tap")
	}
}

func TestStateMachine_DebounceDoubleKeyDown(t *testing.T) {
	var events []hotkey.Event
	sm := hotkey.NewStateMachine(200, func(e hotkey.Event) {
		events = append(events, e)
	})

	sm.KeyDown()
	sm.KeyDown() // duplicate, should be ignored
	time.Sleep(300 * time.Millisecond)
	sm.KeyUp()

	if len(events) != 1 {
		t.Fatalf("expected 1 event (hold), got %d", len(events))
	}
}

func TestStateMachine_Reset(t *testing.T) {
	var events []hotkey.Event
	sm := hotkey.NewStateMachine(200, func(e hotkey.Event) {
		events = append(events, e)
	})

	sm.KeyDown()
	sm.Reset()

	if sm.IsInToggle() {
		t.Error("expected IsInToggle false after reset")
	}
}
