package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
)

const schemaUsage = "usage: tudeo schema [NAME] [--yaml]"

// runSchema prints the embedded schemas of language 1: a list with no name, a schema as JSON, or as YAML with --yaml.
func runSchema(args []string, stdout, stderr io.Writer) int {
	asYAML := false
	var names []string
	for _, a := range args {
		switch {
		case a == "--yaml":
			asYAML = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "tudeo: unknown flag %s\n%s\n", a, schemaUsage)
			return exitUsage
		default:
			names = append(names, a)
		}
	}
	switch len(names) {
	case 0:
		fmt.Fprintln(stdout, strings.Join(lang.Names(), "\n"))
		fmt.Fprintf(stdout, "language %d; tudeo schema <name> prints one as JSON, --yaml as written\n", lang.Version)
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
			fmt.Fprintf(stderr, "tudeo: no schema %q; the schemas are:\n  %s\n", names[0], strings.Join(lang.Names(), "\n  "))
			return exitUsage
		}
		fmt.Fprintln(stdout, strings.TrimRight(string(b), "\n"))
		return 0
	}
	fmt.Fprintln(stderr, "tudeo: "+schemaUsage)
	return exitUsage
}
