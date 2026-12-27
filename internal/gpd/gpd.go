// Package gpd writes the printer description (GPD) that Windows' built-in
// Unidrv engine reads. The whole driver is this text: there is no custom DLL.
package gpd

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Paper is a roll width.
type Paper struct {
	MM   int // roll width in millimetres
	Dots int // printable dots per line at 203 dpi
}

// Papers lists the supported rolls.
var Papers = []Paper{{80, 576}, {58, 384}}

// Find returns the paper with that width.
func Find(mm int) (Paper, bool) {
	for _, p := range Papers {
		if p.MM == mm {
			return p, true
		}
	}
	return Paper{}, false
}

// ModelName is the driver and printer name.
func (p Paper) ModelName() string { return fmt.Sprintf("Menuby %d mm", p.MM) }

// FileName is the GPD file name.
func (p Paper) FileName() string { return fmt.Sprintf("MENUBY%d.GPD", p.MM) }

// Defaults are the factory settings baked into the driver. Empty means "usual".
type Defaults struct {
	Cut    string `json:"cut,omitempty"`
	Feed   string `json:"feed,omitempty"`
	Drawer string `json:"drawer,omitempty"`
	Beep   string `json:"beep,omitempty"`
}

type option struct{ id, flag, en, es, cmd, order string }

const (
	drawer1 = "<1B>p<0019FA>"
	drawer2 = "<1B>p<0119FA>"
	beep    = "<1B>C<040203>"
)

func dots(mm int) int { return int(math.Round(float64(mm) / 25.4 * 203)) }

var cuts = []option{
	{"AtEnd", "end", "At the end", "Al terminar", "<1D>VB<00>", "JOB_FINISH.5"},
	{"EachPage", "page", "After each page", "En cada página", "<1D>VB<00>", "PAGE_FINISH.5"},
	{"Tear", "tear", "No cut, feed to tear", "Sin corte (avanza para arrancar)", "<1B>J<B4>", "JOB_FINISH.5"},
	{"None", "none", "No cut, no feed", "Sin corte ni avance", "", ""},
}

var feeds = func() []option {
	o := []option{{"No", "0", "None", "Nada", "", ""}}
	for _, mm := range []int{5, 10, 15, 20, 25, 30} {
		n := fmt.Sprint(mm)
		o = append(o, option{"F" + n, n, n + " mm", n + " mm", fmt.Sprintf("<1B>J<%02X>", dots(mm)), "PAGE_FINISH.3"})
	}
	return o
}()

var drawers = []option{
	{"No", "none", "Do not open", "No abrir", "", ""},
	{"Before1", "1-before", "Drawer 1, before printing", "Cajón 1, antes de imprimir", drawer1, "DOC_SETUP.5"},
	{"Before2", "2-before", "Drawer 2, before printing", "Cajón 2, antes de imprimir", drawer2, "DOC_SETUP.5"},
	{"Before3", "both-before", "Both drawers, before printing", "Cajones 1 y 2, antes de imprimir", drawer1 + drawer2, "DOC_SETUP.5"},
	{"After1", "1-after", "Drawer 1, after printing", "Cajón 1, después de imprimir", drawer1, "JOB_FINISH.6"},
	{"After2", "2-after", "Drawer 2, after printing", "Cajón 2, después de imprimir", drawer2, "JOB_FINISH.6"},
	{"After3", "both-after", "Both drawers, after printing", "Cajones 1 y 2, después de imprimir", drawer1 + drawer2, "JOB_FINISH.6"},
}

var beeps = []option{
	{"No", "none", "No beep", "Sin pitido", "", ""},
	{"Before", "before", "Before printing", "Antes de imprimir", beep, "DOC_SETUP.6"},
	{"After", "after", "After printing", "Después de imprimir", beep, "JOB_FINISH.7"},
}

func pick(what string, ops []option, flag, usual string) (string, error) {
	if flag == "" {
		flag = usual
	}
	var valid []string
	for _, o := range ops {
		if o.flag == flag {
			return o.id, nil
		}
		valid = append(valid, o.flag)
	}
	sort.Strings(valid)
	return "", fmt.Errorf("--%s %q is not valid; use one of: %s", what, flag, strings.Join(valid, ", "))
}

type writer struct {
	strings.Builder
	es bool
}

func (w *writer) f(format string, a ...any) { fmt.Fprintf(w, format, a...) }

