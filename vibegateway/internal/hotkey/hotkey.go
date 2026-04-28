//go:build windows

package hotkey

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	moduser32kbhook         = windows.NewLazySystemDLL("user32.dll")
	modkernel32kb           = windows.NewLazySystemDLL("kernel32.dll")
	procSetWindowsHookExW   = moduser32kbhook.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = moduser32kbhook.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = moduser32kbhook.NewProc("CallNextHookEx")
	procGetMessageHk        = moduser32kbhook.NewProc("GetMessageW")
	procTranslateMessageHk  = moduser32kbhook.NewProc("TranslateMessage")
	procDispatchMessageHk   = moduser32kbhook.NewProc("DispatchMessageW")
	procPostThreadMessageW  = moduser32kbhook.NewProc("PostThreadMessageW")
	procGetCurrentThreadId  = modkernel32kb.NewProc("GetCurrentThreadId")
)

const (
	whKeyboardLL = 13

	wmKeyDownHk    = 0x0100
	wmKeyUpHk      = 0x0101
	wmSysKeyDownHk = 0x0104
	wmSysKeyUpHk   = 0x0105
	wmQuitHk       = 0x0012

	vkLWin    = 0x5B
	vkRWin    = 0x5C
	vkControl = 0x11
	vkLControl = 0xA2
	vkRControl = 0xA3
)

// kbdllHookStruct mirrors KBDLLHOOKSTRUCT.
type kbdllHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type hkMsg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

// Manager installs a WH_KEYBOARD_LL hook that translates Win+Ctrl into
// KeyDown/KeyUp calls on the StateMachine.
type Manager struct {
	sm         *StateMachine
	hookHandle atomic.Uintptr
	threadID   atomic.Uint32
	once       sync.Once
	hookCb     uintptr

	// key state — only touched from the single locked hook goroutine, no mutex needed
	winDown  bool
	ctrlDown bool
	bothDown bool
}

// NewManager creates a Manager backed by the given StateMachine.
func NewManager(sm *StateMachine) *Manager {
	return &Manager{sm: sm}
}

// Start installs the keyboard hook on a dedicated OS-thread-locked goroutine.
func (m *Manager) Start() error {
	errC := make(chan error, 1)
	go func() {
		// Win32 hooks are thread-affine: the hook proc is invoked on this OS thread.
		// Lock it so Go's scheduler never migrates us.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// NewCallback must be called once; method values are valid closures here.
		m.once.Do(func() {
			m.hookCb = windows.NewCallback(m.hookProc)
		})

		tid, _, _ := procGetCurrentThreadId.Call()
		m.threadID.Store(uint32(tid))

		h, _, err := procSetWindowsHookExW.Call(whKeyboardLL, m.hookCb, 0, 0)
		if h == 0 {
			errC <- fmt.Errorf("SetWindowsHookExW failed: %w", err)
			return
		}
		m.hookHandle.Store(h)
		errC <- nil

		// Pump messages so the hook stays alive.
		var msg hkMsg
		for {
			ret, _, _ := procGetMessageHk.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if ret == 0 || ret == ^uintptr(0) {
				// WM_QUIT or error
				procUnhookWindowsHookEx.Call(h)
				return
			}
			procTranslateMessageHk.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageHk.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	return <-errC
}

// Stop removes the keyboard hook by posting WM_QUIT to the hook thread.
func (m *Manager) Stop() {
	tid := m.threadID.Load()
	if tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmQuitHk, 0, 0)
	}
}

// hookProc is the low-level keyboard hook callback (runs on the locked goroutine).
func (m *Manager) hookProc(nCode int32, wParam uintptr, lParam uintptr) uintptr {
	if nCode < 0 {
		// Must pass to next hook without processing.
		ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
		return ret
	}

	kb := (*kbdllHookStruct)(unsafe.Pointer(lParam))
	vk := kb.VkCode

	isWin := vk == vkLWin || vk == vkRWin
	isCtrl := vk == vkControl || vk == vkLControl || vk == vkRControl

	switch uint32(wParam) {
	case wmKeyDownHk, wmSysKeyDownHk:
		if isWin {
			m.winDown = true
		}
		if isCtrl {
			m.ctrlDown = true
		}
		if m.winDown && m.ctrlDown && !m.bothDown {
			m.bothDown = true
			m.sm.KeyDown()
		}
	case wmKeyUpHk, wmSysKeyUpHk:
		wasDown := m.bothDown
		if isWin {
			m.winDown = false
		}
		if isCtrl {
			m.ctrlDown = false
		}
		if wasDown && (!m.winDown || !m.ctrlDown) {
			m.bothDown = false
			m.sm.KeyUp()
		}
	}

	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

