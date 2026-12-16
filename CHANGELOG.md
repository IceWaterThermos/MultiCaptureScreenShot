# Changelog

All notable changes to **MultiCaptureScreenShot** will be documented in this file.

## [1.0.0] - 2026-12-16

### Added
- Global `Win + Shift + A` region capture hotkey with `RegisterHotKey` + automatic `WH_KEYBOARD_LL` hook fallback when Windows Shell reserves the chord.
- Full virtual-screen multi-monitor capture with Per-Monitor V2 DPI awareness and flicker-free dimmed crosshair drag overlay.
- Independent floating capture viewer windows supporting multiple simultaneous captures without saving files to disk.
- Custom anti-aliased slim caption bar with live dimensions / zoom `%`, one-click **Always-on-Top Pin** toggle, double-click reset to 100% size, and close button.
- Smooth aspect-ratio-preserving edge/corner resizing with high-quality `HALFTONE` scaling and Windows 11 DWM rounded corners & drop shadow.
- Native Windows system tray icon with menu controls (`Capture Region`, `Close All Captures`, `Launch on Windows Startup`, `Quit`) and single-instance mutex protection.
- Automated GitHub Actions CI and tag-triggered Windows release workflows.

### Fixed
- Measured overlay hint banner and selection size badge text dynamically via `DrawTextW(..., DT_CALCRECT)` and monitor DPI scaling so text never clips on any display scaling.