func (w *writer) t(en, es string) string {
	if w.es {
		return es
	}
	return en
}

func (w *writer) option(o option) {
	w.f("    *Option: %s\n    {\n        *Name: \"%s\"\n", o.id, w.t(o.en, o.es))
	if o.cmd != "" {
		w.f("        *Command: CmdSelect\n        {\n            *Order: %s\n            *Cmd: \"%s\"\n        }\n", o.order, o.cmd)
	}
	w.f("    }\n")
}

// PRINTER_PROPERTY: set once on the printer, applies to every program.
func (w *writer) feature(id, name, def string, ops []option) {
	w.f("*Feature: %s\n{\n    *Name: \"%s\"\n    *FeatureType: PRINTER_PROPERTY\n    *DefaultOption: %s\n", id, name, def)
	for _, o := range ops {
		w.option(o)
	}
	w.f("}\n")
}

// logo prints a picture already stored in the printer's memory (FS p).
func (w *writer) logo(id, name, order string) {
	sizes := []option{
		{id: "Normal", en: "Normal", es: "Normal"}, {id: "Wide", en: "Double width", es: "Doble ancho"},
		{id: "Tall", en: "Double height", es: "Doble alto"}, {id: "Big", en: "Double size", es: "Doble ancho y alto"},
	}
	w.f("*Feature: %s\n{\n    *Name: \"%s\"\n    *FeatureType: PRINTER_PROPERTY\n    *DefaultOption: No\n", id, name)
	w.option(option{id: "No", en: "None", es: "Ninguno"})
	for n := 1; n <= 9; n++ {
		w.f("    *Option: L%d\n    {\n        *Name: \"Logo %d\"\n        *switch: %sSize\n        {\n", n, n, id)
		for i, s := range sizes {
			w.f("            *case: %s\n            {\n                *Command: CmdSelect\n                {\n                    *Order: %s\n", s.id, order)
			w.f("                    *Cmd: \"<1B>a<01><1C>p<%02X%02X><1B>a<00>\"\n                }\n            }\n", n, i)
		}
		w.f("        }\n    }\n")
	}
	w.f("}\n")
	w.feature(id+"Size", name+w.t(": size", ": tamaño"), "Normal", sizes)
}

func (w *writer) paper(id, name string, width, height int) {
	w.f("    *Option: %s\n    {\n        *Name: \"%s\"\n        *PageDimensions: PAIR(%d, %d)\n        *PrintableArea: PAIR(%d, %d)\n        *PrintableOrigin: PAIR(0, 0)\n    }\n",
		id, name, width, height, width, height)
}

