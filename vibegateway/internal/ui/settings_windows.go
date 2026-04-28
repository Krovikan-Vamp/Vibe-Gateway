//go:build windows

package ui

import (
	"runtime"
	"strconv"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/zaxx/vibegateway/internal/config"
)

var (
	moduser32ui   = windows.NewLazySystemDLL("user32.dll")
	modgdi32ui    = windows.NewLazySystemDLL("gdi32.dll")
	modkernel32ui = windows.NewLazySystemDLL("kernel32.dll")
	moddwmui      = windows.NewLazySystemDLL("dwmapi.dll")

	// user32
	procCreateWindowExWui  = moduser32ui.NewProc("CreateWindowExW")
	procDestroyWindowui    = moduser32ui.NewProc("DestroyWindow")
	procDefWindowProcWui   = moduser32ui.NewProc("DefWindowProcW")
	procRegisterClassExWui = moduser32ui.NewProc("RegisterClassExW")
	procShowWindowui       = moduser32ui.NewProc("ShowWindow")
	procUpdateWindowui     = moduser32ui.NewProc("UpdateWindow")
	procGetMessageWui      = moduser32ui.NewProc("GetMessageW")
	procTranslateMessageui = moduser32ui.NewProc("TranslateMessage")
	procDispatchMessageWui = moduser32ui.NewProc("DispatchMessageW")
	procSendMessageWui     = moduser32ui.NewProc("SendMessageW")
	procGetWindowTextWui   = moduser32ui.NewProc("GetWindowTextW")
	procGetSystemMetricsui = moduser32ui.NewProc("GetSystemMetrics")
	procGetClientRectui    = moduser32ui.NewProc("GetClientRect")
	procFillRectui         = moduser32ui.NewProc("FillRect")
	procDrawTextWui        = moduser32ui.NewProc("DrawTextW")
	procSetWindowRgnui     = moduser32ui.NewProc("SetWindowRgn")

	// gdi32
	procGetStockObjectui    = modgdi32ui.NewProc("GetStockObject")
	procCreateFontWui       = modgdi32ui.NewProc("CreateFontW")
	procDeleteObjectui      = modgdi32ui.NewProc("DeleteObject")
	procCreateSolidBrushui  = modgdi32ui.NewProc("CreateSolidBrush")
	procSelectObjectui      = modgdi32ui.NewProc("SelectObject")
	procSetTextColorui      = modgdi32ui.NewProc("SetTextColor")
	procSetBkColorui        = modgdi32ui.NewProc("SetBkColor")
	procSetBkModeui         = modgdi32ui.NewProc("SetBkMode")
	procCreateRRRgnui       = modgdi32ui.NewProc("CreateRoundRectRgn")

	// kernel32
	procGetModuleHandleWui = modkernel32ui.NewProc("GetModuleHandleW")

	// dwmapi
	procDwmSetWindowAttrib = moddwmui.NewProc("DwmSetWindowAttribute")
)

