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
	Flags: []cli.Flag{
		&cli.IntFlag{
			Name:    "port",
			Usage:   "port to listen on (overrides BROWSERFULL_PORT)",
			Aliases: []string{"p"},
		},
	},
	Action: serve,
}

func main() {
	err := rootCmd.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatal(err)
	}
}
