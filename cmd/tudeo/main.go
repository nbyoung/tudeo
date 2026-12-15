// Command tudeo turns a piece's YAML into a scratch cut.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/piece"
)

const usage = `usage: tudeo cut <piece.yaml> [--fresh] [--out DIR]
       tudeo version`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println("tudeo 0.0.0 (function prototype)")
	case "cut":
		if err := runCut(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "tudeo: "+err.Error())
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

func runCut(args []string) error {
	// Accept flags before or after the piece path.
	fs := flag.NewFlagSet("cut", flag.ContinueOnError)
	fresh := fs.Bool("fresh", false, "ignore the scene cache")
	out := fs.String("out", "cuts", "output directory")
	var path string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return err
		}
		args = fs.Args()
		if len(args) > 0 {
			if path != "" {
				return fmt.Errorf("more than one piece given")
			}
			path, args = args[0], args[1:]
		}
	}
	if path == "" {
		return fmt.Errorf("%s", usage)
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration %s: %w", config.Path(), err)
	}
	p, warns, err := piece.Load(path)
	if err != nil {
		return err
	}
	for _, w := range warns {
		fmt.Fprintln(os.Stderr, "warning: "+w)
	}
	res, err := cut.Run(p, cut.Options{OutDir: *out, Fresh: *fresh, Config: cfg, Stderr: os.Stderr})
	if err != nil {
		return err
	}
	fmt.Println(res)
	return nil
}
