package main

import (
	"context"
	"fmt"
	"io"
	"os/signal"
	"syscall"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/doctor"
)

// runDoctor prints the host's tools and what each enables. It exits 1 only when ffmpeg cannot serve a cut (6e8c M2),
// or when the configuration is malformed, and 130 on an interrupt (D14).
func runDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "tudeo: doctor takes no arguments")
		fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg, findings, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "tudeo: configuration %s: %v\n", config.Path(), err)
		return exitError
	}
	printFindings(stderr, findings)
	r := doctor.Run(ctx, doctor.Options{Config: cfg, Tudeo: version()})
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "tudeo: interrupted")
		return exitInterrupt
	}
	r.Write(stdout)
	return r.ExitCode()
}
