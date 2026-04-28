package clipboard_test

import (
	"testing"

	"github.com/zaxx/vibegateway/internal/clipboard"
)

func TestCache_SetGet(t *testing.T) {
	c := &clipboard.Cache{}
	c.Set("hello world")
	if got := c.Get(); got != "hello world" {
		t.Errorf("expected 'hello world', got %q", got)
	}
}

func TestCache_DefaultEmpty(t *testing.T) {
	c := &clipboard.Cache{}
	if got := c.Get(); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestCache_Overwrite(t *testing.T) {
	c := &clipboard.Cache{}
	c.Set("first")
	c.Set("second")
	if got := c.Get(); got != "second" {
		t.Errorf("expected 'second', got %q", got)
	}
}
