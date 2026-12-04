package main

import (
	"context"
	"testing"

	"github.com/ahobsonsayers/browserfull/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestRootCommandHelp(t *testing.T) {
	err := rootCmd.Run(context.Background(), []string{"browserfull", "--help"})
	require.NoError(t, err)
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		port     string
		wantPort uint16
		wantErr  string
	}{
		{name: "flag wins over env", args: []string{"--port", "9090"}, port: "8080", wantPort: 9090},
		{name: "env used without flag", port: "9091", wantPort: 9091},
		{name: "zero port from flag fails", args: []string{"--port", "0"}, port: "8080", wantErr: "port cannot be 0"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("BROWSERFULL_PORT", test.port)

			var loaded *config.Config
			portFlag := *rootCmd.Flags[0].(*cli.Uint16Flag)
			cmd := &cli.Command{
				Name:  "browserfull",
				Flags: []cli.Flag{&portFlag},
				Action: func(_ context.Context, cmd *cli.Command) error {
					var err error
					loaded, err = loadConfig(cmd)
					return err
				},
			}

			args := append([]string{"browserfull"}, test.args...)
			err := cmd.Run(context.Background(), args)
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.wantPort, loaded.Port)
		})
	}
}
