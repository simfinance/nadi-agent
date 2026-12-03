package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"nadi-agent/internal/aptbootstrap"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--request-stdin" {
		fmt.Fprintln(os.Stderr, "usage: nadi-apt-bootstrap --request-stdin")
		os.Exit(2)
	}

	bootstrap, err := aptbootstrap.New(aptbootstrap.DefaultConfig())
	if err != nil {
		fail(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := bootstrap.Run(ctx, os.Stdin)
	if err != nil {
		fail(err)
	}

	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
