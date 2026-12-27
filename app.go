//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Rodluisfelipe/menuby-thermal/internal/gpd"
	"github.com/Rodluisfelipe/menuby-thermal/internal/update"
	"github.com/Rodluisfelipe/menuby-thermal/internal/win"
)

// Set when a release is built.
var (
	version = "0.0.0"
	repo    = "" // GitHub "owner/repo" that publishes updates
)

const (
	taskName     = "Menuby Thermal Update"
	uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\MenubyThermal`
)

type printer struct {
	MM       int          `json:"paper"`
	Port     string       `json:"port"`
	Network  bool         `json:"network,omitempty"` // we created the port
	Defaults gpd.Defaults `json:"defaults"`
}

// config remembers what was installed, so an update can refresh it.
type config struct {
	Lang      string    `json:"lang"`
	NoUpdates bool      `json:"noUpdates,omitempty"`
	Printers  []printer `json:"printers"`
}

func appDir() (string, error) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return filepath.Join(p, "Menuby Thermal"), err
}

func appFile(name string) string {
	d, err := appDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, name)
}

func loadConfig() config {
	var c config
	if b, err := os.ReadFile(appFile("config.json")); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (c config) save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(appFile("config.json"), b, 0o644)
}

func isAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func needAdmin() error {
	if !isAdmin() {
		return errors.New(tr("run this command as administrator", "ejecuta este comando como administrador"))
	}
	return nil
}

func run(name string, args ...string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(system, name)
	}
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w %s", filepath.Base(name), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// install sets up one printer. ip is used instead of port when it is set.
func install(p gpd.Paper, port string, ip net.IP, d gpd.Defaults, lang string) error {
	if err := needAdmin(); err != nil {
		return err
	}
	if err := win.InstallDriver(p, d, lang); err != nil {
		return err
	}
	if ip != nil {
		var err error
		if port, err = win.AddNetworkPort(ip); err != nil {
			return err
		}
	}
	if err := win.AddPrinter(p, port); err != nil {
		return err
	}
	c := loadConfig()
	c.Lang = lang
	kept := []printer{{p.MM, port, ip != nil, d}}
	for _, x := range c.Printers {
		if x.MM != p.MM {
			kept = append(kept, x)
		} else if x.Network && x.Port != port {
			_ = win.RemoveNetworkPort(x.Port)
		}
	}
	c.Printers = kept
	return keepProgram(c)
}

// keepProgram leaves a copy for uninstalling and updating.
func keepProgram(c config) error {
	dir, err := appDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	target := appFile(update.Asset)
	if !strings.EqualFold(self, target) {
		b, err := os.ReadFile(self)
		if err != nil {
			return err
		}
		if err := replace(target, b); err != nil {
			return err
		}
	}
	if err := c.save(); err != nil {
		return err
	}
	if err := registerApp(target); err != nil {
		return err
	}
	return setUpdateTask(!c.NoUpdates)
}

// replace swaps a program that may be running: Windows lets it be renamed.
func replace(target string, data []byte) error {
	fresh, old := target+".new", target+".old"
	if err := os.WriteFile(fresh, data, 0o755); err != nil {
		return err
	}
	_ = os.Remove(old)
	if err := os.Rename(target, old); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(fresh, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	return nil
}

// undo puts back the program that replace set aside, which may be running.
func undo(target string) error {
	_ = os.Remove(target)
	return os.Rename(target+".old", target)
}

func registerApp(exe string) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.WRITE)
	if err != nil {
		return err
	}
	defer k.Close()
	for n, v := range map[string]string{
		"DisplayName": "Menuby Thermal", "DisplayVersion": version, "Publisher": "Menuby", "DisplayIcon": exe,
		"URLInfoAbout": "https://menuby.tech", "InstallLocation": filepath.Dir(exe),
		"UninstallString": `"` + exe + `" uninstall --ask`, "QuietUninstallString": `"` + exe + `" uninstall`,
	} {
		if err := k.SetStringValue(n, v); err != nil {
			return err
		}
	}
	_ = k.SetDWordValue("NoModify", 1)
	return k.SetDWordValue("NoRepair", 1)
}

const taskXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers><CalendarTrigger><StartBoundary>2026-01-05T04:00:00</StartBoundary><RandomDelay>PT4H</RandomDelay>
    <ScheduleByWeek><DaysOfWeek><Monday /></DaysOfWeek><WeeksInterval>1</WeeksInterval></ScheduleByWeek></CalendarTrigger></Triggers>
  <Principals><Principal id="Author"><UserId>S-1-5-18</UserId><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings><StartWhenAvailable>true</StartWhenAvailable><RunOnlyIfNetworkAvailable>true</RunOnlyIfNetworkAvailable>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries><StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT20M</ExecutionTimeLimit></Settings>
  <Actions Context="Author"><Exec><Command>%s</Command><Arguments>update</Arguments></Exec></Actions>
</Task>`

// setUpdateTask turns the weekly update check on or off.
func setUpdateTask(on bool) error {
	if _, err := update.Official(repo); err != nil {
		on = false
	}
	if !on {
		_ = run("schtasks.exe", "/Delete", "/F", "/TN", taskName) // it may not exist
		return nil
	}
	return createTask()
}

func createTask() error {
	file := appFile("task.xml")
	defer os.Remove(file)
	b := []byte{0xFF, 0xFE}
	for _, c := range utf16.Encode([]rune(fmt.Sprintf(taskXML, appFile(update.Asset)))) {
		b = append(b, byte(c), byte(c>>8))
	}
	if err := os.WriteFile(file, b, 0o644); err != nil {
		return err
	}
	return run("schtasks.exe", "/Create", "/F", "/TN", taskName, "/XML", file)
}

// refresh reinstalls the drivers with this version. Printers and their settings stay.
func refresh() error {
	if err := needAdmin(); err != nil {
		return err
	}
	c := loadConfig()
	for _, x := range c.Printers {
		p, ok := gpd.Find(x.MM)
		if !ok || !win.PrinterExists(p.ModelName()) {
			continue // the user deleted it: do not bring it back
		}
		if err := win.InstallDriver(p, x.Defaults, c.Lang); err != nil {
			return err
		}
	}
	return registerApp(appFile(update.Asset))
}

// selfUpdate installs the newest release. It returns the new version, or "".
func selfUpdate(s *update.Source) (string, error) {
	if err := needAdmin(); err != nil {
		return "", err
	}
	target := appFile(update.Asset)
	if _, err := os.Stat(target); err != nil {
		return "", errors.New(tr("install a printer first", "primero instala una impresora"))
	}
	m, err := s.Check(version)
	if m == nil || err != nil {
		return "", err
	}
	b, err := s.Download(m)
	if err != nil {
		return "", err
	}
	if err := replace(target, b); err != nil {
		return "", err
	}
	if err := run(target, "refresh"); err != nil { // the new version failed: go back
		return "", errors.Join(fmt.Errorf("version %s failed and was undone: %w", m.Version, err), undo(target), refresh())
	}
	return m.Version, nil
}

func uninstall() error {
	if err := needAdmin(); err != nil {
		return err
	}
	c := loadConfig()
	var problems []error
	for _, p := range gpd.Papers {
		if win.PrinterExists(p.ModelName()) {
			if err := win.RemovePrinter(p.ModelName()); err != nil {
				problems = append(problems, err)
				continue
			}
		}
		if err := win.RemoveDriver(p); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", p.ModelName(), err))
		}
	}
	for _, x := range c.Printers {
		if x.Network {
			for i := 0; i < 6; i++ { // the port is busy for a moment after its printer goes
				if win.RemoveNetworkPort(x.Port) == nil {
					break
				}
				time.Sleep(500 * time.Millisecond)
			}
		}
	}
	if len(problems) > 0 { // keep the program so it can be tried again
		return errors.Join(problems...)
	}
	_ = setUpdateTask(false)
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey)
	for _, f := range []string{"config.json", update.Asset + ".old", update.Asset + ".new", update.Asset, ""} {
		win.DeleteSoon(appFile(f))
	}
	return nil
}
