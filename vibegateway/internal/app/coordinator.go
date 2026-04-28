//go:build windows

package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/zaxx/vibegateway/internal/audio"
	"github.com/zaxx/vibegateway/internal/clipboard"
	"github.com/zaxx/vibegateway/internal/config"
	"github.com/zaxx/vibegateway/internal/history"
	"github.com/zaxx/vibegateway/internal/hotkey"
	"github.com/zaxx/vibegateway/internal/insert"
	"github.com/zaxx/vibegateway/internal/stt"
	"github.com/zaxx/vibegateway/internal/telemetry"
)

// StatusCallback is called when the app state changes.
type StatusCallback func(state State, message string)

// Coordinator is the central app state machine and event router.
type Coordinator struct {
	mu           sync.Mutex
	state        State
	cfg          config.Config
	secretStore  config.SecretStore
	recorder     *audio.Recorder
	sttClient    stt.STTClient
	inserter     *insert.Inserter
	clipCache    *clipboard.Cache
	history      *history.History
	hotkeyMgr    *hotkey.Manager
	hotkeyState  *hotkey.StateMachine
	onStatus     StatusCallback
	cancelRecord context.CancelFunc
	maxRecordTimer *time.Timer
}

// NewCoordinator creates a new Coordinator.
func NewCoordinator(cfg config.Config, store config.SecretStore, onStatus StatusCallback) (*Coordinator, error) {
	if onStatus == nil {
		onStatus = func(State, string) {}
	}

	token, err := store.GetSecret(config.SecretKey)
	if err != nil && err != config.ErrSecretNotFound {
		return nil, fmt.Errorf("loading secret: %w", err)
	}

	sttCfg := stt.CloudflareConfig{
		GatewayURL: cfg.GatewayURL,
		APIToken:   token,
	}

	co := &Coordinator{
		state:       StateIdle,
		cfg:         cfg,
		secretStore: store,
		sttClient:   stt.NewClient(sttCfg),
		inserter:    insert.NewInserter(insert.Mode(cfg.InsertMode)),
		clipCache:   &clipboard.Cache{},
		history:     history.New(100),
		onStatus:    onStatus,
	}

	sm := hotkey.NewStateMachine(cfg.TapThresholdMS, co.onGesture)
	co.hotkeyState = sm
	co.hotkeyMgr = hotkey.NewManager(sm)

	return co, nil
}

// Start registers the global hotkey and begins the app loop.
func (co *Coordinator) Start() error {
	return co.hotkeyMgr.Start()
}

// Stop shuts down the app cleanly.
func (co *Coordinator) Stop() {
	co.hotkeyMgr.Stop()
	co.mu.Lock()
	defer co.mu.Unlock()
	if co.cancelRecord != nil {
		co.cancelRecord()
	}
	if co.maxRecordTimer != nil {
		co.maxRecordTimer.Stop()
	}
}

// CurrentState returns the current app state (thread-safe).
func (co *Coordinator) CurrentState() State {
	co.mu.Lock()
	defer co.mu.Unlock()
	return co.state
}

// LatestTranscript returns the most recent transcript from cache.
func (co *Coordinator) LatestTranscript() string {
	return co.clipCache.Get()
}

// ReloadConfig updates runtime config (e.g., from settings save).
func (co *Coordinator) ReloadConfig(cfg config.Config, token string) {
	co.mu.Lock()
	defer co.mu.Unlock()
	co.cfg = cfg
	co.sttClient = stt.NewClient(stt.CloudflareConfig{
		GatewayURL: cfg.GatewayURL,
		APIToken:   token,
	})
	co.inserter = insert.NewInserter(insert.Mode(cfg.InsertMode))
}

// onGesture is called by the hotkey state machine with a gesture event.
func (co *Coordinator) onGesture(e hotkey.Event) {
	co.mu.Lock()
	state := co.state
	co.mu.Unlock()

	switch e.Type {
	case hotkey.GestureHold:
		if state == StateIdle {
			co.startRecording(StateRecordingHold)
		} else if state == StateRecordingHold {
			co.stopRecording()
		}
	case hotkey.GestureTap:
		if state == StateIdle {
			co.startRecording(StateRecordingToggle)
		} else if state == StateRecordingToggle {
			co.stopRecording()
		}
	}
}

