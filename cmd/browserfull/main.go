package main

import (
	"context"
	"log"
	"os"

	"github.com/urfave/cli/v3"
)

var rootCmd = &cli.Command{
	Name:  "browserfull",
	Usage: "browser session server",
	Commands: []*cli.Command{
		{
			Name:  "serve",
			Usage: "run the server until interrupted",
			Flags: []cli.Flag{
				&cli.IntFlag{
					Name:    "port",
					Usage:   "port to listen on (overrides BROWSERFULL_PORT)",
					Aliases: []string{"p"},
				},
			},
			Action: serve,
		},
	},
	Action: run,
}

func run(_ context.Context, cmd *cli.Command) error {
	return cli.ShowRootCommandHelp(cmd)
}

func main() {
	err := rootCmd.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatal(err)
	}
}