const (
	// Window styles
	wsOverlappedWindowUI = 0x00CF0000
	wsChildUI            = 0x40000000
	wsVisibleUI          = 0x10000000
	wsTabStopUI          = 0x00010000

	// Extended window styles
	wsExControlParentUI = 0x00010000
	wsExClientEdgeUI    = 0x00000200
	wsExAppWindowUI     = 0x00040000

	// Edit styles
	esAutoHScrollUI = 0x0080
	esPasswordUI    = 0x0020
	esNumberUI      = 0x2000

	// Button styles
	bsAutoCheckboxUI = 0x00000003
	bsOwnerDrawUI    = 0x0000000B // BS_OWNERDRAW

	// ComboBox styles
	cbsDropDownListUI = 0x0003
	cbsHasStringsUI   = 0x0200

	// Messages
	wmCommandUI         = 0x0111
	wmCloseUI           = 0x0010
	wmDestroyUI         = 0x0002
	wmSetFontUI         = 0x0030
	wmEraseBkgndUI      = 0x0014
	wmCtlColorEditUI    = 0x0133
	wmCtlColorListBoxUI = 0x0134
	wmCtlColorBtnUI     = 0x0135
	wmCtlColorComboUI   = 0x0137
	wmCtlColorStaticUI  = 0x0138
	wmDrawItemUI        = 0x002B

	// BM (button) messages
	bmGetCheckUI = 0x00F0
	bmSetCheckUI = 0x00F1
	bstCheckedUI = 1

	// CB (combobox) messages
	cbAddStringUI = 0x0143
	cbSetCurSelUI = 0x014E
	cbGetCurSelUI = 0x0147
	cbGetLBTextUI = 0x0148

	// ShowWindow
	swShowUI   = 5
	swNormalUI = 1

	// GetSystemMetrics
	smCxScreenUI = 0
	smCyScreenUI = 1

	// DrawText flags
	dtCenterVCenterUI uintptr = 0x0001 | 0x0004 | 0x0020 | 0x0800 // DT_CENTER|DT_VCENTER|DT_SINGLELINE|DT_NOPREFIX

	// Control IDs — form fields
	idGatewayURL  = 201
	idAPIToken    = 202
	idModel       = 203
	idLanguage    = 204
	idInsertMode  = 205
	idAudioPreset = 206
	idTapThresh   = 207
	idMaxRecord   = 208
	idAlwaysCopy  = 209
	idPlaySounds  = 210
	idDebugLog    = 211
	idSaveBtn     = 212
	idCancelBtn   = 213
	idModelCustom = 214

	// Section header IDs
	idSectConn    = 220
	idSectRecog   = 221
	idSectTiming  = 222
	idSectOptions = 223
	idSecNote     = 240

	// Dark studio palette — COLORREF = 0x00BBGGRR
	sClrBg         uint32 = 0x001b1818 // #18181b zinc-900
	sClrCtrl       uint32 = 0x002a2727 // #27272a zinc-800
	sClrDivider    uint32 = 0x00363232 // zinc-700 divider
	sClrBtnSave    uint32 = 0x005ec522 // #22c55e green-500
	sClrBtnSaveP   uint32 = 0x00449d1a // #1a9d44 green-600 pressed
	sClrBtnCancel  uint32 = 0x00463f3f // #3f3f46 zinc-700
	sClrBtnCancelP uint32 = 0x00363232 // zinc-750 pressed
	sClrTxtPri     uint32 = 0x00fafafa // #fafafa
	sClrTxtSec     uint32 = 0x00aaa1a1 // #a1a1aa zinc-400
	sClrTxtMuted   uint32 = 0x007a7171 // #71717a zinc-500
	sClrTxtSaveFg  uint32 = 0x00162e05 // #052e16 green-950
	sClrTxtCancelFg uint32 = 0x00aaa1a1 // zinc-400
)

// knownModels lists the Cloudflare Workers AI Whisper models available for selection.
var knownModels = []string{
	"@cf/openai/whisper-large-v3-turbo",
	"@cf/openai/whisper",
	"@cf/openai/whisper-sherpa",
}

// wndClassExUI is a minimal WNDCLASSEXW.
type wndClassExUI struct {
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

// settingsMsgUI is a minimal MSG.
type settingsMsgUI struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

// settingsRectUI mirrors RECT.
type settingsRectUI struct{ Left, Top, Right, Bottom int32 }

// drawItemStructUI mirrors DRAWITEMSTRUCT (64-bit layout).
type drawItemStructUI struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	_          uint32 // padding
	HwndItem   uintptr
	HDC        uintptr
	RcItem     settingsRectUI
	ItemData   uintptr
}

// settingsWin holds per-instance state accessed by the WndProc.
type settingsWin struct {
	hwnd     uintptr
	cfg      config.Config
	token    string
	onSave   func(config.Config, string)
	controls map[int]uintptr

	// GDI resources — created in run(), deleted on WM_DESTROY
	hFontUI  uintptr
	hFontSect uintptr
	hBrBg       uintptr
	hBrCtrl     uintptr
	hBrSave     uintptr
	hBrSaveP    uintptr
	hBrCancel   uintptr
	hBrCancelP  uintptr
	hBrDiv      uintptr

	// HWND sets for WM_CTLCOLORSTATIC differentiation
	sectionHwnds  map[uintptr]struct{}
	noteHwnds     map[uintptr]struct{}
	checkboxHwnds map[uintptr]struct{}

	// Divider line Y positions drawn in WM_ERASEBKGND
	dividerY []int32
	clientW  int32

	done bool
}

