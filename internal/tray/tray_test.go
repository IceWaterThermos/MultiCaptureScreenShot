//go:build windows

package tray

import (
	"runtime"
	"testing"
)

func TestCreateAppIcon(t *testing.T) {
	icon := CreateAppIcon()
	if icon == 0 {
		t.Fatal("CreateAppIcon returned 0")
	}
	procDestroyIcon.Call(icon)
}

func TestWinShiftAHotkeyRegistrationOrHookFallback(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const testID = 777
	ok, _, _ := procRegisterHotKey.Call(0, testID, modWin|modShift|modNoRepeat, vkKeyA)
	if ok != 0 {
		procUnregisterHotKey.Call(0, testID)
		return
	}

	hookH, err := installKeyboardLLHook(0)
	if err != nil {
		t.Fatalf("both RegisterHotKey and WH_KEYBOARD_LL fallback failed: %v", err)
	}
	uninstallKeyboardLLHook(hookH)
}
