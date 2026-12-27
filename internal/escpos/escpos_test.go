package escpos

import (
	"reflect"
	"testing"
)

func TestDecode(t *testing.T) {
	d := []byte("\x1b@\x1dP\xcb\xcb\x1bp\x00\x19\xfa\x1bJ\x02\x1dv0\x00\x01\x00\x02\x00\x80\x01\x1dVB\x00")
	r, err := Decode(d)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Events, []string{"init", "drawer 1", "cut"}) || r.Unknown != 0 {
		t.Errorf("events %v, unknown %d", r.Events, r.Unknown)
	}
	if b := r.Image.Bounds(); b.Dx() != 8 || b.Dy() != 4 {
		t.Fatalf("size %v", b)
	}
	if r.Image.GrayAt(0, 2).Y != 0 || r.Image.GrayAt(7, 3).Y != 0 || r.Image.GrayAt(1, 2).Y != 255 {
		t.Error("dots are in the wrong place")
	}
}

func TestDecodeBad(t *testing.T) {
	for _, d := range []string{"", "hello", "\x1dv0\x00\xff\xff\xff\xff\x00", "\x1b", "\x1dv0"} {
		if _, err := Decode([]byte(d)); err == nil {
			t.Errorf("%q must fail", d)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte("\x1b@\x1dv0\x00\x01\x00\x01\x00\x80\x1dVB\x00"))
	f.Fuzz(func(t *testing.T, d []byte) { _, _ = Decode(d) })
}
