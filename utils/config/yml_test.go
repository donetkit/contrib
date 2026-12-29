package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestYMLRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.yaml")
	var cfg YMLConfig
	for _, name := range []string{"long name", "短"} {
		if err := cfg.SaveFullPath(path, map[string]string{"name": name}); err != nil {
			t.Fatal(err)
		}
		var out map[string]string
		if err := cfg.LoadFullPath(path, &out); err != nil || out["name"] != name {
			t.Fatal(err, out)
		}
	}
}

func TestLegacyYAML(t *testing.T) {
	type settings struct {
		Enabled bool
		Timeout time.Duration
		Names   []string
		Code    string
	}
	const input = "enabled: yes\ntimeout: 2s\nnames:\n    - alpha\n    - 中文\ncode: '0012'\n"
	file := filepath.Join(t.TempDir(), "legacy.yaml")
	if err := os.WriteFile(file, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	want := settings{true, 2 * time.Second, []string{"alpha", "中文"}, "0012"}
	var cfg YMLConfig
	for range 2 {
		var got settings
		if err := cfg.LoadFullPath(file, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, want %#v", got, want)
		}
		if err := cfg.SaveFullPath(file, &got); err != nil {
			t.Fatal(err)
		}
	}
}
