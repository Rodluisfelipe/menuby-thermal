//go:build windows

// Package win talks to the Windows print spooler.
package win

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Rodluisfelipe/menuby-thermal/internal/gpd"
)

var (
	winspool       = windows.NewLazySystemDLL("winspool.drv")
	pDriverDir     = winspool.NewProc("GetPrinterDriverDirectoryW")
	pAddDriver     = winspool.NewProc("AddPrinterDriverExW")
	pDelDriver     = winspool.NewProc("DeletePrinterDriverExW")
	pAddPrinter    = winspool.NewProc("AddPrinterW")
	pOpenPrinter   = winspool.NewProc("OpenPrinterW")
	pClosePrinter  = winspool.NewProc("ClosePrinter")
	pDeletePrinter = winspool.NewProc("DeletePrinter")
	pXcvData       = winspool.NewProc("XcvDataW")
)

const environment = "Windows x64"

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

type driverInfo3 struct {
	Version                                                uint32
	Name, Environment, DriverPath, DataFile, ConfigFile    *uint16
	HelpFile, DependentFiles, MonitorName, DefaultDataType *uint16
}

type printerInfo2 struct {
	ServerName, PrinterName, ShareName, PortName, DriverName, Comment, Location *uint16
	DevMode                                                                     uintptr
	SepFile, PrintProcessor, Datatype, Parameters                               *uint16
	SecurityDescriptor                                                          uintptr
	Attributes, Priority, DefaultPriority, StartTime, UntilTime, Status         uint32
	Jobs, AveragePPM                                                            uint32
}

func driverDir() (string, error) {
	buf := make([]uint16, 520)
	var n uint32
	r, _, e := pDriverDir.Call(0, uintptr(unsafe.Pointer(u16(environment))), 1, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", fmt.Errorf("the Windows print service is not responding: %w", e)
	}
	return windows.UTF16ToString(buf), nil
}

// Unidrv belongs to Windows and is not redistributed: it is taken from this PC.
var engine = []string{"UNIDRV.DLL", "UNIDRVUI.DLL", "UNIRES.DLL", "STDNAMES.GPD", "TTFSUB.GPD"}

func engineDir(dir string) (string, error) {
	places, _ := filepath.Glob(filepath.Join(os.Getenv("SystemRoot"), `System32\DriverStore\FileRepository\ntprint.inf_amd64_*\Amd64`))
	places = append(places, filepath.Join(dir, "3"))
next:
	for _, p := range places {
		for _, f := range engine {
			if _, err := os.Stat(filepath.Join(p, f)); err != nil {
				continue next
			}
		}
		return p, nil
	}
	return "", errors.New("this Windows is missing its Unidrv print engine")
}

// InstallDriver registers the driver, or replaces it keeping its printers.
func InstallDriver(p gpd.Paper, d gpd.Defaults, lang string) error {
	if runtime.GOARCH != "amd64" {
		return errors.New("only 64-bit (x64) Windows is supported")
	}
	data, err := gpd.Generate(p, d, lang)
	if err != nil {
		return err
	}
	dir, err := driverDir()
	if err != nil {
		return err
	}
	source, err := engineDir(dir)
	if err != nil {
		return err
	}
	/* Only administrators can write here. In %TEMP% another program could swap
	   the files before the spooler loads them. */
	tmp := filepath.Join(dir, "menuby")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, f := range engine {
		b, err := os.ReadFile(filepath.Join(source, f))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, f), b, 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, p.FileName()), data, 0o644); err != nil {
		return err
	}
	path := func(f string) *uint16 { return u16(filepath.Join(tmp, f)) }
	var deps []uint16
	for _, f := range []string{"UNIRES.DLL", "STDNAMES.GPD", "TTFSUB.GPD"} {
		s, _ := windows.UTF16FromString(filepath.Join(tmp, f))
		deps = append(deps, s...)
	}
	deps = append(deps, 0)
	di := driverInfo3{Version: 3, Name: u16(p.ModelName()), Environment: u16(environment), DriverPath: path("UNIDRV.DLL"),
		DataFile: path(p.FileName()), ConfigFile: path("UNIDRVUI.DLL"), DependentFiles: &deps[0], DefaultDataType: u16("RAW")}
	const copyNewFiles, fromDirectory = 0x8, 0x10
	r, _, e := pAddDriver.Call(0, 3, uintptr(unsafe.Pointer(&di)), copyNewFiles|fromDirectory)
	runtime.KeepAlive(deps)
	if r == 0 {
		return fmt.Errorf("Windows did not accept the driver: %w", e)
	}
	return nil
}

// RemoveDriver unregisters the driver. Its printer must be gone already.
func RemoveDriver(p gpd.Paper) error {
	var last error
	for i := 0; i < 10; i++ { // the spooler lets go a moment after the printer is deleted
		r, _, e := pDelDriver.Call(0, uintptr(unsafe.Pointer(u16(environment))), uintptr(unsafe.Pointer(u16(p.ModelName()))), 0, 0)
		const unknownDriver = syscall.Errno(1797)
		if r != 0 || errors.Is(e, unknownDriver) {
			last = nil
			break
		}
		last = e
		time.Sleep(500 * time.Millisecond)
	}
	if last != nil {
		return last
	}
	dir, err := driverDir()
	if err != nil {
		return err
	}
	for _, ext := range []string{".GPD", ".BUD"} {
		DeleteSoon(filepath.Join(dir, "3", fmt.Sprintf("MENUBY%d%s", p.MM, ext)))
	}
	return nil
}

// DeleteSoon deletes a file now, or at the next restart if it is in use.
func DeleteSoon(path string) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		_ = windows.MoveFileEx(u16(path), nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}

func open(name string, access uint32) (uintptr, error) {
	var h uintptr
	def := struct {
		datatype *uint16
		devmode  uintptr
		access   uint32
	}{access: access}
	r, _, e := pOpenPrinter.Call(uintptr(unsafe.Pointer(u16(name))), uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&def)))
	if r == 0 {
		return 0, e
	}
	return h, nil
}

// AddPrinter creates the printer on that port, replacing a previous one.
func AddPrinter(p gpd.Paper, port string) error {
	name := p.ModelName()
	if PrinterExists(name) {
		if err := RemovePrinter(name); err != nil {
			return fmt.Errorf("the previous printer could not be replaced: %w", err)
		}
	}
	pi := printerInfo2{PrinterName: u16(name), PortName: u16(port), DriverName: u16(name), PrintProcessor: u16("winprint"),
		Datatype: u16("RAW"), Comment: u16("Menuby Thermal")}
	h, _, e := pAddPrinter.Call(0, 2, uintptr(unsafe.Pointer(&pi)))
	if h == 0 {
		return fmt.Errorf("the printer could not be created: %w", e)
	}
	pClosePrinter.Call(h)
	return nil
}

// RemovePrinter deletes a printer.
func RemovePrinter(name string) error {
	const allAccess = 0xF000C
	h, err := open(name, allAccess)
	if err != nil {
		return err
	}
	defer pClosePrinter.Call(h)
	if r, _, e := pDeletePrinter.Call(h); r == 0 {
		return e
	}
	return nil
}

func keyExists(path string) bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// PrinterExists reports whether a printer has that name.
func PrinterExists(name string) bool {
	return keyExists(`SYSTEM\CurrentControlSet\Control\Print\Printers\` + name)
}
