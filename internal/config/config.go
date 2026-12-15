// Package config reads tudeo's configuration.
//
// The file is YAML at $TUDEO_CONFIG, else $XDG_CONFIG_HOME/tudeo/config.yaml, else ~/.config/tudeo/config.yaml.
// A missing file means the defaults.
package config

import (
	"os"
	"path/filepath"
	"strings"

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

// Load reads the configuration over the defaults.
func Load() (Config, error) {
	c := Defaults()
	data, err := os.ReadFile(Path())
	if err == nil {
		if err := yaml.Unmarshal(data, &c); err != nil {
			return c, err
		}
	} else if !os.IsNotExist(err) {
		return c, err
	}
	if strings.HasPrefix(c.VoicesDir, "~") {
		home, _ := os.UserHomeDir()
		c.VoicesDir = filepath.Join(home, c.VoicesDir[1:])
	}
	return c, nil
}
