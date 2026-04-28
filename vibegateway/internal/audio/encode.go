package audio

import (
	"bytes"
	"encoding/binary"
	"math"
)

// Clip holds captured audio data in PCM16 little-endian mono format.
type Clip struct {
	Samples    []int16
	SampleRate int
	Channels   int
}

// ToWAV encodes the clip as a WAV byte slice.
func (c *Clip) ToWAV() ([]byte, error) {
	numSamples := len(c.Samples)
	dataSize := numSamples * 2 // 16-bit = 2 bytes per sample
	fileSize := 36 + dataSize

	buf := bytes.NewBuffer(make([]byte, 0, fileSize+8))

	// RIFF header
	buf.WriteString("RIFF")
	writeUint32LE(buf, uint32(fileSize))
	buf.WriteString("WAVE")

	// fmt chunk
	buf.WriteString("fmt ")
	writeUint32LE(buf, 16)          // chunk size
	writeUint16LE(buf, 1)           // PCM
	writeUint16LE(buf, uint16(c.Channels))
	writeUint32LE(buf, uint32(c.SampleRate))
	byteRate := c.SampleRate * c.Channels * 2
	writeUint32LE(buf, uint32(byteRate))
	blockAlign := c.Channels * 2
	writeUint16LE(buf, uint16(blockAlign))
	writeUint16LE(buf, 16) // bits per sample

	// data chunk
	buf.WriteString("data")
	writeUint32LE(buf, uint32(dataSize))
	for _, s := range c.Samples {
		writeInt16LE(buf, s)
	}

	return buf.Bytes(), nil
}

func writeUint32LE(buf *bytes.Buffer, v uint32) {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	buf.Write(b)
}

func writeUint16LE(buf *bytes.Buffer, v uint16) {
	b := make([]byte, 2)
	binary.LittleEndian.PutUint16(b, v)
	buf.Write(b)
}

func writeInt16LE(buf *bytes.Buffer, v int16) {
	writeUint16LE(buf, uint16(v))
}

// TrimSilence removes leading and trailing silence from the clip.
// threshold is the absolute sample amplitude below which is considered silence.
// minSilenceFrames is how many consecutive silent frames must pass before trimming.
func TrimSilence(clip Clip, threshold int16, minSilenceFrames int) Clip {
	start := 0
	for start < len(clip.Samples) {
		if abs16(clip.Samples[start]) > threshold {
			break
		}
		start++
	}

	end := len(clip.Samples)
	for end > start {
		if abs16(clip.Samples[end-1]) > threshold {
			break
		}
		end--
	}

	trimmed := make([]int16, end-start)
	copy(trimmed, clip.Samples[start:end])
	return Clip{
		Samples:    trimmed,
		SampleRate: clip.SampleRate,
		Channels:   clip.Channels,
	}
}

// Normalize scales samples so the peak amplitude equals targetPeak.
// targetPeak is in the range 0.0–1.0 relative to max int16.
func Normalize(clip Clip, targetPeak float64) Clip {
	if len(clip.Samples) == 0 {
		return clip
	}
	var peak int16
	for _, s := range clip.Samples {
		if a := abs16(s); a > peak {
			peak = a
		}
	}
	if peak == 0 {
		return clip
	}
	scale := (targetPeak * math.MaxInt16) / float64(peak)
	out := make([]int16, len(clip.Samples))
	for i, s := range clip.Samples {
		scaled := float64(s) * scale
		if scaled > math.MaxInt16 {
			scaled = math.MaxInt16
		} else if scaled < math.MinInt16 {
			scaled = math.MinInt16
		}
		out[i] = int16(scaled)
	}
	return Clip{Samples: out, SampleRate: clip.SampleRate, Channels: clip.Channels}
}

func abs16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}
