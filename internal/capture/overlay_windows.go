//go:build windows

package capture

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/win32"
)

const (
	minCapturePixels = 4

	wsPopup   = 0x80000000
	wsVisible = 0x10000000

	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080

	csHRedraw = 0x0002
	csVRedraw = 0x0001

	idcCross = 32515

	hwndTopmost   = ^uintptr(0)
	swpShowWindow = 0x0040

	wmDestroy     = 0x0002
	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmKeyDown     = 0x0100
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204

	vkEscape = 0x1B

	psSolid     = 0
	nullBrush   = 5
	transparent = 1

	dtSingleLine = 0x00000020
	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtCalcRect   = 0x00000400
	dtNoPrefix   = 0x00000800

	fwSemiBold         = 600
	defaultCharset     = 1
	outDefaultPrecis   = 0
	clipDefaultPrecis  = 0
	clearTypeQuality   = 5
	defaultPitch       = 0
	logPixelsY         = 90
	smCXScreen         = 0
	smCYScreen         = 1
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     win32.Rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

var (
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetModuleHandleW    = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW    = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow       = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW      = modUser32.NewProc("DefWindowProcW")
	procLoadCursorW         = modUser32.NewProc("LoadCursorW")
	procSetCursor           = modUser32.NewProc("SetCursor")
	procSetWindowPos        = modUser32.NewProc("SetWindowPos")
	procSetForegroundWindow = modUser32.NewProc("SetForegroundWindow")
	procSetFocus            = modUser32.NewProc("SetFocus")
	procSetCapture          = modUser32.NewProc("SetCapture")
	procReleaseCapture      = modUser32.NewProc("ReleaseCapture")
	procInvalidateRect      = modUser32.NewProc("InvalidateRect")
	procUpdateWindow        = modUser32.NewProc("UpdateWindow")
	procBeginPaint          = modUser32.NewProc("BeginPaint")
	procEndPaint            = modUser32.NewProc("EndPaint")
	procFillRect            = modUser32.NewProc("FillRect")
	procDrawTextW           = modUser32.NewProc("DrawTextW")

	procCreatePen        = modGdi32.NewProc("CreatePen")
	procCreateSolidBrush = modGdi32.NewProc("CreateSolidBrush")
	procGetStockObject   = modGdi32.NewProc("GetStockObject")
	procRectangle        = modGdi32.NewProc("Rectangle")
	procRoundRect        = modGdi32.NewProc("RoundRect")
	procCreateFontW      = modGdi32.NewProc("CreateFontW")
	procSetBkMode        = modGdi32.NewProc("SetBkMode")
	procSetTextColor     = modGdi32.NewProc("SetTextColor")
	procGetDeviceCaps    = modGdi32.NewProc("GetDeviceCaps")
)

var (
	overlayClassOnce sync.Once
	overlayClassErr  error
	overlayClassName = "MultiCaptureScreenShotOverlayClass"

	overlayMu     sync.Mutex
	activeOverlay *overlaySession
)

type overlaySession struct {
	hwnd uintptr
	shot *Shot

	fullDC, fullBmp, fullOld uintptr
	dimDC, dimBmp, dimOld    uintptr
	backDC, backBmp, backOld uintptr

	cursorCross uintptr
	badgeFont   uintptr
	penBorder   uintptr
	penOuter    uintptr
	brushBadge  uintptr
	penBadge    uintptr

	dragging bool
	startX   int32
	startY   int32
	curX     int32
	curY     int32
	finished bool

	onCaptured func(*Shot)
	onCancel   func()
}

// IsActive reports whether a snipping capture overlay is currently open.
func IsActive() bool {
	overlayMu.Lock()
	defer overlayMu.Unlock()
	return activeOverlay != nil
}

// CancelActive cancels any active capture overlay session.
func CancelActive() {
	overlayMu.Lock()
	s := activeOverlay
	overlayMu.Unlock()
	if s != nil {
		s.cancel()
	}
}

// Start freezes the entire virtual screen and displays a Snipping-Tool-style drag selector.
// Must be called on the Win32 UI thread.
func Start(onCaptured func(*Shot), onCancel func()) error {
	overlayMu.Lock()
	if activeOverlay != nil {
		overlayMu.Unlock()
		return nil
	}
	overlayMu.Unlock()

	if err := ensureOverlayClass(); err != nil {
		return err
	}

	shot, err := CaptureVirtualScreen()
	if err != nil {
		return err
	}

	s := &overlaySession{
		shot:       shot,
		onCaptured: onCaptured,
		onCancel:   onCancel,
	}
	if err := s.initGDI(); err != nil {
		s.cleanupGDI()
		return err
	}

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	clsPtr, _ := syscall.UTF16PtrFromString(overlayClassName)
	titlePtr, _ := syscall.UTF16PtrFromString("MultiCaptureScreenShot Overlay")

	overlayMu.Lock()
	activeOverlay = s
	overlayMu.Unlock()

	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsPopup|wsVisible,
		uintptr(int64(shot.OriginX)),
		uintptr(int64(shot.OriginY)),
		uintptr(shot.Width),
		uintptr(shot.Height),
		0, 0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		overlayMu.Lock()
		if activeOverlay == s {
			activeOverlay = nil
		}
		overlayMu.Unlock()
		s.cleanupGDI()
		return fmt.Errorf("CreateWindowExW(overlay) failed: %v", err)
	}
	s.hwnd = hwnd

	procSetWindowPos.Call(
		hwnd,
		hwndTopmost,
		uintptr(int64(shot.OriginX)),
		uintptr(int64(shot.OriginY)),
		uintptr(shot.Width),
		uintptr(shot.Height),
		swpShowWindow,
	)
	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(hwnd)
	procInvalidateRect.Call(hwnd, 0, 0)
	procUpdateWindow.Call(hwnd)
	return nil
}