func (co *Coordinator) startRecording(mode State) {
	co.mu.Lock()
	defer co.mu.Unlock()

	if co.state != StateIdle {
		return // only one session at a time
	}

	co.recorder = audio.NewRecorder(16000, 1)
	if err := co.recorder.Start(); err != nil {
		telemetry.Error("coordinator", "recorder start failed", "err", err)
		co.setState(StateErrorRecoverable)
		co.onStatus(StateErrorRecoverable, fmt.Sprintf("microphone error: %v", err))
		return
	}

	co.setState(mode)
	telemetry.Info("coordinator", "recording started", "mode", mode)
	co.onStatus(mode, "Recording...")

	// Enforce max recording time for toggle mode
	if mode == StateRecordingToggle {
		maxDur := time.Duration(co.cfg.MaxRecordSeconds) * time.Second
		co.maxRecordTimer = time.AfterFunc(maxDur, func() {
			telemetry.Info("coordinator", "max recording time reached, auto-stopping")
			co.stopRecording()
		})
	}
}

func (co *Coordinator) stopRecording() {
	co.mu.Lock()
	if co.maxRecordTimer != nil {
		co.maxRecordTimer.Stop()
		co.maxRecordTimer = nil
	}
	recorder := co.recorder
	isToggle := co.state == StateRecordingToggle
	if co.state != StateRecordingHold && co.state != StateRecordingToggle {
		co.mu.Unlock()
		return
	}
	co.setState(StateStopping)
	co.mu.Unlock()

	t := telemetry.StartTimer("coordinator", "stop_to_transcribe")

	go func() {
		recorder.Stop()
		clip := recorder.Clip()
		telemetry.Info("coordinator", "clip captured", "samples", len(clip.Samples))

		// Preprocess
		clip = audio.TrimSilence(clip, 200, 0)
		if len(clip.Samples) < 100 {
			telemetry.Info("coordinator", "clip too short, aborting")
			co.mu.Lock()
			co.setState(StateIdle)
			co.onStatus(StateIdle, "Idle")
			co.mu.Unlock()
			return
		}

		wav, err := clip.ToWAV()
		if err != nil {
			co.setError(fmt.Sprintf("WAV encoding failed: %v", err))
			return
		}
		t.Done()

		co.mu.Lock()
		cfg := co.cfg
		client := co.sttClient
		co.setState(StateTranscribing)
		co.onStatus(StateTranscribing, "Transcribing...")
		co.mu.Unlock()

		opts := stt.PresetOptions(cfg.AudioPreset, cfg.Model, cfg.Language, isToggle)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		tTranscribe := telemetry.StartTimer("coordinator", "transcription")
		result, err := client.Transcribe(ctx, wav, opts)
		latencyMS := tTranscribe.Done()

		if err != nil {
			co.setError(fmt.Sprintf("transcription failed: %v", err))
			return
		}
		telemetry.Info("coordinator", "transcription done", "chars", len(result.Text), "latency_ms", latencyMS)

		// Always copy to clipboard
		co.clipCache.Set(result.Text)
		co.history.Add(result.Text, latencyMS)
		if cfg.AlwaysCopy {
			if clipErr := clipboard.Set(result.Text); clipErr != nil {
				telemetry.Error("coordinator", "clipboard set failed", "err", clipErr)
			}
		}

		// Insert
		co.mu.Lock()
		co.setState(StateInserting)
		co.onStatus(StateInserting, "Inserting...")
		inserter := co.inserter
		co.mu.Unlock()

		if insertErr := inserter.Insert(result.Text); insertErr != nil {
			telemetry.Error("coordinator", "text insertion failed", "err", insertErr)
			co.setError(fmt.Sprintf("insertion failed (text in clipboard): %v", insertErr))
			return
		}

		co.mu.Lock()
		co.setState(StateIdle)
		co.onStatus(StateIdle, "Idle")
		co.mu.Unlock()
		telemetry.Info("coordinator", "pipeline complete")
	}()
}

func (co *Coordinator) setError(msg string) {
	co.mu.Lock()
	defer co.mu.Unlock()
	co.setState(StateErrorRecoverable)
	co.onStatus(StateErrorRecoverable, msg)
	telemetry.Error("coordinator", msg)

	// Auto-recover after 3 seconds
	time.AfterFunc(3*time.Second, func() {
		co.mu.Lock()
		defer co.mu.Unlock()
		if co.state == StateErrorRecoverable {
			co.setState(StateIdle)
			co.onStatus(StateIdle, "Idle")
		}
	})
}

// setState updates the state (must be called with mu held).
func (co *Coordinator) setState(s State) {
	co.state = s
}
