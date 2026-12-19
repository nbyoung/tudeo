// Package config reads tudeo's configuration.
//
// The file is YAML at $TUDEO_CONFIG, else $XDG_CONFIG_HOME/tudeo/config.yaml, else ~/.config/tudeo/config.yaml.
// A missing file means the defaults.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
	"gopkg.in/yaml.v3"
)

// Config is tudeo's configuration.
type Config struct {
	// Synth is a shell command template. It reads the text on stdin and writes a WAV to {out}.
	// Placeholders: {voice} the voice name, {voices_dir} the voices directory, {out} the WAV path.
	Synth string `yaml:"synth"`
	// VoicesDir holds the voice models; a leading ~ expands to the home directory.
	VoicesDir string `yaml:"voices_dir"`
	// DefaultVoice is the last resort in a voice's resolution (M7).
	DefaultVoice string `yaml:"default_voice"`
	// Browser is the path of a Chromium-family browser for the screen-capture form; empty means search PATH (M1).
	Browser string `yaml:"browser"`
	// MediaRoot holds the media directories, one beneath it for each programme (S6); a leading ~ expands.
	MediaRoot string `yaml:"media_root"`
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

// Load reads the configuration over the defaults. An unknown key warns with its position; a malformed file is an error.
func Load() (Config, []piece.Warning, error) {
	c := Defaults()
	path := Path()
	data, err := os.ReadFile(path)
	var warns []piece.Warning
	switch {
	case err == nil:
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return c, nil, err
		}
		if len(doc.Content) > 0 {
			root := doc.Content[0]
			if root.Kind != yaml.MappingNode {
				return c, nil, fmt.Errorf("the file is not a mapping")
			}
			for i := 0; i+1 < len(root.Content); i += 2 {
				k := root.Content[i]
				if !known[k.Value] {
					warns = append(warns, piece.Warning{File: path, Pos: piece.Pos{Line: k.Line, Col: k.Column},
						Msg: fmt.Sprintf("unknown key %q ignored", k.Value)})
				}
			}
			if err := root.Decode(&c); err != nil {
				return c, nil, err
			}
		}
	case !os.IsNotExist(err):
		return c, nil, err
	}
	c.VoicesDir = expandHome(c.VoicesDir)
	c.MediaRoot = expandHome(c.MediaRoot)
	return c, warns, nil
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	return p
}

var known = map[string]bool{"synth": true, "voices_dir": true, "default_voice": true, "browser": true, "media_root": true}
