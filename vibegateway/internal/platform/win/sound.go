//go:build windows

package platform

import "golang.org/x/sys/windows"

var procMessageBeep = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBeep")

const (
	BeepDefault     uint32 = 0xFFFFFFFF // simple default beep
	BeepOK          uint32 = 0x00000000 // MB_OK — "ding"
	BeepInfo        uint32 = 0x00000040 // MB_ICONINFORMATION — asterisk
	BeepError       uint32 = 0x00000010 // MB_ICONERROR — critical stop
)

// Beep plays a system sound asynchronously.
func Beep(kind uint32) {
	procMessageBeep.Call(uintptr(kind))
}
