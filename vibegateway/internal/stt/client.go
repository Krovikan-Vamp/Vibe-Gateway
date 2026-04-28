package stt

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// TranscribeOptions contains parameters for a transcription request.
type TranscribeOptions struct {
	Model                         string
	Language                      string
	Task                          string
	VADFilter                     bool
	BeamSize                      int
	ConditionOnPreviousText       bool
	NoSpeechThreshold             float64
	HallucinationSilenceThreshold float64
}

// TranscriptSegment represents a single timed segment of text.
type TranscriptSegment struct {
	ID    int     `json:"id"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// TranscriptResult is the normalized output from a transcription request.
type TranscriptResult struct {
	Text      string              `json:"text"`
	WordCount int                 `json:"word_count"`
	Segments  []TranscriptSegment `json:"segments"`
	Raw       []byte              `json:"-"`
	Model     string              `json:"-"`
	LatencyMS int                 `json:"-"`
}

// STTClient defines the transcription interface.
type STTClient interface {
	Transcribe(ctx context.Context, wav []byte, opts TranscribeOptions) (TranscriptResult, error)
}

// CloudflareConfig holds the connection settings for the Cloudflare AI Gateway.
type CloudflareConfig struct {
	GatewayURL string
	APIToken   string
}

// Client implements STTClient against the Cloudflare AI Gateway.
type Client struct {
	cfg        CloudflareConfig
	http       *http.Client
}

// NewClient creates a new Cloudflare STT client.
func NewClient(cfg CloudflareConfig) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: 45 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        10,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
				DisableCompression:  false,
			},
		},
	}
}

// Transcribe sends audio to the Cloudflare AI Gateway and returns the transcript.
// Workers AI Whisper expects a JSON body with audio as a uint8 array.
func (c *Client) Transcribe(ctx context.Context, wav []byte, opts TranscribeOptions) (TranscriptResult, error) {
	start := time.Now()

	if c.cfg.GatewayURL == "" {
		return TranscriptResult{}, fmt.Errorf("gateway_url is not configured")
	}
	if c.cfg.APIToken == "" {
		return TranscriptResult{}, fmt.Errorf("api_token is not configured")
	}

	// Workers AI Whisper REST API requires audio as a base64-encoded string.
	// (The uint8 array format only works via Workers binding, not the REST API.)
	audioBase64 := base64.StdEncoding.EncodeToString(wav)

	// Build JSON request body.
	reqBody := map[string]interface{}{
		"audio": audioBase64,
	}
	if opts.Language != "" && opts.Language != "auto" {
		reqBody["language"] = opts.Language
	}
	if opts.VADFilter {
		reqBody["vad_filter"] = true
	}
	if opts.BeamSize > 0 {
		reqBody["beam_size"] = opts.BeamSize
	}
	if opts.ConditionOnPreviousText {
		reqBody["condition_on_previous_text"] = true
	}
	if opts.NoSpeechThreshold > 0 {
		reqBody["no_speech_threshold"] = opts.NoSpeechThreshold
	}
	if opts.HallucinationSilenceThreshold > 0 {
		reqBody["hallucination_silence_threshold"] = opts.HallucinationSilenceThreshold
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return TranscriptResult{}, fmt.Errorf("marshaling request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.GatewayURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return TranscriptResult{}, fmt.Errorf("creating request: %w", err)
	}
	// Authorization authenticates with Workers AI (the upstream provider).
	// cf-aig-authorization authenticates with the AI Gateway itself when gateway
	// authentication is enabled (the default for named gateways).
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIToken)
	req.Header.Set("cf-aig-authorization", "Bearer "+c.cfg.APIToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return TranscriptResult{}, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return TranscriptResult{}, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return TranscriptResult{}, fmt.Errorf("upstream error %d: %s", resp.StatusCode, truncate(string(rawBody), 200))
	}

	result, err := parseTranscript(rawBody)
	if err != nil {
		return TranscriptResult{}, fmt.Errorf("parsing response: %w", err)
	}
	result.Raw = rawBody
	result.Model = opts.Model
	result.LatencyMS = int(time.Since(start).Milliseconds())
	return result, nil
}

// cfResponse mirrors the Cloudflare Workers AI whisper response shape.
// Both "errors" and "error" fields are handled (Gateway vs direct API differ slightly).
type cfResponse struct {
	Result struct {
		Text      string              `json:"text"`
		WordCount int                 `json:"word_count"`
		Segments  []TranscriptSegment `json:"segments"`
	} `json:"result"`
	Success bool            `json:"success"`
	Errors  []interface{}   `json:"errors"`
	Error   []cfError       `json:"error"`
}

type cfError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func parseTranscript(body []byte) (TranscriptResult, error) {
	var r cfResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return TranscriptResult{}, fmt.Errorf("json unmarshal: %w", err)
	}
	if !r.Success {
		if len(r.Error) > 0 {
			return TranscriptResult{}, fmt.Errorf("api error %d: %s", r.Error[0].Code, r.Error[0].Message)
		}
		return TranscriptResult{}, fmt.Errorf("api returned success=false: %v", r.Errors)
	}
	return TranscriptResult{
		Text:      r.Result.Text,
		WordCount: r.Result.WordCount,
		Segments:  r.Result.Segments,
	}, nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
