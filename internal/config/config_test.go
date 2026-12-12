package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name:    "valid defaults",
			cfg:     Config{Port: 8080, DataDir: "/tmp/browserfull"},
			wantErr: false,
		},
		{
			name:    "valid high port",
			cfg:     Config{Port: 65535, DataDir: "/tmp/browserfull"},
			wantErr: false,
		},
		{
			name:    "zero port",
			cfg:     Config{Port: 0, DataDir: "/tmp/browserfull"},
			wantErr: true,
		},
		{
			name:    "empty data dir",
			cfg:     Config{Port: 8080, DataDir: ""},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.cfg.Validate()
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestLoad_Defaults(t *testing.T) {
	os.Unsetenv("BROWSERFULL_PORT")
	os.Unsetenv("BROWSERFULL_DATA_DIR")

	cfg, err := Load()
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	assert.Equal(t, uint16(8080), cfg.Port)
	assert.NotEmpty(t, cfg.DataDir)
}

func TestLoad_Override(t *testing.T) {
	t.Setenv("BROWSERFULL_PORT", "9090")
	t.Setenv("BROWSERFULL_DATA_DIR", "/tmp/browserfull-data")

	cfg, err := Load()
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	assert.Equal(t, uint16(9090), cfg.Port)
	assert.Equal(t, "/tmp/browserfull-data", cfg.DataDir)
}

func TestLoad_DoesNotValidate(t *testing.T) {
	t.Setenv("BROWSERFULL_PORT", "0")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Error(t, cfg.Validate())
}

func TestLoad_InvalidPort(t *testing.T) {
	t.Setenv("BROWSERFULL_PORT", "not-a-number")

	_, err := Load()
	require.Error(t, err)
}

func TestLoad_AllowedOrigins(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want []string
	}{
		{name: "unset defaults to empty"},
		{name: "single value", env: "*", want: []string{"*"}},
		{name: "comma separated", env: "127.0.0.1,10.0.0.5", want: []string{"127.0.0.1", "10.0.0.5"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.env == "" {
				os.Unsetenv("BROWSERFULL_ALLOWED_ORIGINS")
			} else {
				t.Setenv("BROWSERFULL_ALLOWED_ORIGINS", test.env)
			}

			cfg, err := Load()
			require.NoError(t, err)
			assert.Equal(t, test.want, cfg.AllowedOrigins)
		})
	}
}

func TestExtensionPath(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	ublockDir := filepath.Join(tmpDir, "extensions", "ublock")
	require.NoError(t, os.MkdirAll(ublockDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(ublockDir, "manifest.json"), []byte("{}"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "extensions", "nomanifest"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "extensions", "file"), []byte("{}"), 0o644))

	cfg := Config{Port: 8080, DataDir: tmpDir}

	path, err := cfg.ExtensionPath("ublock")
	require.NoError(t, err)
	assert.Equal(t, ublockDir, path)

	for _, name := range []string{"", ".", "..", "missing", "nomanifest", "file", "../ublock", "a/b"} {
		_, err = cfg.ExtensionPath(name)
		assert.Error(t, err, name)
	}
}

func TestValidate_Extensions(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	ublockDir := filepath.Join(tmpDir, "extensions", "ublock")
	require.NoError(t, os.MkdirAll(ublockDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(ublockDir, "manifest.json"), []byte("{}"), 0o644))

	valid := Config{Port: 8080, DataDir: tmpDir, DefaultExtensions: []string{"ublock"}}
	require.NoError(t, valid.Validate())

	invalid := Config{Port: 8080, DataDir: tmpDir, DefaultExtensions: []string{"missing"}}
	require.Error(t, invalid.Validate())
}

func TestExtensionPaths(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	for _, name := range []string{"ublock", "grammarly"} {
		dir := filepath.Join(tmpDir, "extensions", name)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0o644))
	}

	cfg := Config{DataDir: tmpDir, DefaultExtensions: []string{"ublock"}}

	paths := cfg.ExtensionPaths(&[]string{"grammarly", "ublock", "missing"})
	assert.Equal(t, []string{
		filepath.Join(tmpDir, "extensions", "ublock"),
		filepath.Join(tmpDir, "extensions", "grammarly"),
	}, paths)

	defaults := cfg.ExtensionPaths(nil)
	assert.Equal(t, []string{filepath.Join(tmpDir, "extensions", "ublock")}, defaults)
}

func TestProfilePath(t *testing.T) {
	t.Parallel()

	cfg := Config{DataDir: "/tmp/browserfull"}
	assert.Empty(t, cfg.ProfilePath("my-session"))

	cfg.PersistProfiles = true
	assert.Equal(t, "/tmp/browserfull/profiles/my-session", cfg.ProfilePath("my-session"))
}

func TestHeaded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		defaultOn bool
		requested *bool
		want      bool
	}{
		{name: "default off", defaultOn: false, want: false},
		{name: "default on", defaultOn: true, want: true},
		{name: "request off overrides default on", defaultOn: true, requested: lo.ToPtr(false), want: false},
		{name: "request on overrides default off", defaultOn: false, requested: lo.ToPtr(true), want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := Config{DefaultHeaded: test.defaultOn}
			assert.Equal(t, test.want, cfg.Headed(test.requested))
		})
	}
}
