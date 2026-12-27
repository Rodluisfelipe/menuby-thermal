//go:build windows

package win

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var pLocate = windows.NewLazySystemDLL("cfgmgr32.dll").NewProc("CM_Locate_DevNodeW")

// Device is a printer that is connected right now.
type Device struct{ Port, Model string }

func children(path string) []string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
	if err != nil {
		return nil
	}
	defer k.Close()
	n, _ := k.ReadSubKeyNames(-1)
	return n
}

// USB lists the USB printers that are plugged in and switched on.
func USB() []Device {
	const base = `SYSTEM\CurrentControlSet\Enum\USBPRINT`
	var found []Device
	for _, model := range children(base) {
		for _, inst := range children(base + `\` + model) {
			var node uint32
			if r, _, _ := pLocate.Call(uintptr(unsafe.Pointer(&node)), uintptr(unsafe.Pointer(u16(`USBPRINT\`+model+`\`+inst))), 0); r != 0 {
				continue
			}
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, base+`\`+model+`\`+inst+`\Device Parameters`, registry.READ)
			if err != nil {
				continue
			}
			port, _, _ := k.GetStringValue("PortName")
			k.Close()
			if port != "" {
				found = append(found, Device{port, strings.TrimSpace(strings.ReplaceAll(model, "_", " "))})
			}
		}
	}
	return found
}

// RawPort is where network receipt printers listen.
const RawPort = 9100

// Network looks for receipt printers in this PC's own local networks (/24).
func Network() []net.IP {
	seen := map[string]bool{}
	var targets []net.IP
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() { // never scan public networks
				continue
			}
			own := n.IP.To4()
			for h := 1; h < 255; h++ {
				ip := net.IPv4(own[0], own[1], own[2], byte(h)).To4()
				if !ip.Equal(own) && !seen[ip.String()] {
					seen[ip.String()] = true
					targets = append(targets, ip)
				}
			}
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var found []net.IP
	slots := make(chan struct{}, 64)
	for _, ip := range targets {
		wg.Add(1)
		go func(ip net.IP) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			c, err := net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", ip, RawPort), 700*time.Millisecond)
			if err != nil {
				return
			}
			c.Close()
			mu.Lock()
			found = append(found, ip)
			mu.Unlock()
		}(ip)
	}
	wg.Wait()
	sort.Slice(found, func(a, b int) bool { return bytes.Compare(found[a], found[b]) < 0 })
	return found
}

func xcv(command string, data []byte) error {
	const administer = 1
	h, err := open(",XcvMonitor Standard TCP/IP Port", administer)
	if err != nil {
		return err
	}
	defer pClosePrinter.Call(h)
	var needed, status uint32
	r, _, e := pXcvData.Call(h, uintptr(unsafe.Pointer(u16(command))), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&status)))
	if r == 0 {
		return e
	}
	if status != 0 {
		return syscall.Errno(status)
	}
	return nil
}

func putText(b []byte, s string) {
	for i, c := range utf16.Encode([]rune(s)) {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
}

// AddNetworkPort creates a raw TCP port and returns its name.
func AddNetworkPort(ip net.IP) (string, error) {
	v4 := ip.To4()
	if v4 == nil {
		return "", fmt.Errorf("an IPv4 address is needed")
	}
	name := "Menuby_" + v4.String()
	if keyExists(`SYSTEM\CurrentControlSet\Control\Print\Monitors\Standard TCP/IP Port\Ports\` + name) {
		return name, nil
	}
	// PORT_DATA_1. SNMP stays off: cheap printers do not answer it and would look offline
	d := make([]byte, 964)
	put := func(at int, v uint32) { binary.LittleEndian.PutUint32(d[at:], v) }
	putText(d[0:], name)
	put(128, 1) // version
	put(132, 1) // raw protocol
	put(136, uint32(len(d)))
	putText(d[144:], v4.String()) // host address
	putText(d[242:], "public")
	putText(d[378:], v4.String()) // IP address
	put(952, RawPort)
	if err := xcv("AddPort", d); err != nil {
		return "", fmt.Errorf("the network port could not be created: %w", err)
	}
	return name, nil
}

// RemoveNetworkPort deletes a port created by AddNetworkPort.
func RemoveNetworkPort(name string) error {
	d := make([]byte, 236) // DELETE_PORT_DATA_1
	putText(d, name)
	binary.LittleEndian.PutUint32(d[228:], 1)
	return xcv("DeletePort", d)
}