func ensureOverlayClass() error {
	overlayClassOnce.Do(func() {
		hInstance, _, _ := procGetModuleHandleW.Call(0)
		clsPtr, _ := syscall.UTF16PtrFromString(overlayClassName)
		cross, _, _ := procLoadCursorW.Call(0, idcCross)
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			style:         csHRedraw | csVRedraw,
			lpfnWndProc:   syscall.NewCallback(overlayWndProc),
			hInstance:     hInstance,
			hCursor:       cross,
			lpszClassName: clsPtr,
		}
		atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			overlayClassErr = fmt.Errorf("RegisterClassExW(overlay) failed: %v", err)
		}
	})
	return overlayClassErr
}

func (s *overlaySession) initGDI() error {
	screenDC, _, err := procGetDC.Call(0)
	if screenDC == 0 {
		return fmt.Errorf("GetDC failed: %v", err)
	}
	defer procReleaseDC.Call(0, screenDC)

	w, h := s.shot.Width, s.shot.Height

	// Original screenshot DC/bitmap
	s.fullDC, _, _ = procCreateCompatibleDC.Call(screenDC)
	var fullBits unsafe.Pointer
	s.fullBmp, fullBits, err = createTopDownDIB(s.fullDC, w, h)
	if err != nil {
		return err
	}
	copy(unsafe.Slice((*byte)(fullBits), len(s.shot.Pixels)), s.shot.Pixels)
	s.fullOld, _, _ = procSelectObject.Call(s.fullDC, s.fullBmp)

	// Dimmed background DC/bitmap
	dimmed := DimPixels(s.shot.Pixels, 0.50)
	s.dimDC, _, _ = procCreateCompatibleDC.Call(screenDC)
	var dimBits unsafe.Pointer
	s.dimBmp, dimBits, err = createTopDownDIB(s.dimDC, w, h)
	if err != nil {
		return err
	}
	copy(unsafe.Slice((*byte)(dimBits), len(dimmed)), dimmed)
	s.dimOld, _, _ = procSelectObject.Call(s.dimDC, s.dimBmp)

	// Offscreen double-buffer DC/bitmap
	s.backDC, _, _ = procCreateCompatibleDC.Call(screenDC)
	s.backBmp, _, err = createTopDownDIB(s.backDC, w, h)
	if err != nil {
		return err
	}
	s.backOld, _, _ = procSelectObject.Call(s.backDC, s.backBmp)

	s.cursorCross, _, _ = procLoadCursorW.Call(0, idcCross)

	dpi := int32(96)
	if v, _, _ := procGetDeviceCaps.Call(screenDC, logPixelsY); v >= 96 {
		dpi = int32(v)
	}
	fontFace, _ := syscall.UTF16PtrFromString("Segoe UI")
	fontHeight := -win32.ScaleDPI(14, dpi)
	s.badgeFont, _, _ = procCreateFontW.Call(
		uintptr(fontHeight), // height
		0, 0, 0,
		fwSemiBold,
		0, 0, 0,
		defaultCharset,
		outDefaultPrecis,
		clipDefaultPrecis,
		clearTypeQuality,
		defaultPitch,
		uintptr(unsafe.Pointer(fontFace)),
	)

	// COLORREF is 0x00BBGGRR
	s.penBorder, _, _ = procCreatePen.Call(psSolid, 2, rgbColor(56, 189, 248))  // Sky blue #38BDF8
	s.penOuter, _, _ = procCreatePen.Call(psSolid, 1, rgbColor(15, 23, 42))     // Dark contrast #0F172A
	s.brushBadge, _, _ = procCreateSolidBrush.Call(rgbColor(15, 23, 42))        // Slate 900
	s.penBadge, _, _ = procCreatePen.Call(psSolid, 1, rgbColor(51, 65, 85))     // Slate 700
	return nil
}

