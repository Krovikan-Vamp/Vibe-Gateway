//go:build windows

package platform

// Toast is a non-intrusive dark overlay card that floats above all windows.
// It replaces Windows balloon notifications with a custom 340×72 px pill
// positioned in the bottom-right corner.  All public methods are goroutine-safe.
//
// Design intent:
//   - Near-black surface (#18181b) — recording studio, not OS notification center
//   - Color-coded 10 px status dot: red=recording, amber=transcribing, green=done
//   - Segoe UI type hierarchy: bold title / muted body
//   - Rounded corners (14 px), near-opaque (245/255), non-activating

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ── Public API ────────────────────────────────────────────────────────────────

// ToastLevel controls the accent dot color.
type ToastLevel int

const (
	ToastRecording  ToastLevel = iota // red   — microphone live
	ToastProcessing                   // amber — AI thinking
	ToastDone                         // green — transcript ready
	ToastError                        // red   — failed
)

// Toast is a floating overlay card.
type Toast struct {
	hwndVal atomic.Uintptr
	ready   chan struct{}
}

// NewToast creates the overlay window on a dedicated OS thread and returns
// once the window is ready to receive messages.
func NewToast() *Toast {
	t := &Toast{ready: make(chan struct{})}
	go t.run()
	<-t.ready
	return t
}

// Show displays the toast with optional auto-dismiss.
// autoDismissMS == 0 means the card stays until Hide() is called.
func (t *Toast) Show(title, body string, level ToastLevel, autoDismissMS uint32) {
	tsMu.Lock()
	tsTitle  = title
	tsBody   = body
	tsLevel  = level
	tsAutoMS = autoDismissMS
	tsMu.Unlock()
	if hwnd := t.hwndVal.Load(); hwnd != 0 {
		procPostMessageW.Call(hwnd, uintptr(wmTShow), 0, 0)
	}
}

// Hide dismisses the toast immediately.
func (t *Toast) Hide() {
	if hwnd := t.hwndVal.Load(); hwnd != 0 {
		procPostMessageW.Call(hwnd, uintptr(wmTHide), 0, 0)
	}
}

// ── Shared display state ──────────────────────────────────────────────────────
// Written on the caller's goroutine before PostMessage; read on the toast
// goroutine's OS thread in the WndProc.  The mutex provides the happens-before.

var (
	tsMu    sync.Mutex
	tsTitle string
	tsBody  string
	tsLevel ToastLevel
	tsAutoMS uint32
)

// ── Font / brush handles (accessed only on the toast goroutine's OS thread) ───

var (
	tFontTitle uintptr // HFONT — Segoe UI Bold 14 px
	tFontBody  uintptr // HFONT — Segoe UI Regular 12 px
	tBgBrush   uintptr // HBRUSH — background fill
)

// ── Layout ────────────────────────────────────────────────────────────────────

const (
	twW      int32 = 340 // card width
	twH      int32 = 72  // card height
	twEdge   int32 = 20  // margin from screen edge / taskbar
	twRadius int32 = 14  // corner radius

	twDotCX int32 = 22 // dot center-x from left
	twDotR  int32 = 5  // dot radius → 10 px diameter
	twTextX int32 = 38 // text left edge
	twPadR  int32 = 16 // right padding
)

// ── Colors (COLORREF = 0x00BBGGRR) ───────────────────────────────────────────

const (
	clrBg       uint32 = 0x001b1818 // #18181b zinc-900
	clrDotGreen uint32 = 0x005ec522 // #22c55e
	clrDotAmber uint32 = 0x000b9ef5 // #f59e0b
	clrDotRed   uint32 = 0x004444ef // #ef4444
	clrTxtPri   uint32 = 0x00fafafa // #fafafa near-white
	clrTxtSec   uint32 = 0x007a7171 // #71717a zinc-500
)

// ── Win32 constants ───────────────────────────────────────────────────────────

const (
	twClassName = "VGToastWnd"

	wmTCreate uint32 = 0x0001
	wmTPaint  uint32 = 0x000F
	wmTTimer  uint32 = 0x0113
	wmTShow   uint32 = 0x8000 + 20 // WM_APP+20
	wmTHide   uint32 = 0x8000 + 21 // WM_APP+21

	timerTID uintptr = 88

	twExStyle uintptr = 0x00080000 | // WS_EX_LAYERED
		0x00000008 | // WS_EX_TOPMOST
		0x00000080 | // WS_EX_TOOLWINDOW (no taskbar button)
		0x08000000   // WS_EX_NOACTIVATE

	twStyle uintptr = 0x80000000 // WS_POPUP

	twSwHide     uintptr = 0
	twSWP_SHOW   uintptr = 0x0040 // SWP_SHOWWINDOW
	twSWP_NOACT  uintptr = 0x0010 // SWP_NOACTIVATE
	twLwaAlpha   uintptr = 0x0002 // LWA_ALPHA
	twAlpha      uintptr = 245    // 245/255 ≈ 96 % opaque
	twSPIWorkArea uintptr = 0x0030 // SPI_GETWORKAREA

	twTransparent uintptr = 1 // SetBkMode TRANSPARENT
	twFwBold      uintptr = 700
	twFwNormal    uintptr = 400
	twCleartypeQ  uintptr = 5
	twDefaultCS   uintptr = 1 // DEFAULT_CHARSET
	twNullPen     uintptr = 8 // GetStockObject(8) = NULL_PEN

	// DrawTextW flags
	twDT = uintptr(0x0020 | 0x0000 | 0x0004 | 0x8000 | 0x0800)
	// DT_SINGLELINE | DT_LEFT | DT_VCENTER | DT_END_ELLIPSIS | DT_NOPREFIX
)

