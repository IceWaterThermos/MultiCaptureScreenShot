//go:build windows

package viewer

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/capture"
	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/win32"
)

const (
	baseCaptionHeight  = 30
	baseButtonWidth    = 34
	baseResizeMargin   = 6
	baseCornerPriority = 3
	baseMinWinWidth    = 140
	baseMinImageHeight = 36
	borderPx           = 1

	wsPopup        = 0x80000000
	wsThickFrame   = 0x00040000
	wsMinimizeBox  = 0x00020000
	wsSysMenu      = 0x00080000
	wsClipChildren = 0x02000000

	wsExTopmost = 0x00000008

	csHRedraw = 0x0002
	csVRedraw = 0x0001
	csDblClks = 0x0008

	idcArrow = 32512

	hwndTopmost   = ^uintptr(0)
	hwndNoTopmost = ^uintptr(1)

	swShowNormal  = 1
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	swpFrameChgd  = 0x0020

	wmDestroy      = 0x0002
	wmSize         = 0x0005
	wmActivate     = 0x0006
	wmPaint        = 0x000F
	wmClose        = 0x0010
	wmEraseBkgnd   = 0x0014
	wmGetMinMax    = 0x0024
	wmNcCalcSize   = 0x0083
	wmNcHitTest    = 0x0084
	wmNcActivate   = 0x0086
	wmNcLBtnDblClk = 0x00A3
	wmMouseMove    = 0x0200
	wmLButtonDown  = 0x0201
	wmLButtonUp    = 0x0202
	wmSizing       = 0x0214
	wmCaptureChgd  = 0x0215
	wmMouseLeave   = 0x02A3
	wmDpiChanged   = 0x02E0

	htClient      = 1
	htCaption     = 2
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	wmszLeft        = 1
	wmszRight       = 2
	wmszTop         = 3
	wmszTopLeft     = 4
	wmszTopRight    = 5
	wmszBottom      = 6
	wmszBottomLeft  = 7
	wmszBottomRight = 8

	tmeLeave = 0x00000002

	srcCopy      = 0x00CC0020
	halftoneMode = 4
	dibRGBColors = 0
	biRGB        = 0
	transparent  = 1

	dtLeft        = 0x00000000
	dtSingleLine  = 0x00000020
	dtVCenter     = 0x00000004
	dtEndEllipsis = 0x00008000
	dtNoPrefix    = 0x00000800

	fwMedium          = 500
	defaultCharset    = 1
	outDefaultPrecis  = 0
	clipDefaultPrecis = 0
	clearTypeQuality  = 5
	defaultPitch      = 0

	dwmwaWindowCornerPreference = 33
	dwmwcpRoundSmall            = 3
)

type point struct {
	x, y int32
}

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

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type trackMouseEventStruct struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type dwmMargins struct {
	cxLeftWidth    int32
	cxRightWidth   int32
	cyTopHeight    int32
	cyBottomHeight int32
}

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modDwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procGetModuleHandleW    = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW    = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow       = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW      = modUser32.NewProc("DefWindowProcW")
	procLoadCursorW         = modUser32.NewProc("LoadCursorW")
	procShowWindow          = modUser32.NewProc("ShowWindow")
	procUpdateWindow        = modUser32.NewProc("UpdateWindow")
	procSetWindowPos        = modUser32.NewProc("SetWindowPos")
	procSetForegroundWindow = modUser32.NewProc("SetForegroundWindow")
	procGetWindowRect       = modUser32.NewProc("GetWindowRect")
	procGetClientRect       = modUser32.NewProc("GetClientRect")
	procScreenToClient      = modUser32.NewProc("ScreenToClient")
	procInvalidateRect      = modUser32.NewProc("InvalidateRect")
	procBeginPaint          = modUser32.NewProc("BeginPaint")
	procEndPaint            = modUser32.NewProc("EndPaint")
	procFillRect            = modUser32.NewProc("FillRect")
	procDrawTextW           = modUser32.NewProc("DrawTextW")
	procSetCapture          = modUser32.NewProc("SetCapture")
	procReleaseCapture      = modUser32.NewProc("ReleaseCapture")
	procTrackMouseEvent     = modUser32.NewProc("TrackMouseEvent")
	procGetDC               = modUser32.NewProc("GetDC")
	procReleaseDC           = modUser32.NewProc("ReleaseDC")

	procCreateCompatibleDC = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = modGdi32.NewProc("DeleteDC")
	procCreateDIBSection   = modGdi32.NewProc("CreateDIBSection")
	procSelectObject       = modGdi32.NewProc("SelectObject")
	procDeleteObject       = modGdi32.NewProc("DeleteObject")
	procBitBlt             = modGdi32.NewProc("BitBlt")
	procStretchBlt         = modGdi32.NewProc("StretchBlt")
	procSetStretchBltMode  = modGdi32.NewProc("SetStretchBltMode")
	procSetBrushOrgEx      = modGdi32.NewProc("SetBrushOrgEx")
	procCreateSolidBrush   = modGdi32.NewProc("CreateSolidBrush")
	procCreateFontW        = modGdi32.NewProc("CreateFontW")
	procSetBkMode          = modGdi32.NewProc("SetBkMode")
	procSetTextColor       = modGdi32.NewProc("SetTextColor")

	procDwmSetWindowAttribute        = modDwmapi.NewProc("DwmSetWindowAttribute")
	procDwmExtendFrameIntoClientArea = modDwmapi.NewProc("DwmExtendFrameIntoClientArea")
)

