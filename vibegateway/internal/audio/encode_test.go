package audio_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/zaxx/vibegateway/internal/audio"
)

func makeSine(sampleRate, freqHz, numSamples int) audio.Clip {
	samples := make([]int16, numSamples)
	for i := range samples {
		t := float64(i) / float64(sampleRate)
		v := 8000.0 * sinApprox(2*3.14159*float64(freqHz)*t)
		samples[i] = int16(v)
	}
	return audio.Clip{Samples: samples, SampleRate: sampleRate, Channels: 1}
}

func sinApprox(x float64) float64 {
	// simple Taylor approximation for test
	x = x - float64(int(x/(2*3.14159)))*2*3.14159
	return x - x*x*x/6 + x*x*x*x*x/120
}

func TestToWAV_Header(t *testing.T) {
	clip := makeSine(16000, 440, 1600)
	wav, err := clip.ToWAV()
	if err != nil {
		t.Fatalf("ToWAV error: %v", err)
	}
	if string(wav[:4]) != "RIFF" {
		t.Errorf("expected RIFF header, got %q", string(wav[:4]))
	}
	if string(wav[8:12]) != "WAVE" {
		t.Errorf("expected WAVE, got %q", string(wav[8:12]))
	}
	if string(wav[12:16]) != "fmt " {
		t.Errorf("expected fmt chunk")
	}
}

func TestToWAV_SampleRate(t *testing.T) {
	clip := audio.Clip{Samples: []int16{1, 2, 3, 4}, SampleRate: 16000, Channels: 1}
	wav, err := clip.ToWAV()
	if err != nil {
		t.Fatalf("ToWAV error: %v", err)
	}
	// Sample rate is at bytes 24-27
	sr := binary.LittleEndian.Uint32(wav[24:28])
	if sr != 16000 {
		t.Errorf("expected sample rate 16000, got %d", sr)
	}
}

func TestTrimSilence_RemovesLeadingAndTrailing(t *testing.T) {
	samples := []int16{0, 0, 0, 100, 200, 100, 0, 0}
	clip := audio.Clip{Samples: samples, SampleRate: 16000, Channels: 1}
	trimmed := audio.TrimSilence(clip, 10, 0)
	if len(trimmed.Samples) == 0 {
		t.Fatal("expected non-empty trimmed clip")
	}
	if trimmed.Samples[0] == 0 {
		t.Error("expected leading silence removed")
	}
	if trimmed.Samples[len(trimmed.Samples)-1] == 0 {
		t.Error("expected trailing silence removed")
	}
}

func TestTrimSilence_AllSilence(t *testing.T) {
	samples := []int16{0, 0, 0, 0}
	clip := audio.Clip{Samples: samples, SampleRate: 16000, Channels: 1}
	trimmed := audio.TrimSilence(clip, 10, 0)
	if len(trimmed.Samples) != 0 {
		t.Errorf("expected empty clip after all-silence trim, got %d samples", len(trimmed.Samples))
	}
}

func TestNormalize(t *testing.T) {
	samples := []int16{0, 100, -100, 50}
	clip := audio.Clip{Samples: samples, SampleRate: 16000, Channels: 1}
	normalized := audio.Normalize(clip, 1.0)
	var peak int16
	for _, s := range normalized.Samples {
		if s < 0 {
			s = -s
		}
		if s > peak {
			peak = s
		}
	}
	if peak < 30000 {
		t.Errorf("expected normalized peak near max int16, got %d", peak)
	}
}

func TestNormalize_EmptyClip(t *testing.T) {
	clip := audio.Clip{Samples: nil, SampleRate: 16000, Channels: 1}
	out := audio.Normalize(clip, 1.0)
	if len(out.Samples) != 0 {
		t.Error("expected empty output for empty input")
	}
}

func TestWAVRoundTrip(t *testing.T) {
	original := []int16{1000, -1000, 500, -500}
	clip := audio.Clip{Samples: original, SampleRate: 44100, Channels: 1}
	wav, err := clip.ToWAV()
	if err != nil {
		t.Fatal(err)
	}
	// Read back PCM from the data chunk (after 44-byte header)
	r := bytes.NewReader(wav[44:])
	out := make([]int16, len(original))
	if err := binary.Read(r, binary.LittleEndian, out); err != nil {
		t.Fatal(err)
	}
	for i, v := range original {
		if out[i] != v {
			t.Errorf("sample %d: expected %d got %d", i, v, out[i])
		}
	}
}