var (
	swMu       sync.Mutex
	swInst     *settingsWin
	swProcOnce sync.Once
	swProcCb   uintptr // windows.NewCallback result, created once
)

// ShowSettings opens a native Win32 settings window on a new goroutine.
// It returns immediately. onSave is called on the same goroutine if the
// user clicks Save.
func ShowSettings(cfg config.Config, token string, onSave func(config.Config, string)) {
	swMu.Lock()
	if swInst != nil {
		// Already open – bring to front
		procShowWindowui.Call(swInst.hwnd, swNormalUI)
		swMu.Unlock()
		return
	}
	sw := &settingsWin{
		cfg:      cfg,
		token:    token,
		onSave:   onSave,
		controls: make(map[int]uintptr),
	}
	swInst = sw
	swMu.Unlock()

	go func() {
		sw.run()
		swMu.Lock()
		swInst = nil
		swMu.Unlock()
	}()
}

func (sw *settingsWin) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	swProcOnce.Do(func() {
		swProcCb = windows.NewCallback(settingsProc)
	})

	hInst, _, _ := procGetModuleHandleWui.Call(0)

	// Create GDI resources before RegisterClass (background brush needed for class).
	segoe, _ := windows.UTF16PtrFromString("Segoe UI")
	makeFontUI := func(size int, weight uintptr) uintptr {
		h, _, _ := procCreateFontWui.Call(
			uintptr(uint32(int32(size))), 0, 0, 0,
			weight, 0, 0, 0,
			1,    // DEFAULT_CHARSET
			0, 0, // out/clip precision
			5,    // CLEARTYPE_QUALITY
			0, uintptr(unsafe.Pointer(segoe)),
		)
		return h
	}
	sw.hFontUI   = makeFontUI(-12, 400) // Segoe UI 9pt Regular
	sw.hFontSect = makeFontUI(-10, 700) // Segoe UI 8pt Bold for section headers

	sw.hBrBg, _, _      = procCreateSolidBrushui.Call(uintptr(sClrBg))
	sw.hBrCtrl, _, _    = procCreateSolidBrushui.Call(uintptr(sClrCtrl))
	sw.hBrSave, _, _    = procCreateSolidBrushui.Call(uintptr(sClrBtnSave))
	sw.hBrSaveP, _, _   = procCreateSolidBrushui.Call(uintptr(sClrBtnSaveP))
	sw.hBrCancel, _, _  = procCreateSolidBrushui.Call(uintptr(sClrBtnCancel))
	sw.hBrCancelP, _, _ = procCreateSolidBrushui.Call(uintptr(sClrBtnCancelP))
	sw.hBrDiv, _, _     = procCreateSolidBrushui.Call(uintptr(sClrDivider))

	sw.sectionHwnds  = make(map[uintptr]struct{})
	sw.noteHwnds     = make(map[uintptr]struct{})
	sw.checkboxHwnds = make(map[uintptr]struct{})

	className, _ := windows.UTF16PtrFromString("VGSettingsWnd2") // v2 = dark
	wc := wndClassExUI{
		CbSize:        uint32(unsafe.Sizeof(wndClassExUI{})),
		LpfnWndProc:   swProcCb,
		HInstance:     hInst,
		HbrBackground: sw.hBrBg, // dark zinc-900
		LpszClassName: className,
	}
	procRegisterClassExWui.Call(uintptr(unsafe.Pointer(&wc)))

	const winW, winH = 520, 660
	sW, _, _ := procGetSystemMetricsui.Call(smCxScreenUI)
	sH, _, _ := procGetSystemMetricsui.Call(smCyScreenUI)
	x := (int(sW) - winW) / 2
	y := (int(sH) - winH) / 2
	if x < 0 { x = 0 }
	if y < 0 { y = 0 }

	title, _ := windows.UTF16PtrFromString("VibeGateway Settings")
	style := uintptr(wsOverlappedWindowUI &^ 0x00030000)
	hwnd, _, _ := procCreateWindowExWui.Call(
		wsExAppWindowUI|wsExControlParentUI,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		style,
		uintptr(x), uintptr(y),
		uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}
	sw.hwnd = hwnd
	sw.clientW = winW

	// Dark title bar (Windows 10 1809+).
	darkMode := uint32(1)
	procDwmSetWindowAttrib.Call(hwnd, 20, uintptr(unsafe.Pointer(&darkMode)), 4)

	sw.buildControls()
	procShowWindowui.Call(hwnd, swShowUI)
	procUpdateWindowui.Call(hwnd)

	var m settingsMsgUI
	for !sw.done {
		ret, _, _ := procGetMessageWui.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if ret == 0 || ret == ^uintptr(0) {
			break
		}
		procTranslateMessageui.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageWui.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func settingsProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	swMu.Lock()
	sw := swInst
	swMu.Unlock()

	switch msg {

	case wmEraseBkgndUI:
		// Fill background zinc-900 and draw 1px divider lines between sections.
		if sw == nil {
			break
		}
		var cr settingsRectUI
		procGetClientRectui.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
		procFillRectui.Call(wParam, uintptr(unsafe.Pointer(&cr)), sw.hBrBg)
		for _, dy := range sw.dividerY {
			lr := settingsRectUI{cr.Left + 20, dy, cr.Right - 20, dy + 1}
			procFillRectui.Call(wParam, uintptr(unsafe.Pointer(&lr)), sw.hBrDiv)
		}
		return 1

	// Dark control backgrounds.
	case wmCtlColorEditUI, wmCtlColorComboUI:
		if sw == nil {
			break
		}
		procSetTextColorui.Call(wParam, uintptr(sClrTxtPri))
		procSetBkColorui.Call(wParam, uintptr(sClrCtrl))
		return sw.hBrCtrl

	case wmCtlColorListBoxUI:
		if sw == nil {
			break
		}
		procSetTextColorui.Call(wParam, uintptr(sClrTxtPri))
		procSetBkColorui.Call(wParam, uintptr(sClrCtrl))
		return sw.hBrCtrl

	case wmCtlColorStaticUI:
		if sw == nil {
			break
		}
		child := lParam
		var textClr uint32
		if _, ok := sw.sectionHwnds[child]; ok {
			textClr = sClrTxtMuted
		} else if _, ok := sw.noteHwnds[child]; ok {
			textClr = sClrTxtMuted
		} else if _, ok := sw.checkboxHwnds[child]; ok {
			textClr = sClrTxtPri
		} else {
			textClr = sClrTxtSec // field labels
		}
		procSetTextColorui.Call(wParam, uintptr(textClr))
		procSetBkColorui.Call(wParam, uintptr(sClrBg))
		return sw.hBrBg

	case wmCtlColorBtnUI:
		// Non-ownerdraw buttons (none currently, but handle defensively).
		if sw == nil {
			break
		}
		return sw.hBrBg

	case wmDrawItemUI:
		// Custom-draw Save and Cancel buttons.
		if sw == nil {
			break
		}
		dis := (*drawItemStructUI)(unsafe.Pointer(lParam))
		id := int(dis.CtlID)
		if id != idSaveBtn && id != idCancelBtn {
			break
		}
		pressed := dis.ItemState&0x0001 != 0 // ODS_SELECTED
		var bgBrush uintptr
		var textClr uint32
		if id == idSaveBtn {
			if pressed {
				bgBrush = sw.hBrSaveP
			} else {
				bgBrush = sw.hBrSave
			}
			textClr = sClrTxtSaveFg
		} else {
			if pressed {
				bgBrush = sw.hBrCancelP
			} else {
				bgBrush = sw.hBrCancel
			}
			textClr = sClrTxtCancelFg
		}
		procFillRectui.Call(dis.HDC, uintptr(unsafe.Pointer(&dis.RcItem)), bgBrush)
		procSetTextColorui.Call(dis.HDC, uintptr(textClr))
		procSetBkModeui.Call(dis.HDC, 1) // TRANSPARENT
		old, _, _ := procSelectObjectui.Call(dis.HDC, sw.hFontUI)
		buf := make([]uint16, 64)
		procGetWindowTextWui.Call(dis.HwndItem, uintptr(unsafe.Pointer(&buf[0])), 64)
		procDrawTextWui.Call(dis.HDC,
			uintptr(unsafe.Pointer(&buf[0])), ^uintptr(0),
			uintptr(unsafe.Pointer(&dis.RcItem)), dtCenterVCenterUI)
		procSelectObjectui.Call(dis.HDC, old)
		return 1

	case wmCloseUI:
		if sw != nil {
			sw.done = true
		}
		procDestroyWindowui.Call(hwnd)
		return 0

	case wmDestroyUI:
		if sw != nil {
			sw.done = true
			// Free GDI resources.
			for _, h := range []uintptr{
				sw.hFontUI, sw.hFontSect,
				sw.hBrBg, sw.hBrCtrl,
				sw.hBrSave, sw.hBrSaveP,
				sw.hBrCancel, sw.hBrCancelP,
				sw.hBrDiv,
			} {
				if h != 0 {
					procDeleteObjectui.Call(h)
				}
			}
		}
		return 0

	case wmCommandUI:
		if sw == nil {
			break
		}
		switch int(wParam & 0xFFFF) {
		case idSaveBtn:
			sw.readAndSave()
			sw.done = true
			procDestroyWindowui.Call(hwnd)
			return 0
		case idCancelBtn:
			sw.done = true
			procDestroyWindowui.Call(hwnd)
			return 0
		}
	}
	ret, _, _ := procDefWindowProcWui.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (sw *settingsWin) buildControls() {
	const (
		padX   = 20
		lx     = padX
		ex     = 172  // lx(20) + label(144) + gap(8)
		lw     = 144
		ew     = 328  // winW(520) - ex(172) - padX(20)
		rh     = 24   // control height
		lh     = 16   // label height
		sh     = 14   // section header height
		ch     = 22   // checkbox height
		rowGap = 36   // row-to-row gap
		divOff = 8    // divider drawn this many px before section header
		secGap = 14   // extra space before each section group
	)
	winW := int(sw.clientW)
	y := 12

	// ── CONNECTION ────────────────────────────────────────────────────────────
	sw.sectionHeader("CONNECTION", idSectConn, lx, y, winW-padX*2, sh)
	y += sh + 8

	sw.label("Gateway URL", lx, y, lw, lh)
	sw.controls[idGatewayURL] = sw.edit(sw.cfg.GatewayURL, idGatewayURL, ex, y, ew, rh, 0)
	y += rowGap

	sw.label("API Token", lx, y, lw, lh)
	sw.controls[idAPIToken] = sw.edit(sw.token, idAPIToken, ex, y, ew, rh, esPasswordUI)
	y += rowGap

	sw.label("Model", lx, y, lw, lh)
	sw.controls[idModel] = sw.comboEditable(idModel, ex, y, ew, 120, knownModels, sw.cfg.Model)
	y += rowGap

	// ── RECOGNITION ───────────────────────────────────────────────────────────
	y += secGap - divOff
	sw.dividerY = append(sw.dividerY, int32(y))
	y += divOff + 4
	sw.sectionHeader("RECOGNITION", idSectRecog, lx, y, winW-padX*2, sh)
	y += sh + 8

	sw.label("Language", lx, y, lw, lh)
	sw.controls[idLanguage] = sw.edit(sw.cfg.Language, idLanguage, ex, y, 100, rh, 0)
	y += rowGap

	sw.label("Insert Mode", lx, y, lw, lh)
	sw.controls[idInsertMode] = sw.combo(idInsertMode, ex, y, 140, 90,
		[]string{"auto", "paste", "sendinput"}, sw.cfg.InsertMode)
	y += rowGap

	sw.label("Audio Preset", lx, y, lw, lh)
	sw.controls[idAudioPreset] = sw.combo(idAudioPreset, ex, y, 140, 90,
		[]string{"fast", "balanced", "accurate"}, sw.cfg.AudioPreset)
	y += rowGap

	// ── TIMING ────────────────────────────────────────────────────────────────
	y += secGap - divOff
	sw.dividerY = append(sw.dividerY, int32(y))
	y += divOff + 4
	sw.sectionHeader("TIMING", idSectTiming, lx, y, winW-padX*2, sh)
	y += sh + 8

	sw.label("Tap Threshold (ms)", lx, y, lw, lh)
	sw.controls[idTapThresh] = sw.edit(strconv.Itoa(sw.cfg.TapThresholdMS), idTapThresh, ex, y, 70, rh, esNumberUI)
	y += rowGap

	sw.label("Max Recording (s)", lx, y, lw, lh)
	sw.controls[idMaxRecord] = sw.edit(strconv.Itoa(sw.cfg.MaxRecordSeconds), idMaxRecord, ex, y, 70, rh, esNumberUI)
	y += rowGap

	// ── OPTIONS ───────────────────────────────────────────────────────────────
	y += secGap - divOff
	sw.dividerY = append(sw.dividerY, int32(y))
	y += divOff + 4
	sw.sectionHeader("OPTIONS", idSectOptions, lx, y, winW-padX*2, sh)
	y += sh + 10

	sw.controls[idAlwaysCopy] = sw.checkbox("Always copy to clipboard", idAlwaysCopy, lx, y, 300, ch, sw.cfg.AlwaysCopy)
	y += ch + 6
	sw.controls[idPlaySounds] = sw.checkbox("Play sounds", idPlaySounds, lx, y, 200, ch, sw.cfg.PlaySounds)
	y += ch + 6
	sw.controls[idDebugLog] = sw.checkbox("Debug logging", idDebugLog, lx, y, 200, ch, sw.cfg.DebugLogging)
	y += ch + 18

	// ── SECURITY NOTE + BUTTONS ───────────────────────────────────────────────
	sw.noteLabel("Token is stored securely in Windows Credential Manager.", idSecNote, lx, y, 440, lh)
	y += lh + 26

	btnW, btnH := 92, 30
	sw.button("Cancel", idCancelBtn, winW-padX-btnW*2-8, y, btnW, btnH)
	sw.button("Save", idSaveBtn, winW-padX-btnW, y, btnW, btnH)
}

// sectionHeader creates a bold uppercase section label and tracks its HWND.
func (sw *settingsWin) sectionHeader(text string, id, x, y, w, h int) uintptr {
	ptr, _ := windows.UTF16PtrFromString(text)
	cls, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr)),
		wsChildUI|wsVisibleUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontSect, 1)
	sw.sectionHwnds[hwnd] = struct{}{}
	return hwnd
}

