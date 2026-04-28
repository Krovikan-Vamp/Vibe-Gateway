//go:build windows

package tray

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/zaxx/vibegateway/internal/app"
)

var (
	moduser32ui             = windows.NewLazySystemDLL("user32.dll")
	modshell32              = windows.NewLazySystemDLL("shell32.dll")
	procShellNotifyIcon     = modshell32.NewProc("Shell_NotifyIconW")
	procLoadIconW           = moduser32ui.NewProc("LoadIconW")
	procCreatePopupMenu     = moduser32ui.NewProc("CreatePopupMenu")
	procAppendMenuW         = moduser32ui.NewProc("AppendMenuW")
	procTrackPopupMenu      = moduser32ui.NewProc("TrackPopupMenu")
	procDestroyMenu         = moduser32ui.NewProc("DestroyMenu")
	procGetCursorPos        = moduser32ui.NewProc("GetCursorPos")
	procSetForegroundWindow = moduser32ui.NewProc("SetForegroundWindow")
)

const (
	nimAdd     = 0x00000000
	nimModify  = 0x00000001
	nimDelete  = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010 // enable balloon notification

	niifInfo    uint32 = 0x00000001
	niifWarning uint32 = 0x00000002
	niifError   uint32 = 0x00000003
	niifNoSound uint32 = 0x00000010 // suppress balloon sound

	// Stock icons
	idiApplication = 32512
	idiError       = 32513
	idiQuestion    = 32514
	idiAsterisk    = 32516 // same as IDI_INFORMATION

	wmApp  = 0x8000
	wmTray = wmApp + 1

	// Tray notification lParam values
	wmRButtonUp = 0x0205
	wmLButtonUp = 0x0202

	menuIDQuit        = 1001
	menuIDSettings    = 1002
	menuIDPasteLatest = 1003
	menuIDLatestText  = 1004

	mfString       = 0x00000000
	mfSeparator    = 0x00000800
	mfDisabled     = 0x00000002
	tpmRightButton = 0x0002
	tpmNonotify    = 0x0080
	tpmReturncmd   = 0x0100
)

// notifyIconData is the full NOTIFYICONDATAW layout for Windows Vista+ (cbSize=976 on 64-bit).
// Fields must exactly match the Windows struct layout; Go inserts padding automatically.
type notifyIconData struct {
	CbSize uint32
	// 4 bytes implicit padding (uintptr alignment)
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	// 4 bytes implicit padding (uintptr alignment)
	HIcon        uintptr
	SzTip        [128]uint16 // 256 bytes
	DwState      uint32
	DwStateMask  uint32
	SzInfo       [256]uint16 // 512 bytes — balloon body
	UTimeout     uint32      // union: uTimeout / uVersion
	SzInfoTitle  [64]uint16  // 128 bytes — balloon title
	DwInfoFlags  uint32
	GuidItem     [16]byte
	HBalloonIcon uintptr
}

// POINT for cursor position
type point struct {
	X, Y int32
}

// Tray manages the Windows system tray icon and menu.
type Tray struct {
	mu         sync.Mutex
	hwnd       uintptr
	nid        notifyIconData
	latestTx   string
	onQuit     func()
	onSettings func()
	playSounds bool
	// pre-loaded stock icons
	iconIdle         uintptr
	iconRecording    uintptr
	iconTranscribing uintptr
	iconError        uintptr
}

// NewTray creates a new system tray icon.
func NewTray(hwnd uintptr, playSounds bool, onQuit, onSettings func()) *Tray {
	t := &Tray{
		hwnd:       hwnd,
		onQuit:     onQuit,
		onSettings: onSettings,
		playSounds: playSounds,
	}
	// Pre-load stock icons for each state.
	t.iconIdle, _, _ = procLoadIconW.Call(0, idiApplication)
	t.iconRecording, _, _ = procLoadIconW.Call(0, idiAsterisk)
	t.iconTranscribing, _, _ = procLoadIconW.Call(0, idiQuestion)
	t.iconError, _, _ = procLoadIconW.Call(0, idiError)

	t.nid.CbSize = uint32(unsafe.Sizeof(t.nid))
	t.nid.HWnd = hwnd
	t.nid.UID = 1
	t.nid.UFlags = nifTip | nifMessage | nifIcon
	t.nid.HIcon = t.iconIdle
	t.nid.UCallbackMessage = wmTray
	copy(t.nid.SzTip[:], windows.StringToUTF16("VibeGateway - Idle"))
	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&t.nid)))
	return t
}