// ── Win32 structs ─────────────────────────────────────────────────────────────

type toastRect struct {
	Left, Top, Right, Bottom int32
}

type tPaintStruct struct {
	HDC        uintptr
	FErase     uint32
	RcPaint    toastRect
	FRestore   uint32
	FIncUpdate uint32
	Reserved   [32]byte
}

// ── Win32 proc declarations ───────────────────────────────────────────────────
// Prefixed with procT* to avoid conflicts with window.go / tray.go.

var (
	modGDI32 = windows.NewLazySystemDLL("gdi32.dll")
	modU32T  = windows.NewLazySystemDLL("user32.dll")

	// user32
	procTBeginPaint      = modU32T.NewProc("BeginPaint")
	procTEndPaint        = modU32T.NewProc("EndPaint")
	procTFillRect        = modU32T.NewProc("FillRect")
	procTDrawText        = modU32T.NewProc("DrawTextW")
	procTSetLayered      = modU32T.NewProc("SetLayeredWindowAttributes")
	procTSetWindowRgn    = modU32T.NewProc("SetWindowRgn")
	procTSetTimer        = modU32T.NewProc("SetTimer")
	procTKillTimer       = modU32T.NewProc("KillTimer")
	procTShowWindow      = modU32T.NewProc("ShowWindow")
	procTSetWindowPos    = modU32T.NewProc("SetWindowPos")
	procTSysParamsInfo   = modU32T.NewProc("SystemParametersInfoW")
	procTInvalidateRect  = modU32T.NewProc("InvalidateRect")
	procTUpdateWindow    = modU32T.NewProc("UpdateWindow")

	// gdi32
	procTCreateSolidBrush = modGDI32.NewProc("CreateSolidBrush")
	procTDeleteObject     = modGDI32.NewProc("DeleteObject")
	procTCreateFontW      = modGDI32.NewProc("CreateFontW")
	procTSelectObject     = modGDI32.NewProc("SelectObject")
	procTSetTextColor     = modGDI32.NewProc("SetTextColor")
	procTSetBkMode        = modGDI32.NewProc("SetBkMode")
	procTEllipse          = modGDI32.NewProc("Ellipse")
	procTGetStockObject   = modGDI32.NewProc("GetStockObject")
	procTCreateRRRgn      = modGDI32.NewProc("CreateRoundRectRgn")
)

// ── WndProc ───────────────────────────────────────────────────────────────────

// toastCallback is stored as a package-level var so windows.NewCallback
// is called once (it allocates a CGO slot).
var toastCallback = windows.NewCallback(toastWndProcFn)

