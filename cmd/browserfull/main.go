package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ahobsonsayers/browserfull/internal/config"
	"github.com/ahobsonsayers/browserfull/server"
	"github.com/joho/godotenv"
	"github.com/urfave/cli/v3"
)

var rootCmd = &cli.Command{
	Name:  "browserfull",
	Usage: "browser session server",
	Flags: []cli.Flag{
		&cli.Uint16Flag{
			Name:    "port",
			Usage:   "port to listen on (overrides BROWSERFULL_PORT)",
			Aliases: []string{"p"},
		},
	},
	Action: serveAction,
}

func main() {
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal(err)
	}

	err = rootCmd.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatal(err)
	}
}

func serveAction(ctx context.Context, cmd *cli.Command) error {
	cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	return server.Start(ctx, cfg)
}

func loadConfig(cmd *cli.Command) (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	if cmd.IsSet("port") {
		cfg.Port = cmd.Uint16("port")
	}

	err = cfg.Validate()
	if err != nil {
		return nil, err
	}

	return cfg, nil
}