const viewerClassName = "MultiCaptureScreenShotViewerClass"

var (
	viewerClassOnce sync.Once
	viewerClassErr  error

	windowRegistryMu sync.Mutex
	windowRegistry   = make(map[uintptr]*Window)
)

// Manager owns all active floating capture viewer windows.
type Manager struct {
	appIcon        uintptr
	onCountChanged func(count int)

	mu      sync.Mutex
	nextID  int
	windows map[uintptr]*Window
}

// NewManager creates a viewer Manager.
func NewManager(appIcon uintptr, onCountChanged func(count int)) *Manager {
	return &Manager{
		appIcon:        appIcon,
		onCountChanged: onCountChanged,
		windows:        make(map[uintptr]*Window),
	}
}

// Count returns the number of currently open capture windows.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.windows)
}

// CloseAll destroys all currently open capture windows. Must be called on the UI thread.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	hwnds := make([]uintptr, 0, len(m.windows))
	for hwnd := range m.windows {
		hwnds = append(hwnds, hwnd)
	}
	m.mu.Unlock()

	for _, hwnd := range hwnds {
		procDestroyWindow.Call(hwnd)
	}
}

// Open spawns a new independent pinned capture viewer window for shot. Must be called on the UI thread.
func (m *Manager) Open(shot *capture.Shot) (*Window, error) {
	if shot == nil || shot.Width <= 0 || shot.Height <= 0 {
		return nil, errors.New("invalid screenshot")
	}
	if err := ensureViewerClass(m.appIcon); err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.nextID++
	id := m.nextID
	m.mu.Unlock()

	w := &Window{
		id:      id,
		mgr:     m,
		imgW:    shot.Width,
		imgH:    shot.Height,
		pinned:  true,
		focused: true,
		dpi:     96,
	}

	if err := w.initImageBitmap(shot); err != nil {
		return nil, err
	}

	// Determine target monitor work area for initial placement
	shotRect := win32.Rect{
		Left:   shot.OriginX,
		Top:    shot.OriginY,
		Right:  shot.OriginX + shot.Width,
		Bottom: shot.OriginY + shot.Height,
	}
	workArea, _ := win32.WorkAreaForRect(shotRect)

	// Start with system 96 DPI metrics, then refine once HWND knows its exact per-monitor DPI
	initRect := ComputeInitialRect(
		shot.OriginX, shot.OriginY, shot.Width, shot.Height,
		workArea,
		w.captionHeight(), borderPx, w.minWinWidth(), w.minImageHeight(),
	)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	clsPtr, _ := syscall.UTF16PtrFromString(viewerClassName)
	title := fmt.Sprintf("Capture #%d (%dx%d)", id, shot.Width, shot.Height)
	titlePtr, _ := syscall.UTF16PtrFromString(title)

	style := uintptr(wsPopup | wsThickFrame | wsMinimizeBox | wsSysMenu | wsClipChildren)
	exStyle := uintptr(wsExTopmost)

	hwnd, _, err := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		style,
		uintptr(int64(initRect.Left)),
		uintptr(int64(initRect.Top)),
		uintptr(initRect.Width()),
		uintptr(initRect.Height()),
		0, 0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		w.cleanupGDI()
		return nil, fmt.Errorf("CreateWindowExW(viewer) failed: %v", err)
	}
	w.hwnd = hwnd
	w.dpi = win32.GetWindowDPI(hwnd)
	w.rebuildFont()

	// Register window before showing/triggering further messages
	windowRegistryMu.Lock()
	windowRegistry[hwnd] = w
	windowRegistryMu.Unlock()

	m.mu.Lock()
	m.windows[hwnd] = w
	count := len(m.windows)
	m.mu.Unlock()

	// Recompute rect with exact monitor DPI so caption bar height matches monitor scaling
	dpiRect := ComputeInitialRect(
		shot.OriginX, shot.OriginY, shot.Width, shot.Height,
		workArea,
		w.captionHeight(), borderPx, w.minWinWidth(), w.minImageHeight(),
	)

	applyDWMChrome(hwnd)

	procSetWindowPos.Call(
		hwnd,
		hwndTopmost,
		uintptr(int64(dpiRect.Left)),
		uintptr(int64(dpiRect.Top)),
		uintptr(dpiRect.Width()),
		uintptr(dpiRect.Height()),
		swpFrameChgd,
	)
	procShowWindow.Call(hwnd, swShowNormal)
	procSetForegroundWindow.Call(hwnd)
	procUpdateWindow.Call(hwnd)

	if m.onCountChanged != nil {
		m.onCountChanged(count)
	}
	return w, nil
}

