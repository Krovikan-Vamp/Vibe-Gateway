# Cloudflare Gateway Dictation App Spec (Go, Windows)

## Overview

This document specifies a Windows desktop dictation app inspired by VibeVoice-style workflows: global hotkey activation, speech recording, Cloudflare-hosted Whisper transcription, cursor insertion, and clipboard backup. VibeVoice positions itself as a universal speech-to-text tool, and similar Whisper hotkey tools emphasize hold-to-talk and push-to-talk dictation flows, which validates the desired interaction model for this app.[1][2][3] Cloudflare documents hosted Whisper models, including `whisper` and `whisper-large-v3-turbo`, and the turbo variant exposes parameters useful for low-latency dictation such as VAD filtering and silence thresholds.[4][5]

The implementation target is a simple but production-minded Go project focused on performance, reliability, and one-shot implementability by a coding agent. Cloudflare’s AI Gateway and Workers AI platform support voice and speech-processing workflows, making a user-supplied Gateway URL plus token a reasonable integration model for self-billed inference.[6][4][5]

## Product Goal

Build a lightweight Windows tray app that allows a user to:

- Hold `Win+Ctrl` to record speech, stop on release, and insert final text at the active cursor
- Tap `Win+Ctrl` to start a long recording, tap again to stop, and insert final text at the active cursor
- Always copy the final transcription result to the clipboard
- Use their own Cloudflare AI Gateway URL and token
- Default to Whisper-family transcription models
- Prioritize low latency and predictable insertion behavior

## Primary User Experience

The app should feel like a fast dictation utility rather than a general voice assistant. Hold-to-talk is the primary interaction because comparable Whisper-based hotkey apps center their UX around capturing only while the user is actively pressing a hotkey, then transcribing on release.[2][3] Toggle recording is the secondary mode for longer dictations, matching the requested behavior and common push-to-talk workflow expectations.[3][1]

### Expected happy path

1. User focuses any text field in Windows.
2. User holds `Win+Ctrl` and speaks.
3. On key release, the app finalizes the clip and uploads it to Cloudflare.
4. The app receives a transcript.
5. The transcript is copied to the clipboard.
6. The app inserts the transcript into the active field.
7. A subtle success signal is emitted, if enabled.

### Alternate long-form path

1. User taps `Win+Ctrl` quickly.
2. App enters toggle-recording mode.
3. User speaks without holding keys.
4. User taps `Win+Ctrl` again.
5. The same completion pipeline executes.

## Non-Goals

The first version should not attempt to be a full voice command system, meeting transcription tool, or code-aware dictation assistant. Comparable products in the broader “vibe coding” or voice workflow space often layer additional commands and app actions on top of transcription, but that complexity should remain out of scope for a one-shot implementation target.[7][8]

Out of scope for v1:

- Live streaming partial transcript overlay
- Voice commands or editor automation macros
- Multi-platform support
- Cloud transcript sync or remote history
- Rich text formatting or post-processing by an LLM
- Diarization, subtitle export, or meeting mode

## Requirements

### Functional requirements

1. Register a global hotkey using `Win+Ctrl`.
2. Support both hold mode and tap-toggle mode using the same hotkey.
3. Capture microphone audio from the selected or default input device.
4. Submit audio for transcription through a user-provided Cloudflare AI Gateway URL with bearer token authentication.
5. Default to Cloudflare Whisper models, preferring `whisper-large-v3-turbo` and falling back to `whisper` if configured.[5][4]
6. Copy the finalized transcript to the clipboard after every successful transcription.[9]
7. Insert the text into the focused application after transcription completes.[10][9]
8. Provide a tray icon and a minimal settings UI.
9. Persist non-secret settings locally and store secrets securely.
10. Provide error feedback without losing the transcript if insertion fails.

### Performance requirements

