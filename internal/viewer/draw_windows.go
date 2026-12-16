//go:build windows

package viewer

import (
	"math"
)

type rgba struct {
	r, g, b, a uint8
}

type captionStyle struct {
	width       int32
	height      int32
	btnWidth    int32
	pinned      bool
	focused     bool
	hoverBtn    int
	pressedBtn  int
}

const (
	btnNone  = 0
	btnPin   = 1
	btnClose = 2
)

// renderCaptionBarBGRA renders an anti-aliased 32-bit top-down BGRA caption bar background,
// top accent line, and vector Pin / Close buttons.
func renderCaptionBarBGRA(dst []byte, st captionStyle) {
	w := int(st.width)
	h := int(st.height)
	if w <= 0 || h <= 0 || len(dst) < w*h*4 {
		return
	}

	bg := rgba{24, 24, 27, 255} // #18181B
	if !st.focused {
		bg = rgba{30, 34, 42, 255}
	}
	bottomSep := rgba{51, 65, 85, 255} // #334155
	accentTop := rgba{71, 85, 105, 255}
	if st.pinned {
		accentTop = rgba{56, 189, 248, 255} // #38BDF8 sky accent when pinned
	}

	// Fill background
	for y := 0; y < h; y++ {
		c := bg
		if y == 0 || (st.pinned && y == 1) {
			c = accentTop
		} else if y == h-1 {
			c = bottomSep
		}
		rowOff := y * w * 4
		for x := 0; x < w; x++ {
			i := rowOff + x*4
			dst[i+0] = c.b
			dst[i+1] = c.g
			dst[i+2] = c.r
			dst[i+3] = 255
		}
	}

	bw := int(st.btnWidth)
	if bw < 20 || w < bw*2 {
		return
	}

	closeX0 := w - bw
	pinX0 := w - bw*2

	// Draw Close button background on hover/press
	if st.hoverBtn == btnClose || st.pressedBtn == btnClose {
		c := rgba{225, 29, 72, 255} // #E11D48 rose-600
		if st.pressedBtn == btnClose {
			c = rgba{190, 18, 60, 255} // #BE123C rose-700
		}
		fillRectSolid(dst, w, h, closeX0, 0, w, h-1, c)
	}

	// Draw Pin button pill background
	padX := maxInt(3, bw/8)
	padY := maxInt(4, h/6)
	pillR := float64(maxInt(4, (h-padY*2)/4))
	if st.pinned {
		pillCol := rgba{37, 99, 235, 255} // #2563EB blue-600
		if st.pressedBtn == btnPin {
			pillCol = rgba{29, 78, 216, 255}
		} else if st.hoverBtn == btnPin {
			pillCol = rgba{59, 130, 246, 255}
		}
		fillRoundRectAA(dst, w, h, float64(pinX0+padX), float64(padY), float64(closeX0-padX), float64(h-1-padY), pillR, pillCol)
	} else if st.hoverBtn == btnPin || st.pressedBtn == btnPin {
		pillCol := rgba{51, 65, 85, 255} // #334155
		if st.pressedBtn == btnPin {
			pillCol = rgba{71, 85, 105, 255}
		}
		fillRoundRectAA(dst, w, h, float64(pinX0+padX), float64(padY), float64(closeX0-padX), float64(h-1-padY), pillR, pillCol)
	}

	// Draw Pin glyph (vector supersampled)
	pinCx := float64(pinX0) + float64(bw)*0.5
	pinCy := float64(h-1) * 0.5
	iconScale := math.Min(float64(h)*0.48, float64(bw)*0.42)
	pinColor := rgba{148, 163, 184, 255} // muted slate when unpinned
	if st.pinned {
		pinColor = rgba{255, 255, 255, 255}
	} else if st.hoverBtn == btnPin {
		pinColor = rgba{241, 245, 249, 255}
	}
	angle := 0.0 // upright locked pushpin when pinned
	if !st.pinned {
		angle = math.Pi / 4.0 // tilted 45 deg when unpinned
	}
	drawPushpinAA(dst, w, h, pinCx, pinCy, iconScale, angle, pinColor)

	// Draw Close 'X' glyph (vector supersampled)
	closeCx := float64(closeX0) + float64(bw)*0.5
	closeCy := float64(h-1) * 0.5
	crossHalf := math.Max(3.5, iconScale*0.34)
	stroke := math.Max(1.35, iconScale*0.105)
	closeColor := rgba{203, 213, 225, 255}
	if st.hoverBtn == btnClose || st.pressedBtn == btnClose {
		closeColor = rgba{255, 255, 255, 255}
	}
	drawCrossAA(dst, w, h, closeCx, closeCy, crossHalf, stroke, closeColor)
}

func fillRectSolid(dst []byte, w, h, x0, y0, x1, y1 int, c rgba) {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	for y := y0; y < y1; y++ {
		row := y * w * 4
		for x := x0; x < x1; x++ {
			i := row + x*4
			dst[i+0] = c.b
			dst[i+1] = c.g
			dst[i+2] = c.r
			dst[i+3] = 255
		}
	}
}

