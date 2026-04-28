//go:build windows

package audio

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modole32           = windows.NewLazySystemDLL("ole32.dll")
	modmmdevapi        = windows.NewLazySystemDLL("mmdevapi.dll")
	procCoInitializeEx = modole32.NewProc("CoInitializeEx")
)

// Buffer holds in-memory captured PCM samples with thread-safe access.
type Buffer struct {
	mu      sync.Mutex
	samples []int16
}

func (b *Buffer) Append(samples []int16) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.samples = append(b.samples, samples...)
}

func (b *Buffer) Drain() []int16 {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]int16, len(b.samples))
	copy(out, b.samples)
	b.samples = b.samples[:0]
	return out
}

func (b *Buffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.samples)
}

// Recorder captures audio from the default Windows input device using WASAPI.
// For MVP we use the WinMM waveIn API for maximum compatibility.
type Recorder struct {
	sampleRate int
	channels   int
	buffer     *Buffer
	stopC      chan struct{}
	waveIn     uintptr
}

// device handle for waveIn
var (
	modwinmm          = windows.NewLazySystemDLL("winmm.dll")
	procWaveInOpen    = modwinmm.NewProc("waveInOpen")
	procWaveInStart   = modwinmm.NewProc("waveInStart")
	procWaveInStop    = modwinmm.NewProc("waveInStop")
	procWaveInClose   = modwinmm.NewProc("waveInClose")
	procWaveInPrepareHeader  = modwinmm.NewProc("waveInPrepareHeader")
	procWaveInAddBuffer      = modwinmm.NewProc("waveInAddBuffer")
	procWaveInUnprepareHeader = modwinmm.NewProc("waveInUnprepareHeader")
)

// WAVEFORMATEX defines the audio format for waveIn.
type waveFormatEx struct {
	WFormatTag      uint16
	NChannels       uint16
	NSamplesPerSec  uint32
	NAvgBytesPerSec uint32
	NBlockAlign     uint16
	WBitsPerSample  uint16
	CbSize          uint16
}

// WAVEHDR is the wave header structure.
type waveHdr struct {
	LpData          uintptr
	DwBufferLength  uint32
	DwBytesRecorded uint32
	DwUser          uintptr
	DwFlags         uint32
	DwLoops         uint32
	LpNext          uintptr
	Reserved        uintptr
}

const (
	waveMapperID = ^uintptr(0) // WAVE_MAPPER = -1
	callbackNull = 0
	waveInFormatPCM = 1
	waveHdrDone  = 0x00000001
)

// bufSize is the capture buffer size in bytes per chunk.
const bufSize = 8192

// NewRecorder creates a new Recorder.
func NewRecorder(sampleRate, channels int) *Recorder {
	return &Recorder{
		sampleRate: sampleRate,
		channels:   channels,
		buffer:     &Buffer{},
		stopC:      make(chan struct{}),
	}
}

// Start opens the audio device and begins capturing.
func (r *Recorder) Start() error {
	// Initialize COM for this thread
	ret, _, _ := procCoInitializeEx.Call(0, 0)
	_ = ret

	format := waveFormatEx{
		WFormatTag:     waveInFormatPCM,
		NChannels:      uint16(r.channels),
		NSamplesPerSec: uint32(r.sampleRate),
		WBitsPerSample: 16,
	}
	format.NBlockAlign = format.NChannels * (format.WBitsPerSample / 8)
	format.NAvgBytesPerSec = format.NSamplesPerSec * uint32(format.NBlockAlign)

	var waveIn uintptr
	mmResult, _, _ := procWaveInOpen.Call(
		uintptr(unsafe.Pointer(&waveIn)),
		waveMapperID,
		uintptr(unsafe.Pointer(&format)),
		0, 0, callbackNull,
	)
	if mmResult != 0 {
		return fmt.Errorf("waveInOpen failed: mmresult=%d", mmResult)
	}
	r.waveIn = waveIn

	// Start capture loop
	go r.captureLoop()

	procWaveInStart.Call(r.waveIn)
	return nil
}

// Stop halts recording and closes the device.
func (r *Recorder) Stop() {
	select {
	case <-r.stopC:
	default:
		close(r.stopC)
	}
	procWaveInStop.Call(r.waveIn)
	procWaveInClose.Call(r.waveIn)
}

// Clip finalizes and returns the recorded audio as a Clip.
func (r *Recorder) Clip() Clip {
	return Clip{
		Samples:    r.buffer.Drain(),
		SampleRate: r.sampleRate,
		Channels:   r.channels,
	}
}

func (r *Recorder) captureLoop() {
	rawBuf := make([]byte, bufSize)
	hdr := waveHdr{
		LpData:         uintptr(unsafe.Pointer(&rawBuf[0])),
		DwBufferLength: uint32(bufSize),
	}
	procWaveInPrepareHeader.Call(r.waveIn, uintptr(unsafe.Pointer(&hdr)), unsafe.Sizeof(hdr))
	procWaveInAddBuffer.Call(r.waveIn, uintptr(unsafe.Pointer(&hdr)), unsafe.Sizeof(hdr))

	for {
		select {
		case <-r.stopC:
			procWaveInUnprepareHeader.Call(r.waveIn, uintptr(unsafe.Pointer(&hdr)), unsafe.Sizeof(hdr))
			return
		default:
			if hdr.DwFlags&waveHdrDone != 0 {
				// convert bytes to int16 samples
				n := int(hdr.DwBytesRecorded) / 2
				samples := make([]int16, n)
				for i := 0; i < n; i++ {
					lo := rawBuf[i*2]
					hi := rawBuf[i*2+1]
					samples[i] = int16(uint16(lo) | uint16(hi)<<8)
				}
				r.buffer.Append(samples)

				// Requeue buffer
				hdr.DwFlags = 0
				hdr.DwBytesRecorded = 0
				procWaveInPrepareHeader.Call(r.waveIn, uintptr(unsafe.Pointer(&hdr)), unsafe.Sizeof(hdr))
				procWaveInAddBuffer.Call(r.waveIn, uintptr(unsafe.Pointer(&hdr)), unsafe.Sizeof(hdr))
			}
		}
	}
}