- Hotkey down to recording start: target under 50 ms
- Recording stop to HTTP request start: target under 100 ms
- End-to-result for short dictation: target 700–1800 ms depending on network and model
- Idle CPU usage: effectively negligible
- Idle memory footprint: target under 80 MB
- No temp-file writes for standard dictation path

### Reliability requirements

- Only one active recording session at a time
- App must survive intermittent network or API failures
- Clipboard copy must happen even if text insertion fails
- Settings corruption must not prevent startup; use safe defaults
- Microphone device changes should be recoverable without process restart

## Platform and Language Choice

Go is a strong fit because the app is primarily systems plumbing: Windows hotkeys, audio capture, HTTP upload, clipboard integration, concurrency, and a tray process. The standard library is sufficient for the network layer, and Win32 integration can be handled through `golang.org/x/sys/windows` plus thin wrappers around the required APIs.

Platform target:

- Windows 11 primary
- Windows 10 best-effort if the same APIs and libraries behave correctly

## Architecture

The app should use a modular, event-driven architecture with a small coordinator managing state transitions. This keeps the implementation straightforward for a coding agent while avoiding the fragility of a monolithic `main.go`.

### Proposed repository layout

```text
vibegateway/
  cmd/
    vibegateway/
      main.go
  internal/
    app/
      coordinator.go
      state.go
      events.go
    audio/
      recorder.go
      preprocess.go
      encode.go
      devices.go
    clipboard/
      clipboard.go
    config/
      config.go
      storage.go
      secrets_windows.go
    hotkey/
      hotkey.go
      state_machine.go
    history/
      history.go
    insert/
      inserter.go
      paste.go
      sendinput.go
    platform/
      win/
        hotkeys.go
        keyboard.go
        clipboard.go
        window.go
        toast.go
    stt/
      client.go
      cloudflare.go
      models.go
      types.go
    telemetry/
      logger.go
      timing.go
    tray/
      tray.go
      menu.go
  ui/
    settings/
      (optional, if using a tiny embedded webview or native wrappers)
  assets/
  README.md
  go.mod
```

### Core modules

| Module | Responsibility |
|---|---|
| `app` | Central coordinator, state machine, event routing |
| `hotkey` | Gesture detection, tap-vs-hold logic |
| `audio` | Capture, buffering, silence trim, optional normalization |
| `stt` | Cloudflare API client and response normalization |
| `insert` | Cursor insertion via clipboard paste and keystroke simulation |
| `clipboard` | Clipboard set, restore, latest-result cache |
| `tray` | Tray icon, status, menu commands, open settings |
| `config` | Persistent settings and secret storage |
| `telemetry` | Structured logs and latency measurements |
| `platform/win` | Win32 interop boundaries |

## State Machine

The app should implement an explicit state machine rather than branching off raw key events. This is necessary because tap-toggle and hold-to-talk share the same hotkey, and correct behavior depends on timing thresholds and current state.

### States

- `Idle`
- `RecordingHold`
- `RecordingToggle`
- `Stopping`
- `Transcribing`
- `Inserting`
- `ErrorRecoverable`

### Valid transitions

```text
Idle -> RecordingHold -> Stopping -> Transcribing -> Inserting -> Idle
Idle -> RecordingToggle -> Stopping -> Transcribing -> Inserting -> Idle
Transcribing -> ErrorRecoverable -> Idle
Inserting -> ErrorRecoverable -> Idle
```

### Gesture interpretation

Use a tap threshold of 180 ms by default.

- Key down on `Win+Ctrl`: begin provisional recording immediately
- If key up occurs before threshold and app was not already in toggle mode, enter `RecordingToggle`
- If key remains down beyond threshold, remain in `RecordingHold`
- Key up during `RecordingHold`: stop and finalize
- Short press while in `RecordingToggle`: stop and finalize

This approach avoids delayed recording starts, which would otherwise clip the beginning of speech.

## Detailed Functional Spec

### Hotkey subsystem

