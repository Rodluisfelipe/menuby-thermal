//go:build windows

// Menuby Thermal: a free Windows driver for ESC/POS receipt printers.
package main

import (
	"flag"
	"fmt"
	"image/png"
	"net"
	"os"
	"runtime"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/Rodluisfelipe/menuby-thermal/internal/escpos"
	"github.com/Rodluisfelipe/menuby-thermal/internal/gpd"
	"github.com/Rodluisfelipe/menuby-thermal/internal/update"
	"github.com/Rodluisfelipe/menuby-thermal/internal/win"
)

var lang = win.Language()

func tr(en, es string) string {
	if lang == "es" {
		return es
	}
	return en
}

const usage = `Menuby Thermal %s

  menuby-thermal                          open the assistant
  menuby-thermal list                     show connected printers
  menuby-thermal install --paper 80       install (add --port USB001 or --ip 192.168.1.50)
      --cut end|page|tear|none            --feed 0|5|10|15|20|25|30 (mm)
      --drawer none|1-before|2-before|both-before|1-after|2-after|both-after
      --beep none|before|after            --lang en|es
  menuby-thermal test --paper 80          print a test (--out file.prn saves it instead)
  menuby-thermal preview in.prn out.png   see a print job as a picture
  menuby-thermal update                   install the newest version now
  menuby-thermal updates on|off           weekly automatic updates
  menuby-thermal uninstall                remove everything
`

// console gives this windowed program the terminal it was started from.
func console() {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 {
		return // already redirected
	}
	attach := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	if r, _, _ := attach.Call(uintptr(^uint32(0))); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}

func main() {
	runtime.LockOSThread()
	if l := os.Getenv("MENUBY_LANG"); l == "en" || l == "es" {
		lang = l
	}
	if len(os.Args) == 1 {
		assistant()
		return
	}
	console()
	if err := command(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func command(name string, args []string) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprintf(fs.Output(), usage, version) }
	mm := fs.Int("paper", 80, "")
	var d gpd.Defaults
	var port, ip, out string
	var ask bool
	switch name {
	case "install":
		fs.StringVar(&port, "port", "", "")
		fs.StringVar(&ip, "ip", "", "")
		fs.StringVar(&d.Cut, "cut", "", "")
		fs.StringVar(&d.Feed, "feed", "", "")
		fs.StringVar(&d.Drawer, "drawer", "", "")
		fs.StringVar(&d.Beep, "beep", "", "")
		fs.StringVar(&lang, "lang", lang, "")
	case "test":
		fs.StringVar(&out, "out", "", "")
	case "uninstall":
		fs.BoolVar(&ask, "ask", false, "")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	paper, ok := gpd.Find(*mm)
	if !ok {
		return fmt.Errorf("--paper must be 80 or 58")
	}
	switch name {
	case "list":
		for _, x := range win.USB() {
			fmt.Printf("USB      %-8s %s\n", x.Port, x.Model)
		}
		for _, x := range win.Network() {
			fmt.Printf("Network  %s\n", x)
		}
		return nil
	case "install":
		if lang != "en" && lang != "es" {
			return fmt.Errorf("--lang must be en or es")
		}
		if _, err := gpd.Generate(paper, d, lang); err != nil { // check the options before touching anything
			return err
		}
		var addr net.IP
		switch {
		case ip != "" && port != "":
			return fmt.Errorf("use --port or --ip, not both")
		case ip != "":
			if addr = net.ParseIP(ip).To4(); addr == nil {
				return fmt.Errorf("--ip must be an IPv4 address")
			}
		case port == "":
			found := win.USB()
			if len(found) != 1 {
				return fmt.Errorf("%d USB printers found: choose with --port or --ip", len(found))
			}
			port = found[0].Port
		}
		if err := install(paper, port, addr, d, lang); err != nil {
			return err
		}
		fmt.Println("Installed:", paper.ModelName())
		return nil
	case "test":
		return win.PrintTest(paper.ModelName(), headline(), out)
	case "preview":
		if fs.NArg() != 2 {
			return fmt.Errorf("usage: preview in.prn out.png")
		}
		return preview(fs.Arg(0), fs.Arg(1))
	case "update":
		s, err := update.Official(repo)
		if err != nil {
			return err
		}
		v, err := selfUpdate(s)
		if err == nil && v == "" {
			fmt.Println("Up to date:", version)
		} else if err == nil {
			fmt.Println("Updated to", v)
		}
		return err
	case "updates":
		if fs.NArg() != 1 || (fs.Arg(0) != "on" && fs.Arg(0) != "off") {
			return fmt.Errorf("usage: updates on|off")
		}
		return setUpdates(fs.Arg(0) == "on")
	case "refresh": // run by the updater
		return refresh()
	case "uninstall":
		if ask {
			confirmUninstall()
			return nil
		}
		return uninstall()
	case "version":
		fmt.Println(version)
		return nil
	case "help":
		fmt.Printf(usage, version)
		return nil
	}
	return fmt.Errorf("unknown command %q; try: help", name)
}

func setUpdates(on bool) error {
	if err := needAdmin(); err != nil {
		return err
	}
	if on {
		if _, err := update.Official(repo); err != nil {
			return err
		}
	}
	c := loadConfig()
	if len(c.Printers) == 0 {
		return fmt.Errorf("install a printer first")
	}
	c.NoUpdates = !on
	if err := c.save(); err != nil {
		return err
	}
	return setUpdateTask(on)
}

func preview(in, out string) error {
	b, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	r, err := escpos.Decode(b)
	if err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := png.Encode(f, r.Image); err != nil {
		f.Close()
		return err
	}
	size := r.Image.Bounds()
	fmt.Printf("size: %dx%d\nevents: %s\nunknown bytes: %d\n", size.Dx(), size.Dy(), strings.Join(r.Events, ", "), r.Unknown)
	return f.Close()
}
