package agentbrowser

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/ahobsonsayers/browserfull/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLaunchOptionsValidate(t *testing.T) {
	tests := []struct {
		name    string
		display string
		headed  bool
		want    bool
	}{
		{name: "headless request", display: ":99", headed: false, want: false},
		{name: "headed with display", display: ":99", headed: true, want: true},
		{name: "headed without display", display: "", headed: true, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("DISPLAY", test.display)
			assert.Equal(t, test.want, LaunchOptions{Headed: test.headed}.validate().Headed)
		})
	}
}

func TestPrune(t *testing.T) {
	dataDir := t.TempDir()

	files := map[string]string{
		"dead.pid":         strconv.Itoa(1 << 30),
		"dead.engine":      "chrome",
		"dead.stream":      "9222",
		"dead.version":     "1.0.0",
		"dead.sock":        "",
		"alive.pid":        strconv.Itoa(os.Getpid()),
		"alive.engine":     "chrome",
		"nopid.engine":     "chrome",
		"dashboard.pid":    strconv.Itoa(os.Getpid()),
		"dashboard.config": "{}",
		"config.json":      "{}",
	}

	for name, content := range files {
		path := filepath.Join(dataDir, name)
		err := os.WriteFile(path, []byte(content), 0o644)
		require.NoError(t, err)
	}

	client := &Client{cfg: &config.Config{DataDir: dataDir}}

	removed, err := client.Prune()
	require.NoError(t, err)
	assert.Equal(t, 2, removed)

	assert.NoFileExists(t, filepath.Join(dataDir, "dead.pid"))
	assert.NoFileExists(t, filepath.Join(dataDir, "dead.engine"))
	assert.NoFileExists(t, filepath.Join(dataDir, "dead.sock"))
	assert.NoFileExists(t, filepath.Join(dataDir, "nopid.engine"))
	assert.FileExists(t, filepath.Join(dataDir, "alive.pid"))
	assert.FileExists(t, filepath.Join(dataDir, "alive.engine"))
	assert.FileExists(t, filepath.Join(dataDir, "dashboard.pid"))
	assert.FileExists(t, filepath.Join(dataDir, "config.json"))
}

func TestAgentBrowserLaunch(t *testing.T) {
	dataDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dataDir) })

	cfg := &config.Config{
		Port:    8080,
		DataDir: dataDir,
	}

	browser, err := New(cfg)
	require.NoError(t, err)

	sessionName := fmt.Sprintf("%d", time.Now().UnixNano())

	info, err := browser.Launch(sessionName, LaunchOptions{})
	require.NoError(t, err)
	require.NotNil(t, info)

	t.Cleanup(func() { browser.Close(sessionName) })

	defer assert.Equal(t, sessionName, info.SessionName)
	assert.NotEmpty(t, info.CDPURL)
	assert.Positive(t, info.PID)
	assert.NotEmpty(t, info.Engine)
	assert.NotEmpty(t, info.Version)
}