The app should register a global hotkey and use a low-overhead gesture layer on top. Windows global hotkey and send-text workflows are commonly implemented with OS-level registration and simulated paste/input behavior, which is relevant here because insertion behavior differs across target applications.[10][11]

Requirements:

- Support global `Win+Ctrl`
- Debounce duplicate key events
- Distinguish tap from hold using timing threshold
- Ignore hotkey presses while already stopping or transcribing
- Expose user-configurable alternate hotkey later, but not required for v1

### Audio subsystem

#### Capture

Use low-latency microphone capture from the default input device unless a specific device is selected. The capture pipeline should write to an in-memory buffer, not a temp file, to reduce latency and filesystem overhead.

#### Preprocessing

Apply lightweight local processing only:

- Trim leading silence
- Trim trailing silence
- Optional simple gain normalization
- Optional sample rate conversion to match the upstream model preferences

#### Encoding

For v1, use an implementation strategy that is easy for a coding agent to complete reliably. The audio module may keep raw PCM internally, then encode to a format accepted by the final Cloudflare request path. If a stable WAV path is easiest to implement, that is acceptable for MVP, with later optimization to smaller compressed payloads.

### STT subsystem

Cloudflare documents the `whisper` model and the `whisper-large-v3-turbo` model under Workers AI, and the turbo model exposes transcription-oriented parameters such as `task`, `language`, `vad_filter`, `beam_size`, `condition_on_previous_text`, `no_speech_threshold`, and `hallucination_silence_threshold`.[4][5] The app should wrap Cloudflare integration behind a narrow interface so the HTTP wire format can evolve without disturbing the rest of the codebase.

#### Required config inputs

- `gateway_url` (string)
- `api_token` (secret)
- `model` (default `@cf/openai/whisper-large-v3-turbo`)
- `language` (default `auto` or unset)
- `audio_preset` (`fast`, `balanced`, `accurate`)

#### Internal interface

```go
type STTClient interface {
    Transcribe(ctx context.Context, clip AudioClip, opts TranscribeOptions) (TranscriptResult, error)
}

type TranscribeOptions struct {
    Model                          string
    Language                       string
    Task                           string
    VADFilter                      bool
    BeamSize                       int
    ConditionOnPreviousText        bool
    NoSpeechThreshold              float64
    HallucinationSilenceThreshold  float64
}

type TranscriptResult struct {
    Text       string
    WordCount  int
    Segments   []TranscriptSegment
    Raw        []byte
    Model      string
    LatencyMS  int
}
```

#### Default transcription presets

| Preset | VAD | Beam | Condition on previous text | Notes |
|---|---|---:|---|---|
| Fast | `false` for hold, `true` for toggle | 1 | `false` | Lowest latency [5] |
| Balanced | `true` for toggle, configurable for hold | 2 | `false` | Recommended default [5] |
| Accurate | `true` | 4 | `false` | Higher cost/latency [5] |

#### Recommended defaults

- `model = @cf/openai/whisper-large-v3-turbo`[5]
- `task = transcribe`[5]
- `condition_on_previous_text = false` for isolated dictation snippets[5]
- `vad_filter = true` for long toggle recordings[5]
- `no_speech_threshold = 0.6` as baseline[5]
- `hallucination_silence_threshold` set for long recordings to reduce silence-driven junk output[5]

### Cloudflare request examples

The coding agent should isolate the actual request path behind configuration because AI Gateway deployments may front Workers AI in slightly different URL shapes. Cloudflare’s model docs confirm the available model identifiers and response payload shape, while AI Gateway is the appropriate place for user-owned routing, auth, and observability.[6][4][5]

#### Canonical internal JSON shape

```json
{
  "model": "@cf/openai/whisper-large-v3-turbo",
  "task": "transcribe",
  "language": "en",
  "vad_filter": true,
  "beam_size": 2,
  "condition_on_previous_text": false,
  "no_speech_threshold": 0.6,
  "hallucination_silence_threshold": 1.5,
  "audio": "<binary payload supplied separately>"
}
```