func (s *overlaySession) cleanupGDI() {
	deleteSelected := func(dc, bmp, old uintptr) {
		if dc != 0 && old != 0 {
			procSelectObject.Call(dc, old)
		}
		if bmp != 0 {
			procDeleteObject.Call(bmp)
		}
		if dc != 0 {
			procDeleteDC.Call(dc)
		}
	}
	deleteSelected(s.fullDC, s.fullBmp, s.fullOld)
	deleteSelected(s.dimDC, s.dimBmp, s.dimOld)
	deleteSelected(s.backDC, s.backBmp, s.backOld)
	s.fullDC, s.fullBmp, s.fullOld = 0, 0, 0
	s.dimDC, s.dimBmp, s.dimOld = 0, 0, 0
	s.backDC, s.backBmp, s.backOld = 0, 0, 0

	for _, obj := range []*uintptr{&s.badgeFont, &s.penBorder, &s.penOuter, &s.brushBadge, &s.penBadge} {
		if *obj != 0 {
			procDeleteObject.Call(*obj)
			*obj = 0
		}
	}
}

func (s *overlaySession) cancel() {
	if s.finished {
		return
	}
	s.finished = true
	if s.dragging {
		s.dragging = false
		procReleaseCapture.Call()
	}
	hwnd := s.hwnd
	cb := s.onCancel
	s.detachActive()
	if hwnd != 0 {
		procDestroyWindow.Call(hwnd)
	}
	if cb != nil {
		cb()
	}
}

func (s *overlaySession) complete(sel win32.Rect) {
	if s.finished {
		return
	}
	s.finished = true
	s.dragging = false
	procReleaseCapture.Call()

	sel = NormalizeRect(sel.Left, sel.Top, sel.Right, sel.Bottom)
	var cropped *Shot
	if sel.Width() >= minCapturePixels && sel.Height() >= minCapturePixels {
		if c, err := Crop(s.shot, sel); err == nil {
			cropped = c
		}
	}

	hwnd := s.hwnd
	onCaptured := s.onCaptured
	onCancel := s.onCancel
	s.detachActive()
	if hwnd != 0 {
		procDestroyWindow.Call(hwnd)
	}

	if cropped != nil {
		if onCaptured != nil {
			onCaptured(cropped)
		}
	} else if onCancel != nil {
		onCancel()
	}
}

