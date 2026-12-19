package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
)

type sourceFlags []lang.Source

func (s *sourceFlags) String() string { return "" }
func (s *sourceFlags) Set(v string) error {
	id, url, ok := strings.Cut(v, "=")
	if !ok {
		return fmt.Errorf("--source %q is not id=url", v)
	}
	*s = append(*s, lang.Source{ID: id, URL: url})
	return nil
}

// runInit writes a production workspace's skeleton. It asks nothing, fetches nothing and runs neither git nor tabloio.
func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o lang.InitOptions
	fs.StringVar(&o.Programme, "programme", "", "the programme's name; default the directory's name")
	fs.StringVar(&o.Title, "title", "", "the programme's title; default its name")
	fs.StringVar(&o.Series, "series", "", "the first series' name; default the programme's name")
	var srcs sourceFlags
	fs.Var(&srcs, "source", "a source as id=url, repeatable")
	var dirs []string
	for len(args) > 0 { // flags before or after the directory
		if err := fs.Parse(args); err != nil {
			fmt.Fprintf(stderr, "tudeo: %v\nusage: tudeo init [dir] [--programme NAME] [--title TITLE] [--series NAME] [--source id=url ...]\n", err)
			return exitUsage
		}
		args = fs.Args()
		if len(args) > 0 {
			dirs, args = append(dirs, args[0]), args[1:]
		}
	}
	if len(dirs) > 1 {
		fmt.Fprintln(stderr, "tudeo: more than one directory given")
		return exitUsage
	}
	if len(dirs) == 1 {
		o.Dir = dirs[0]
	}
	o.Sources = srcs
	prog, entries, err := lang.Init(o)
	if err != nil {
		fmt.Fprintln(stderr, "tudeo: "+err.Error())
		return exitError
	}
	dir := o.Dir
	if dir == "" {
		dir = "."
	}
	fmt.Fprintf(stdout, "tudeo init: a production workspace for programme %s in %s\n", prog, dir)
	for _, e := range entries {
		fmt.Fprintf(stdout, "  %-40s %s\n", e.Path, e.Note)
	}
	fmt.Fprintln(stdout, "Next:")
	if dir != "." {
		fmt.Fprintf(stdout, "  cd %s\n", dir)
	}
	fmt.Fprintln(stdout, "  tudeo check")
	fmt.Fprintln(stdout, "  write pieces/<piece>.yaml, a stub or a full piece, then tudeo cut pieces/<piece>.yaml")
	return 0
}
