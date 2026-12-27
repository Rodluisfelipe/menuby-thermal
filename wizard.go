//go:build windows

package main

import (
	"net"
	"os"

	"golang.org/x/sys/windows"

	"github.com/Rodluisfelipe/menuby-thermal/internal/gpd"
	"github.com/Rodluisfelipe/menuby-thermal/internal/update"
	"github.com/Rodluisfelipe/menuby-thermal/internal/win"
)

func headline() string { return tr("Your printer is ready!", "¡Tu impresora quedó lista!") }

func ask(title, detail string, b ...win.Button) int32 {
	return win.Ask(title, detail, tr("Close", "Cerrar"), b...)
}

func failed(title string, err error) {
	ask(title, tr("Close any program that is printing and try again.\n\nDetail: ",
		"Cierra los programas que estén imprimiendo e inténtalo otra vez.\n\nDetalle: ")+err.Error())
}

// elevate reopens the program with permission to install drivers.
func elevate(args string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(self)
	a, _ := windows.UTF16PtrFromString(args)
	_ = windows.ShellExecute(0, verb, file, a, nil, windows.SW_SHOWNORMAL) // refused: nothing to do
}

func assistant() {
	if !isAdmin() {
		elevate("")
		return
	}
	const again, updates, remove = 1, 2 + 1, 4
	c := loadConfig()
	if len(c.Printers) > 0 {
		b := []win.Button{{ID: again, Text: tr("Set up a printer\nAdd one, or connect it again", "Configurar una impresora\nAgrega una o vuelve a conectarla")}}
		if _, err := update.Official(repo); err == nil {
			t := tr("Turn automatic updates off\nThey are on: checked once a week", "Apagar las actualizaciones automáticas\nEstán prendidas: se revisan una vez por semana")
			if c.NoUpdates {
				t = tr("Turn automatic updates on\nThey are off", "Prender las actualizaciones automáticas\nEstán apagadas")
			}
			b = append(b, win.Button{ID: updates, Text: t})
		}
		b = append(b, win.Button{ID: remove, Text: tr("Uninstall\nRemoves the driver and its printers", "Desinstalar\nQuita el driver y sus impresoras")})
		switch ask("Menuby Thermal "+version, tr("What do you want to do?", "¿Qué quieres hacer?"), b...) {
		case updates:
			if err := setUpdates(c.NoUpdates); err != nil {
				failed(tr("It could not be changed", "No se pudo cambiar"), err)
			}
			return
		case remove:
			confirmUninstall()
			return
		case again:
		default:
			return
		}
	}
	mm := ask(tr("Let's set up your printer", "Vamos a configurar tu impresora"),
		tr("Connect it and switch it on. How wide is the paper?", "Conéctala y préndela. ¿De qué ancho es el papel?"),
		win.Button{ID: 80, Text: tr("Wide paper (80 mm)\nThe usual one in restaurants and shops", "Papel ancho (80 mm)\nLa más común en restaurantes y cajas")},
		win.Button{ID: 58, Text: tr("Narrow paper (58 mm)\nSmall and portable printers", "Papel angosto (58 mm)\nLas pequeñas y portátiles")})
	paper, ok := gpd.Find(int(mm))
	if !ok {
		return
	}
	port, ip := choosePrinter()
	if port == "" && ip == nil {
		return
	}
	if err := install(paper, port, ip, gpd.Defaults{}, lang); err != nil {
		failed(tr("It could not be installed", "No se pudo instalar"), err)
		return
	}
	for ask(headline(), tr("It is called “", "Se llama «")+paper.ModelName()+tr("”. Choose it in any program.", "». Escógela en cualquier programa."),
		win.Button{ID: 1, Text: tr("Print a test", "Imprimir una prueba")}) == 1 {
		if err := win.PrintTest(paper.ModelName(), headline(), ""); err != nil {
			failed(tr("The test did not print", "La prueba no salió"), err)
		}
	}
}

func choosePrinter() (string, net.IP) {
	const search, network, first = 1, 3, 100
	var ips []net.IP
	scanned := false
	for {
		usb := win.USB()
		var b []win.Button
		for i, d := range usb {
			b = append(b, win.Button{ID: int32(first + i), Text: d.Model + "\nUSB · " + d.Port})
		}
		for i, ip := range ips {
			b = append(b, win.Button{ID: int32(first + len(usb) + i), Text: ip.String() + tr("\nNetwork printer", "\nImpresora de red")})
		}
		title, detail := tr("Which one is it?", "¿Cuál es?"), tr("Pick the receipt printer. Office printers on your network may also appear here: this driver is not for them.",
			"Escoge la térmica. También pueden aparecer impresoras de oficina de tu red: este driver no es para ellas.")
		if len(b) == 0 {
			title = tr("No printer found", "No veo ninguna impresora")
			detail = tr("Check that it is on and that the cable is firmly in place at both ends.", "Revisa que esté prendida y que el cable esté bien puesto en los dos lados.")
			b = append(b, win.Button{ID: search, Text: tr("Search again", "Buscar otra vez")})
		}
		if !scanned || len(ips) == 0 {
			b = append(b, win.Button{ID: network, Text: tr("It is a network printer\nSearch this network (takes a few seconds)", "Es una impresora de red\nBuscar en esta red (tarda unos segundos)")})
		}
		switch r := int(ask(title, detail, b...)); {
		case r == search:
		case r == network:
			ips, scanned = win.Network(), true
		case r >= first && r < first+len(usb):
			return usb[r-first].Port, nil
		case r >= first+len(usb) && r < first+len(usb)+len(ips):
			return "", ips[r-first-len(usb)]
		default:
			return "", nil
		}
	}
}

func confirmUninstall() {
	if !isAdmin() {
		elevate("uninstall --ask")
		return
	}
	if ask(tr("Uninstall Menuby Thermal?", "¿Desinstalar Menuby Thermal?"), tr("The Menuby printers on this PC will be removed.", "Se quitarán las impresoras Menuby de este PC."),
		win.Button{ID: 1, Text: tr("Uninstall", "Desinstalar")}) != 1 {
		return
	}
	if err := uninstall(); err != nil {
		failed(tr("It could not be fully removed", "No se pudo quitar del todo"), err)
		return
	}
	ask(tr("Uninstalled", "Listo, se desinstaló"), tr("The driver is no longer on this PC.", "El driver ya no está en este PC."))
}
