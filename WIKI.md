# VibeGateway Wiki

Welcome to the VibeGateway wiki. This document serves as a comprehensive guide for both users and developers of the VibeGateway application.

---

## 🚀 For Users

VibeGateway is a lightweight, high-performance Windows utility designed for seamless speech-to-text dictation. It leverages Cloudflare's Whisper models to provide near-instant transcription directly into your active text field.

### 🌟 Key Features

- **Seamless Dictation**: Use a global hotkey to record speech and have it automatically typed into your active application.
- **Two Interaction Modes**:
  - **Hold-to-Talk**: Hold `Win+Ctrl`, speak, and release. The transcription appears instantly.
  - **Toggle Mode**: Tap `Win+Ctrl` to start recording, and tap again to stop. Perfect for longer dictations.
- **Clipboard Integration**: Every successful transcription is automatically copied to your clipboard, ensuring you never lose a word.
- **Cloudflare Powered**: Uses the cutting-edge Whisper models hosted on Cloudflare AI Gateway for incredible accuracy and low latency.
- **System Tray Presence**: Runs quietly in your system tray, providing status updates and easy access to settings.

### 🛠️ Getting Started

#### Prerequisites

1. **Windows 10 or 11**: The app is built specifically for the Windows ecosystem.
2. **Microphone**: A working microphone input device.
3. **Cloudflare AI Gateway**: You will need a Cloudflare account with an active AI Gateway setup and a Whisper model endpoint.

#### Installation & Setup

1. **Download & Run**: Once you have the `vibegatery.exe` binary, simply run it.
2. **Configuration**: On the first run, a configuration file is created at `%APPDATA%\vibegateway\config.json`.
3. **Set your Gateway**: Open the `config.json` file and enter your Cloudflare AI Gateway URL.
4. **Secure your Token**: Your API token is **not** stored in the config file. It is stored securely in the **Windows Credential Manager**. You can set this via the app's settings UI or by using a script to add it to the Windows Vault.

#### Usage Guide

| Action | How to do it | What happens |
| :--- | :--- | :--- |
| **Quick Dictation** | Hold `Win+Ctrl` | Records while held; transcribes on release. |
| **Long Dictation** | Tap `Win+Ctrl` | Starts recording; tap again to stop and transcribe. |
| **Check Status** | Look at Tray Icon | The icon changes color/state based on recording status. |

### ⚙️ Configuration Reference

The `config.json` file allows you to fine-tune the experience:

| Setting | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `gateway_url` | String | *Required* | Your Cloudflare AI Gateway URL. |
| `model` | String | `@cf/openai/whisper-large-v3-turbo` | The Whisper model to use. |
| `language` | String | `"auto"` | Language for transcription (`"auto"` detects automatically). |
| `insert_mode` | String | `"auto"` | How text is inserted (`"auto"`, `"paste"`, or `"sendinput"`). |
| `always_copy` | Boolean | `true` | Whether to always copy result to clipboard. |
int `tap_threshold_ms` | Integer | `180` | Time in ms to distinguish a tap from a hold. |
| `audio_preset` | String | `"balanced"` | `fast`, `balanced`, or `accurate` (affects VAD/Beam size). |

---

## 💻 For Developers

VibeGateway is built with **Go** and is designed to be a modular, event-driven system.

### 🏗️ Architecture

The project follows a clean, modular structure within the `internal/` directory:

- **`cmd/vibegateway`**: The entry point. Handles initialization and the main Windows message loop.
- **`app/` (The Coordinator)**: The heart of the application. It manages the state machine (`Idle` ↔ `Recording` ↔ `Transcribing` ↔ `Inserting`) and routes events between modules.
- **`audio/`**: Handles low-level audio capture, WAV encoding, and post-processing (silence trimming, normalization).
- **`stt/`**: The client for Cloudflare AI Gateway. Implements the HTTP logic for uploading audio and receiving transcripts.
- **`hotkey/`**: Implements the gesture detection logic (distinguishing between a "tap" and a "hold" based on timing).
- ** `insert/`**: Handles the "magic" of getting text into the active window using either Clipboard Paste or Unicode `SendInput` simulation.
- **`platform/win/`**: Windows-specific implementations, including the system tray icon and toast notifications.
- **`config/`**: Manages JSON configuration and secure interaction with the Windows Credential Manager.

### 🛠️ Development Workflow

#### Prerequisites

- **Go 1.21+**
- **Windows Environment** (for building and testing the core features)

#### Building

To build the production Windows executable:

```bash
GOOS=windows GOARCH=amd64 go build -o vibegateway.exe ./cmd/vibegateway
```

#### Testing

The project maintains a high standard of test coverage. Always run tests before submitting changes:

```bash
go test ./...
```

### 🔐 Security & Best Practices

- **Secrets Management**: Never store API tokens in `config.json`. Always use the `SecretStore` interface which interfaces with the Windows Credential Manager.
- **Dry Run**: When writing any new scripts that modify system state or files, implement a `--dry-run` flag.
- **Error Handling**: The `Coordinator` is designed to be resilient. Ensure that any new feature handles network failures gracefully without crashing the main loop.

---
*Last updated: April 27, 2026*
