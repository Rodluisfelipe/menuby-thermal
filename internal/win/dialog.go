//go:build windows

package win

import (
	"encoding/binary"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pTask   = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	pModule = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	pIcon   = windows.NewLazySystemDLL("user32.dll").NewProc("LoadIconW")
	pUILang = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")
)

// Language is "es" on a Windows in Spanish and "en" everywhere else.
func Language() string {
	if l, _, _ := pUILang.Call(); l&0x3FF == 0x0A {
		return "es"
	}
	return "en"
}

// Button is a big dialog button. Text is "Title\nexplanation".
type Button struct {
	ID   int32
	Text string
}

// Ask shows a dialog and returns the chosen button, or 2 if it was closed.
func Ask(title, detail, closeText string, buttons ...Button) int32 {
	var alive []*uint16 // stored below as bytes, invisible to the garbage collector
	ptr := func(s string) uint64 {
		p := u16(s)
		alive = append(alive, p)
		return uint64(uintptr(unsafe.Pointer(p)))
	}
	buttons = append(buttons[:len(buttons):len(buttons)], Button{2, closeText})
	b := make([]byte, 12*len(buttons))
	for i, o := range buttons {
		binary.LittleEndian.PutUint32(b[i*12:], uint32(o.ID))
		binary.LittleEndian.PutUint64(b[i*12+4:], ptr(o.Text))
	}
	mod, _, _ := pModule.Call(0)
	icon, _, _ := pIcon.Call(mod, uintptr(unsafe.Pointer(u16("APP"))))
	c := make([]byte, 160) // TASKDIALOGCONFIG, packed to 1 byte
	p32 := func(o int, v uint32) { binary.LittleEndian.PutUint32(c[o:], v) }
	p64 := func(o int, v uint64) { binary.LittleEndian.PutUint64(c[o:], v) }
	p32(0, 160)
	flags := uint32(0x8 | 0x10 | 0x1000000) // can be closed, big buttons, width fits the text
	if icon != 0 {
		flags |= 0x2
		p64(36, uint64(icon))
	}
	p32(20, flags)
	p64(28, ptr("Menuby Thermal"))
	p64(44, ptr(title))
	p64(52, ptr(detail))
	p32(60, uint32(len(buttons)))
	p64(64, uint64(uintptr(unsafe.Pointer(&b[0]))))
	r := int32(2)
	pTask.Call(uintptr(unsafe.Pointer(&c[0])), uintptr(unsafe.Pointer(&r)), 0, 0)
	runtime.KeepAlive(alive)
	runtime.KeepAlive(b)
	return r
}
