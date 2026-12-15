package main

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/archtest"
)

func rules() []archtest.Rule {
	return []archtest.Rule{
		{
			Name:  "core-knows-no-surface",
			Files: archtest.Files{Under: []string{"internal/core"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/cli", "internal/tui"),
			Hint:  "the core sits below the command line and the terminal interface and knows neither",
		},
		{
			Name:  "cli-does-not-import-tui",
			Files: archtest.Files{Under: []string{"internal/cli"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/tui"),
			Hint:  "both surfaces call the core and not each other",
		},
		{
			Name:  "tui-does-not-import-cli",
			Files: archtest.Files{Under: []string{"internal/tui"}, Tests: archtest.WithTests},
			Check: archtest.ForbidImports("internal/cli"),
			Hint:  "both surfaces call the core and not each other",
		},
		{
			Name:  "surfaces-do-not-open-the-state",
			Files: archtest.Files{Under: []string{"internal/cli", "internal/tui"}},
			Check: archtest.ForbidSelectors("github.com/castrowithcee/qatlas-relay/internal/core/state", "Open"),
			Hint:  "the running role owns its state; manage it through internal/core/control",
		},
	}
}

func TestArchitecture(t *testing.T) {
	archtest.Check(t, os.DirFS("."), rules(), nil)
}

// TestRulesCatchForbiddenImports proves that each rule fails on the import it forbids.
func TestRulesCatchForbiddenImports(t *testing.T) {
	const mod = "github.com/castrowithcee/qatlas-relay"
	cases := []struct{ name, from, to, rule string }{
		{"core imports cli", "core", "cli", "core-knows-no-surface"},
		{"core imports tui", "core", "tui", "core-knows-no-surface"},
		{"cli imports tui", "cli", "tui", "cli-does-not-import-tui"},
		{"tui imports cli", "tui", "cli", "tui-does-not-import-cli"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{"go.mod": {Data: []byte("module " + mod + "\n")}}
			for _, p := range []string{"core", "cli", "tui"} {
				src := "package " + p + "\n"
				if p == c.from {
					src += "import _ \"" + mod + "/internal/" + c.to + "\"\n"
				}
				fsys["internal/"+p+"/a.go"] = &fstest.MapFile{Data: []byte(src)}
			}
			findings, err := archtest.Find(fsys, rules()...)
			if err != nil {
				t.Fatal(err)
			}
			if len(findings) != 1 || !strings.Contains(findings[0].Rule, c.rule) {
				t.Fatalf("want one finding of %s, got %+v", c.rule, findings)
			}
		})
	}
}
