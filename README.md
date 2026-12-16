<div align="center">
  <img src="assets/banner.svg" alt="MultiCaptureScreenShot Banner" width="100%" />

  <br /><br />

  <p>
    <a href="https://github.com/IceWaterThermos/MultiCaptureScreenShot/actions/workflows/ci.yml">
      <img src="https://github.com/IceWaterThermos/MultiCaptureScreenShot/actions/workflows/ci.yml/badge.svg" alt="CI Status" />
    </a>
    <a href="https://github.com/IceWaterThermos/MultiCaptureScreenShot/releases">
      <img src="https://img.shields.io/github/v/release/IceWaterThermos/MultiCaptureScreenShot?include_prereleases&style=flat&color=38BDF8" alt="Latest Release" />
    </a>
    <img src="https://img.shields.io/badge/platform-Windows%2010%20%2F%2011-0078D6?logo=windows&logoColor=white" alt="Windows 10/11" />
    <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" />
    <img src="https://img.shields.io/badge/dependencies-zero-22C55E" alt="Zero Dependencies" />
    <a href="LICENSE">
      <img src="https://img.shields.io/badge/license-Apache%202.0-blue" alt="Apache 2.0 License" />
    </a>
  </p>

  <p>
    <strong>Press <code>Win + Shift + A</code>. Drag. Pin. Compare.</strong><br />
    A lightweight, single-executable Windows tray utility that lets you capture multiple screen regions into independent floating windows with an <strong>always-on-top pin toggle</strong> and <strong>aspect-ratio-preserving resize</strong> — without ever saving a single file.
  </p>

  <p>
    <a href="#why-multicapturescreenshot">Why?</a> •
    <a href="#quick-start">Quick Start</a> •
    <a href="#features">Features</a> •
    <a href="#controls">Controls</a> •
    <a href="#architecture">Architecture</a> •
    <a href="#building-from-source">Build</a>
  </p>
</div>

---

## Why MultiCaptureScreenShot?

Windows' built-in `Win + Shift + S` is great for taking a single screenshot to save or paste — but when you just want to **compare two charts, reference an API table, or check UI diffs side-by-side**, you have to save each capture (or open Snipping Tool repeatedly) before taking the next one.

| Workflow | Windows `Win + Shift + S` | **MultiCaptureScreenShot (`Win + Shift + A`)** |
| :--- | :--- | :--- |
| **Take multiple temporary references** | Overwrites clipboard or forces saving/opening editor | Spawns an independent floating window per capture immediately |
| **Keep reference above active app** | Manual window management | Starts **pinned Always-on-Top** with one-click pin/unpin in the caption bar |
| **Resize cleanly to compare** | Heavy editor chrome | Minimal slim caption bar + smooth **aspect-ratio-locked resize** |
| **Footprint** | UWP/WinUI app + background services | Single **~2.1 MB** native `.exe`, zero external dependencies, 0% idle CPU |

---

## Features

| Capability | Details |
| :--- | :--- |
| **Instant Region Capture (`Win + Shift + A`)** | Freezes all connected monitors into a crisp Snipping-Tool-style dimmed overlay with crosshair cursor, bright selection cutout, and auto-sized `W × H` badge. |
| **Multi-Monitor & High-DPI Native** | Per-Monitor V2 DPI awareness captures exact physical pixels across mixed-scaling monitors (including negative virtual coordinates) with zero blur or offset. |
| **Reliable Global Hotkey** | Uses `RegisterHotKey` first and automatically falls back to a zero-overhead `WH_KEYBOARD_LL` hook when Windows Shell already reserves `Win + Shift + A`. |
| **Independent Floating Viewers** | Open as many simultaneous captures (`Capture #1`, `Capture #2`, …) as you need without saving files to disk. |
| **Minimal Custom Caption Bar** | Sleek dark title bar with capture ID & dimensions (or live zoom `%`), an anti-aliased **Pushpin** toggle button, and a **Close (`×`)** button. |
| **Aspect-Ratio-Locked Resize** | Drag any of the 4 edges or 4 corners to resize smoothly with `HALFTONE` scaling and zero image distortion. Double-click the caption bar to snap back to 100% original size. |
| **Native Windows Tray App** | Pure Go + direct Win32 syscalls (`user32.dll`, `gdi32.dll`, `dwmapi.dll`, `shell32.dll`, `advapi32.dll`). Single-instance lock and optional **Launch on Windows Startup** toggle. |

---

## Quick Start

