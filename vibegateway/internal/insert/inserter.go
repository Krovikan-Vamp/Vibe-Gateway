//go:build windows

package insert

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/zaxx/vibegateway/internal/clipboard"
	"github.com/zaxx/vibegateway/internal/telemetry"
)

var (
	moduser32         = windows.NewLazySystemDLL("user32.dll")
	procSendInput     = moduser32.NewProc("SendInput")
	procGetForegroundWindow = moduser32.NewProc("GetForegroundWindow")
	procSetForegroundWindow = moduser32.NewProc("SetForegroundWindow")
)

const (
	inputKeyboard = 1
	keyeventfKeyup    = 0x0002
	keyeventfUnicode  = 0x0004
	vkControl     = 0x11
	vkV           = 0x56
)

// INPUT structure (keyboard)
type keyboardInput struct {
	Type uint32
	Ki   struct {
		WVk         uint16
		WScan       uint16
		DwFlags     uint32
		Time        uint32
		DwExtraInfo uintptr
		_           [8]byte // padding to match union size
	}
}

// Mode specifies how text is inserted.
type Mode string

const (
	ModeAuto      Mode = "auto"
	ModePaste     Mode = "paste"
	ModeSendInput Mode = "sendinput"
)

// Inserter handles text insertion into the focused window.
type Inserter struct {
	mode Mode
}

// NewInserter creates a new Inserter with the given mode.
func NewInserter(mode Mode) *Inserter {
	if mode == "" {
		mode = ModeAuto
	}
	return &Inserter{mode: mode}
}

// Insert places text in the currently focused application.
// It returns an error if insertion fails, but the caller should
// ensure the text is already on the clipboard before calling Insert.
func (ins *Inserter) Insert(text string) error {
	switch ins.mode {
	case ModePaste:
		return ins.paste(text)
	case ModeSendInput:
		return ins.sendUnicode(text)
	default: // auto
		if err := ins.paste(text); err != nil {
			telemetry.Error("insert", "paste failed, trying sendinput", "err", err)
			return ins.sendUnicode(text)
		}
		return nil
	}
}

// paste sets the clipboard and sends Ctrl+V.
func (ins *Inserter) paste(text string) error {
	if err := clipboard.Set(text); err != nil {
		return fmt.Errorf("clipboard set: %w", err)
	}
	time.Sleep(30 * time.Millisecond) // brief pause to let clipboard settle

	// Press Ctrl
	if err := sendKey(vkControl, false); err != nil {
		return err
	}
	// Press V
	if err := sendKey(vkV, false); err != nil {
		return err
	}
	time.Sleep(10 * time.Millisecond)
	// Release V
	if err := sendKey(vkV, true); err != nil {
		return err
	}
	// Release Ctrl
	if err := sendKey(vkControl, true); err != nil {
		return err
	}
	return nil
}

// sendUnicode sends text as Unicode key events.
func (ins *Inserter) sendUnicode(text string) error {
	runes := []rune(text)
	for _, r := range runes {
		if err := sendUnicodeChar(r, false); err != nil {
			return err
		}
		if err := sendUnicodeChar(r, true); err != nil {
			return err
		}
	}
	return nil
}

func sendKey(vk uint16, keyUp bool) error {
	var input keyboardInput
	input.Type = inputKeyboard
	input.Ki.WVk = vk
	if keyUp {
		input.Ki.DwFlags = keyeventfKeyup
	}
	ret, _, err := procSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&input)),
		unsafe.Sizeof(input),
	)
	if ret == 0 {
		return fmt.Errorf("SendInput: %w", err)
	}
	return nil
}

func sendUnicodeChar(r rune, keyUp bool) error {
	var input keyboardInput
	input.Type = inputKeyboard
	input.Ki.WScan = uint16(r)
	flags := uint32(keyeventfUnicode)
	if keyUp {
		flags |= keyeventfKeyup
	}
	input.Ki.DwFlags = flags
	ret, _, err := procSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&input)),
		unsafe.Sizeof(input),
	)
	if ret == 0 {
		return fmt.Errorf("SendInput unicode: %w", err)
	}
	return nil
}
