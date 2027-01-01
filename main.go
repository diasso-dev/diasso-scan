// Command diasso-scan lists the AI / LLM vendors a repository sends data to,
// with file:line evidence, and drafts the AI section of security
// questionnaires. A scan just reads files. It doesn't use the network or run
// code. The one network call is `diasso-scan push drata`, and it only runs when
// you ask for it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

// globList is a repeatable string flag that also accepts comma-separated
// values, so `--ignore a --ignore b` and `--ignore a,b` both yield {a, b}.
type globList []string

func (g *globList) String() string { return strings.Join(*g, ",") }

func (g *globList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*g = append(*g, part)
		}
	}
	return nil
}

func main() {
	err := runScanner(os.Args[1:], os.Stdout)
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errNewSubprocessor):
		fmt.Fprintf(os.Stderr, "diasso-scan: %v\n", err)
		os.Exit(3)
	case errors.Is(err, errEnding):
		fmt.Fprintf(os.Stderr, "diasso-scan: %v\n", err)
		os.Exit(4)
	default:
		fmt.Fprintf(os.Stderr, "diasso-scan: %v\n", err)
		os.Exit(1)
	}
}
