//go:build windows

package win32

import (
	"syscall"
	"unsafe"
)

const (
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE = (DPI_AWARENESS_CONTEXT)-3
	dpiAwarenessContextPerMonitorAware = ^uintptr(2)

	monitorDefaultToNearest = 0x00000002
)

// Rect mirrors Win32 RECT.
type Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// Width returns Right - Left.
func (r Rect) Width() int32 { return r.Right - r.Left }

// Height returns Bottom - Top.
func (r Rect) Height() int32 { return r.Bottom - r.Top }

type monitorInfo struct {
	cbSize    uint32
	rcMonitor Rect
	rcWork    Rect
	dwFlags   uint32
}

var (
	modUser32 = syscall.NewLazyDLL("user32.dll")

	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = modUser32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procMonitorFromRect               = modUser32.NewProc("MonitorFromRect")
	procGetMonitorInfoW               = modUser32.NewProc("GetMonitorInfoW")
)

// EnablePerMonitorDPIAwareness enables Per-Monitor V2 DPI awareness so virtual screen
// coordinates and window sizing are exact physical pixels on multi-monitor / scaled setups.
func EnablePerMonitorDPIAwareness() {
	if err := procSetProcessDpiAwarenessContext.Find(); err == nil {
		if r, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2); r != 0 {
			return
		}
		if r, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAware); r != 0 {
			return
		}
	}
	if err := procSetProcessDPIAware.Find(); err == nil {
		procSetProcessDPIAware.Call()
	}
}

// GetWindowDPI returns the DPI of the given window (defaults to 96 if unavailable).
func GetWindowDPI(hwnd uintptr) int32 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi > 0 {
			return int32(dpi)
		}
	}
	return 96
}

// ScaleDPI scales a 96-DPI pixel value to the target DPI.
func ScaleDPI(px, dpi int32) int32 {
	if dpi <= 0 {
		dpi = 96
	}
	return (px*dpi + 48) / 96
}

// WorkAreaForRect returns the work area (excluding taskbar) of the monitor nearest to r.
func WorkAreaForRect(r Rect) (Rect, bool) {
	hMon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNearest)
	if hMon == 0 {
		return Rect{}, false
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	if ok == 0 {
		return Rect{}, false
	}
	return mi.rcWork, true
}
