package app

import (
	"errors"
	"io/fs"
	"os"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/segment"
)

// ParseConfig parses and validates a config (segment types and styles).
func ParseConfig(data []byte) (*config.Config, error) {
	cfg, err := config.Parse(data)
	if err != nil {
		return nil, err
	}
	if err := segment.Validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadPreset parses a built-in preset.
func LoadPreset(name string) (*config.Config, error) {
	b, err := preset.Config(name)
	if err != nil {
		return nil, err
	}
	return ParseConfig(b)
}

// LoadConfig reads the user's config; a missing file means the default preset.
func LoadConfig(getenv func(string) string, goos string) (*config.Config, error) {
	data, err := os.ReadFile(config.Path(getenv, goos))
	if errors.Is(err, fs.ErrNotExist) {
		return LoadPreset(preset.Default)
	}
	if err != nil {
		return nil, err
	}
	return ParseConfig(data)
}
