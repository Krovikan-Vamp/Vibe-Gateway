//go:build windows

package clipboard

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	moduser32         = windows.NewLazySystemDLL("user32.dll")
	modkernel32       = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard  = moduser32.NewProc("OpenClipboard")
	procCloseClipboard = moduser32.NewProc("CloseClipboard")
	procEmptyClipboard = moduser32.NewProc("EmptyClipboard")
	procSetClipboardData = moduser32.NewProc("SetClipboardData")
	procGetClipboardData = moduser32.NewProc("GetClipboardData")
	procGlobalAlloc    = modkernel32.NewProc("GlobalAlloc")
	procGlobalLock     = modkernel32.NewProc("GlobalLock")
	procGlobalUnlock   = modkernel32.NewProc("GlobalUnlock")
	procGlobalFree     = modkernel32.NewProc("GlobalFree")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// Set places text on the Windows clipboard.
func Set(text string) error {
	return withRetry(3, func() error {
		ret, _, err := procOpenClipboard.Call(0)
		if ret == 0 {
			return fmt.Errorf("OpenClipboard: %w", err)
		}
		defer procCloseClipboard.Call()

		ret, _, err = procEmptyClipboard.Call()
		if ret == 0 {
			return fmt.Errorf("EmptyClipboard: %w", err)
		}

		u16, err := syscall.UTF16FromString(text)
		if err != nil {
			return err
		}
		size := uintptr(len(u16) * 2)
		h, _, err := procGlobalAlloc.Call(gmemMoveable, size)
		if h == 0 {
			return fmt.Errorf("GlobalAlloc: %w", err)
		}
		ptr, _, _ := procGlobalLock.Call(h)
		if ptr == 0 {
			procGlobalFree.Call(h)
			return fmt.Errorf("GlobalLock failed")
		}
		dst := (*[1 << 20]uint16)(unsafe.Pointer(ptr))[:len(u16):len(u16)]
		copy(dst, u16)
		procGlobalUnlock.Call(h)

		ret, _, err = procSetClipboardData.Call(cfUnicodeText, h)
		if ret == 0 {
			procGlobalFree.Call(h)
			return fmt.Errorf("SetClipboardData: %w", err)
		}
		return nil
	})
}

// Get retrieves text from the Windows clipboard.
func Get() (string, error) {
	var text string
	err := withRetry(3, func() error {
		ret, _, err := procOpenClipboard.Call(0)
		if ret == 0 {
			return fmt.Errorf("OpenClipboard: %w", err)
		}
		defer procCloseClipboard.Call()

		h, _, _ := procGetClipboardData.Call(cfUnicodeText)
		if h == 0 {
			text = ""
			return nil
		}
		ptr, _, _ := procGlobalLock.Call(h)
		if ptr == 0 {
			return fmt.Errorf("GlobalLock failed")
		}
		defer procGlobalUnlock.Call(h)

		raw := (*[1 << 20]uint16)(unsafe.Pointer(ptr))
		// Find null terminator
		n := 0
		for raw[n] != 0 {
			n++
		}
		text = syscall.UTF16ToString(raw[:n])
		return nil
	})
	return text, err
}

func withRetry(n int, fn func() error) error {
	var err error
	for i := 0; i < n; i++ {
		if err = fn(); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}
