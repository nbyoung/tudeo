package main

import (
	"context"
	"fmt"
	"io"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/doctor"
)

// runDoctor prints the host's tools and what each enables; it exits 1 only when ffmpeg is missing or lacks an
// encoder or filter that the cut uses (6e8c M2).
func runDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "tudeo: doctor takes no arguments")
		return exitUsage
	}
	cfg, findings, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, "tudeo: "+err.Error())
		return exitError
	}
	for _, f := range findings {
		fmt.Fprintln(stderr, "tudeo: configuration: "+f.Msg)
	}
	r := doctor.Run(context.Background(), doctor.Options{Config: cfg, Tudeo: version()})
	r.Write(stdout)
	return r.ExitCode()
}
