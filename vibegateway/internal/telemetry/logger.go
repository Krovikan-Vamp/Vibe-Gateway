package telemetry

import (
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"time"
)

// Level controls log verbosity.
type Level int

const (
	LevelInfo  Level = iota
	LevelDebug Level = iota
)

// Logger is a structured logger with timing helpers.
type Logger struct {
	mu    sync.Mutex
	inner *log.Logger
	level Level
}

var defaultLogger = &Logger{
	inner: log.New(os.Stderr, "[vibegateway] ", log.LstdFlags|log.Lmicroseconds),
	level: LevelInfo,
}

// SetDebug enables debug-level logging.
func SetDebug(on bool) {
	defaultLogger.mu.Lock()
	defer defaultLogger.mu.Unlock()
	if on {
		defaultLogger.level = LevelDebug
	} else {
		defaultLogger.level = LevelInfo
	}
}

// SetOutput redirects log output. Pass nil to restore os.Stderr.
func SetOutput(w io.Writer) {
	defaultLogger.mu.Lock()
	defer defaultLogger.mu.Unlock()
	if w == nil {
		w = os.Stderr
	}
	defaultLogger.inner.SetOutput(w)
}

// Info logs at info level.
func Info(category, msg string, fields ...interface{}) {
	defaultLogger.log(LevelInfo, category, msg, fields...)
}

// Debug logs at debug level (only emitted when debug logging is enabled).
func Debug(category, msg string, fields ...interface{}) {
	defaultLogger.log(LevelDebug, category, msg, fields...)
}

// Error logs at info level with "ERROR" prefix.
func Error(category, msg string, fields ...interface{}) {
	allFields := append([]interface{}{"level", "ERROR"}, fields...)
	defaultLogger.log(LevelInfo, category, msg, allFields...)
}

func (l *Logger) log(lv Level, category, msg string, fields ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if lv > l.level {
		return
	}
	line := fmt.Sprintf("[%s] %s", category, msg)
	for i := 0; i+1 < len(fields); i += 2 {
		line += fmt.Sprintf(" %v=%v", fields[i], fields[i+1])
	}
	l.inner.Println(line)
}

// Timer measures elapsed time and logs on Done.
type Timer struct {
	category string
	label    string
	start    time.Time
}

// StartTimer begins a latency measurement.
func StartTimer(category, label string) Timer {
	return Timer{category: category, label: label, start: time.Now()}
}

// ElapsedMS returns elapsed milliseconds.
func (t Timer) ElapsedMS() int {
	return int(time.Since(t.start).Milliseconds())
}

// Done logs the elapsed time and returns milliseconds elapsed.
func (t Timer) Done() int {
	ms := t.ElapsedMS()
	Info(t.category, t.label, "elapsed_ms", ms)
	return ms
}