func (m *Manager) unregister(hwnd uintptr) {
	m.mu.Lock()
	_, existed := m.windows[hwnd]
	delete(m.windows, hwnd)
	count := len(m.windows)
	m.mu.Unlock()

	if existed && m.onCountChanged != nil {
		m.onCountChanged(count)
	}
}

// Window represents a single floating captured image window.
type Window struct {
	id   int
	hwnd uintptr
	mgr  *Manager

	imgW int32
	imgH int32

	imgDC, imgBmp, imgOld uintptr
	titleFont             uintptr

	dpi          int32
	pinned       bool
	focused      bool
	hoverBtn     int
	pressedBtn   int
	trackingMouse bool
}

// HWND returns the native Win32 handle.
func (w *Window) HWND() uintptr { return w.hwnd }

// IsPinned reports whether this capture window is pinned always-on-top.
func (w *Window) IsPinned() bool { return w.pinned }

// SetPinned toggles always-on-top state for this capture window.
func (w *Window) SetPinned(pinned bool) {
	w.pinned = pinned
	insertAfter := hwndNoTopmost
	if pinned {
		insertAfter = hwndTopmost
	}
	procSetWindowPos.Call(w.hwnd, insertAfter, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	procInvalidateRect.Call(w.hwnd, 0, 0)
}

func (w *Window) captionHeight() int32  { return win32.ScaleDPI(baseCaptionHeight, w.dpi) }
func (w *Window) buttonWidth() int32    { return win32.ScaleDPI(baseButtonWidth, w.dpi) }
func (w *Window) resizeMargin() int32   { return win32.ScaleDPI(baseResizeMargin, w.dpi) }
func (w *Window) minWinWidth() int32    { return win32.ScaleDPI(baseMinWinWidth, w.dpi) }
func (w *Window) minImageHeight() int32 { return win32.ScaleDPI(baseMinImageHeight, w.dpi) }

func (w *Window) initImageBitmap(shot *capture.Shot) error {
	screenDC, _, err := procGetDC.Call(0)
	if screenDC == 0 {
		return fmt.Errorf("GetDC failed: %v", err)
	}
	defer procReleaseDC.Call(0, screenDC)

	dc, _, err := procCreateCompatibleDC.Call(screenDC)
	if dc == 0 {
		return fmt.Errorf("CreateCompatibleDC failed: %v", err)
	}

	hbm, bits, err := createTopDownDIB(dc, shot.Width, shot.Height)
	if err != nil {
		procDeleteDC.Call(dc)
		return err
	}
	copy(unsafe.Slice((*byte)(bits), len(shot.Pixels)), shot.Pixels)
	old, _, _ := procSelectObject.Call(dc, hbm)

	w.imgDC = dc
	w.imgBmp = hbm
	w.imgOld = old
	return nil
}

func (w *Window) rebuildFont() {
	if w.titleFont != 0 {
		procDeleteObject.Call(w.titleFont)
		w.titleFont = 0
	}
	fontH := -win32.ScaleDPI(12, w.dpi)
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	w.titleFont, _, _ = procCreateFontW.Call(
		uintptr(int64(fontH)),
		0, 0, 0,
		fwMedium,
		0, 0, 0,
		defaultCharset,
		outDefaultPrecis,
		clipDefaultPrecis,
		clearTypeQuality,
		defaultPitch,
		uintptr(unsafe.Pointer(face)),
	)
}

func (w *Window) cleanupGDI() {
	if w.imgDC != 0 && w.imgOld != 0 {
		procSelectObject.Call(w.imgDC, w.imgOld)
	}
	if w.imgBmp != 0 {
		procDeleteObject.Call(w.imgBmp)
	}
	if w.imgDC != 0 {
		procDeleteDC.Call(w.imgDC)
	}
	if w.titleFont != 0 {
		procDeleteObject.Call(w.titleFont)
	}
	w.imgDC, w.imgBmp, w.imgOld, w.titleFont = 0, 0, 0, 0
}

func (w *Window) resetToActualSize() {
	var rc win32.Rect
	procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	workArea, _ := win32.WorkAreaForRect(rc)
	target := ComputeInitialRect(
		rc.Left+borderPx,
		rc.Top+w.captionHeight(),
		w.imgW,
		w.imgH,
		workArea,
		w.captionHeight(),
		borderPx,
		w.minWinWidth(),
		w.minImageHeight(),
	)
	procSetWindowPos.Call(
		w.hwnd,
		0,
		uintptr(int64(target.Left)),
		uintptr(int64(target.Top)),
		uintptr(target.Width()),
		uintptr(target.Height()),
		swpNoZOrder|swpNoActivate,
	)
}

func (w *Window) buttonAt(x, y, clientW int32) int {
	capH := w.captionHeight()
	if y < 0 || y >= capH {
		return btnNone
	}
	bw := w.buttonWidth()
	if x >= clientW-bw && x < clientW {
		return btnClose
	}
	if x >= clientW-bw*2 && x < clientW-bw {
		return btnPin
	}
	return btnNone
}

func (w *Window) paint(hdc uintptr) {
	var rc win32.Rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Width(), rc.Height()
	if cw <= 0 || ch <= 0 {
		return
	}

	// Double-buffer into an offscreen 32-bit DIB so resizing & hover updates never flicker.
	backDC, _, _ := procCreateCompatibleDC.Call(hdc)
	if backDC == 0 {
		return
	}
	defer procDeleteDC.Call(backDC)

	backBmp, backBits, err := createTopDownDIB(backDC, cw, ch)
	if err != nil {
		return
	}
	defer procDeleteObject.Call(backBmp)

	oldBack, _, _ := procSelectObject.Call(backDC, backBmp)
	defer procSelectObject.Call(backDC, oldBack)

	capH := w.captionHeight()
	if capH > ch {
		capH = ch
	}

	// 1. Fill full background with dark slate backdrop (visible only if letterboxed)
	bgBrush, _, _ := procCreateSolidBrush.Call(rgbColor(15, 23, 42))
	procFillRect.Call(backDC, uintptr(unsafe.Pointer(&rc)), bgBrush)
	procDeleteObject.Call(bgBrush)

	// 2. Render crisp anti-aliased caption bar pixels directly into the top rows of backBits
	backSlice := unsafe.Slice((*byte)(backBits), int(cw)*int(ch)*4)
	renderCaptionBarBGRA(backSlice[:int(cw)*int(capH)*4], captionStyle{
		width:      cw,
		height:     capH,
		btnWidth:   w.buttonWidth(),
		pinned:     w.pinned,
		focused:    w.focused,
		hoverBtn:   w.hoverBtn,
		pressedBtn: w.pressedBtn,
	})

	// 3. Draw caption title text (ID + dimensions or zoom %)
	dstRect := ComputeImageDestRect(cw, ch, w.imgW, w.imgH, capH, borderPx)
	titleText := formatCaptionTitle(w.id, w.imgW, w.imgH, dstRect.Width(), dstRect.Height())
	titlePadL := win32.ScaleDPI(10, w.dpi)
	titlePadR := w.buttonWidth()*2 + win32.ScaleDPI(6, w.dpi)
	if cw > titlePadL+titlePadR+16 {
		textRC := win32.Rect{
			Left:   titlePadL,
			Top:    1,
			Right:  cw - titlePadR,
			Bottom: capH - 1,
		}
		oldFont, _, _ := procSelectObject.Call(backDC, w.titleFont)
		procSetBkMode.Call(backDC, transparent)
		if w.focused {
			procSetTextColor.Call(backDC, rgbColor(241, 245, 249))
		} else {
			procSetTextColor.Call(backDC, rgbColor(148, 163, 184))
		}
		utf16Title, _ := syscall.UTF16FromString(titleText)
		if len(utf16Title) > 1 {
			procDrawTextW.Call(
				backDC,
				uintptr(unsafe.Pointer(&utf16Title[0])),
				uintptr(len(utf16Title)-1),
				uintptr(unsafe.Pointer(&textRC)),
				dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis|dtNoPrefix,
			)
		}
		procSelectObject.Call(backDC, oldFont)
	}

	// 4. Draw captured image (exact 1:1 BitBlt or high-quality HALFTONE StretchBlt)
	if w.imgDC != 0 && dstRect.Width() > 0 && dstRect.Height() > 0 {
		if dstRect.Width() == w.imgW && dstRect.Height() == w.imgH {
			procBitBlt.Call(
				backDC,
				uintptr(dstRect.Left), uintptr(dstRect.Top),
				uintptr(dstRect.Width()), uintptr(dstRect.Height()),
				w.imgDC,
				0, 0,
				srcCopy,
			)
		} else {
			procSetStretchBltMode.Call(backDC, halftoneMode)
			procSetBrushOrgEx.Call(backDC, 0, 0, 0)
			procStretchBlt.Call(
				backDC,
				uintptr(dstRect.Left), uintptr(dstRect.Top),
				uintptr(dstRect.Width()), uintptr(dstRect.Height()),
				w.imgDC,
				0, 0,
				uintptr(w.imgW), uintptr(w.imgH),
				srcCopy,
			)
		}
	}

	// 5. Draw 1px crisp outer border along left, right, and bottom so light images stay clearly bounded
	borderCol := rgbColor(71, 85, 105) // slate-600
	if w.pinned {
		borderCol = rgbColor(56, 189, 248) // sky-400
	}
	brBorder, _, _ := procCreateSolidBrush.Call(borderCol)
	leftR := win32.Rect{Left: 0, Top: 0, Right: borderPx, Bottom: ch}
	rightR := win32.Rect{Left: cw - borderPx, Top: 0, Right: cw, Bottom: ch}
	botR := win32.Rect{Left: 0, Top: ch - borderPx, Right: cw, Bottom: ch}
	procFillRect.Call(backDC, uintptr(unsafe.Pointer(&leftR)), brBorder)
	procFillRect.Call(backDC, uintptr(unsafe.Pointer(&rightR)), brBorder)
	procFillRect.Call(backDC, uintptr(unsafe.Pointer(&botR)), brBorder)
	procDeleteObject.Call(brBorder)

	// Ensure opaque alpha on bottom row (where DWM shadow margin sits) and top rows
	for i := 3; i < len(backSlice); i += 4 {
		backSlice[i] = 0xFF
	}

	// 6. Blit composited backbuffer to screen DC
	procBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), backDC, 0, 0, srcCopy)
}