#### Suggested Go HTTP builder shape

```go
type CloudflareConfig struct {
    GatewayURL string
    APIToken   string
}

func (c *Client) Transcribe(ctx context.Context, wav []byte, opts TranscribeOptions) (TranscriptResult, error) {
    body := &bytes.Buffer{}
    writer := multipart.NewWriter(body)

    _ = writer.WriteField("model", opts.Model)
    _ = writer.WriteField("task", opts.Task)
    if opts.Language != "" && opts.Language != "auto" {
        _ = writer.WriteField("language", opts.Language)
    }
    _ = writer.WriteField("vad_filter", strconv.FormatBool(opts.VADFilter))
    _ = writer.WriteField("beam_size", strconv.Itoa(opts.BeamSize))
    _ = writer.WriteField("condition_on_previous_text", strconv.FormatBool(opts.ConditionOnPreviousText))
    _ = writer.WriteField("no_speech_threshold", strconv.FormatFloat(opts.NoSpeechThreshold, 'f', -1, 64))
    _ = writer.WriteField("hallucination_silence_threshold", strconv.FormatFloat(opts.HallucinationSilenceThreshold, 'f', -1, 64))

    part, _ := writer.CreateFormFile("file", "audio.wav")
    _, _ = part.Write(wav)
    _ = writer.Close()

    req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.gatewayURL, body)
    if err != nil {
        return TranscriptResult{}, err
    }
    req.Header.Set("Authorization", "Bearer "+c.token)
    req.Header.Set("Content-Type", writer.FormDataContentType())

    resp, err := c.http.Do(req)
    if err != nil {
        return TranscriptResult{}, err
    }
    defer resp.Body.Close()

    // normalize provider response here
    return parseTranscript(resp.Body)
}
```

The agent should implement the exact final field names and endpoint path against the user’s chosen Gateway route, but the internal structure above is the right abstraction boundary.

### Response normalization

Cloudflare’s `whisper-large-v3-turbo` documentation shows a response including text, word count, segments, and VTT output.[5] The app should normalize any successful response into this internal model:

```go
type TranscriptSegment struct {
    ID    int     `json:"id"`
    Start float64 `json:"start"`
    End   float64 `json:"end"`
    Text  string  `json:"text"`
}

type TranscriptResult struct {
    Text      string              `json:"text"`
    WordCount int                 `json:"word_count"`
    Segments  []TranscriptSegment `json:"segments"`
    Raw       []byte              `json:"-"`
    Model     string              `json:"-"`
    LatencyMS int                 `json:"-"`
}
```

Only `Text` is required for insertion, but storing segment data in memory makes debugging and future enhancements easier.

## Text Insertion Strategy

Insertion is the highest-risk subsystem because Windows applications vary in what input simulation methods they accept. Clipboard-driven insertion is a well-established fallback, and direct send-text strategies may behave differently across editors, browsers, terminals, and elevated windows.[11][10][9]

### Insertion modes

- `auto` (default)
- `paste`
- `sendinput`

### Auto mode algorithm

1. Read and preserve clipboard contents if feasible.
2. Set clipboard to transcript text.
3. Send `Ctrl+V` to the active window.
4. If paste appears to fail or target app is in a known-failure list, attempt Unicode keystroke simulation.
5. If insertion still fails, keep transcript in clipboard and show a failure toast.
6. Optionally restore prior clipboard after a delay, but only if doing so does not race with the paste operation.

### Clipboard-first rationale

Copying to clipboard before insertion satisfies the product requirement and guarantees the transcript is not lost when insertion fails. This also creates a practical “advanced paste” path because the latest result is already available for manual or hotkey-driven re-paste.[9][10]

### Advanced paste feature

Include support in the architecture, even if not fully surfaced in MVP:

- Keep `latestTranscript` in memory
- Tray action: `Paste latest result`
- Optional future hotkey: `Shift+Win+Ctrl`
- Plain-text only