// Generate returns the GPD file, in Windows-1252 with CRLF line endings.
func Generate(p Paper, d Defaults, lang string) ([]byte, error) {
	usualCut := "end"
	if p.MM == 58 { // 58 mm printers almost never have a cutter
		usualCut = "tear"
	}
	cut, err := pick("cut", cuts, d.Cut, usualCut)
	if err != nil {
		return nil, err
	}
	feed, err := pick("feed", feeds, d.Feed, "0")
	if err != nil {
		return nil, err
	}
	drawer, err := pick("drawer", drawers, d.Drawer, "none")
	if err != nil {
		return nil, err
	}
	beep, err := pick("beep", beeps, d.Beep, "none")
	if err != nil {
		return nil, err
	}

	w := &writer{es: lang == "es"}
	w.f(`*%% Menuby Thermal: ESC/POS receipt printers, 203 dpi. MIT License
*GPDSpecVersion: "1.0"
*GPDFileVersion: "1.0"
*GPDFileName: "%s"
*CodePage: 1252
*Include: "StdNames.gpd"
*ModelName: "%s"
*MasterUnits: PAIR(203, 203)
*ResourceDLL: "unires.dll"
*PrinterType: SERIAL
*MaxCopies: 1

`, p.FileName(), p.ModelName())
	w.f(`*Feature: Orientation
{
    *rcNameID: =ORIENTATION_DISPLAY
    *DefaultOption: PORTRAIT
    *Option: PORTRAIT
    {
        *rcNameID: =PORTRAIT_DISPLAY
    }
    *Option: LANDSCAPE_CC270
    {
        *rcNameID: =LANDSCAPE_DISPLAY
    }
}
*Feature: InputBin
{
    *rcNameID: =PAPER_SOURCE_DISPLAY
    *DefaultOption: ROLL
    *Option: ROLL
    {
        *Name: "%s"
    }
}
*Feature: Resolution
{
    *rcNameID: =RESOLUTION_DISPLAY
    *DefaultOption: R203
    *Option: R203
    {
        *Name: "203 x 203 dpi"
        *DPI: PAIR(203, 203)
        *TextDPI: PAIR(203, 203)
        *PinsPerLogPass: 24
        *SpotDiameter: 170
        *Command: CmdSendBlockData { *Cmd: "<1D>v0<00>" %%l{NumOfDataBytes / 24} "<1800>" }
    }
}
*Feature: PaperSize
{
    *rcNameID: =PAPER_SIZE_DISPLAY
    *DefaultOption: ROLLPAPER
`, w.t("Roll", "Rollo"))
	// Windows drops paper names longer than 31 characters
	w.paper("ROLLPAPER", fmt.Sprintf(w.t("%d mm continuous roll", "Rollo %d mm continuo"), p.MM), p.Dots, dots(3276))
	w.paper("MEDIUM", fmt.Sprintf("%d x 297 mm", p.MM), p.Dots, dots(297))
	w.paper("SHORT", fmt.Sprintf("%d x 210 mm", p.MM), p.Dots, dots(210))
	w.f(`    *Option: CUSTOMSIZE
    {
        *rcNameID: =USER_DEFINED_SIZE_DISPLAY
        *MinSize: PAIR(80, 80)
        *MaxSize: PAIR(%d, 32767)
        *MaxPrintableWidth: %d
        *MinLeftMargin: 0
        *CenterPrintable?: TRUE
    }
}
*Feature: Halftone
{
    *rcNameID: =HALFTONING_DISPLAY
    *DefaultOption: HT_PATSIZE_AUTO
    *Option: HT_PATSIZE_AUTO
    {
        *rcNameID: =HT_AUTO_SELECT_DISPLAY
    }
    *Option: HT_PATSIZE_SUPERCELL_M
    {
        *rcNameID: =HT_SUPERCELL_DISPLAY
    }
}
`, p.Dots, p.Dots)
	w.feature("MbCut", w.t("Paper cut", "Corte del papel"), cut, cuts)
	w.feature("MbFeed", w.t("Extra paper before the cut", "Papel extra antes del corte"), feed, feeds)
	w.feature("MbDrawer", w.t("Cash drawer", "Cajón de dinero"), drawer, drawers)
	w.feature("MbBeep", w.t("Beep", "Pitido"), beep, beeps)
	w.logo("MbTopLogo", w.t("Stored logo, top", "Logo guardado, arriba"), "DOC_SETUP.7")
	w.logo("MbBottomLogo", w.t("Stored logo, bottom", "Logo guardado, abajo"), "JOB_FINISH.2")
	w.f(`
*%% ESC @ resets the printer; GS P makes one feed unit equal one 203 dpi dot
*Command: CmdStartDoc
{
    *Order: DOC_SETUP.1
    *Cmd: "<1B>@<1D>P<CBCB>"
}
*RotateCoordinate?: FALSE
*RotateRaster?: FALSE
*RotateFont?: FALSE
*CursorXAfterCR: AT_PRINTABLE_X_ORIGIN
*XMoveThreshold: 0
*YMoveThreshold: 0
*XMoveUnit: 203
*YMoveUnit: 203
*Command: CmdXMoveAbsolute { *Cmd: "<1B>$" %%l{DestX} }
*Command: CmdYMoveRelDown { *Cmd: "<1B>J" %%c[0,255]{max_repeat(DestYRel)} }
*Command: CmdCR { *Cmd: "" }
*Command: CmdLF { *Cmd: "" }
*%% No form feed: the unused part of the page is never printed
*Command: CmdFF { *Cmd: "" }
*EjectPageWithFF?: TRUE
*OutputDataFormat: H_BYTE
*OptimizeLeftBound?: FALSE
*CursorXAfterSendBlockData: AT_GRXDATA_ORIGIN
*CursorYAfterSendBlockData: AUTO_INCREMENT
*DefaultCTT: 0
`)
	out := make([]byte, 0, w.Len()+2048)
	for _, r := range w.String() {
		switch {
		case r == '\n':
			out = append(out, '\r', '\n')
		case r < 256:
			out = append(out, byte(r)) // Latin-1 is a subset of Windows-1252
		default:
			return nil, fmt.Errorf("character %q is not in Windows-1252", r)
		}
	}
	return out, nil
}