// noteLabel creates a muted-color note label and tracks its HWND.
func (sw *settingsWin) noteLabel(text string, id, x, y, w, h int) uintptr {
	ptr, _ := windows.UTF16PtrFromString(text)
	cls, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr)),
		wsChildUI|wsVisibleUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	sw.noteHwnds[hwnd] = struct{}{}
	return hwnd
}

func (sw *settingsWin) label(text string, x, y, w, h int) uintptr {
	ptr, _ := windows.UTF16PtrFromString(text)
	cls, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr)),
		wsChildUI|wsVisibleUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		sw.hwnd, 0, 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	return hwnd
}

func (sw *settingsWin) edit(text string, id, x, y, w, h int, style uintptr) uintptr {
	ptr, _ := windows.UTF16PtrFromString(text)
	cls, _ := windows.UTF16PtrFromString("EDIT")
	// WS_EX_CLIENTEDGE removed — the dark WM_CTLCOLOREDIT provides visual boundary.
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr)),
		wsChildUI|wsVisibleUI|wsTabStopUI|esAutoHScrollUI|style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	return hwnd
}

func (sw *settingsWin) combo(id, x, y, w, dropH int, items []string, selected string) uintptr {
	cls, _ := windows.UTF16PtrFromString("COMBOBOX")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), 0,
		wsChildUI|wsVisibleUI|wsTabStopUI|cbsDropDownListUI|cbsHasStringsUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(dropH),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	for i, item := range items {
		iptr, _ := windows.UTF16PtrFromString(item)
		procSendMessageWui.Call(hwnd, cbAddStringUI, 0, uintptr(unsafe.Pointer(iptr)))
		if item == selected {
			procSendMessageWui.Call(hwnd, cbSetCurSelUI, uintptr(i), 0)
		}
	}
	return hwnd
}

