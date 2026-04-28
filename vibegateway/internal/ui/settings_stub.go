//go:build !windows

package ui

import "github.com/zaxx/vibegateway/internal/config"

// ShowSettings is a no-op on non-Windows platforms.
func ShowSettings(_ config.Config, _ string, _ func(config.Config, string)) {}