func formatCaptionTitle(id int, imgW, imgH, curW, curH int32) string {
	if curW <= 0 || imgW <= 0 || (curW == imgW && curH == imgH) {
		return fmt.Sprintf("Capture #%d · %d×%d", id, imgW, imgH)
	}
	pct := int(math.Round(float64(curW) * 100.0 / float64(imgW)))
	if pct < 1 {
		pct = 1
	}
	return fmt.Sprintf("Capture #%d · %d%%", id, pct)
}

// ComputeInitialRect places a newly captured window directly over its captured region
// (shifted up by captionHeight so the image aligns cleanly) and clamps it inside workArea.
func ComputeInitialRect(originX, originY, imgW, imgH int32, workArea win32.Rect, capH, border, minWinW, minImgH int32) win32.Rect {
	dispW := imgW
	dispH := imgH

	// If capture exceeds work area, scale down proportionally so the whole capture + caption fits cleanly
	if workArea.Width() > 0 && workArea.Height() > 0 {
		maxImgW := workArea.Width() - 2*border - 16
		maxImgH := workArea.Height() - capH - border - 16
		if maxImgW > minWinW && maxImgH > minImgH && (dispW > maxImgW || dispH > maxImgH) {
			scaleW := float64(maxImgW) / float64(dispW)
			scaleH := float64(maxImgH) / float64(dispH)
			scale := math.Min(scaleW, scaleH)
			dispW = int32(math.Round(float64(dispW) * scale))
			dispH = int32(math.Round(float64(dispH) * scale))
		}
	}

	winW := dispW + 2*border
	if winW < minWinW {
		winW = minWinW
	}
	winH := capH + dispH + border
	if dispH < minImgH {
		winH = capH + minImgH + border
	}

	x := originX - border
	y := originY - capH

	if workArea.Width() > 0 && workArea.Height() > 0 {
		if x+winW > workArea.Right {
			x = workArea.Right - winW
		}
		if y+winH > workArea.Bottom {
			y = workArea.Bottom - winH
		}
		if x < workArea.Left {
			x = workArea.Left
		}
		if y < workArea.Top {
			y = workArea.Top
		}
	}

	return win32.Rect{Left: x, Top: y, Right: x + winW, Bottom: y + winH}
}