1. **Download or build `MultiCaptureScreenShot.exe`** (see [Releases](https://github.com/IceWaterThermos/MultiCaptureScreenShot/releases) or [Building from Source](#building-from-source)).
2. **Double-click `MultiCaptureScreenShot.exe`** — no installer required. A small blue viewfinder icon appears in your Windows system tray.
3. **Press `Win + Shift + A`** anywhere to enter capture mode.
4. **Drag to select a region** (press `Esc` or right-click to cancel).
5. **Your capture opens right over the selected region**, pinned on top and ready to move or resize.
6. **Press `Win + Shift + A` again** anytime to open more captures side-by-side!

> **Tip:** Click the system tray icon and check **Launch on Windows Startup** so `Win + Shift + A` is always ready after sign-in.

---

## Controls

### During Region Selection (`Win + Shift + A`)
| Action | Effect |
| :--- | :--- |
| **Left-click & drag** | Select region and spawn a floating capture window |
| **`Esc` or Right-click** | Cancel capture |

### On Any Floating Capture Window
| Action | Effect |
| :--- | :--- |
| **Drag caption bar** | Move the capture window |
| **Click Pushpin button** | Toggle **Always-on-Top** (blue highlight = pinned, gray = normal stacking) |
| **Drag any edge or corner** | Resize smoothly while preserving exact image aspect ratio |
| **Double-click caption bar** | Reset window to **100% original 1:1 pixel size** |
| **Click `×` or `Alt + F4`** | Close this capture window |

### System Tray Menu
- **Capture Region (`Win + Shift + A`)** — Start a new capture directly from the tray.
- **Close All Captures** — Dismiss all open floating capture windows in one click.
- **Launch on Windows Startup** — Register/unregister in `HKCU\...\Run`.
- **Quit** — Close all captures, release the global hotkey, and exit cleanly.

---

## Architecture

```mermaid
flowchart LR
    HK["Win + Shift + A<br/>(RegisterHotKey / WH_KEYBOARD_LL)"] --> SNAP["Virtual Screen Snapshot<br/>(Per-Monitor V2 DPI BitBlt)"]
    SNAP --> OV["Flicker-Free Dimmed Overlay<br/>(Crosshair + Bright Cutout)"]
    OV -->|Crop Region| MGR["Viewer Manager<br/>(Single Win32 UI Thread)"]
    MGR --> W1["Capture #1<br/>Pinned · Resizable"]
    MGR --> W2["Capture #2<br/>Pinned · Resizable"]
    MGR --> WN["Capture #N<br/>Independent Window"]
```

### Engineering Highlights
- **Zero External Dependencies**: 100% Go standard library + direct Win32 DLL bindings — fast builds, auditable code, no Electron, no WebView2, no CGO.
- **Zero-Flicker Double Buffering**: Both the fullscreen selection overlay and every floating capture window composite into 32-bit top-down DIB backbuffers before blitting to the screen DC.
- **Crisp Vector UI at Any DPI**: Caption bar pushpin and close icons are supersampled (4×4 AA) directly into the DIB buffer, paired with ClearType `Segoe UI` labels and native Windows 11 DWM rounded corners & drop shadow.
- **Clean Resource Lifecycle**: Every GDI `HDC`, `HBITMAP`, `HFONT`, `HPEN`, `HBRUSH`, and `HICON` is deterministically destroyed on window close.

---

## Building from Source

Requires **Go 1.26+** on Windows (no CGO or C compiler required).

```powershell
# Clone the repository
git clone https://github.com/IceWaterThermos/MultiCaptureScreenShot.git
cd MultiCaptureScreenShot

# Run static analysis and tests
go vet ./...
go test -count=1 -v ./...

# Build standalone Windows GUI executable (no console window)
go build -ldflags "-H=windowsgui -s -w" -o MultiCaptureScreenShot.exe .
```

### Command-Line Flags

```powershell
# Mirror diagnostic logs to stderr in addition to the log file
.\MultiCaptureScreenShot.exe --console
```

Diagnostic logs are stored at `%LOCALAPPDATA%\MultiCaptureScreenShot\multicapturescreenshot.log`.

---

## Project Structure

```text
MultiCaptureScreenShot/
├── main.go                          # App lifecycle, single-instance lock, controller wiring
├── assets/
│   └── banner.svg                   # Repository hero banner
├── .github/
│   ├── workflows/
│   │   ├── ci.yml                   # Automated Windows vet, test, and build workflow
│   │   └── release.yml              # Tag-triggered Windows release + SHA256SUMS publisher
│   ├── ISSUE_TEMPLATE/              # Bug report & feature request templates
│   └── PULL_REQUEST_TEMPLATE.md     # PR checklist
└── internal/
    ├── capture/
    │   ├── screen_windows.go        # Multi-monitor virtual screen capture (BitBlt + DIB) & cropping
    │   ├── overlay_windows.go       # Flicker-free dimmed fullscreen drag-selection overlay
    │   └── capture_test.go          # Unit tests for cropping, dimming, and GDI DIB blitting
    ├── viewer/
    │   ├── viewer_windows.go        # Floating capture window, pin toggle, aspect-ratio resize, DWM chrome
    │   ├── draw_windows.go          # Anti-aliased custom caption bar & vector Pin / Close icons
    │   └── viewer_test.go           # Unit & lifecycle tests for resizing, hit-testing, and multi-window state
    ├── tray/
    │   ├── tray_windows.go          # Hidden Win32 message loop, tray icon & popup menu
    │   ├── hotkey_windows.go        # Lightweight WH_KEYBOARD_LL fallback for Win+Shift+A
    │   ├── icon_windows.go          # Procedural 32x32 app/tray icon (GDI DIB -> HICON)
    │   └── tray_test.go             # Icon and hotkey registration/fallback tests
    ├── config/
    │   └── autostart_windows.go     # HKCU Run registry integration for Windows startup
    └── win32/
        └── dpi_windows.go           # Per-Monitor V2 DPI awareness & monitor work-area helpers
```

---

## Troubleshooting

- **`Win + Shift + A` doesn't trigger inside an elevated (Administrator) window**
  - Windows UIPI prevents standard-privilege processes from receiving keyboard hook events while an Administrator window has focus. Click the tray icon → **Capture Region**, or run `MultiCaptureScreenShot.exe` with matching privileges if needed.
- **Where are logs located?**
  - Check `%LOCALAPPDATA%\MultiCaptureScreenShot\multicapturescreenshot.log`.

---

## Contributing

Contributions, bug reports, and feature ideas are welcome! Please see [CONTRIBUTING.md](CONTRIBUTING.md) to get started.

## License

Licensed under the [Apache License 2.0](LICENSE).
