//go:build windows

// Package icon renders the tray bitmap with GDI, which gives antialias-free
// output equivalent to what Pillow produced in the Python version.
package icon

import (
	"image"
	"math"
	"syscall"
	"unsafe"
)

// designEdge is the edge length of the design grid the shapes are laid out on.
// The bitmap itself is rendered at the exact size of a notification area cell
// (16 px at 100 % scaling, 20 px at 125 %), so no resampling blurs the result.
const designEdge = 64

var (
	modgdi32  = syscall.NewLazyDLL("gdi32.dll")
	moduser32 = syscall.NewLazyDLL("user32.dll")

	procCreateCompatibleDC = modgdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = modgdi32.NewProc("DeleteDC")
	procCreateDIBSection   = modgdi32.NewProc("CreateDIBSection")
	procSelectObject       = modgdi32.NewProc("SelectObject")
	procDeleteObject       = modgdi32.NewProc("DeleteObject")
	procCreateSolidBrush   = modgdi32.NewProc("CreateSolidBrush")
	procFillRect           = moduser32.NewProc("FillRect")
	procCreatePen          = modgdi32.NewProc("CreatePen")
	procMoveToEx           = modgdi32.NewProc("MoveToEx")
	procLineTo             = modgdi32.NewProc("LineTo")
	procGdiFlush           = modgdi32.NewProc("GdiFlush")
	procGetDC              = moduser32.NewProc("GetDC")
	procReleaseDC          = moduser32.NewProc("ReleaseDC")
)

const psSolid = 0

type rgb struct{ r, g, b byte }

var (
	colBodyDisconnected = rgb{40, 40, 40}
	colBodyBattery      = rgb{30, 30, 30}
	// The frame is a light grey on purpose: a dark frame disappears into the
	// dark taskbar, while the dark body keeps the shape readable on a light one.
	colOutline         = rgb{210, 210, 210}
	colTipDisconnected = rgb{150, 150, 150}
	colTipBattery      = rgb{210, 210, 210}
	colCross           = rgb{255, 50, 50}
	colGreen           = rgb{0, 200, 0}
	colYellow          = rgb{255, 200, 0}
)

// canvas is a 32bpp top-down DIB section plus the memory DC used to draw into
// it. Coordinates passed to the drawing methods are in design grid units and are
// scaled to the bitmap edge.
type canvas struct {
	hdc   uintptr
	hbm   uintptr
	hOld  uintptr
	bits  unsafe.Pointer
	edge  int32
	scale float64
}

func newCanvas(edge int32) (*canvas, error) {
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, syscall.GetLastError()
	}
	defer procReleaseDC.Call(0, screenDC)

	hdc, _, callErr := procCreateCompatibleDC.Call(screenDC)
	if hdc == 0 {
		return nil, callErr
	}

	type bitmapInfoHeader struct {
		size          uint32
		width         int32
		height        int32
		planes        uint16
		bitCount      uint16
		compression   uint32
		sizeImage     uint32
		xPelsPerMeter int32
		yPelsPerMeter int32
		clrUsed       uint32
		clrImportant  uint32
	}
	bmi := bitmapInfoHeader{
		size:      uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		width:     edge,
		height:    -edge, // negative height => top-down rows
		planes:    1,
		bitCount:  32,
		sizeImage: uint32(edge * edge * 4),
	}

	var bits unsafe.Pointer
	hbm, _, callErr := procCreateDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&bmi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbm == 0 {
		procDeleteDC.Call(hdc)
		return nil, callErr
	}

	hOld, _, _ := procSelectObject.Call(hdc, hbm)

	return &canvas{
		hdc:   hdc,
		hbm:   hbm,
		hOld:  hOld,
		bits:  bits,
		edge:  edge,
		scale: float64(edge) / float64(designEdge),
	}, nil
}

func (c *canvas) free() {
	procSelectObject.Call(c.hdc, c.hOld)
	procDeleteObject.Call(c.hbm)
	procDeleteDC.Call(c.hdc)
}

func (c *canvas) bytes() []byte {
	return unsafe.Slice((*byte)(c.bits), int(c.edge*c.edge*4))
}

// px converts a design grid coordinate to a device pixel.
func (c *canvas) px(v int32) int32 {
	return int32(math.Round(float64(v) * c.scale))
}

// pxWidth converts a design grid line width, never collapsing it to nothing.
func (c *canvas) pxWidth(v int32) int32 {
	if w := c.px(v); w > 0 {
		return w
	}
	return 1
}

