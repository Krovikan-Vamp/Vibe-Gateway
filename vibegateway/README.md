# VibeGateway

A lightweight Windows tray app for speech-to-text dictation via Cloudflare AI Gateway (Whisper).

## Features

- **Hold `Win+Ctrl`** to record while held, transcribe and insert text on release
- **Tap `Win+Ctrl`** to start toggle-recording, tap again to stop and insert
- Transcript always copied to clipboard (fallback if insertion fails)
- Cloudflare AI Gateway with user-supplied URL and bearer token
- Default model: `@cf/openai/whisper-large-v3-turbo`
- System tray icon with status display
- Secrets stored in Windows Credential Manager

## Requirements

- Windows 10 or Windows 11
- Microphone input device
- Cloudflare AI Gateway account and URL

## Building

```sh
# Requires Go 1.21+
GOOS=windows GOARCH=amd64 go build -o vibegateway.exe ./cmd/vibegateway
```

## Configuration

On first run, a config file is created at `%APPDATA%\vibegateway\config.json`.

Edit this file to set your Gateway URL and other preferences:

```json
{
  "gateway_url": "https://gateway.ai.cloudflare.com/v1/YOUR_ACCOUNT/YOUR_GATEWAY/workers-ai/",
  "token_ref": "vibegateway_api_token",
  "model": "@cf/openai/whisper-large-v3-turbo",
  "language": "auto",
  "insert_mode": "auto",
  "always_copy": true,
  "tap_threshold_ms": 180,
  "max_record_seconds": 180,
  "audio_preset": "balanced",
  "play_sounds": false,
  "debug_logging": false
}
```

Your API token is stored securely in Windows Credential Manager (not in the config file).

## Hotkey

| Action | Gesture |
|--------|---------|
| Hold-to-talk | Hold `Win+Ctrl` while speaking, release to transcribe |
| Toggle mode | Tap `Win+Ctrl` to start, tap again to stop |

## Audio Presets

| Preset | Beam Size | VAD Filter | Notes |
|--------|-----------|------------|-------|
| `fast` | 1 | Toggle only | Lowest latency |
| `balanced` | 2 | Toggle only | Recommended |
| `accurate` | 4 | Always | Best quality |

## Insert Modes

| Mode | Behavior |
|------|----------|
| `auto` | Tries paste first, falls back to Unicode key simulation |
| `paste` | Clipboard paste (Ctrl+V) only |
| `sendinput` | Unicode keystroke simulation only |

## Architecture

```
cmd/vibegateway/      - main entry point (Windows only)
internal/
  app/                - state machine and event coordinator
  audio/              - WAV encoding, silence trim, normalization
  clipboard/          - Windows clipboard API + result cache
  config/             - settings persistence + Windows Credential Manager
  history/            - in-memory transcript history
  hotkey/             - gesture state machine (hold vs. tap)
  insert/             - text insertion (paste + sendinput)
  platform/win/       - Windows message window
  stt/                - Cloudflare AI Gateway client + presets
  telemetry/          - structured logging + timing
  tray/               - Windows tray icon and menu
```

## State Machine

```
Idle → RecordingHold → Stopping → Transcribing → Inserting → Idle
Idle → RecordingToggle → Stopping → Transcribing → Inserting → Idle
Transcribing/Inserting → ErrorRecoverable → Idle (auto after 3s)
```

## Running Tests

```sh
go test ./internal/...
```

Tests for platform-independent packages (config, hotkey, audio, stt, clipboard, history, app, telemetry) run on any platform.