func (s *overlaySession) detachActive() {
	overlayMu.Lock()
	if activeOverlay == s {
		activeOverlay = nil
	}
	overlayMu.Unlock()
}

func (s *overlaySession) paint(hdc uintptr) {
	w, h := s.shot.Width, s.shot.Height

	// 1. Fill backbuffer with dimmed screenshot
	procBitBlt.Call(s.backDC, 0, 0, uintptr(w), uintptr(h), s.dimDC, 0, 0, srcCopy)

	if s.dragging {
		r := NormalizeRect(s.startX, s.startY, s.curX, s.curY)
		rw, rh := r.Width(), r.Height()
		if rw > 0 && rh > 0 {
			// 2. Restore original bright pixels inside selection
			procBitBlt.Call(
				s.backDC,
				uintptr(r.Left), uintptr(r.Top),
				uintptr(rw), uintptr(rh),
				s.fullDC,
				uintptr(r.Left), uintptr(r.Top),
				srcCopy,
			)

			// 3. Draw crisp dual-contrast selection rectangle
			nullBr, _, _ := procGetStockObject.Call(nullBrush)
			oldBr, _, _ := procSelectObject.Call(s.backDC, nullBr)

			oldPen, _, _ := procSelectObject.Call(s.backDC, s.penOuter)
			procRectangle.Call(
				s.backDC,
				uintptr(r.Left-2), uintptr(r.Top-2),
				uintptr(r.Right+2), uintptr(r.Bottom+2),
			)
			procSelectObject.Call(s.backDC, s.penBorder)
			procRectangle.Call(
				s.backDC,
				uintptr(r.Left), uintptr(r.Top),
				uintptr(r.Right), uintptr(r.Bottom),
			)
			procSelectObject.Call(s.backDC, oldPen)
			procSelectObject.Call(s.backDC, oldBr)

			// 4. Draw floating dimension badge (W x H)
			s.drawBadge(s.backDC, fmt.Sprintf("%d × %d", rw, rh), r)
		}
	} else {
		// Show subtle instruction hint near top center of primary monitor, auto-sized to text
		const hintText = "Drag to capture  •  Esc or Right-click to cancel"
		tw, th := s.measureText(s.backDC, hintText)
		hintW := tw + 32
		hintH := th + 14
		if hintH < 32 {
			hintH = 32
		}
		primW := getSystemMetric(smCXScreen)
		primLeft := -s.shot.OriginX
		primTop := -s.shot.OriginY
		hx := primLeft + (primW-hintW)/2
		hy := primTop + 28
		s.drawPill(s.backDC, hintText, hx, hy, hintW, hintH)
	}

	// 5. Blit backbuffer to window DC
	procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), s.backDC, 0, 0, srcCopy)
}

func (s *overlaySession) drawBadge(dc uintptr, text string, sel win32.Rect) {
	tw, th := s.measureText(dc, text)
	badgeW := tw + 22
	if badgeW < 84 {
		badgeW = 84
	}
	badgeH := th + 10
	if badgeH < 26 {
		badgeH = 26
	}
	bx := sel.Left
	by := sel.Top - badgeH - 8
	if by < 8 {
		by = sel.Bottom + 8
	}
	if by+badgeH > s.shot.Height-8 {
		by = sel.Top + 8
	}
	if bx+badgeW > s.shot.Width-8 {
		bx = s.shot.Width - badgeW - 8
	}
	if bx < 8 {
		bx = 8
	}
	s.drawPill(dc, text, bx, by, badgeW, badgeH)
}