// comboEditable creates a CBS_DROPDOWN combobox (editable + dropdown list).
func (sw *settingsWin) comboEditable(id, x, y, w, dropH int, items []string, selected string) uintptr {
	const cbsDropDown = 0x0002 // editable with dropdown list
	cls, _ := windows.UTF16PtrFromString("COMBOBOX")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), 0,
		wsChildUI|wsVisibleUI|wsTabStopUI|uintptr(cbsDropDown)|cbsHasStringsUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(dropH),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	selIdx := -1
	for i, item := range items {
		iptr, _ := windows.UTF16PtrFromString(item)
		procSendMessageWui.Call(hwnd, cbAddStringUI, 0, uintptr(unsafe.Pointer(iptr)))
		if item == selected {
			selIdx = i
		}
	}
	if selIdx >= 0 {
		procSendMessageWui.Call(hwnd, cbSetCurSelUI, uintptr(selIdx), 0)
	} else if selected != "" {
		// Custom value not in list – set the edit text directly
		const wmSetText = 0x000C
		tptr, _ := windows.UTF16PtrFromString(selected)
		procSendMessageWui.Call(hwnd, wmSetText, 0, uintptr(unsafe.Pointer(tptr)))
	}
	return hwnd
}

func (sw *settingsWin) checkbox(text string, id, x, y, w, h int, checked bool) uintptr {
	ptr, _ := windows.UTF16PtrFromString(text)
	cls, _ := windows.UTF16PtrFromString("BUTTON")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr)),
		wsChildUI|wsVisibleUI|wsTabStopUI|bsAutoCheckboxUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	if checked {
		procSendMessageWui.Call(hwnd, bmSetCheckUI, bstCheckedUI, 0)
	}
	sw.checkboxHwnds[hwnd] = struct{}{}
	return hwnd
}

