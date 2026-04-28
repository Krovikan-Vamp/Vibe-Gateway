package telemetry_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/zaxx/vibegateway/internal/telemetry"
)

func TestTimer_Done(t *testing.T) {
	timer := telemetry.StartTimer("test", "operation")
	ms := timer.Done()
	if ms < 0 {
		t.Errorf("expected non-negative elapsed, got %d", ms)
	}
}

func TestTimer_ElapsedMS(t *testing.T) {
	timer := telemetry.StartTimer("test", "op")
	ms := timer.ElapsedMS()
	if ms < 0 {
		t.Errorf("expected non-negative elapsed, got %d", ms)
	}
}

func TestLogger_WritesToOutput(t *testing.T) {
	var buf bytes.Buffer
	telemetry.SetOutput(&buf)
	defer telemetry.SetOutput(nil)

	telemetry.Info("test", "hello world")
	if !strings.Contains(buf.String(), "hello world") {
		t.Errorf("expected 'hello world' in log output, got: %q", buf.String())
	}
}

func TestLogger_DebugNotShownByDefault(t *testing.T) {
	var buf bytes.Buffer
	telemetry.SetOutput(&buf)
	defer telemetry.SetOutput(nil)

	telemetry.SetDebug(false)
	telemetry.Debug("test", "secret debug message")
	if strings.Contains(buf.String(), "secret debug message") {
		t.Error("debug message should not appear when debug logging is off")
	}
}

func TestLogger_DebugShownWhenEnabled(t *testing.T) {
	var buf bytes.Buffer
	telemetry.SetOutput(&buf)
	defer telemetry.SetOutput(nil)

	telemetry.SetDebug(true)
	telemetry.Debug("test", "debug visible")
	telemetry.SetDebug(false)

	if !strings.Contains(buf.String(), "debug visible") {
		t.Errorf("expected debug message in output, got: %q", buf.String())
	}
}
