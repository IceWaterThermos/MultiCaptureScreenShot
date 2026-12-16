//go:build windows

package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/capture"
	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/config"
	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/tray"
	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/viewer"
	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/win32"
)

const singleInstanceMutex = `Local\MultiCaptureScreenShot_SingleInstance_v1`

type appController struct {
	trayApp   *tray.App
	viewerMgr *viewer.Manager

	mu               sync.Mutex
	hotkeyRegistered bool
}

func (c *appController) startCapture() {
	if capture.IsActive() {
		return
	}
	err := capture.Start(
		func(shot *capture.Shot) {
			if c.viewerMgr == nil {
				return
			}
			w, err := c.viewerMgr.Open(shot)
			if err != nil {
				log.Printf("[capture] failed to open viewer window: %v", err)
				c.trayApp.ShowNotification("Capture Failed", err.Error(), true)
				return
			}
			log.Printf("[capture] opened window hwnd=0x%x size=%dx%d origin=(%d,%d)",
				w.HWND(), shot.Width, shot.Height, shot.OriginX, shot.OriginY)
		},
		func() {
			log.Printf("[capture] cancelled")
		},
	)
	if err != nil {
		log.Printf("[capture] failed to start overlay: %v", err)
		c.trayApp.ShowNotification("Capture Error", err.Error(), true)
	}
}

func (c *appController) onViewerCountChanged(count int) {
	if c.trayApp == nil {
		return
	}
	var tip string
	switch count {
	case 0:
		tip = "MultiCaptureScreenShot (Win + Shift + A)"
	case 1:
		tip = "MultiCaptureScreenShot — 1 capture open (Win + Shift + A)"
	default:
		tip = fmt.Sprintf("MultiCaptureScreenShot — %d captures open (Win + Shift + A)", count)
	}
	c.trayApp.SetTooltip(tip)
}

func (c *appController) getMenuState() tray.MenuState {
	c.mu.Lock()
	hk := c.hotkeyRegistered
	c.mu.Unlock()

	count := 0
	if c.viewerMgr != nil {
		count = c.viewerMgr.Count()
	}
	return tray.MenuState{
		OpenCount:        count,
		HotkeyRegistered: hk,
		AutoStart:        config.IsAutoStartEnabled(),
	}
}

func (c *appController) onMenuCommand(cmdID int) {
	switch cmdID {
	case tray.CmdCapture:
		// Wait briefly so the tray popup menu fully disappears before freezing the screen.
		time.AfterFunc(150*time.Millisecond, func() {
			c.trayApp.Invoke(c.startCapture)
		})

	case tray.CmdCloseAll:
		if c.viewerMgr != nil {
			c.viewerMgr.CloseAll()
		}

	case tray.CmdAutoStart:
		next := !config.IsAutoStartEnabled()
		if err := config.SetAutoStart(next); err != nil {
			log.Printf("[ui] SetAutoStart(%v) failed: %v", next, err)
			c.trayApp.ShowNotification("Startup Setting Failed", err.Error(), true)
		}

	case tray.CmdExit:
		capture.CancelActive()
		if c.viewerMgr != nil {
			c.viewerMgr.CloseAll()
		}
		c.trayApp.Quit()
	}
}

func logDir() string {
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		dir := filepath.Join(base, "MultiCaptureScreenShot")
		if err := os.MkdirAll(dir, 0o755); err == nil {
			return dir
		}
	}
	return os.TempDir()
}

func setupLogging(console bool) func() {
	logPath := filepath.Join(logDir(), "multicapturescreenshot.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() > 2*1024*1024 {
		_ = os.Remove(logPath)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return func() {}
	}
	if console {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	} else {
		log.SetOutput(f)
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return func() { _ = f.Close() }
}

func main() {
	consoleLog := flag.Bool("console", false, "Mirror logs to stderr")
	flag.Parse()

	// Enable Per-Monitor V2 DPI awareness before creating any Win32 window.
	win32.EnablePerMonitorDPIAwareness()

	closeLog := setupLogging(*consoleLog)
	defer closeLog()

	mutexHandle, err := tray.AcquireSingleInstance(singleInstanceMutex)
	if err != nil {
		log.Printf("MultiCaptureScreenShot is already running: %v", err)
		return
	}
	defer tray.ReleaseHandle(mutexHandle)

	ctrl := &appController{}

	ctrl.trayApp = tray.New(tray.Callbacks{
		OnReady: func(hwnd uintptr, appIcon uintptr, hotkeyErr error) {
			ctrl.viewerMgr = viewer.NewManager(appIcon, ctrl.onViewerCountChanged)
			ctrl.mu.Lock()
			ctrl.hotkeyRegistered = (hotkeyErr == nil)
			ctrl.mu.Unlock()

			if hotkeyErr != nil {
				log.Printf("[hotkey] %v", hotkeyErr)
				ctrl.trayApp.ShowNotification(
					"Hotkey Unavailable",
					"Win + Shift + A is already used by another app. You can still capture from the tray menu.",
					true,
				)
			} else {
				log.Printf("MultiCaptureScreenShot started: hotkey Win+Shift+A registered")
			}
		},
		OnHotkey:      ctrl.startCapture,
		GetMenuState:  ctrl.getMenuState,
		OnMenuCommand: ctrl.onMenuCommand,
		OnExit: func() {
			log.Printf("MultiCaptureScreenShot shutting down")
		},
	})

	if err := ctrl.trayApp.Run(); err != nil {
		log.Fatalf("tray run failed: %v", err)
	}
}