## Tray and Settings UI

The app should launch as a tray application. A heavyweight cross-platform desktop shell is unnecessary for v1 unless the coding agent needs it for speed of implementation.

### Tray menu items

- Status: Idle / Recording / Transcribing / Error
- Start/Stop recording (optional)
- Open Settings
- Test insertion
- View latest transcript
- Paste latest transcript
- Quit

### Settings fields

| Field | Type | Default |
|---|---|---|
| Gateway URL | string | empty |
| API token | secret | empty |
| Model | enum | `@cf/openai/whisper-large-v3-turbo` [5] |
| Language | string | `auto` |
| Insert mode | enum | `auto` |
| Always copy to clipboard | bool | `true` |
| Tap threshold ms | int | `180` |
| Max toggle recording seconds | int | `180` |
| Audio preset | enum | `balanced` |
| Input device | string | default OS device |
| Play sounds | bool | `false` |
| Debug logging | bool | `false` |

## Configuration and Secrets

Non-secret settings should be stored in a local config file such as JSON or TOML under the user profile. The token should be stored in Windows Credential Manager if available, or protected with DPAPI as a fallback. Secrets must never be written to logs.

### Config struct

```go
type Config struct {
    GatewayURL       string `json:"gateway_url"`
    TokenRef         string `json:"token_ref"`
    Model            string `json:"model"`
    Language         string `json:"language"`
    InsertMode       string `json:"insert_mode"`
    AlwaysCopy       bool   `json:"always_copy"`
    TapThresholdMS   int    `json:"tap_threshold_ms"`
    MaxRecordSeconds int    `json:"max_record_seconds"`
    AudioPreset      string `json:"audio_preset"`
    InputDeviceID    string `json:"input_device_id"`
    PlaySounds       bool   `json:"play_sounds"`
    DebugLogging     bool   `json:"debug_logging"`
}
```

## Telemetry and Diagnostics

The app should include structured local logs because timing problems will be the hardest issues to debug in one-shot implementation.

Log categories:

- Hotkey down/up timestamps
- Gesture interpretation decision
- Recording duration
- Audio byte size
- Request start/end times
- HTTP status and provider latency
- Transcript text length
- Clipboard success/failure
- Insertion method used
- Insert success/failure

Do not log raw transcript text by default. If debug mode logs transcript snippets, cap length and redact aggressively.

## Error Handling

### Recoverable errors

- Missing or invalid Gateway URL
- Missing or invalid token
- Network timeout
- HTTP 401/403/429/5xx
- Unsupported upstream response format
- Empty transcript
- Clipboard unavailable
- Insert failure
- No microphone or device open failure

### Required behavior

- Never crash on recoverable errors
- Surface the error in tray status and optional toast
- If transcript exists but insertion fails, leave it in clipboard and indicate that clearly
- If transcription fails, do not replace clipboard contents

## Performance Strategy

Cloudflare’s Whisper docs and tutorial material support a model where shorter audio and parameter tuning improve overall responsiveness, and Cloudflare also documents chunking for larger files, which reinforces the design choice to keep normal dictation sessions compact and upload-ready.[5][12]

### Key implementation choices

- Start recording immediately on hotkey down
- Buffer in memory
- Reuse byte buffers via pools
- Avoid temp files in the normal path
- Keep network transport warm with a reused `http.Client`
- Use bounded timeouts and cancellation on stop
- Prefer shorter dictation windows and cap toggle recordings
- Enable VAD in longer recordings to reduce silence payloads where useful[5]

### Suggested HTTP client tuning

```go
httpClient := &http.Client{
    Timeout: 45 * time.Second,
    Transport: &http.Transport{
        MaxIdleConns:        10,
        MaxIdleConnsPerHost: 10,
        IdleConnTimeout:     90 * time.Second,
        DisableCompression:  false,
    },
}
```

## Testing Plan

### Manual acceptance tests

