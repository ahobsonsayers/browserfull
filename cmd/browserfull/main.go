package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ahobsonsayers/browserfull/server"
	"github.com/ahobsonsayers/browserfull/worker"
)

var rootCmd = &cli.Command{
	Name:  "browserfull",
	Usage: "browserfull cli",
	Commands: []*cli.Command{
		{
			Name:  "greet",
			Usage: "print a greeting",
			Arguments: []cli.Argument{
				&cli.StringArg{
					Name: "name",
				},
			},
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:    "lang",
					Value:   "english",
					Usage:   "language for the greeting (english|spanish)",
					Aliases: []string{"l"},
				},
				&cli.BoolFlag{
					Name:    "shout",
					Usage:   "uppercase the greeting",
					Aliases: []string{"s"},
				},
			},
			Action: greet,
		},
		{
			Name:  "serve",
			Usage: "run the api server until interrupted",
			Flags: []cli.Flag{
				&cli.IntFlag{
					Name:  "port",
					Value: server.DefaultPort,
					Usage: "port to listen on",
				},
			},
			Action: serve,
		},
		{
			Name:  "work",
			Usage: "run the worker until interrupted",
			Flags: []cli.Flag{
				&cli.DurationFlag{
					Name:  "period",
					Value: time.Second,
					Usage: "polling period for the worker",
				},
			},
			Action: runWorker,
		},
	},
	Action: run,
}

func run(_ context.Context, cmd *cli.Command) error {
	return cli.ShowRootCommandHelp(cmd)
}

func greet(_ context.Context, cmd *cli.Command) error {
	name := cmd.StringArg("name")
	if name == "" {
		name = "world"
	}

	greeting := "Hello"
	if cmd.String("lang") == "spanish" {
		greeting = "Hola"
	}

	msg := fmt.Sprintf("%s %s", greeting, name)
	if cmd.Bool("shout") {
		msg += "!"
	}

	fmt.Println(msg)

	return nil
}

func serve(ctx context.Context, cmd *cli.Command) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	return server.Start(
		ctx, server.Config{
			Port: cmd.Int("port"),
		},
	)
}

func runWorker(ctx context.Context, cmd *cli.Command) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	w, err := worker.NewWorker(
		worker.Config{
			PollingPeriod: cmd.Duration("period"),
		},
	)
	if err != nil {
		return err
	}

	go func() {
		for result := range w.Results() {
			fmt.Printf("Current Time: %v\n", result)
		}
	}()
	go func() {
		for err := range w.Errors() {
			log.Printf("Worker error: %v", err)
		}
	}()

	err = w.Start(ctx)
	if errors.Is(err, context.Canceled) {
		// Stopped cleanly via signal
		return nil
	}

	return err
}

func main() {
	err := rootCmd.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatal(err)
	}
}