// HandleMessage processes a Windows message forwarded from the message window.
// Returns true if the message was consumed.
func (t *Tray) HandleMessage(msg uint32, wParam, lParam uintptr) bool {
	if msg != wmTray {
		return false
	}
	switch lParam {
	case wmRButtonUp, wmLButtonUp:
		t.ShowContextMenu()
	}
	return true
}

// SetStatus updates the tray icon and tooltip to reflect the current state.
func (t *Tray) SetStatus(state app.State, msg string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Change icon per state.
	switch state {
	case app.StateRecordingHold, app.StateRecordingToggle:
		t.nid.HIcon = t.iconRecording
	case app.StateTranscribing, app.StateStopping:
		t.nid.HIcon = t.iconTranscribing
	case app.StateErrorRecoverable:
		t.nid.HIcon = t.iconError
	default:
		t.nid.HIcon = t.iconIdle
	}

	tip := fmt.Sprintf("VibeGateway - %s", state.String())
	if msg != "" && msg != "Idle" {
		tip += ": " + msg
	}
	u16, _ := windows.UTF16FromString(tip)
	n := len(u16)
	if n > 128 {
		n = 128
	}
	copy(t.nid.SzTip[:], u16[:n])
	t.nid.UFlags = nifTip | nifMessage | nifIcon
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&t.nid)))
}

// Notify shows a balloon notification from the tray icon.
// isError selects the error icon/sound; otherwise uses the info style.
func (t *Tray) Notify(title, body string, isError bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Fill balloon fields.
	titleU16, _ := windows.UTF16FromString(title)
	bodyU16, _ := windows.UTF16FromString(body)

	tn := len(titleU16)
	if tn > 64 {
		tn = 64
	}
	bn := len(bodyU16)
	if bn > 256 {
		bn = 256
	}

	for i := range t.nid.SzInfoTitle {
		t.nid.SzInfoTitle[i] = 0
	}
	for i := range t.nid.SzInfo {
		t.nid.SzInfo[i] = 0
	}
	copy(t.nid.SzInfoTitle[:], titleU16[:tn])
	copy(t.nid.SzInfo[:], bodyU16[:bn])

	infoFlags := niifInfo
	if isError {
		infoFlags = niifError
	}
	if !t.playSounds {
		infoFlags |= niifNoSound
	}
	t.nid.DwInfoFlags = infoFlags
	t.nid.UTimeout = 4000 // ms (ignored Vista+, but set for XP compat)

	// NIF_INFO triggers the balloon; clear it after so tooltip-only updates don't re-show.
	t.nid.UFlags = nifTip | nifMessage | nifIcon | nifInfo
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&t.nid)))
	t.nid.UFlags = nifTip | nifMessage | nifIcon // reset
}

// SetLatestTranscript updates the stored latest text for the paste menu item.
func (t *Tray) SetLatestTranscript(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(text) > 60 {
		t.latestTx = text[:57] + "..."
	} else {
		t.latestTx = text
	}
}

// ShowContextMenu displays the tray right-click menu.
func (t *Tray) ShowContextMenu() {
	hmenu, _, _ := procCreatePopupMenu.Call()
	if hmenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hmenu)

	t.mu.Lock()
	latest := t.latestTx
	t.mu.Unlock()

	appendItem(hmenu, menuIDSettings, "Settings...")
	appendItem(hmenu, menuIDLatestText, truncMenu("Latest: "+latest, 60))
	appendSep(hmenu)
	appendItem(hmenu, menuIDPasteLatest, "Paste latest transcript")
	appendSep(hmenu)
	appendItem(hmenu, menuIDQuit, "Quit")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(t.hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		hmenu,
		tpmRightButton|tpmNonotify|tpmReturncmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0, t.hwnd, 0,
	)

	switch int(cmd) {
	case menuIDQuit:
		if t.onQuit != nil {
			t.onQuit()
		}
	case menuIDSettings:
		if t.onSettings != nil {
			t.onSettings()
		}
	}
}

// Remove removes the tray icon.
func (t *Tray) Remove() {
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&t.nid)))
}

func appendItem(hmenu uintptr, id uint32, label string) {
	u16, _ := windows.UTF16PtrFromString(label)
	procAppendMenuW.Call(hmenu, mfString, uintptr(id), uintptr(unsafe.Pointer(u16)))
}

func appendSep(hmenu uintptr) {
	procAppendMenuW.Call(hmenu, mfSeparator, 0, 0)
}

func truncMenu(s string, max int) string {
	if len(s) > max {
		return s[:max-3] + "..."
	}
	return s
}
