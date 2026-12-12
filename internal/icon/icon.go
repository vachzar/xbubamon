//go:build windows

// Package icon renders the tray bitmap with GDI, which gives antialias-free
// output equivalent to what Pillow produced in the Python version.
package icon

import (
	"image"
	"syscall"
	"unsafe"
)

// Size is the edge length of the generated bitmap, matching the original app.
const Size = 64

var (
	modgdi32  = syscall.NewLazyDLL("gdi32.dll")
	moduser32 = syscall.NewLazyDLL("user32.dll")

	procCreateCompatibleDC    = modgdi32.NewProc("CreateCompatibleDC")
	procDeleteDC              = modgdi32.NewProc("DeleteDC")
	procCreateDIBSection      = modgdi32.NewProc("CreateDIBSection")
	procSelectObject          = modgdi32.NewProc("SelectObject")
	procDeleteObject          = modgdi32.NewProc("DeleteObject")
	procCreateSolidBrush      = modgdi32.NewProc("CreateSolidBrush")
	procFillRect              = moduser32.NewProc("FillRect")
	procCreatePen             = modgdi32.NewProc("CreatePen")
	procCreateFontW           = modgdi32.NewProc("CreateFontW")
	procMoveToEx              = modgdi32.NewProc("MoveToEx")
	procLineTo                = modgdi32.NewProc("LineTo")
	procPolygon               = modgdi32.NewProc("Polygon")
	procSetTextColor          = modgdi32.NewProc("SetTextColor")
	procSetBkMode             = modgdi32.NewProc("SetBkMode")
	procTextOutW              = modgdi32.NewProc("TextOutW")
	procGetTextExtentPoint32W = modgdi32.NewProc("GetTextExtentPoint32W")
	procGdiFlush              = modgdi32.NewProc("GdiFlush")
	procGetDC                 = moduser32.NewProc("GetDC")
	procReleaseDC             = moduser32.NewProc("ReleaseDC")
)

const (
	transparentBkMode = 1
	psSolid           = 0
	fwNormal          = 400
	defaultCharset    = 1
)

type rgb struct{ r, g, b byte }

var (
	colBodyDisconnected = rgb{40, 40, 40}
	colBodyBattery      = rgb{30, 30, 30}
	colOutline          = rgb{80, 80, 80}
	colTipDisconnected  = rgb{60, 60, 60}
	colTipBattery       = rgb{80, 80, 80}
	colTipOutline       = rgb{100, 100, 100}
	colCross            = rgb{255, 50, 50}
	colGreen            = rgb{0, 200, 0}
	colYellow           = rgb{255, 200, 0}
	colWhite            = rgb{255, 255, 255}
	colGrey             = rgb{200, 200, 200}
	colDragonOutline    = rgb{150, 150, 150}
	colDragonOutlineOff = rgb{200, 200, 200}
	colBlack            = rgb{0, 0, 0}
)

type point struct{ x, y int32 }

// canvas is a 32bpp top-down DIB section plus the memory DC used to draw into it.
type canvas struct {
	hdc  uintptr
	hbm  uintptr
	hOld uintptr
	bits unsafe.Pointer
}

func newCanvas() (*canvas, error) {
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
		width:     Size,
		height:    -Size, // negative height => top-down rows
		planes:    1,
		bitCount:  32,
		sizeImage: Size * Size * 4,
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

	return &canvas{hdc: hdc, hbm: hbm, hOld: hOld, bits: bits}, nil
}

func (c *canvas) free() {
	procSelectObject.Call(c.hdc, c.hOld)
	procDeleteObject.Call(c.hbm)
	procDeleteDC.Call(c.hdc)
}

func (c *canvas) bytes() []byte {
	return unsafe.Slice((*byte)(c.bits), Size*Size*4)
}

// fillRect fills [x0,y0]-[x1,y1] inclusive with the given colour.
func (c *canvas) fillRect(x0, y0, x1, y1 int32, col rgb) {
	brush, _, _ := procCreateSolidBrush.Call(uintptr(colorRef(col)))
	defer procDeleteObject.Call(brush)

	type rect struct{ left, top, right, bottom int32 }
	r := rect{x0, y0, x1 + 1, y1 + 1}
	procFillRect.Call(c.hdc, uintptr(unsafe.Pointer(&r)), brush)
}

func (c *canvas) outlinedRect(x0, y0, x1, y1, width int32, fill, outline rgb) {
	c.fillRect(x0, y0, x1, y1, outline)
	if x1-width >= x0+width && y1-width >= y0+width {
		c.fillRect(x0+width, y0+width, x1-width, y1-width, fill)
	}
}

func (c *canvas) line(x0, y0, x1, y1, width int32, col rgb) {
	pen, _, _ := procCreatePen.Call(psSolid, uintptr(width), uintptr(colorRef(col)))
	defer procDeleteObject.Call(pen)
	old, _, _ := procSelectObject.Call(c.hdc, pen)
	procMoveToEx.Call(c.hdc, uintptr(x0), uintptr(y0), 0)
	procLineTo.Call(c.hdc, uintptr(x1), uintptr(y1))
	procSelectObject.Call(c.hdc, old)
}

