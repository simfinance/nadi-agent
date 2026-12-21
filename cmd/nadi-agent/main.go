package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nadi-agent/internal/app"
	"nadi-agent/internal/config"
	"nadi-agent/internal/logging"
	"nadi-agent/internal/version"
)

func main() {
	showVersion := flag.Bool("version", false, "Print NADI Agent version")
	enroll := flag.Bool("enroll", false, "Register this Agent Core with NADI Central")
	flag.Parse()

	if *showVersion {
		fmt.Printf("NADI Agent %s\n", version.Agent)
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}

	logger := logging.New(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	application := app.New(cfg, logger)

	if *enroll {
		if err := application.Enroll(ctx, ""); err != nil {
			logger.Error("NADI Agent Core registration failed", "error", err)
			os.Exit(1)
		}

		return
	}

	if err := application.Run(ctx); err != nil {
		logger.Error("NADI Agent Core stopped with an error", "error", err)
		os.Exit(1)
	}
}
