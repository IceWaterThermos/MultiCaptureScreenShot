//go:build windows

package viewer

import (
	"math"
	"runtime"
	"testing"

	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/capture"
	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/win32"
)

func TestComputeInitialRectClampsToWorkArea(t *testing.T) {
	work := win32.Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	// Capture near the very top edge (y=10) so shifting up by capH=30 would go negative -> must clamp to Top=0
	r := ComputeInitialRect(100, 10, 400, 300, work, 30, 1, 140, 36)
	if r.Top != 0 {
		t.Fatalf("expected Top clamped to 0, got %d", r.Top)
	}
	if r.Width() != 402 || r.Height() != 331 {
		t.Fatalf("expected 402x331, got %dx%d", r.Width(), r.Height())
	}
}

func TestComputeInitialRectScalesOversizedCapture(t *testing.T) {
	work := win32.Rect{Left: 0, Top: 0, Right: 1000, Bottom: 600}
	r := ComputeInitialRect(0, 0, 2000, 1000, work, 30, 1, 140, 36)
	if r.Width() > work.Width() || r.Height() > work.Height() {
		t.Fatalf("oversized capture was not scaled to fit workArea: %+v", r)
	}
	// Aspect ratio of image area should still be ~2:1
	imgW := float64(r.Width() - 2)
	imgH := float64(r.Height() - 31)
	ratio := imgW / imgH
	if math.Abs(ratio-2.0) > 0.05 {
		t.Fatalf("expected ~2.0 aspect ratio, got %.3f", ratio)
	}
}

func TestAdjustSizingRectPreservesAspectAndAnchor(t *testing.T) {
	const (
		imgW, imgH = 400, 200 // 2:1 aspect ratio
		capH       = 30
		border     = 1
		minW       = 140
		minH       = 36
	)

	// Dragging right edge to widen image area from 400 to 600 -> image height must become 300
	start := win32.Rect{Left: 100, Top: 100, Right: 100 + 600 + 2*border, Bottom: 100 + 200 + capH + border}
	res := AdjustSizingRect(start, wmszRight, imgW, imgH, capH, border, minW, minH)
	if res.Left != 100 || res.Top != 100 {
		t.Fatalf("expected top-left anchor preserved, got (%d,%d)", res.Left, res.Top)
	}
	if gotImgW := res.Width() - 2*border; gotImgW != 600 {
		t.Fatalf("expected image width 600, got %d", gotImgW)
	}
	if gotImgH := res.Height() - capH - border; gotImgH != 300 {
		t.Fatalf("expected image height 300, got %d", gotImgH)
	}

	// Dragging top-left corner inward past minimum -> right & bottom must remain anchored!
	tiny := win32.Rect{Left: 480, Top: 320, Right: 500, Bottom: 350}
	clamped := AdjustSizingRect(tiny, wmszTopLeft, imgW, imgH, capH, border, minW, minH)
	if clamped.Right != 500 || clamped.Bottom != 350 {
		t.Fatalf("expected bottom-right anchor (500,350), got (%d,%d)", clamped.Right, clamped.Bottom)
	}
	if clamped.Width() < minW {
		t.Fatalf("expected width >= %d, got %d", minW, clamped.Width())
	}
}

func TestComputeImageDestRectCentersNarrowCapture(t *testing.T) {
	// Window is 140 wide (minimum), capture is 40x200 -> should center horizontally without stretching
	dst := ComputeImageDestRect(140, 231, 40, 200, 30, 1)
	if dst.Width() != 40 || dst.Height() != 200 {
		t.Fatalf("expected 40x200 unstretched, got %dx%d", dst.Width(), dst.Height())
	}
	if dst.Left != 50 {
		t.Fatalf("expected centered Left=50, got %d", dst.Left)
	}
}

func TestHitTestButtonsAndResizeEdges(t *testing.T) {
	const (
		w, h      = 400, 300
		capH      = 30
		btnW      = 34
		margin    = 6
		cornerPri = 3
	)

	// Center of Close button -> HTCLIENT (so WM_LBUTTONDOWN clicks Close)
	if got := HitTest(w-17, 15, w, h, capH, btnW, margin, cornerPri); got != htClient {
		t.Fatalf("expected htClient on Close button, got %d", got)
	}
	// Center of Pin button -> HTCLIENT
	if got := HitTest(w-btnW-17, 15, w, h, capH, btnW, margin, cornerPri); got != htClient {
		t.Fatalf("expected htClient on Pin button, got %d", got)
	}
	// Middle of caption bar -> HTCAPTION (drag window)
	if got := HitTest(120, 15, w, h, capH, btnW, margin, cornerPri); got != htCaption {
		t.Fatalf("expected htCaption on caption bar, got %d", got)
	}
	// Bottom-right corner -> HTBOTTOMRIGHT
	if got := HitTest(w-2, h-2, w, h, capH, btnW, margin, cornerPri); got != htBottomRight {
		t.Fatalf("expected htBottomRight, got %d", got)
	}
	// Top-left corner -> HTTOPLEFT
	if got := HitTest(2, 2, w, h, capH, btnW, margin, cornerPri); got != htTopLeft {
		t.Fatalf("expected htTopLeft, got %d", got)
	}
	// Image interior -> HTCLIENT
	if got := HitTest(200, 150, w, h, capH, btnW, margin, cornerPri); got != htClient {
		t.Fatalf("expected htClient inside image, got %d", got)
	}
}

func TestRenderCaptionBarProducesOpaquePixels(t *testing.T) {
	buf := make([]byte, 300*30*4)
	renderCaptionBarBGRA(buf, captionStyle{
		width:    300,
		height:   30,
		btnWidth: 34,
		pinned:   true,
		focused:  true,
		hoverBtn: btnPin,
	})
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 255 {
			t.Fatalf("expected opaque alpha 255 at byte %d, got %d", i, buf[i])
		}
	}
}

func TestViewerWindowLifecycleMultipleWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var counts []int
	mgr := NewManager(0, func(c int) {
		counts = append(counts, c)
	})

	makeShot := func(x, y, w, h int32) *capture.Shot {
		pix := make([]byte, int(w)*int(h)*4)
		for i := 3; i < len(pix); i += 4 {
			pix[i] = 0xFF
		}
		return &capture.Shot{OriginX: x, OriginY: y, Width: w, Height: h, Pixels: pix}
	}

	w1, err := mgr.Open(makeShot(100, 100, 240, 160))
	if err != nil {
		t.Fatalf("Open(1) failed: %v", err)
	}
	w2, err := mgr.Open(makeShot(360, 140, 200, 180))
	if err != nil {
		t.Fatalf("Open(2) failed: %v", err)
	}
	if mgr.Count() != 2 {
		t.Fatalf("expected 2 open windows, got %d", mgr.Count())
	}
	if !w1.IsPinned() || !w2.IsPinned() {
		t.Fatal("expected new capture windows to start pinned")
	}

	w1.SetPinned(false)
	if w1.IsPinned() {
		t.Fatal("expected w1 unpinned")
	}
	w1.SetPinned(true)
	if !w1.IsPinned() {
		t.Fatal("expected w1 pinned again")
	}

	mgr.CloseAll()
	if mgr.Count() != 0 {
		t.Fatalf("expected 0 open windows after CloseAll, got %d", mgr.Count())
	}
	if len(counts) < 4 || counts[len(counts)-1] != 0 {
		t.Fatalf("unexpected count callbacks: %v", counts)
	}
}
