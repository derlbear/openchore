package config

import (
	"errors"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/liftedkilt/openchore/internal/model"
)

// Load reads a bounded YAML file. A missing file leaves startup defaults intact.
func Load(path string) (*Config, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxYAMLBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	if len(data) > MaxYAMLBytes {
		return nil, fieldError("yaml", "too_large")
	}
	// Startup historically allows extra keys and empty files. The interactive
	// importer uses Parse's stricter schema for administrator-supplied files.
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fieldError("yaml", "syntax")
	}
	cfg := &Config{}
	if len(doc.Content) > 0 {
		cfg.document = doc.Content[0]
		if err := cfg.document.Decode(cfg); err != nil {
			return nil, fieldError("yaml", "type")
		}
	}
	return cfg, nil
}

// legacyThemes maps pre-redesign theme names to skins.
var legacyThemes = map[string]string{
	"default": model.ThemeSunroom,
	"forest":  model.ThemeSunroom,
	"quest":   model.ThemeBlocks,
	"galaxy":  model.ThemeTint,
}

// normalizeTheme returns the skin for a configured theme, mapping legacy
// names. Empty stays empty. ok is false for an unknown name.
func normalizeTheme(t string) (string, bool) {
	if t == "" || model.ValidTheme(t) {
		return t, true
	}
	if mapped, found := legacyThemes[t]; found {
		return mapped, true
	}
	return "", false
}

// validPin mirrors the API's PIN format rule: 4-8 numeric digits.
func validPin(pin string) bool {
	if len(pin) < 4 || len(pin) > 8 {
		return false
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
