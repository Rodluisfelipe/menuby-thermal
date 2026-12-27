//go:build windows && e2e

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Rodluisfelipe/menuby-thermal/internal/escpos"
	"github.com/Rodluisfelipe/menuby-thermal/internal/update"
	"github.com/Rodluisfelipe/menuby-thermal/internal/win"
)

/* The whole life of the driver on a real Windows: install, print, update, undo
   a broken update and uninstall. Needs administrator and dist\v1.exe, dist\v2.exe
   and dist\broken.exe. Pictures of every receipt are left in dist\receipts. */

func cli(t *testing.T, exe string, args ...string) {
	t.Helper()
	c := exec.Command(exe, args...)
	c.Env = append(os.Environ(), "MENUBY_LANG=en")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v %s", args, err, out)
	}
}

func receipt(t *testing.T, name string, data []byte, width int, events string) {
	t.Helper()
	r, err := escpos.Decode(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	_ = os.MkdirAll(`dist\receipts`, 0o755)
	var b bytes.Buffer
	_ = png.Encode(&b, r.Image)
	_ = os.WriteFile(`dist\receipts\`+name+".png", b.Bytes(), 0o644)
	if got := strings.Join(r.Events, ","); got != events {
		t.Errorf("%s: events %q, want %q", name, got, events)
	}
	if r.Unknown != 0 {
		t.Errorf("%s: %d unknown bytes", name, r.Unknown)
	}
	if ink := inked(r.Image); ink.Min.X != 0 || ink.Max.X != width {
		t.Errorf("%s: the box goes from %d to %d, want 0 to %d", name, ink.Min.X, ink.Max.X, width)
	}
	if h := r.Image.Bounds().Dy(); h < 400 || h > 900 { // no blank paper after the content
		t.Errorf("%s: %d dots of paper", name, h)
	}
}

func inked(g *image.Gray) image.Rectangle {
	var r image.Rectangle
	for y := 0; y < g.Rect.Dy(); y++ {
		for x := 0; x < g.Rect.Dx(); x++ {
			if g.GrayAt(x, y).Y == 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

func printToFile(t *testing.T, mm string) []byte {
	t.Helper()
	f := filepath.Join(t.TempDir(), "out.prn")
	cli(t, appFile(update.Asset), "test", "--paper", mm, "--out", f)
	var b []byte
	for i := 0; i < 50; i++ { // the spooler writes it a moment later
		n, _ := os.ReadFile(f)
		if len(n) > 0 && len(n) == len(b) {
			return n
		}
		b = n
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("nothing was printed")
	return nil
}

func installedVersion() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.READ)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("DisplayVersion")
	return v
}

func release(t *testing.T, v, exe string) *update.Source {
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	m := []byte(fmt.Sprintf(`{"version":%q,"sha256":"%x"}`, v, sha256.Sum256(program)))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case "update.json":
			w.Write(m)
		case "update.json.sig":
			fmt.Fprint(w, base64.StdEncoding.EncodeToString(ed25519.Sign(priv, m)))
		default:
			w.Write(program)
		}
	}))
	t.Cleanup(s.Close)
	return &update.Source{Base: s.URL, Key: pub, HTTP: s.Client()}
}

func TestWholeLife(t *testing.T) {
	if !isAdmin() {
		t.Skip("needs administrator")
	}
	if _, err := os.Stat(appFile("config.json")); err == nil {
		t.Skip("Menuby Thermal is already installed here: not touching it")
	}
	defer func() {
		if err := uninstall(); err != nil {
			t.Error("cleaning up:", err)
		}
	}()

	cli(t, `dist\v1.exe`, "install", "--paper", "80", "--port", "FILE:")
	receipt(t, "80mm", printToFile(t, "80"), 576, "init,cut")

	cli(t, `dist\v1.exe`, "install", "--paper", "80", "--port", "FILE:", "--lang", "es",
		"--cut", "page", "--feed", "10", "--drawer", "both-before", "--beep", "after")
	receipt(t, "80mm-options", printToFile(t, "80"), 576, "init,drawer 1,drawer 2,cut,beep")

	// A network printer: this test is the printer
	l, err := net.Listen("tcp4", "127.0.0.1:9100")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	job := make(chan []byte, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
		b, _ := io.ReadAll(c)
		c.Close()
		job <- b
	}()
	cli(t, `dist\v1.exe`, "install", "--paper", "58", "--ip", "127.0.0.1")
	cli(t, `dist\v1.exe`, "test", "--paper", "58")
	select {
	case b := <-job:
		receipt(t, "58mm-network", b, 384, "init")
	case <-time.After(25 * time.Second):
		t.Error("the network printer received nothing")
	}

	if err := createTask(); err != nil {
		t.Error("weekly task:", err)
	}

	// A good update keeps the printers and their options
	version = "1.0.0"
	if v, err := selfUpdate(release(t, "1.0.1", `dist\v2.exe`)); err != nil || v != "1.0.1" {
		t.Errorf("update: %q %v", v, err)
	}
	if v := installedVersion(); v != "1.0.1" {
		t.Errorf("installed version is %q", v)
	}
	receipt(t, "80mm-updated", printToFile(t, "80"), 576, "init,drawer 1,drawer 2,cut,beep")

	// A broken one is undone
	version = "1.0.1"
	if v, err := selfUpdate(release(t, "1.0.2", `dist\broken.exe`)); err == nil || v != "" {
		t.Errorf("a broken update was accepted: %q", v)
	}
	if v := installedVersion(); v != "1.0.1" {
		t.Errorf("after undoing, the version is %q", v)
	}
	receipt(t, "80mm-undone", printToFile(t, "80"), 576, "init,drawer 1,drawer 2,cut,beep")

	cli(t, `dist\v2.exe`, "uninstall")
	for _, n := range []string{"Menuby 80 mm", "Menuby 58 mm"} {
		if win.PrinterExists(n) {
			t.Errorf("%s is still there", n)
		}
	}
	if installedVersion() != "" {
		t.Error("still in the installed programs list")
	}
	if run("schtasks.exe", "/Query", "/TN", taskName) == nil {
		t.Error("the weekly task is still there")
	}
	if left, _ := os.ReadDir(appFile("")); len(left) > 0 {
		t.Errorf("files left behind: %v", left)
	}
}