func toastWndProcFn(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {

	case wmTPaint:
		var ps tPaintStruct
		hdc, _, _ := procTBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			paintToast(hdc)
			procTEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmTShow:
		procTKillTimer.Call(hwnd, timerTID)

		var work toastRect
		procTSysParamsInfo.Call(twSPIWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
		x := int(work.Right) - int(twW) - int(twEdge)
		y := int(work.Bottom) - int(twH) - int(twEdge)

		procTSetWindowPos.Call(
			hwnd, 0, // HWND_TOP
			uintptr(x), uintptr(y),
			uintptr(twW), uintptr(twH),
			twSWP_SHOW|twSWP_NOACT,
		)
		procTInvalidateRect.Call(hwnd, 0, 1)
		procTUpdateWindow.Call(hwnd)

		tsMu.Lock()
		autoMS := tsAutoMS
		tsMu.Unlock()
		if autoMS > 0 {
			procTSetTimer.Call(hwnd, timerTID, uintptr(autoMS), 0)
		}
		return 0

	case wmTHide:
		procTKillTimer.Call(hwnd, timerTID)
		procTShowWindow.Call(hwnd, twSwHide)
		return 0

	case wmTTimer:
		if wParam == timerTID {
			procTKillTimer.Call(hwnd, timerTID)
			procTShowWindow.Call(hwnd, twSwHide)
		}
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

// paintToast draws the card content into hdc.
// Called on the toast goroutine's OS thread during WM_PAINT.
func paintToast(hdc uintptr) {
	tsMu.Lock()
	title := tsTitle
	body  := tsBody
	level := tsLevel
	tsMu.Unlock()

	rc := toastRect{0, 0, twW, twH}

	// 1. Dark background fill.
	procTFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), tBgBrush)

	// 2. Status dot (filled circle, no outline).
	dotColor := clrDotRed
	switch level {
	case ToastProcessing:
		dotColor = clrDotAmber
	case ToastDone:
		dotColor = clrDotGreen
	}
	dotBrush, _, _ := procTCreateSolidBrush.Call(uintptr(dotColor))
	nullPen, _, _  := procTGetStockObject.Call(twNullPen)
	oldBrush, _, _ := procTSelectObject.Call(hdc, dotBrush)
	oldPen, _, _   := procTSelectObject.Call(hdc, nullPen)

	cy := twH / 2
	procTEllipse.Call(hdc,
		uintptr(twDotCX-twDotR), uintptr(cy-twDotR),
		uintptr(twDotCX+twDotR), uintptr(cy+twDotR),
	)
	procTSelectObject.Call(hdc, oldBrush)
	procTSelectObject.Call(hdc, oldPen)
	procTDeleteObject.Call(dotBrush)

	// 3. Text — transparent background so we don't overwrite the dark fill.
	procTSetBkMode.Call(hdc, twTransparent)

	titlePtr, _ := windows.UTF16PtrFromString(title)
	bodyPtr, _  := windows.UTF16PtrFromString(body)

	if body == "" {
		// Single line: vertically centered in full height.
		tr := toastRect{twTextX, 0, twW - twPadR, twH}
		oldFont, _, _ := procTSelectObject.Call(hdc, tFontTitle)
		procTSetTextColor.Call(hdc, uintptr(clrTxtPri))
		procTDrawText.Call(hdc,
			uintptr(unsafe.Pointer(titlePtr)), ^uintptr(0),
			uintptr(unsafe.Pointer(&tr)), twDT)
		procTSelectObject.Call(hdc, oldFont)
	} else {
		mid := twH / 2
		// Title in top half.
		tr := toastRect{twTextX, 2, twW - twPadR, mid}
		oldFont, _, _ := procTSelectObject.Call(hdc, tFontTitle)
		procTSetTextColor.Call(hdc, uintptr(clrTxtPri))
		procTDrawText.Call(hdc,
			uintptr(unsafe.Pointer(titlePtr)), ^uintptr(0),
			uintptr(unsafe.Pointer(&tr)), twDT)
		procTSelectObject.Call(hdc, oldFont)

		// Body in bottom half — lighter weight, muted color.
		br := toastRect{twTextX, mid, twW - twPadR, twH - 2}
		oldFont2, _, _ := procTSelectObject.Call(hdc, tFontBody)
		procTSetTextColor.Call(hdc, uintptr(clrTxtSec))
		procTDrawText.Call(hdc,
			uintptr(unsafe.Pointer(bodyPtr)), ^uintptr(0),
			uintptr(unsafe.Pointer(&br)), twDT)
		procTSelectObject.Call(hdc, oldFont2)
	}
}

// ── Toast goroutine ───────────────────────────────────────────────────────────

func (t *Toast) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := windows.UTF16PtrFromString(twClassName)

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   toastCallback,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		twExStyle,
		uintptr(unsafe.Pointer(className)),
		0,       // no title
		twStyle,
		0, 0, uintptr(twW), uintptr(twH), // position is set on Show
		0, 0, 0, 0,
	)
	if hwnd == 0 {
		close(t.ready)
		return
	}

	// Apply rounded clipping region.
	rgn, _, _ := procTCreateRRRgn.Call(
		0, 0, uintptr(twW), uintptr(twH),
		uintptr(twRadius), uintptr(twRadius),
	)
	procTSetWindowRgn.Call(hwnd, rgn, 0)

	// Apply per-window alpha.
	procTSetLayered.Call(hwnd, 0, twAlpha, twLwaAlpha)

	// Create GDI resources (safe to do here — same OS thread as WndProc).
	segoe, _ := windows.UTF16PtrFromString("Segoe UI")
	tFontTitle = makeFont(-14, twFwBold, segoe)
	tFontBody  = makeFont(-12, twFwNormal, segoe)
	tBgBrush, _, _ = procTCreateSolidBrush.Call(uintptr(clrBg))

	t.hwndVal.Store(hwnd)
	close(t.ready)

	// Message loop.
	var m Msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if ret == 0 || ret == ^uintptr(0) {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	// Cleanup GDI objects.
	if tFontTitle != 0 {
		procTDeleteObject.Call(tFontTitle)
		tFontTitle = 0
	}
	if tFontBody != 0 {
		procTDeleteObject.Call(tFontBody)
		tFontBody = 0
	}
	if tBgBrush != 0 {
		procTDeleteObject.Call(tBgBrush)
		tBgBrush = 0
	}
}

// makeFont creates an HFONT.  size is in pixels (negative for char height).
func makeFont(size int, weight uintptr, face *uint16) uintptr {
	h, _, _ := procTCreateFontW.Call(
		uintptr(uint32(int32(size))), // convert to int32 then uint32 to preserve sign bits
		0, 0, 0,
		weight,
		0, 0, 0,        // italic, underline, strikeout
		twDefaultCS,    // DEFAULT_CHARSET
		0, 0,           // out/clip precision
		twCleartypeQ,   // CLEARTYPE_QUALITY
		0,              // pitch and family
		uintptr(unsafe.Pointer(face)),
	)
	return h
}
