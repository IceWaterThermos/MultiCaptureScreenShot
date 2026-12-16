//go:build windows

package tray

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	whKeyboardLL = 13

	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105

	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
	vkLWin     = 0x5B
	vkRWin     = 0x5C

	llkhfInjected = 0x00000010
)

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

var (
	procSetWindowsHookExW   = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = modUser32.NewProc("CallNextHookEx")
	procGetAsyncKeyState    = modUser32.NewProc("GetAsyncKeyState")
)

var (
	llHookHandle uintptr
	llHookTarget uintptr
	llHookLatch  bool
)

// installKeyboardLLHook installs a lightweight low-level keyboard hook on the current
// UI message-loop thread to capture Win + Shift + A even when Windows Shell reserves it.
func installKeyboardLLHook(targetHwnd uintptr) (uintptr, error) {
	llHookTarget = targetHwnd
	llHookLatch = false

	hMod, _, _ := procGetModuleHandleW.Call(0)
	h, _, err := procSetWindowsHookExW.Call(
		whKeyboardLL,
		syscall.NewCallback(keyboardLLProc),
		hMod,
		0,
	)
	if h == 0 {
		llHookTarget = 0
		return 0, fmt.Errorf("SetWindowsHookExW(WH_KEYBOARD_LL) failed: %v", err)
	}
	llHookHandle = h
	return h, nil
}

func uninstallKeyboardLLHook(h uintptr) {
	if h != 0 {
		procUnhookWindowsHookEx.Call(h)
	}
	llHookHandle = 0
	llHookTarget = 0
	llHookLatch = false
}

func isKeyDown(vk uintptr) bool {
	state, _, _ := procGetAsyncKeyState.Call(vk)
	return int16(state) < 0
}

func keyboardLLProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && lParam != 0 {
		info := (*kbdLLHookStruct)(cPtr(lParam))
		if info.vkCode == vkKeyA && (info.flags&llkhfInjected) == 0 {
			switch wParam {
			case wmKeyDown, wmSysKeyDown:
				winDown := isKeyDown(vkLWin) || isKeyDown(vkRWin)
				shiftDown := isKeyDown(vkLShift) || isKeyDown(vkRShift)
				ctrlDown := isKeyDown(vkLControl) || isKeyDown(vkRControl)
				altDown := isKeyDown(vkLMenu) || isKeyDown(vkRMenu)

				if winDown && shiftDown && !ctrlDown && !altDown {
					if !llHookLatch {
						llHookLatch = true
						if llHookTarget != 0 {
							procPostMessageW.Call(llHookTarget, wmAppHotkey, 0, 0)
						}
					}
					// Consume the 'A' keydown so Windows Shell does not act on Win+Shift+A
					return 1
				}

			case wmKeyUp, wmSysKeyUp:
				if llHookLatch {
					llHookLatch = false
					return 1
				}
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(llHookHandle, uintptr(nCode), wParam, lParam)
	return ret
}

func cPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
