package tui

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

var updateGoldens = flag.Bool("update", false, "rewrite the golden files")

// checkGolden compares the screen of m, without escape sequences, with the golden file name.
func checkGolden(t *testing.T, name string, m *model) {
	t.Helper()
	got := ansi.Strip(m.view) + "\n"
	golden := filepath.Join("testdata", name+".golden")
	if *updateGoldens {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("the screen differs from %s; review it and run `just snap-update`:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

func TestGoldenScreens(t *testing.T) {
	for _, lang := range []struct{ code, pref string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		for name, roles := range roleSets {
			m := newTestModel(t, roles...)
			m.prefs.Language = lang.pref
			if err := m.rebuildText(); err != nil {
				t.Fatal(err)
			}
			m.refresh()
			checkGolden(t, name+"."+lang.code, m)
			if name == "both" {
				show(m, pageMembers)
				checkGolden(t, "both-server."+lang.code, m)
				press(m, "?")
				checkGolden(t, "help."+lang.code, m)
			}
		}
	}
}
