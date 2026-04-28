package history_test

import (
	"testing"

	"github.com/zaxx/vibegateway/internal/history"
)

func TestHistory_AddAndLatest(t *testing.T) {
	h := history.New(10)
	h.Add("hello", 300)
	e, ok := h.Latest()
	if !ok {
		t.Fatal("expected entry")
	}
	if e.Text != "hello" {
		t.Errorf("expected 'hello', got %q", e.Text)
	}
	if e.LatencyMS != 300 {
		t.Errorf("expected 300ms, got %d", e.LatencyMS)
	}
}

func TestHistory_Empty(t *testing.T) {
	h := history.New(10)
	_, ok := h.Latest()
	if ok {
		t.Error("expected no entry for empty history")
	}
}

func TestHistory_MaxCapacity(t *testing.T) {
	h := history.New(3)
	h.Add("a", 1)
	h.Add("b", 2)
	h.Add("c", 3)
	h.Add("d", 4)
	if h.Len() != 3 {
		t.Errorf("expected 3 entries after eviction, got %d", h.Len())
	}
	entries := h.All()
	if entries[0].Text != "b" {
		t.Errorf("expected oldest entry 'b', got %q", entries[0].Text)
	}
}

func TestHistory_All(t *testing.T) {
	h := history.New(5)
	h.Add("x", 100)
	h.Add("y", 200)
	all := h.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(all))
	}
	if all[0].Text != "x" || all[1].Text != "y" {
		t.Errorf("unexpected order: %v", all)
	}
}
