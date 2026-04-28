package history

import (
	"sync"
	"time"
)

// Entry represents a single transcription session.
type Entry struct {
	Timestamp time.Time
	Text      string
	LatencyMS int
}

// History maintains a bounded in-memory log of recent transcription results.
type History struct {
	mu      sync.Mutex
	entries []Entry
	max     int
}

// New creates a History that retains up to max entries.
func New(max int) *History {
	if max <= 0 {
		max = 50
	}
	return &History{max: max}
}

// Add appends a new entry, evicting the oldest if at capacity.
func (h *History) Add(text string, latencyMS int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := Entry{
		Timestamp: time.Now(),
		Text:      text,
		LatencyMS: latencyMS,
	}
	h.entries = append(h.entries, e)
	if len(h.entries) > h.max {
		h.entries = h.entries[len(h.entries)-h.max:]
	}
}

// Latest returns the most recent entry, or zero value if empty.
func (h *History) Latest() (Entry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.entries) == 0 {
		return Entry{}, false
	}
	return h.entries[len(h.entries)-1], true
}

// All returns a copy of all entries oldest-first.
func (h *History) All() []Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Entry, len(h.entries))
	copy(out, h.entries)
	return out
}

// Len returns the current number of entries.
func (h *History) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.entries)
}
