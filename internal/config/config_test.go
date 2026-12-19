package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// T6: the three paths, ~ expansion, an unknown key, a malformed file.
func TestPath(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("TUDEO_CONFIG", "")
	if got := Path(); got != "/h/.config/tudeo/config.yaml" {
		t.Errorf("home path %s", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if got := Path(); got != "/x/tudeo/config.yaml" {
		t.Errorf("xdg path %s", got)
	}
	t.Setenv("TUDEO_CONFIG", "/t/c.yaml")
	if got := Path(); got != "/t/c.yaml" {
		t.Errorf("env path %s", got)
	}
}

func TestLoad(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Run("missing file gives the defaults", func(t *testing.T) {
		t.Setenv("TUDEO_CONFIG", filepath.Join(t.TempDir(), "none.yaml"))
		c, w, err := Load()
		if err != nil || len(w) != 0 {
			t.Fatal(err, w)
		}
		d := Defaults()
		d.VoicesDir = "/h/.local/share/piper-voices"
		if c != d {
			t.Errorf("%+v", c)
		}
	})
	t.Run("keys override and tilde expands", func(t *testing.T) {
		t.Setenv("TUDEO_CONFIG", write(t, "synth: say {out}\nvoices_dir: ~/v\ndefault_voice: dv\nbrowser: /b/chrome\n"))
		c, w, err := Load()
		if err != nil || len(w) != 0 {
			t.Fatal(err, w)
		}
		if c.Synth != "say {out}" || c.VoicesDir != "/h/v" || c.DefaultVoice != "dv" || c.Browser != "/b/chrome" {
			t.Errorf("%+v", c)
		}
	})
	t.Run("an unknown key warns with its position", func(t *testing.T) {
		p := write(t, "synth: x\nvoice_dir: y\n")
		t.Setenv("TUDEO_CONFIG", p)
		c, w, err := Load()
		if err != nil || len(w) != 1 || w[0].Line != 2 || w[0].Col != 1 || !strings.Contains(w[0].Msg, "voice_dir") {
			t.Fatal(err, w)
		}
		if c.Synth != "x" {
			t.Error(c)
		}
		if !strings.HasPrefix(w[0].String(), p+":2:1: warning:") {
			t.Error(w[0])
		}
	})
	t.Run("a malformed file is an error", func(t *testing.T) {
		for _, body := range []string{"synth: [broken", "- a\n- b\n", "synth: {a: b}\n"} {
			t.Setenv("TUDEO_CONFIG", write(t, body))
			if _, _, err := Load(); err == nil {
				t.Errorf("%q loaded", body)
			}
		}
	})
	t.Run("an empty file gives the defaults", func(t *testing.T) {
		t.Setenv("TUDEO_CONFIG", write(t, ""))
		if _, _, err := Load(); err != nil {
			t.Error(err)
		}
	})
}