// polygon fills the closed shape and strokes its outline.
func (c *canvas) polygon(points []point, fill, outline rgb) {
	brush, _, _ := procCreateSolidBrush.Call(uintptr(colorRef(fill)))
	defer procDeleteObject.Call(brush)
	pen, _, _ := procCreatePen.Call(psSolid, 1, uintptr(colorRef(outline)))
	defer procDeleteObject.Call(pen)

	oldBrush, _, _ := procSelectObject.Call(c.hdc, brush)
	oldPen, _, _ := procSelectObject.Call(c.hdc, pen)
	procPolygon.Call(c.hdc, uintptr(unsafe.Pointer(&points[0])), uintptr(len(points)))
	procSelectObject.Call(c.hdc, oldBrush)
	procSelectObject.Call(c.hdc, oldPen)
}

// centeredText draws text centred inside [x0,x1] with its top edge at y.
func (c *canvas) centeredText(text string, y, x0, x1 int32, col rgb) {
	face, err := syscall.UTF16PtrFromString("Arial")
	if err != nil {
		return
	}
	textHeight := int32(-14)
	font, _, _ := procCreateFontW.Call(
		uintptr(textHeight), 0, 0, 0, fwNormal, 0, 0, 0,
		defaultCharset, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(face)),
	)
	defer procDeleteObject.Call(font)
	old, _, _ := procSelectObject.Call(c.hdc, font)

	procSetBkMode.Call(c.hdc, transparentBkMode)
	procSetTextColor.Call(c.hdc, uintptr(colorRef(col)))

	utf16, err := syscall.UTF16FromString(text)
	if err == nil && len(utf16) > 1 {
		var extent struct{ cx, cy int32 }
		procGetTextExtentPoint32W.Call(
			c.hdc,
			uintptr(unsafe.Pointer(&utf16[0])),
			uintptr(len(utf16)-1),
			uintptr(unsafe.Pointer(&extent)),
		)
		x := x0 + (x1-x0+1-extent.cx)/2
		procTextOutW.Call(
			c.hdc,
			uintptr(x),
			uintptr(y),
			uintptr(unsafe.Pointer(&utf16[0])),
			uintptr(len(utf16)-1),
		)
	}

	procSelectObject.Call(c.hdc, old)
}

func colorRef(c rgb) uint32 {
	return uint32(c.r) | uint32(c.g)<<8 | uint32(c.b)<<16
}

// Render draws the icon. A nil battery means "no device connected".
func Render(battery *int) *image.RGBA {
	c, err := newCanvas()
	if err != nil {
		return blank()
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

	img := image.NewRGBA(image.Rect(0, 0, Size, Size))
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
	c.outlinedRect(4, 4, 60, 60, 2, colBodyDisconnected, colOutline)
	c.outlinedRect(24, 0, 40, 6, 1, colTipDisconnected, colOutline)

	c.line(12, 12, 52, 52, 5, colCross)
	c.line(52, 12, 12, 52, 5, colCross)

	const dx, dy = int32(19), int32(22)
	c.polygon([]point{
		{dx, dy}, {dx + 26, dy}, {dx + 22, dy + 18}, {dx + 4, dy + 18},
	}, colWhite, colDragonOutlineOff)
	// Horns.
	c.polygon([]point{{dx + 2, dy + 2}, {dx + 8, dy + 2}, {dx + 5, dy - 6}}, colWhite, colWhite)
	c.polygon([]point{{dx + 18, dy + 2}, {dx + 24, dy + 2}, {dx + 21, dy - 6}}, colWhite, colWhite)
	// Eyes.
	c.fillRect(dx+6, dy+5, dx+10, dy+9, colBlack)
	c.fillRect(dx+16, dy+5, dx+20, dy+9, colBlack)
	// Nose.
	c.fillRect(dx+8, dy+13, dx+18, dy+16, colWhite)
	c.fillRect(dx+10, dy+14, dx+12, dy+16, colBlack)
	c.fillRect(dx+16, dy+14, dx+18, dy+16, colBlack)
}

func drawBattery(c *canvas, battery int) {
	level := battery
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}

	c.outlinedRect(4, 4, 60, 60, 2, colBodyBattery, colOutline)
	c.outlinedRect(24, 0, 40, 6, 1, colTipBattery, colTipOutline)

	col := colCross
	switch {
	case level > 60:
		col = colGreen
	case level > 30:
		col = colYellow
	}
	// 48 = the inner height of the body, so a full battery never paints over the
	// top outline. Same value as the original Pillow renderer.
	height := 48 * level / 100
	if height > 0 {
		c.fillRect(8, 56-int32(height), 56, 56, col)
	}

	dragon := colWhite
	outline := colDragonOutline
	if level <= 50 {
		dragon = colGrey
	}

	const dx, dy = int32(18), int32(16)
	c.polygon([]point{
		{dx, dy}, {dx + 26, dy}, {dx + 22, dy + 16}, {dx + 4, dy + 16},
	}, dragon, outline)
	// Horns.
	c.polygon([]point{{dx + 2, dy + 2}, {dx + 8, dy + 2}, {dx + 5, dy - 6}}, dragon, dragon)
	c.polygon([]point{{dx + 18, dy + 2}, {dx + 24, dy + 2}, {dx + 21, dy - 6}}, dragon, dragon)
	// Eyes.
	c.fillRect(dx+6, dy+4, dx+10, dy+8, colBlack)
	c.fillRect(dx+16, dy+4, dx+20, dy+8, colBlack)
	// Nose.
	c.fillRect(dx+8, dy+12, dx+18, dy+15, dragon)
	c.fillRect(dx+10, dy+13, dx+12, dy+15, colBlack)
	c.fillRect(dx+16, dy+13, dx+18, dy+15, colBlack)

	c.centeredText(itoa(level)+"%", 42, 8, 56, colWhite)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func blank() *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, Size, Size))
}
