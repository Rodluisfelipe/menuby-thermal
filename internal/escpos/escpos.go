// Package escpos turns the bytes sent to a receipt printer back into a picture.
package escpos

import (
	"fmt"
	"image"
	"image/color"
)

// Receipt is what the printer would have produced.
type Receipt struct {
	Image   *image.Gray
	Events  []string // init, cut, drawer 1, beep, logo 2...
	Unknown int      // bytes that are not graphics or a known command
}

type block struct {
	x, y, stride, rows int
	data               []byte
}

const maxHeight = 200000 // about 25 metres of paper

// Decode reads raster ESC/POS data, the kind this driver produces.
func Decode(d []byte) (*Receipt, error) {
	r := &Receipt{}
	var blocks []block
	var cuts []int
	x, y, width := 0, 0, 0
	for i := 0; i < len(d); {
		rest := d[i:]
		has := func(n int, prefix string) bool { return len(rest) >= n && string(rest[:len(prefix)]) == prefix }
		switch {
		case has(8, "\x1dv0"):
			b := block{x, y, int(rest[4]) | int(rest[5])<<8, int(rest[6]) | int(rest[7])<<8, nil}
			n := b.stride * b.rows
			if len(rest) < 8+n {
				return nil, fmt.Errorf("byte %d: the image is cut short", i)
			}
			b.data = rest[8 : 8+n]
			blocks = append(blocks, b)
			if w := x + b.stride*8; w > width {
				width = w
			}
			y, x, i = y+b.rows, 0, i+8+n
		case has(2, "\x1b@"):
			r.Events = append(r.Events, "init")
			x, i = 0, i+2
		case has(4, "\x1dP"):
			i += 4
		case has(3, "\x1bJ"):
			y, x, i = y+int(rest[2]), 0, i+3
		case has(4, "\x1b$"):
			x, i = int(rest[2])|int(rest[3])<<8, i+4
		case has(3, "\x1ba"):
			i += 3
		case has(4, "\x1dVB"):
			r.Events = append(r.Events, "cut")
			cuts, i = append(cuts, y), i+4
		case has(5, "\x1bp"):
			r.Events = append(r.Events, fmt.Sprintf("drawer %d", int(rest[2]&1)+1))
			i += 5
		case has(5, "\x1bC"):
			r.Events = append(r.Events, "beep")
			i += 5
		case has(4, "\x1cp"):
			r.Events = append(r.Events, fmt.Sprintf("logo %d", rest[2]))
			i += 4
		default:
			r.Unknown++
			i++
		}
		if y > maxHeight {
			return nil, fmt.Errorf("the receipt is too long to preview")
		}
	}
	if width == 0 {
		return nil, fmt.Errorf("there is no picture in this data")
	}
	r.Image = image.NewGray(image.Rect(0, 0, width, y))
	for i := range r.Image.Pix {
		r.Image.Pix[i] = 255
	}
	for _, b := range blocks {
		for row := 0; row < b.rows; row++ {
			for c := 0; c < b.stride*8; c++ {
				if b.data[row*b.stride+c/8]>>(7-c%8)&1 == 1 {
					r.Image.SetGray(b.x+c, b.y+row, color.Gray{})
				}
			}
		}
	}
	for _, at := range cuts { // a dashed line where the paper is cut
		for c := 0; c < width; c++ {
			if at > 0 && c/8%2 == 0 && r.Image.GrayAt(c, at-1).Y == 255 {
				r.Image.SetGray(c, at-1, color.Gray{Y: 128})
			}
		}
	}
	return r, nil
}