// ComputeImageDestRect calculates the aspect-fit centered destination rectangle for the image
// inside the viewer's client area below the caption bar.
func ComputeImageDestRect(clientW, clientH, imgW, imgH, capH, border int32) win32.Rect {
	availW := clientW - 2*border
	availH := clientH - capH - border
	if availW <= 0 || availH <= 0 || imgW <= 0 || imgH <= 0 {
		return win32.Rect{}
	}

	// Preserve exact aspect ratio without ever distorting pixels
	aspect := float64(imgW) / float64(imgH)
	fitW := availW
	fitH := int32(math.Round(float64(fitW) / aspect))
	if fitH > availH {
		fitH = availH
		fitW = int32(math.Round(float64(fitH) * aspect))
	}
	if fitW < 1 {
		fitW = 1
	}
	if fitH < 1 {
		fitH = 1
	}
	// Avoid 1px rounding jitter when already very close to full fit
	if abs32(fitW-availW) <= 1 && abs32(fitH-availH) <= 1 {
		fitW = availW
		fitH = availH
	}

	left := border + (availW-fitW)/2
	top := capH + (availH-fitH)/2
	return win32.Rect{
		Left:   left,
		Top:    top,
		Right:  left + fitW,
		Bottom: top + fitH,
	}
}

// AdjustSizingRect enforces aspect-ratio-preserving resizing on WM_SIZING while keeping
// the opposite edge/corner anchored and respecting minimum window dimensions.
func AdjustSizingRect(r win32.Rect, edge uint32, imgW, imgH, capH, border, minWinW, minImgH int32) win32.Rect {
	if imgW <= 0 || imgH <= 0 {
		return r
	}
	aspect := float64(imgW) / float64(imgH)

	minImgW := minWinW - 2*border
	if minImgW < 16 {
		minImgW = 16
	}
	minTotalH := capH + minImgH + border

	curImgW := r.Width() - 2*border
	curImgH := r.Height() - capH - border

	var newW, newH int32

	switch edge {
	case wmszLeft, wmszRight:
		if curImgW < minImgW {
			curImgW = minImgW
		}
		targetImgH := int32(math.Round(float64(curImgW) / aspect))
		if targetImgH < minImgH {
			targetImgH = minImgH
			curImgW = int32(math.Round(float64(targetImgH) * aspect))
			if curImgW < minImgW {
				curImgW = minImgW
			}
		}
		newW = curImgW + 2*border
		newH = capH + targetImgH + border

	case wmszTop, wmszBottom:
		if curImgH < minImgH {
			curImgH = minImgH
		}
		targetImgW := int32(math.Round(float64(curImgH) * aspect))
		if targetImgW < minImgW {
			targetImgW = minImgW
		}
		newW = targetImgW + 2*border
		newH = capH + curImgH + border

	default:
		// Corner drags: drive by width, clamp both axes to minimums
		if curImgW < minImgW {
			curImgW = minImgW
		}
		targetImgH := int32(math.Round(float64(curImgW) / aspect))
		if targetImgH < minImgH {
			targetImgH = minImgH
			curImgW = int32(math.Round(float64(targetImgH) * aspect))
			if curImgW < minImgW {
				curImgW = minImgW
			}
		}
		newW = curImgW + 2*border
		newH = capH + targetImgH + border
	}

	if newW < minWinW {
		newW = minWinW
	}
	if newH < minTotalH {
		newH = minTotalH
	}

	// Anchor opposite edge/corner depending on drag direction
	switch edge {
	case wmszLeft:
		r.Left = r.Right - newW
		r.Bottom = r.Top + newH
	case wmszRight:
		r.Right = r.Left + newW
		r.Bottom = r.Top + newH
	case wmszTop:
		r.Top = r.Bottom - newH
		r.Right = r.Left + newW
	case wmszBottom:
		r.Bottom = r.Top + newH
		r.Right = r.Left + newW
	case wmszTopLeft:
		r.Left = r.Right - newW
		r.Top = r.Bottom - newH
	case wmszTopRight:
		r.Right = r.Left + newW
		r.Top = r.Bottom - newH
	case wmszBottomLeft:
		r.Left = r.Right - newW
		r.Bottom = r.Top + newH
	case wmszBottomRight:
		r.Right = r.Left + newW
		r.Bottom = r.Top + newH
	}
	return r
}