// button creates a BS_OWNERDRAW button so the dark WM_DRAWITEM handler can paint it.
func (sw *settingsWin) button(text string, id, x, y, w, h int) uintptr {
	ptr, _ := windows.UTF16PtrFromString(text)
	cls, _ := windows.UTF16PtrFromString("BUTTON")
	hwnd, _, _ := procCreateWindowExWui.Call(0,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ptr)),
		wsChildUI|wsVisibleUI|wsTabStopUI|bsOwnerDrawUI,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		sw.hwnd, uintptr(id), 0, 0)
	procSendMessageWui.Call(hwnd, wmSetFontUI, sw.hFontUI, 1)
	// Clip to a rounded region (6px) consistent with the toast overlay.
	rgn, _, _ := procCreateRRRgnui.Call(0, 0, uintptr(w), uintptr(h), 6, 6)
	procSetWindowRgnui.Call(hwnd, rgn, 1)
	return hwnd
}

func (sw *settingsWin) getText(hwnd uintptr) string {
	buf := make([]uint16, 2048)
	procGetWindowTextWui.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

func (sw *settingsWin) getChecked(hwnd uintptr) bool {
	ret, _, _ := procSendMessageWui.Call(hwnd, bmGetCheckUI, 0, 0)
	return ret == bstCheckedUI
}

func (sw *settingsWin) getCombo(hwnd uintptr) string {
	idx, _, _ := procSendMessageWui.Call(hwnd, cbGetCurSelUI, 0, 0)
	if int32(idx) < 0 {
		return ""
	}
	buf := make([]uint16, 256)
	procSendMessageWui.Call(hwnd, cbGetLBTextUI, idx, uintptr(unsafe.Pointer(&buf[0])))
	return windows.UTF16ToString(buf)
}

func (sw *settingsWin) readAndSave() {
	newCfg := sw.cfg
	newToken := sw.getText(sw.controls[idAPIToken])

	newCfg.GatewayURL = sw.getText(sw.controls[idGatewayURL])
	// Model is an editable combobox – use GetWindowText to read current edit value.
	newCfg.Model = sw.getText(sw.controls[idModel])
	if newCfg.Model == "" {
		newCfg.Model = config.DefaultModel
	}
	newCfg.Language = sw.getText(sw.controls[idLanguage])
	newCfg.InsertMode = sw.getCombo(sw.controls[idInsertMode])
	newCfg.AudioPreset = sw.getCombo(sw.controls[idAudioPreset])
	if v, err := strconv.Atoi(sw.getText(sw.controls[idTapThresh])); err == nil && v > 0 {
		newCfg.TapThresholdMS = v
	}
	if v, err := strconv.Atoi(sw.getText(sw.controls[idMaxRecord])); err == nil && v > 0 {
		newCfg.MaxRecordSeconds = v
	}
	newCfg.AlwaysCopy = sw.getChecked(sw.controls[idAlwaysCopy])
	newCfg.PlaySounds = sw.getChecked(sw.controls[idPlaySounds])
	newCfg.DebugLogging = sw.getChecked(sw.controls[idDebugLog])

	if sw.onSave != nil {
		sw.onSave(newCfg, newToken)
	}
}
