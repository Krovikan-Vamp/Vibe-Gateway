//go:build windows

package main

import (
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/zaxx/vibegateway/internal/app"
	"github.com/zaxx/vibegateway/internal/config"
	platform "github.com/zaxx/vibegateway/internal/platform/win"
	"github.com/zaxx/vibegateway/internal/telemetry"
	"github.com/zaxx/vibegateway/internal/tray"
	"github.com/zaxx/vibegateway/internal/ui"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config load warning: %v", err)
	}

	if cfg.DebugLogging {
		telemetry.SetDebug(true)
	}
	_ = cfg.Validate()

	secretStore := config.NewSecretStore()

	var (
		trayIcon    *tray.Tray
		coordinator *app.Coordinator
		toast       *platform.Toast
		prevState   = app.StateIdle
		mu          sync.Mutex
	)

	statusCallback := func(state app.State, msg string) {
		telemetry.Info("main", "state change", "state", state)

		mu.Lock()
		prev := prevState
		prevState = state
		mu.Unlock()

		if trayIcon == nil {
			return
		}
		trayIcon.SetStatus(state, msg)

		// Sound feedback
		if cfg.PlaySounds {
			switch {
			case state.IsRecording() && !prev.IsRecording():
				platform.Beep(platform.BeepOK)
			case state == app.StateIdle && prev == app.StateInserting:
				platform.Beep(platform.BeepInfo)
			case state == app.StateErrorRecoverable:
				platform.Beep(platform.BeepError)
			}
		}

		// Overlay toast notifications — replace clunky Windows balloons.
		if toast != nil {
			switch state {
			case app.StateRecordingHold:
				toast.Show("Recording", "Hold Win+Ctrl — release to stop", platform.ToastRecording, 0)
			case app.StateRecordingToggle:
				toast.Show("Recording", "Press Win+Ctrl again to stop", platform.ToastRecording, 0)
			case app.StateTranscribing:
				toast.Show("Transcribing…", "", platform.ToastProcessing, 0)
			case app.StateErrorRecoverable:
				toast.Show("Error", msg, platform.ToastError, 4000)
			case app.StateIdle:
				if prev == app.StateInserting {
					tx := coordinator.LatestTranscript()
					if len(tx) > 72 {
						tx = tx[:72] + "…"
					}
					if tx != "" {
						toast.Show("Done", tx, platform.ToastDone, 3000)
					} else {
						toast.Hide()
					}
				} else if prev == app.StateRecordingHold || prev == app.StateRecordingToggle {
					// Cancelled before transcription
					toast.Hide()
				}
			}
		}
	}

	coordinator, err = app.NewCoordinator(cfg, secretStore, statusCallback)
	if err != nil {
		log.Fatalf("failed to initialize app: %v", err)
	}

	// Log whether a token is present at startup (without revealing the value).
	if startupToken, tokenErr := secretStore.GetSecret(config.SecretKey); tokenErr != nil {
		telemetry.Info("main", "api token not found in credential store — open Settings to configure", "err", tokenErr)
	} else if startupToken == "" {
		telemetry.Info("main", "api token is empty — open Settings to configure")
	} else {
		telemetry.Info("main", "api token loaded from credential store", "len", len(startupToken))
	}

	// Message handler: forwards tray WM_APP+1 messages to the tray icon.
	msgHandler := func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
		if trayIcon != nil && trayIcon.HandleMessage(msg, wParam, lParam) {
			return 0
		}
		return ^uintptr(0)
	}

	hwnd, winErr := platform.CreateMessageWindow("VibeGatewayWindow", msgHandler)
	if winErr != nil || hwnd == 0 {
		log.Fatalf("failed to create message window: %v", winErr)
	}

	openSettings := func() {
		token, _ := secretStore.GetSecret(config.SecretKey)
		ui.ShowSettings(cfg, token, func(newCfg config.Config, newToken string) {
			if saveErr := config.Save(newCfg); saveErr != nil {
				telemetry.Error("main", "config save failed", "err", saveErr)
			}
			if newToken != "" {
				if storeErr := secretStore.SetSecret(config.SecretKey, newToken); storeErr != nil {
					telemetry.Error("main", "token save failed", "err", storeErr)
				}
			} else {
				// Token field was left blank — re-read the stored value so we
				// don't accidentally wipe the coordinator's in-memory token.
				newToken, _ = secretStore.GetSecret(config.SecretKey)
			}
			coordinator.ReloadConfig(newCfg, newToken)
			cfg = newCfg
			telemetry.SetDebug(newCfg.DebugLogging)
			telemetry.Info("main", "settings saved")
		})
	}

	trayIcon = tray.NewTray(hwnd, cfg.PlaySounds, func() {
		platform.PostQuit()
	}, openSettings)
	defer trayIcon.Remove()

	// Start the custom overlay toast (non-activating dark card, bottom-right).
	toast = platform.NewToast()

	if startErr := coordinator.Start(); startErr != nil {
		log.Fatalf("failed to start coordinator: %v", startErr)
	}
	defer coordinator.Stop()

	telemetry.Info("main", "VibeGateway running — tray icon should be visible")

	if cfg.GatewayURL == "" {
		go openSettings()
	}

	sigC := make(chan os.Signal, 1)
	signal.Notify(sigC, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigC
		platform.PostQuit()
	}()

	platform.RunMessageLoop()
	telemetry.Info("main", "VibeGateway shutting down")
}