// HitTest classifies a window-local coordinate for resizing, caption dragging, or client buttons.
func HitTest(x, y, w, h, capH, btnW, resizeMargin, cornerPriority int32) uintptr {
	inButtons := y >= cornerPriority && y < capH && x >= w-btnW*2 && x < w-cornerPriority

	onLeft := x < resizeMargin
	onRight := x >= w-resizeMargin
	onTop := y < resizeMargin
	onBottom := y >= h-resizeMargin

	if !inButtons {
		if onTop && onLeft {
			return htTopLeft
		}
		if onTop && onRight {
			return htTopRight
		}
		if onBottom && onLeft {
			return htBottomLeft
		}
		if onBottom && onRight {
			return htBottomRight
		}
		if onLeft {
			return htLeft
		}
		if onRight {
			return htRight
		}
		if onTop {
			return htTop
		}
		if onBottom {
			return htBottom
		}
	}

	if y < capH {
		if x >= w-btnW*2 {
			return htClient
		}
		return htCaption
	}
	return htClient
}

func ensureViewerClass(appIcon uintptr) error {
	viewerClassOnce.Do(func() {
		hInstance, _, _ := procGetModuleHandleW.Call(0)
		clsPtr, _ := syscall.UTF16PtrFromString(viewerClassName)
		arrow, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			style:         csHRedraw | csVRedraw | csDblClks,
			lpfnWndProc:   syscall.NewCallback(viewerWndProc),
			hInstance:     hInstance,
			hIcon:         appIcon,
			hIconSm:       appIcon,
			hCursor:       arrow,
			lpszClassName: clsPtr,
		}
		atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			viewerClassErr = fmt.Errorf("RegisterClassExW(viewer) failed: %v", err)
		}
	})
	return viewerClassErr
}

