package gpd

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	names := regexp.MustCompile(`\*Option: (\w+)\r\n    \{\r\n        \*Name: "([^"]*)"\r\n        \*PageDimensions`)
	for _, p := range Papers {
		for _, lang := range []string{"en", "es"} {
			b, err := Generate(p, Defaults{}, lang)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(b, []byte("{")) != bytes.Count(b, []byte("}")) {
				t.Errorf("%d %s: unbalanced braces", p.MM, lang)
			}
			if bytes.Contains(b, []byte("%!")) {
				t.Errorf("%d %s: bad format verb", p.MM, lang)
			}
			m := names.FindAllSubmatch(b, -1)
			if len(m) != 3 {
				t.Fatalf("%d %s: %d papers", p.MM, lang, len(m))
			}
			for _, n := range m {
				if len(n[2]) > 31 { // Windows silently drops longer names
					t.Errorf("paper name too long: %q", n[2])
				}
			}
		}
	}
}

func TestDefaults(t *testing.T) {
	p, _ := Find(80)
	b, err := Generate(p, Defaults{Cut: "page", Feed: "10", Drawer: "both-before", Beep: "after"}, "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"EachPage", "F10", "Before3", "After"} {
		if !strings.Contains(string(b), "*DefaultOption: "+want+"\r\n") {
			t.Errorf("default %s missing", want)
		}
	}
	if _, err := Generate(p, Defaults{Cut: "sideways"}, "en"); err == nil {
		t.Error("an invalid option must be rejected")
	}
}