func blendPixel(dst []byte, w, h, x, y int, c rgba, cov float64) {
	if x < 0 || x >= w || y < 0 || y >= h || cov <= 0 {
		return
	}
	if cov > 1 {
		cov = 1
	}
	alpha := cov * (float64(c.a) / 255.0)
	inv := 1.0 - alpha
	i := (y*w + x) * 4
	dst[i+0] = uint8(float64(c.b)*alpha + float64(dst[i+0])*inv + 0.5)
	dst[i+1] = uint8(float64(c.g)*alpha + float64(dst[i+1])*inv + 0.5)
	dst[i+2] = uint8(float64(c.r)*alpha + float64(dst[i+2])*inv + 0.5)
	dst[i+3] = 255
}

func fillRoundRectAA(dst []byte, w, h int, x0, y0, x1, y1, radius float64, c rgba) {
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	hw := (x1 - x0) * 0.5
	hh := (y1 - y0) * 0.5
	if radius > hw {
		radius = hw
	}
	if radius > hh {
		radius = hh
	}

	minX := maxInt(0, int(math.Floor(x0-1)))
	maxX := minInt(w-1, int(math.Ceil(x1+1)))
	minY := maxInt(0, int(math.Floor(y0-1)))
	maxY := minInt(h-1, int(math.Ceil(y1+1)))

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			dx := math.Abs(px-cx) - (hw - radius)
			dy := math.Abs(py-cy) - (hh - radius)
			dist := math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - radius
			cov := clamp01(0.5 - dist)
			if cov > 0 {
				blendPixel(dst, w, h, x, y, c, cov)
			}
		}
	}
}

func drawCrossAA(dst []byte, w, h int, cx, cy, half, thickness float64, c rgba) {
	r := thickness * 0.5
	minX := maxInt(0, int(math.Floor(cx-half-r-2)))
	maxX := minInt(w-1, int(math.Ceil(cx+half+r+2)))
	minY := maxInt(0, int(math.Floor(cy-half-r-2)))
	maxY := minInt(h-1, int(math.Ceil(cy+half+r+2)))

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			d1 := distSegment(px, py, cx-half, cy-half, cx+half, cy+half)
			d2 := distSegment(px, py, cx-half, cy+half, cx+half, cy-half)
			d := math.Min(d1, d2) - r
			cov := clamp01(0.5 - d)
			if cov > 0 {
				blendPixel(dst, w, h, x, y, c, cov)
			}
		}
	}
}

// drawPushpinAA draws a clean geometric pushpin silhouette centered at (cx, cy).
// angle=0 draws an upright pinned thumbtack; angle=pi/4 draws a tilted unpinned thumbtack.
func drawPushpinAA(dst []byte, w, h int, cx, cy, size, angle float64, c rgba) {
	cosA := math.Cos(-angle)
	sinA := math.Sin(-angle)
	bound := int(math.Ceil(size * 0.85))
	minX := maxInt(0, int(cx)-bound)
	maxX := minInt(w-1, int(cx)+bound)
	minY := maxInt(0, int(cy)-bound)
	maxY := minInt(h-1, int(cy)+bound)

	// 4x4 supersampling for crisp subpixel edges
	const sub = 4
	const invSub = 1.0 / float64(sub)
	const invTotal = 1.0 / float64(sub*sub)

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			hits := 0
			for sy := 0; sy < sub; sy++ {
				py := float64(y) + (float64(sy)+0.5)*invSub - cy
				for sx := 0; sx < sub; sx++ {
					px := float64(x) + (float64(sx)+0.5)*invSub - cx
					// Transform into normalized pushpin space [-0.5, 0.5]
					lx := (px*cosA - py*sinA) / size
					ly := (px*sinA + py*cosA) / size
					if insidePushpin(lx, ly) {
						hits++
					}
				}
			}
			if hits > 0 {
				blendPixel(dst, w, h, x, y, c, float64(hits)*invTotal)
			}
		}
	}
}

// insidePushpin defines a classic clean thumbtack silhouette in normalized [-0.5, 0.5] coordinates.
func insidePushpin(x, y float64) bool {
	ax := math.Abs(x)
	// Top flat cap
	if y >= -0.44 && y <= -0.31 && ax <= 0.27 {
		return true
	}
	// Tapered body neck
	if y > -0.31 && y <= 0.04 {
		t := (y + 0.31) / 0.35
		halfW := 0.16 + t*0.05
		if ax <= halfW {
			return true
		}
	}
	// Wide flange/collar
	if y > 0.04 && y <= 0.17 && ax <= 0.36 {
		return true
	}
	// Pointed needle
	if y > 0.17 && y <= 0.48 {
		t := (y - 0.17) / 0.31
		halfW := 0.08 * (1.0 - t*0.65)
		if ax <= halfW {
			return true
		}
	}
	return false
}

func distSegment(px, py, ax, ay, bx, by float64) float64 {
	dx := bx - ax
	dy := by - ay
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	projX := ax + t*dx
	projY := ay + t*dy
	return math.Hypot(px-projX, py-projY)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
