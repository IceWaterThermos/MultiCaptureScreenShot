//go:build windows

package config

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyQueryValue   = 0x0001
	keySetValue     = 0x0002
	regSZ           = 1
	runKeyPath      = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName    = "MultiCaptureScreenShot"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
)

// IsAutoStartEnabled reports whether MultiCaptureScreenShot is registered in HKCU Run.
func IsAutoStartEnabled() bool {
	var hKey uintptr
	subKey, err := syscall.UTF16PtrFromString(runKeyPath)
	if err != nil {
		return false
	}
	ret, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKey)),
		0,
		keyQueryValue,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if ret != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)

	valName, err := syscall.UTF16PtrFromString(runValueName)
	if err != nil {
		return false
	}
	var dataType uint32
	var dataLen uint32
	ret, _, _ = procRegQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		uintptr(unsafe.Pointer(&dataType)),
		0,
		uintptr(unsafe.Pointer(&dataLen)),
	)
	return ret == 0 && dataLen > 0
}

// SetAutoStart enables or disables launching MultiCaptureScreenShot on Windows sign-in.
func SetAutoStart(enable bool) error {
	var hKey uintptr
	subKey, err := syscall.UTF16PtrFromString(runKeyPath)
	if err != nil {
		return err
	}
	ret, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKey)),
		0,
		keySetValue,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if ret != 0 {
		return fmt.Errorf("RegOpenKeyExW failed: code %d", ret)
	}
	defer procRegCloseKey.Call(hKey)

	valName, err := syscall.UTF16PtrFromString(runValueName)
	if err != nil {
		return err
	}

	if !enable {
		ret, _, _ = procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		if ret != 0 && ret != 2 {
			return fmt.Errorf("RegDeleteValueW failed: code %d", ret)
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	quoted := fmt.Sprintf(`"%s"`, exePath)
	utf16Val, err := syscall.UTF16FromString(quoted)
	if err != nil {
		return err
	}
	byteLen := uint32(len(utf16Val) * 2)
	ret, _, _ = procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&utf16Val[0])),
		uintptr(byteLen),
	)
	if ret != 0 {
		return fmt.Errorf("RegSetValueExW failed: code %d", ret)
	}
	return nil
}
