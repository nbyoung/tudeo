// Package config reads tudeo's configuration.
//
// The file is YAML at $TUDEO_CONFIG, else $XDG_CONFIG_HOME/tudeo/config.yaml, else ~/.config/tudeo/config.yaml.
// A missing file means the defaults.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Config is tudeo's configuration.
type Config struct {
	// Synth is a shell command template. It reads the text on stdin and writes a WAV to {out}.
	// Placeholders: {voice} the voice name, {voices_dir} the voices directory, {out} the WAV path.
	Synth string
	// VoicesDir holds the voice models; a leading ~ expands to the home directory.
	VoicesDir string
	// DefaultVoice is the last resort in a voice's resolution (M7).
	DefaultVoice string
	// Browser is the path of a Chromium-family browser for the screen-capture form; empty means search PATH (M1).
	Browser string
	// MediaRoot holds the media directories, one beneath it for each programme (S6); a leading ~ expands.
	MediaRoot string
}

// Defaults are Piper's, so nothing needs configuring when piper is on PATH.
func Defaults() Config {
	return Config{
		Synth:        "piper -m {voices_dir}/{voice}.onnx -f {out}",
		VoicesDir:    "~/.local/share/piper-voices",
		DefaultVoice: "en_US-bryce-medium",
	}
}

// Path returns the configuration file's location.
func Path() string {
	if p := os.Getenv("TUDEO_CONFIG"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "tudeo", "config.yaml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "tudeo", "config.yaml")
}

// Load reads the configuration over the defaults, through yamlx, and validates it against the config schema (D11). A
// key that is unknown, a `synth` without {out}, and a value that is the wrong kind of text warn, and the default
// applies; a file that is not YAML, no mapping, or holds a key that is no text is an error.
func Load() (Config, []lang.Finding, error) {
	c := Defaults()
	path := Path()
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
	case os.IsNotExist(err):
		return finish(c), nil, nil
	default:
		return c, nil, err
	}
	disp := filepath.ToSlash(path)
	doc, issues := yamlx.Decode(disp, data)
	if doc == nil && len(bytes.TrimSpace(data)) == 0 { // an empty file holds no key
		return finish(c), nil, nil
	}
	for _, is := range issues {
		if is.Fatal {
			return c, nil, errors.New(is.Msg)
		}
	}
	if doc.Root.Kind != yaml.MappingNode {
		return c, nil, errors.New("the file is not a mapping")
	}
	flagged := map[string]bool{}
	fs := lang.ConfigFindings(path)
	for _, f := range fs {
		if len(f.Loc) > 0 {
			flagged[f.Loc[0]] = true
		}
	}
	for _, f := range fs {
		if f.Sev == lang.Error {
			return c, nil, errors.New(f.Msg)
		}
	}
	values := map[string]*string{"synth": &c.Synth, "voices_dir": &c.VoicesDir, "default_voice": &c.DefaultVoice,
		"browser": &c.Browser, "media_root": &c.MediaRoot}
	for key, dst := range values {
		n := yamlx.Value(doc.Root, key)
		if n == nil {
			continue
		}
		if n.Kind != yaml.ScalarNode {
			return c, nil, fmt.Errorf("%s is not text", key)
		}
		if !flagged[key] {
			*dst = n.Value
		}
	}
	return finish(c), fs, nil
}

func finish(c Config) Config {
	c.VoicesDir = expandHome(c.VoicesDir)
	c.MediaRoot = expandHome(c.MediaRoot)
	return c
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	return p
}
