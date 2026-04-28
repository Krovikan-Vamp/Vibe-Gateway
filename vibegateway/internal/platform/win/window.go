//go:build windows

package platform

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	moduser32            = windows.NewLazySystemDLL("user32.dll")
	procCreateWindowExW  = moduser32.NewProc("CreateWindowExW")
	procDefWindowProcW   = moduser32.NewProc("DefWindowProcW")
	procRegisterClassExW = moduser32.NewProc("RegisterClassExW")
	procGetMessageW      = moduser32.NewProc("GetMessageW")
	procTranslateMessage = moduser32.NewProc("TranslateMessage")
	procDispatchMessageW = moduser32.NewProc("DispatchMessageW")
	procPostQuitMessage  = moduser32.NewProc("PostQuitMessage")
	procPostMessageW     = moduser32.NewProc("PostMessageW")
)

const (
	wmDestroy = 0x0002
	wmCommand = 0x0111
	wmUser    = 0x0400
	wmQuit    = 0x0012
	wmTrayMsg = wmUser + 1

	csHRedraw = 0x0002
	csVRedraw = 0x0001

	wsOverlapped = 0x00000000
)

// WNDCLASSEX is a minimal wndclassex struct.
type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

// MSG mirrors Windows MSG structure.
type Msg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

// MsgHandler is a message callback.
type MsgHandler func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr

var registeredHandlers = map[uintptr]MsgHandler{}

// CreateMessageWindow creates an invisible message-only window for tray and hotkey messages.
// Returns the HWND.
func CreateMessageWindow(className string, handler MsgHandler) (uintptr, error) {
	classNamePtr, _ := windows.UTF16PtrFromString(className)

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   windows.NewCallback(wndProc),
		LpszClassName: classNamePtr,
	}

	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		// May fail if already registered; continue
	}

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNamePtr)),
		0,
		wsOverlapped,
		0, 0, 0, 0,
		^uintptr(0)-2, // HWND_MESSAGE = -3
		0, 0, 0,
	)

	if hwnd != 0 && handler != nil {
		registeredHandlers[hwnd] = handler
	}
	return hwnd, nil
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if h, ok := registeredHandlers[hwnd]; ok {
		result := h(hwnd, msg, wParam, lParam)
		// If handler returns ^uintptr(0) it signals "not handled"; fall through to DefWindowProc.
		if result != ^uintptr(0) {
			return result
		}
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

// DefaultProc calls DefWindowProcW for the given message (use from handlers for unhandled messages).
func DefaultProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

// RunMessageLoop runs the Windows message loop until WM_QUIT.
func RunMessageLoop() {
	var m Msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if ret == 0 || ret == ^uintptr(0) {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// PostQuit posts a WM_QUIT message to exit the message loop.
func PostQuit() {
	procPostQuitMessage.Call(0)
}
