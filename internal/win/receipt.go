//go:build windows

package win

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gdi         = windows.NewLazySystemDLL("gdi32.dll")
	pCreateDC   = gdi.NewProc("CreateDCW")
	pDeleteDC   = gdi.NewProc("DeleteDC")
	pStartDoc   = gdi.NewProc("StartDocW")
	pEndDoc     = gdi.NewProc("EndDoc")
	pStartPage  = gdi.NewProc("StartPage")
	pEndPage    = gdi.NewProc("EndPage")
	pCreateFont = gdi.NewProc("CreateFontW")
	pSelect     = gdi.NewProc("SelectObject")
	pDelObj     = gdi.NewProc("DeleteObject")
	pTextOut    = gdi.NewProc("TextOutW")
	pAlign      = gdi.NewProc("SetTextAlign")
	pCaps       = gdi.NewProc("GetDeviceCaps")
	pRect       = gdi.NewProc("Rectangle")
	pStretch    = gdi.NewProc("StretchDIBits")
)

//go:embed logo.png
var logo []byte

func drawLogo(dc, x uintptr, y int) int {
	img, err := png.Decode(bytes.NewReader(logo))
	if err != nil {
		return 0
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	head := make([]byte, 40) // BITMAPINFOHEADER: 32 bits, top-down
	binary.LittleEndian.PutUint32(head[0:], 40)
	binary.LittleEndian.PutUint32(head[4:], uint32(w))
	binary.LittleEndian.PutUint32(head[8:], uint32(int32(-h)))
	binary.LittleEndian.PutUint16(head[12:], 1)
	binary.LittleEndian.PutUint16(head[14:], 32)
	pix := make([]byte, w*h*4)
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			r, g, b, _ := img.At(i, j).RGBA()
			p := pix[(j*w+i)*4:]
			p[0], p[1], p[2] = byte(b>>8), byte(g>>8), byte(r>>8)
		}
	}
	const srcCopy = 0x00CC0020
	pStretch.Call(dc, x-uintptr(w/2), uintptr(y), uintptr(w), uintptr(h), 0, 0, uintptr(w), uintptr(h),
		uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&head[0])), 0, srcCopy)
	return h
}

type docInfo struct {
	size                   int32
	name, output, datatype *uint16
	kind                   uint32
}

// PrintTest prints a receipt through the driver, like any program would.
// With file set, the data goes to that file instead of the printer.
func PrintTest(printer, headline, file string) error {
	dc, _, e := pCreateDC.Call(uintptr(unsafe.Pointer(u16("WINSPOOL"))), uintptr(unsafe.Pointer(u16(printer))), 0, 0)
	if dc == 0 {
		return fmt.Errorf("printer %q is not available: %w", printer, e)
	}
	defer pDeleteDC.Call(dc)
	di := docInfo{name: u16("Menuby Thermal test")}
	di.size = int32(unsafe.Sizeof(di))
	if file != "" {
		di.output = u16(file)
	}
	if r, _, e := pStartDoc.Call(dc, uintptr(unsafe.Pointer(&di))); int32(r) <= 0 {
		return fmt.Errorf("printing could not start: %w", e)
	}
	pStartPage.Call(dc)
	const horzRes, center, arial = 8, 6, "Arial"
	width, _, _ := pCaps.Call(dc, horzRes)
	y := 10
	line := func(t string, height, weight int) {
		f, _, _ := pCreateFont.Call(uintptr(-height), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 3, 0, uintptr(unsafe.Pointer(u16(arial))))
		old, _, _ := pSelect.Call(dc, f)
		s, _ := windows.UTF16FromString(t)
		pTextOut.Call(dc, width/2, uintptr(y), uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1))
		pSelect.Call(dc, old)
		pDelObj.Call(f)
		y += height + height/3
	}
	pAlign.Call(dc, center)
	y += drawLogo(dc, width/2, y) + 6
	line("Menuby", 64, 800)
	line(headline, 28, 700)
	line("áéíóú ñ ç ü € £ $ 12.50", 24, 400)
	line(printer+" · "+time.Now().Format("2006-01-02 15:04"), 20, 400)
	// If both sides of this box are visible, the paper width is right
	pRect.Call(dc, 0, uintptr(y), width, uintptr(y+30))
	r, _, _ := pEndPage.Call(dc)
	pEndDoc.Call(dc)
	if int32(r) <= 0 {
		return errors.New("Windows could not produce the receipt")
	}
	return nil
}
