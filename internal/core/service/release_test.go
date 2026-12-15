package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// An update refuses a release without the unit of a service that is set up, so every archive has to carry them.
func TestReleaseCarriesTheUnits(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "release.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Files []struct{ Source, Path string }
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	carried := map[string]string{}
	for _, f := range config.Files {
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Source)))
		if err != nil {
			t.Fatal(err)
		}
		carried[f.Path] = string(text)
	}
	units, err := Units()
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range units {
		if carried[path] != string(text) {
			t.Errorf("release.json does not carry the unit %s", path)
		}
	}
}
