package stt_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"context"
	"testing"

	"github.com/zaxx/vibegateway/internal/stt"
)

func makeServer(t *testing.T, responseBody interface{}, statusCode int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		if err := json.NewEncoder(w).Encode(responseBody); err != nil {
			t.Errorf("encode error: %v", err)
		}
	}))
}

func TestTranscribe_Success(t *testing.T) {
	serverResp := map[string]interface{}{
		"success": true,
		"result": map[string]interface{}{
			"text":       "Hello world",
			"word_count": 2,
			"segments":   []interface{}{},
		},
		"errors": []interface{}{},
	}
	srv := makeServer(t, serverResp, http.StatusOK)
	defer srv.Close()

	client := stt.NewClient(stt.CloudflareConfig{
		GatewayURL: srv.URL,
		APIToken:   "test-token",
	})

	result, err := client.Transcribe(context.Background(), []byte{0x52, 0x49, 0x46, 0x46}, stt.TranscribeOptions{
		Model:    "@cf/openai/whisper-large-v3-turbo",
		Task:     "transcribe",
		BeamSize: 2,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Text != "Hello world" {
		t.Errorf("expected 'Hello world', got %q", result.Text)
	}
	if result.WordCount != 2 {
		t.Errorf("expected word count 2, got %d", result.WordCount)
	}
	if result.LatencyMS < 0 {
		t.Error("expected non-negative latency")
	}
}

func TestTranscribe_HTTPError(t *testing.T) {
	serverResp := map[string]interface{}{"error": "unauthorized"}
	srv := makeServer(t, serverResp, http.StatusUnauthorized)
	defer srv.Close()

	client := stt.NewClient(stt.CloudflareConfig{
		GatewayURL: srv.URL,
		APIToken:   "bad-token",
	})
	_, err := client.Transcribe(context.Background(), []byte{0x52, 0x49, 0x46, 0x46}, stt.TranscribeOptions{})
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
}

func TestTranscribe_MissingGatewayURL(t *testing.T) {
	client := stt.NewClient(stt.CloudflareConfig{APIToken: "tok"})
	_, err := client.Transcribe(context.Background(), []byte{0x52, 0x49, 0x46, 0x46}, stt.TranscribeOptions{})
	if err == nil {
		t.Fatal("expected error for missing gateway URL")
	}
}

func TestTranscribe_MissingToken(t *testing.T) {
	client := stt.NewClient(stt.CloudflareConfig{GatewayURL: "https://example.com"})
	_, err := client.Transcribe(context.Background(), []byte{0x52, 0x49, 0x46, 0x46}, stt.TranscribeOptions{})
	if err == nil {
		t.Fatal("expected error for missing token")
	}
}

func TestTranscribe_APISuccessFalse(t *testing.T) {
	serverResp := map[string]interface{}{
		"success": false,
		"errors":  []interface{}{"invalid model"},
		"result":  map[string]interface{}{},
	}
	srv := makeServer(t, serverResp, http.StatusOK)
	defer srv.Close()

	client := stt.NewClient(stt.CloudflareConfig{
		GatewayURL: srv.URL,
		APIToken:   "token",
	})
	_, err := client.Transcribe(context.Background(), []byte{0x52, 0x49, 0x46, 0x46}, stt.TranscribeOptions{})
	if err == nil {
		t.Fatal("expected error for success=false response")
	}
}

func TestTranscribe_RequestContainsBearerToken(t *testing.T) {
	var capturedAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"result":  map[string]interface{}{"text": "ok", "word_count": 1, "segments": nil},
			"errors":  nil,
		})
	}))
	defer srv.Close()

	client := stt.NewClient(stt.CloudflareConfig{GatewayURL: srv.URL, APIToken: "my-secret-token"})
	client.Transcribe(context.Background(), []byte{0x52, 0x49, 0x46, 0x46}, stt.TranscribeOptions{})

	if capturedAuth != "Bearer my-secret-token" {
		t.Errorf("expected Bearer token in Authorization header, got %q", capturedAuth)
	}
}
