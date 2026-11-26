package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Config holds the persistent TUI settings.
type Config struct {
	// Theme is the theme name (validated by the theme package, not here).
	Theme string `json:"theme,omitempty"`
	// DefaultChart is the chart shown when the TUI opens; empty means automatic.
	DefaultChart string `json:"default_chart,omitempty"`
	// Metric is the metric unit to compare, e.g. "ns/op".
	Metric string `json:"metric,omitempty"`
	// Threshold is the regression threshold in percent; it must be >= 0.
	Threshold float64 `json:"threshold,omitempty"`
	// Panels is the ordered list of charts to display.
	Panels []string `json:"panels,omitempty"`
}

// Default returns the configuration used when no file exists.
func Default() Config {
	return Config{Theme: "flare", Metric: "ns/op", Threshold: 5}
}

// path returns the config file location under the project root dir.
func path(dir string) string {
	return filepath.Join(dir, ".flare", "config.json")
}

// Load reads <dir>/.flare/config.json. A missing file yields Default();
// fields absent from the file keep their default value.
func Load(dir string) (Config, error) {
	data, err := os.ReadFile(path(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("config: read: %w", err)
	}
	cfg := Default()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: parse %s: %w", path(dir), err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// validate checks the values this package owns.
func (c Config) validate() error {
	if c.Threshold < 0 {
		return fmt.Errorf("config: threshold must be >= 0, got %v", c.Threshold)
	}
	for i, p := range c.Panels {
		if p == "" {
			return fmt.Errorf("config: panels[%d] is empty", i)
		}
	}
	return nil
}

// Save validates cfg and writes it atomically to <dir>/.flare/config.json,
// creating .flare/ if needed.
func Save(dir string, cfg Config) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config: encode: %w", err)
	}
	data = append(data, '\n')
	target := path(dir)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("config: create dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "config-*.tmp")
	if err != nil {
		return fmt.Errorf("config: temp file: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("config: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: close: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return fmt.Errorf("config: chmod: %w", err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return fmt.Errorf("config: rename: %w", err)
	}
	return nil
}