func applyDWMChrome(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() == nil {
		pref := uint32(dwmwcpRoundSmall)
		procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&pref)), 4)
	}
	if procDwmExtendFrameIntoClientArea.Find() == nil {
		margins := dwmMargins{cyBottomHeight: 1}
		procDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
	}
}

func viewerWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	windowRegistryMu.Lock()
	w := windowRegistry[hwnd]
	windowRegistryMu.Unlock()

	if w != nil {
		switch msg {
		case wmNcCalcSize:
			if wParam != 0 {
				return 0
			}

		case wmNcActivate:
			return 1

		case wmActivate:
			w.focused = (wParam & 0xFFFF) != 0
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0

		case wmEraseBkgnd:
			return 1

		case wmGetMinMax:
			if lParam != 0 {
				mmi := (*minMaxInfo)(cPtr(lParam))
				mmi.ptMinTrackSize.x = w.minWinWidth()
				mmi.ptMinTrackSize.y = w.captionHeight() + w.minImageHeight() + borderPx
				return 0
			}

		case wmSizing:
			if lParam != 0 {
				rectPtr := (*win32.Rect)(cPtr(lParam))
				*rectPtr = AdjustSizingRect(
					*rectPtr,
					uint32(wParam),
					w.imgW, w.imgH,
					w.captionHeight(), borderPx,
					w.minWinWidth(), w.minImageHeight(),
				)
				return 1
			}

		case wmSize:
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0

		case wmDpiChanged:
			newDPI := int32(wParam & 0xFFFF)
			if newDPI > 0 {
				w.dpi = newDPI
				w.rebuildFont()
			}
			if lParam != 0 {
				suggested := (*win32.Rect)(cPtr(lParam))
				procSetWindowPos.Call(
					hwnd, 0,
					uintptr(int64(suggested.Left)),
					uintptr(int64(suggested.Top)),
					uintptr(suggested.Width()),
					uintptr(suggested.Height()),
					swpNoZOrder|swpNoActivate,
				)
			}
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0

		case wmNcHitTest:
			sx, sy := unpackPoint(lParam)
			pt := point{x: sx, y: sy}
			procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
			var rc win32.Rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			return HitTest(
				pt.x, pt.y,
				rc.Width(), rc.Height(),
				w.captionHeight(),
				w.buttonWidth(),
				w.resizeMargin(),
				win32.ScaleDPI(baseCornerPriority, w.dpi),
			)

		case wmNcLBtnDblClk:
			if wParam == htCaption {
				w.resetToActualSize()
				return 0
			}

		case wmMouseMove:
			x, y := unpackPoint(lParam)
			var rc win32.Rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			btn := w.buttonAt(x, y, rc.Width())
			if btn != w.hoverBtn {
				w.hoverBtn = btn
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			if !w.trackingMouse {
				tme := trackMouseEventStruct{
					cbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
					dwFlags:   tmeLeave,
					hwndTrack: hwnd,
				}
				procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
				w.trackingMouse = true
			}
			return 0

		case wmMouseLeave:
			w.trackingMouse = false
			if w.hoverBtn != btnNone {
				w.hoverBtn = btnNone
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0

		case wmLButtonDown:
			x, y := unpackPoint(lParam)
			var rc win32.Rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			btn := w.buttonAt(x, y, rc.Width())
			if btn != btnNone {
				w.pressedBtn = btn
				procSetCapture.Call(hwnd)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}

		case wmLButtonUp:
			if w.pressedBtn != btnNone {
				pressed := w.pressedBtn
				w.pressedBtn = btnNone
				procReleaseCapture.Call()

				x, y := unpackPoint(lParam)
				var rc win32.Rect
				procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
				btn := w.buttonAt(x, y, rc.Width())
				procInvalidateRect.Call(hwnd, 0, 0)

				if btn == pressed {
					switch pressed {
					case btnPin:
						w.SetPinned(!w.pinned)
					case btnClose:
						procDestroyWindow.Call(hwnd)
					}
				}
				return 0
			}

		case wmCaptureChgd:
			if w.pressedBtn != btnNone {
				w.pressedBtn = btnNone
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0

		case wmPaint:
			var ps paintStruct
			hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				w.paint(hdc)
				procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			}
			return 0

		case wmClose:
			procDestroyWindow.Call(hwnd)
			return 0

		case wmDestroy:
			windowRegistryMu.Lock()
			delete(windowRegistry, hwnd)
			windowRegistryMu.Unlock()
			w.cleanupGDI()
			if w.mgr != nil {
				w.mgr.unregister(hwnd)
			}
			return 0
		}
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func createTopDownDIB(hdc uintptr, w, h int32) (uintptr, unsafe.Pointer, error) {
	bmi := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       w,
		biHeight:      -h,
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
	}
	var bits unsafe.Pointer
	hbm, _, err := procCreateDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbm == 0 || bits == nil {
		return 0, nil, fmt.Errorf("CreateDIBSection(%dx%d) failed: %v", w, h, err)
	}
	return hbm, bits, nil
}

func unpackPoint(lParam uintptr) (int32, int32) {
	x := int32(int16(lParam & 0xFFFF))
	y := int32(int16((lParam >> 16) & 0xFFFF))
	return x, y
}

func rgbColor(r, g, b uint8) uintptr {
	return uintptr(r) | (uintptr(g) << 8) | (uintptr(b) << 16)
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// cPtr converts a Windows-owned C struct address passed via WndProc lParam into an unsafe.Pointer.
func cPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