// fillRectPx fills a device pixel rectangle, both corners inclusive.
func (c *canvas) fillRectPx(x0, y0, x1, y1 int32, col rgb) {
	if x1 < x0 || y1 < y0 {
		return
	}

	brush, _, _ := procCreateSolidBrush.Call(uintptr(colorRef(col)))
	defer procDeleteObject.Call(brush)

	type rect struct{ left, top, right, bottom int32 }
	r := rect{x0, y0, x1 + 1, y1 + 1}
	procFillRect.Call(c.hdc, uintptr(unsafe.Pointer(&r)), brush)
}

// fillRect fills [x0,y0]-[x1,y1] inclusive, in design grid units.
func (c *canvas) fillRect(x0, y0, x1, y1 int32, col rgb) {
	c.fillRectPx(c.px(x0), c.px(y0), c.px(x1), c.px(y1), col)
}

func (c *canvas) outlinedRect(x0, y0, x1, y1, width int32, fill, outline rgb) {
	px0, py0, px1, py1 := c.px(x0), c.px(y0), c.px(x1), c.px(y1)
	w := c.pxWidth(width)

	c.fillRectPx(px0, py0, px1, py1, outline)
	c.fillRectPx(px0+w, py0+w, px1-w, py1-w, fill)
}

func (c *canvas) line(x0, y0, x1, y1, width int32, col rgb) {
	pen, _, _ := procCreatePen.Call(psSolid, uintptr(c.pxWidth(width)), uintptr(colorRef(col)))
	defer procDeleteObject.Call(pen)
	old, _, _ := procSelectObject.Call(c.hdc, pen)
	procMoveToEx.Call(c.hdc, uintptr(c.px(x0)), uintptr(c.px(y0)), 0)
	procLineTo.Call(c.hdc, uintptr(c.px(x1)), uintptr(c.px(y1)))
	procSelectObject.Call(c.hdc, old)
}

func colorRef(c rgb) uint32 {
	return uint32(c.r) | uint32(c.g)<<8 | uint32(c.b)<<16
}

// Render draws the icon, edge pixels per side. A nil battery means "no device
// connected".
func Render(battery *int, edge int) *image.RGBA {
	c, err := newCanvas(int32(edge))
	if err != nil {
		return blank(edge)
	}
	defer c.free()

	// Marker colour: whatever is still set to it after drawing stays transparent,
	// because GDI leaves the alpha channel untouched.
	const (
		markB = 0xFF
		markG = 0x00
		markR = 0xFF
	)
	buf := c.bytes()
	for i := 0; i < len(buf); i += 4 {
		buf[i+0], buf[i+1], buf[i+2], buf[i+3] = markB, markG, markR, 0
	}

	if battery == nil {
		drawDisconnected(c)
	} else {
		drawBattery(c, *battery)
	}

	procGdiFlush.Call()

	img := image.NewRGBA(image.Rect(0, 0, edge, edge))
	for i := 0; i < len(buf); i += 4 {
		a := byte(255)
		if buf[i+0] == markB && buf[i+1] == markG && buf[i+2] == markR {
			a = 0
		}
		img.Pix[i+0] = buf[i+2]
		img.Pix[i+1] = buf[i+1]
		img.Pix[i+2] = buf[i+0]
		img.Pix[i+3] = a
	}
	return img
}

func drawDisconnected(c *canvas) {
	c.outlinedRect(0, 20, 58, 44, 2, colBodyDisconnected, colOutline)
	c.fillRect(59, 29, 63, 35, colTipDisconnected)

	c.line(6, 23, 52, 41, 5, colCross)
	c.line(52, 23, 6, 41, 5, colCross)
}

func drawBattery(c *canvas, battery int) {
	level := battery
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}

	// The notification area hands out a square cell (16 px at 100 % scaling,
	// 20 px at 125 %), so a wider icon is impossible. Lying the battery on its
	// side, keeping it low and letting the fill run right up to the frame is
	// what makes it read like the battery glyph Windows itself uses.
	c.outlinedRect(0, 20, 58, 44, 2, colBodyBattery, colOutline)
	c.fillRect(59, 29, 63, 35, colTipBattery)

	col := colCross
	switch {
	case level > 60:
		col = colGreen
	case level > 30:
		col = colYellow
	}
	// 52 = the width of the body interior, so the fill starts at the left frame
	// and never paints over the frame on the cap side.
	width := 52 * level / 100
	if width > 0 {
		c.fillRect(3, 23, 3+int32(width)-1, 41, col)
	}
}

func blank(edge int) *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, edge, edge))
}