func (s *overlaySession) measureText(dc uintptr, text string) (int32, int32) {
	utf16Text, _ := syscall.UTF16FromString(text)
	if len(utf16Text) <= 1 {
		return 0, 0
	}
	oldFont, _, _ := procSelectObject.Call(dc, s.badgeFont)
	var rc win32.Rect
	procDrawTextW.Call(
		dc,
		uintptr(unsafe.Pointer(&utf16Text[0])),
		uintptr(len(utf16Text)-1),
		uintptr(unsafe.Pointer(&rc)),
		dtSingleLine|dtCalcRect|dtNoPrefix,
	)
	procSelectObject.Call(dc, oldFont)
	return rc.Width(), rc.Height()
}

func (s *overlaySession) drawPill(dc uintptr, text string, x, y, w, h int32) {
	oldBr, _, _ := procSelectObject.Call(dc, s.brushBadge)
	oldPen, _, _ := procSelectObject.Call(dc, s.penBadge)
	procRoundRect.Call(dc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y+h), 10, 10)
	procSelectObject.Call(dc, oldPen)
	procSelectObject.Call(dc, oldBr)

	oldFont, _, _ := procSelectObject.Call(dc, s.badgeFont)
	procSetBkMode.Call(dc, transparent)
	procSetTextColor.Call(dc, rgbColor(241, 245, 249))

	rc := win32.Rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
	utf16Text, _ := syscall.UTF16FromString(text)
	if len(utf16Text) > 1 {
		procDrawTextW.Call(
			dc,
			uintptr(unsafe.Pointer(&utf16Text[0])),
			uintptr(len(utf16Text)-1),
			uintptr(unsafe.Pointer(&rc)),
			dtSingleLine|dtCenter|dtVCenter|dtNoPrefix,
		)
	}
	procSelectObject.Call(dc, oldFont)
}

func overlayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	overlayMu.Lock()
	s := activeOverlay
	overlayMu.Unlock()

	if s != nil && (s.hwnd == 0 || s.hwnd == hwnd) {
		switch msg {
		case wmEraseBkgnd:
			return 1

		case wmSetCursor:
			if s.cursorCross != 0 {
				procSetCursor.Call(s.cursorCross)
				return 1
			}

		case wmPaint:
			var ps paintStruct
			hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				s.paint(hdc)
				procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			}
			return 0

		case wmLButtonDown:
			x, y := unpackPoint(lParam)
			s.dragging = true
			s.startX, s.startY = x, y
			s.curX, s.curY = x, y
			procSetCapture.Call(hwnd)
			procInvalidateRect.Call(hwnd, 0, 0)
			procUpdateWindow.Call(hwnd)
			return 0

		case wmMouseMove:
			if s.dragging {
				x, y := unpackPoint(lParam)
				if x != s.curX || y != s.curY {
					s.curX, s.curY = x, y
					procInvalidateRect.Call(hwnd, 0, 0)
					procUpdateWindow.Call(hwnd)
				}
			}
			return 0

		case wmLButtonUp:
			if s.dragging {
				x, y := unpackPoint(lParam)
				s.curX, s.curY = x, y
				s.complete(win32.Rect{Left: s.startX, Top: s.startY, Right: x, Bottom: y})
			}
			return 0

		case wmRButtonDown:
			s.cancel()
			return 0

		case wmKeyDown:
			if wParam == vkEscape {
				s.cancel()
				return 0
			}

		case wmDestroy:
			s.detachActive()
			s.cleanupGDI()
			return 0
		}
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func unpackPoint(lParam uintptr) (int32, int32) {
	x := int32(int16(lParam & 0xFFFF))
	y := int32(int16((lParam >> 16) & 0xFFFF))
	return x, y
}

func rgbColor(r, g, b uint8) uintptr {
	return uintptr(r) | (uintptr(g) << 8) | (uintptr(b) << 16)
}