1. **Hold mode in Notepad**: hold `Win+Ctrl`, speak, release, verify text insertion.
2. **Toggle mode in Notepad**: tap once to start, tap again to stop, verify insertion.
3. **Clipboard fallback**: force insertion failure path and verify transcript remains pasteable.
4. **Browser text field**: verify behavior in Chrome/Edge input areas.
5. **IDE/editor**: verify behavior in VS Code and one terminal-like environment.
6. **Invalid token**: verify graceful error handling.
7. **Network outage**: verify timeout and recovery.
8. **Mic unavailable**: verify clear error and return to idle.

### Unit test targets

- Tap-vs-hold state machine
- Config validation
- Request builder
- Response normalization
- Insert mode fallback decision logic
- Silence trim helpers

## Coding-Agent Guidance

This project should be implemented in phases, but the codebase should be laid out from the beginning to avoid later restructuring.

### Phase order

1. App bootstrap + tray + config
2. Hotkey state machine
3. Microphone capture and in-memory clip finalization
4. Cloudflare transcription client
5. Clipboard copy and insertion modes
6. Telemetry and settings polish

### Hard rules for the agent

- Do not couple Cloudflare request formatting directly into UI or hotkey code.
- Do not perform network requests on the UI thread.
- Do not write temp audio files unless debugging is explicitly enabled.
- Do not assume every app accepts simulated keystrokes; keep clipboard fallback first-class.
- Do not drop the transcript if insertion fails.
- Do not store API tokens in plaintext.

## Implementation Notes and Trade-offs

The main engineering uncertainty is the exact Cloudflare Gateway request shape for the user’s environment, not the broader model availability. Cloudflare clearly documents Whisper model availability and voice-oriented platform capabilities, but the final integration may either hit a Gateway-routed Workers AI endpoint directly or a small user-managed Worker sitting behind Gateway for additional control.[6][4][5] For that reason, the spec intentionally separates the internal `STTClient` abstraction from the user-supplied URL shape.

The second major risk is Windows insertion compatibility. Paste-based insertion is usually the safest path, while Unicode keystroke simulation is the best secondary fallback. A successful implementation should treat insertion as a subsystem with policy, retries, and fallback ordering rather than a single one-line helper.[11][10][9]

## Recommended Defaults Summary

| Setting | Value | Reason |
|---|---|---|
| Model | `@cf/openai/whisper-large-v3-turbo` | Best default balance of speed and quality on Cloudflare docs [5] |
| Fallback model | `@cf/openai/whisper` | Compatibility fallback [4] |
| Tap threshold | `180 ms` | Fast distinction between tap and hold |
| Insert mode | `auto` | Best cross-app compatibility [10][9] |
| Always copy | `true` | Ensures fallback paste path [9] |
| Toggle recording max | `180 s` | Prevent runaway recordings |
| Default preset | `balanced` | Good trade-off between latency and quality [5] |
| `condition_on_previous_text` | `false` | Better for isolated dictation snippets [5] |
| `vad_filter` | `true` for toggle mode | Reduces silence in longer recordings [5] |

## MVP Acceptance Criteria

A build is acceptable as MVP when all of the following are true:

- Holding `Win+Ctrl` records speech and inserts text on release.
- Tapping `Win+Ctrl` once starts recording and tapping again stops it.
- The final transcript is copied to clipboard on every success.[9]
- The app can use a user-supplied Cloudflare Gateway URL and token.
- The default model is a Whisper-family Cloudflare model.[4][5]
- If insertion fails, the transcript is still available via clipboard.
- The app remains resident in the tray and can recover from recoverable API failures.

## Recommended Next Deliverables

The best follow-up artifacts for implementation are:

1. A starter Go repository scaffold with package stubs matching this spec
2. A concrete `README.md` for the coding agent
3. A config schema and example file
4. A state-machine diagram or transition table
5. A small compatibility matrix for insertion modes by target app