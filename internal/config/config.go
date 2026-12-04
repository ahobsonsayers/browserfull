package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/samber/lo"
	"github.com/sethvargo/go-envconfig"
)

const defaultConfigFileName = "config.json"

type Config struct {
	Port            uint16   `env:"BROWSERFULL_PORT,default=8080"`
	AllowedOrigins  []string `env:"BROWSERFULL_ALLOWED_ORIGINS"`
	BrowserExecPath string   `env:"BROWSERFULL_BROWSER_EXECUTABLE_PATH"`
	DataDir         string   `env:"BROWSERFULL_DATA_DIR,default=$HOME/.browserfull"`

	// Env vars for defaults
	DefaultHeaded     bool     `env:"BROWSERFULL_DEFAULT_HEADED"`
	DefaultExtensions []string `env:"BROWSERFULL_DEFAULT_EXTENSIONS"`
}

func Load() (*Config, error) {
	var cfg Config

	err := envconfig.Process(context.Background(), &cfg)
	if err != nil {
		return nil, err
	}

	err = cfg.Validate()
	if err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) Validate() error {
	if c.Port == 0 {
		return errors.New("port cannot be 0")
	}

	if c.DataDir == "" {
		return errors.New("data dir cannot be empty")
	}

	for _, name := range c.DefaultExtensions {
		_, err := c.ExtensionPath(name)
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *Config) ConfigFilePath() string {
	return filepath.Join(c.DataDir, defaultConfigFileName)
}

// Headed resolves the default headed mode and param
// value to the actual headed mode to use.
func (c *Config) Headed(headedParam *bool) bool {
	return lo.FromPtrOr(headedParam, c.DefaultHeaded)
}

// ExtensionPaths resolves the default extensions and param values
// to the paths of extensions paths to use.
// Extensions that do not resolve are logged and skipped.
func (c *Config) ExtensionPaths(paramExtensions *[]string) []string {
	extentensionNames := slices.Concat(c.DefaultExtensions, lo.FromPtr(paramExtensions))
	extentensionNames = lo.Uniq(extentensionNames)

	extentensionPaths := make([]string, 0, len(extentensionNames))
	for _, extentensionName := range extentensionNames {
		path, err := c.ExtensionPath(extentensionName)
		if err != nil {
			slog.Warn(
				"skipping extension",
				"name", extentensionName,
				"error", err,
			)
			continue
		}

		extentensionPaths = append(extentensionPaths, path)
	}

	return extentensionPaths
}

// ExtensionPath returns the directory of an unpacked extension in the data
// dir's extensions library.
func (c *Config) ExtensionPath(name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid extension name '%s'", name)
	}

	extensionPath := filepath.Join(c.DataDir, "extensions", name)

	extensionPathInfo, err := os.Stat(extensionPath)
	if err != nil {
		return "", fmt.Errorf("extension '%s' not found: %w", name, err)
	}
	if !extensionPathInfo.IsDir() {
		return "", fmt.Errorf("extension '%s' is not a directory", name)
	}

	manifestPath := filepath.Join(extensionPath, "manifest.json")

	_, err = os.Stat(manifestPath)
	if err != nil {
		return "", fmt.Errorf("extension '%s' has no manifest.json: %w", name, err)
	}

	return extensionPath, nil
}
