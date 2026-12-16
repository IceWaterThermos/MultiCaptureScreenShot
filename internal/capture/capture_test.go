//go:build windows

package capture

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/IceWaterThermos/MultiCaptureScreenShot/internal/win32"
)

func TestNormalizeRect(t *testing.T) {
	r := NormalizeRect(300, 200, 100, 50)
	if r.Left != 100 || r.Top != 50 || r.Right != 300 || r.Bottom != 200 {
		t.Fatalf("unexpected normalized rect: %+v", r)
	}
}

func TestCropPreservesPixelsAndVirtualOrigin(t *testing.T) {
	// 4x4 synthetic BGRA image where pixel (x,y) has B=x, G=y, R=x+y, A=255
	const w, h = 4, 4
	pix := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			pix[i+0] = byte(x)
			pix[i+1] = byte(y)
			pix[i+2] = byte(x + y)
			pix[i+3] = 255
		}
	}
	src := &Shot{
		OriginX: -1920,
		OriginY: 100,
		Width:   w,
		Height:  h,
		Pixels:  pix,
	}

	// Dragged bottom-right to top-left (reversed coords) from (3,3) to (1,2)
	cropped, err := Crop(src, win32.Rect{Left: 3, Top: 3, Right: 1, Bottom: 2})
	if err != nil {
		t.Fatalf("Crop failed: %v", err)
	}
	if cropped.Width != 2 || cropped.Height != 1 {
		t.Fatalf("expected 2x1, got %dx%d", cropped.Width, cropped.Height)
	}
	if cropped.OriginX != -1919 || cropped.OriginY != 102 {
		t.Fatalf("expected origin (-1919, 102), got (%d, %d)", cropped.OriginX, cropped.OriginY)
	}
	// First pixel corresponds to (1,2), second to (2,2)
	if cropped.Pixels[0] != 1 || cropped.Pixels[1] != 2 || cropped.Pixels[2] != 3 || cropped.Pixels[3] != 255 {
		t.Fatalf("unexpected first cropped pixel: %v", cropped.Pixels[:4])
	}
	if cropped.Pixels[4] != 2 || cropped.Pixels[5] != 2 || cropped.Pixels[6] != 4 || cropped.Pixels[7] != 255 {
		t.Fatalf("unexpected second cropped pixel: %v", cropped.Pixels[4:8])
	}
}

func TestCropOutOfBoundsClamps(t *testing.T) {
	src := &Shot{
		OriginX: 0,
		OriginY: 0,
		Width:   10,
		Height:  10,
		Pixels:  make([]byte, 10*10*4),
	}
	cropped, err := Crop(src, win32.Rect{Left: -5, Top: 5, Right: 20, Bottom: 15})
	if err != nil {
		t.Fatalf("Crop failed: %v", err)
	}
	if cropped.Width != 10 || cropped.Height != 5 {
		t.Fatalf("expected clamped 10x5, got %dx%d", cropped.Width, cropped.Height)
	}
}

func TestDimPixels(t *testing.T) {
	src := []byte{100, 200, 50, 255}
	dim := DimPixels(src, 0.5)
	if dim[0] != 50 || dim[1] != 100 || dim[2] != 25 || dim[3] != 255 {
		t.Fatalf("unexpected dimmed pixel: %v", dim)
	}
}

func TestGDIDIBSectionBitBltRoundTrip(t *testing.T) {
	srcDC, _, _ := procCreateCompatibleDC.Call(0)
	if srcDC == 0 {
		t.Fatal("CreateCompatibleDC(src) failed")
	}
	defer procDeleteDC.Call(srcDC)

	dstDC, _, _ := procCreateCompatibleDC.Call(0)
	if dstDC == 0 {
		t.Fatal("CreateCompatibleDC(dst) failed")
	}
	defer procDeleteDC.Call(dstDC)

	const w, h = 8, 6
	srcBmp, srcBits, err := createTopDownDIB(srcDC, w, h)
	if err != nil {
		t.Fatalf("createTopDownDIB(src) failed: %v", err)
	}
	defer procDeleteObject.Call(srcBmp)
	oldSrc, _, _ := procSelectObject.Call(srcDC, srcBmp)
	defer procSelectObject.Call(srcDC, oldSrc)

	dstBmp, dstBits, err := createTopDownDIB(dstDC, w, h)
	if err != nil {
		t.Fatalf("createTopDownDIB(dst) failed: %v", err)
	}
	defer procDeleteObject.Call(dstBmp)
	oldDst, _, _ := procSelectObject.Call(dstDC, dstBmp)
	defer procSelectObject.Call(dstDC, oldDst)

	srcSlice := unsafe.Slice((*byte)(srcBits), w*h*4)
	for i := 0; i < len(srcSlice); i += 4 {
		srcSlice[i+0] = 0x11
		srcSlice[i+1] = 0x22
		srcSlice[i+2] = 0x33
		srcSlice[i+3] = 0xFF
	}

	ok, _, err := procBitBlt.Call(dstDC, 0, 0, w, h, srcDC, 0, 0, srcCopy)
	if ok == 0 {
		t.Fatalf("BitBlt(mem->mem) failed: %v", err)
	}

	dstSlice := unsafe.Slice((*byte)(dstBits), w*h*4)
	if dstSlice[0] != 0x11 || dstSlice[1] != 0x22 || dstSlice[2] != 0x33 {
		t.Fatalf("unexpected blitted pixel: %v", dstSlice[:4])
	}
}

func TestCaptureVirtualScreenSmoke(t *testing.T) {
	shot, err := CaptureVirtualScreen()
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "Access is denied") {
			t.Skipf("interactive desktop unavailable in this session: %v", err)
		}
		t.Fatalf("CaptureVirtualScreen failed: %v", err)
	}
	if shot.Width <= 0 || shot.Height <= 0 {
		t.Fatalf("unexpected screen dimensions: %dx%d", shot.Width, shot.Height)
	}
	if len(shot.Pixels) != int(shot.Width)*int(shot.Height)*4 {
		t.Fatalf("unexpected pixel buffer len=%d for %dx%d", len(shot.Pixels), shot.Width, shot.Height)
	}
	if shot.Pixels[3] != 0xFF {
		t.Fatalf("expected opaque alpha 0xFF, got 0x%x", shot.Pixels[3])
	}
}
