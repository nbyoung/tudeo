package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
)

// runSchema prints the embedded schemas of language 1: a list with no name, a schema as JSON, or as YAML with --yaml.
func runSchema(args []string, stdout, stderr io.Writer) int {
	asYAML := false
	var names []string
	for _, a := range args {
		if a == "--yaml" {
			asYAML = true
		} else {
			names = append(names, a)
		}
	}
	switch len(names) {
	case 0:
		fmt.Fprintln(stdout, strings.Join(lang.Names(), "\n"))
		fmt.Fprintf(stdout, "language %d; tudeo schema <name> prints one as JSON, --yaml as YAML\n", lang.Version)
		return 0
	case 1:
		var b []byte
		var err error
		if asYAML {
			b, err = lang.SchemaYAML(names[0])
		} else {
			b, err = lang.SchemaJSON(names[0])
		}
		if err != nil {
			fmt.Fprintln(stderr, "tudeo: "+err.Error())
			return exitError
		}
		fmt.Fprintln(stdout, strings.TrimRight(string(b), "\n"))
		return 0
	}
	fmt.Fprintln(stderr, "tudeo: usage: tudeo schema [--yaml] [name]")
	return exitUsage
}
