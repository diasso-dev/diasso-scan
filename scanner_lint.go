package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/diasso-dev/diasso-scan/internal/scanner"
)

// errLint is returned by `lint` when it printed something.
var errLint = errors.New("the code calls a model that has ended or ends soon")

// runLint is `lint [PATH]`: no report files, only the lines to change. For MegaLinter, pre-commit and the like.
func runLint(args []string, stdout io.Writer) error {
	fset := flag.NewFlagSet("diasso-scan lint", flag.ContinueOnError)
	days := fset.Int("days", 90, "print models that end within this many `days`, or already ended")
	format := fset.String("format", "text", "text (file:line: message) or sarif")
	var ignore globList
	fset.Var(&ignore, "ignore", "skip paths that match this shell glob; repeatable and comma-separated")
	fset.Usage = func() {
		fmt.Fprint(fset.Output(), "Usage: diasso-scan lint [PATH] [flags]\n\nPrints the lines that call an AI model its vendor has stopped or stops soon. Writes no files. Exits 1 when there are any.\nTo scan a folder named lint, use ./lint.\n\nFlags:\n")
		fset.PrintDefaults()
	}
	root, given := ".", false
	for rest := args; ; {
		if err := fset.Parse(rest); err != nil {
			return err
		}
		if fset.NArg() == 0 {
			break
		}
		if given {
			return errors.New("lint: one path at most")
		}
		root, rest, given = fset.Arg(0), fset.Args()[1:], true
	}
	if *days < 0 || *format != "text" && *format != "sarif" {
		return errors.New("lint: --days needs 0 or more, --format needs text or sarif")
	}
	if err := ignore.check(); err != nil {
		return err
	}
	abs, err := scanRoot(root)
	if err != nil {
		return err
	}
	inv, err := scanner.Scan(abs, ignore)
	if err != nil {
		return err
	}
	inv.ToolVersion = buildVersion()
	n, err := scanner.WriteLint(stdout, inv, inGitRepo(abs), *days, *format == "sarif")
	if err != nil {
		return err
	}
	if inv.SizeLimited > 0 {
		fmt.Fprintf(os.Stderr, "diasso-scan: warning: %d file(s) over the size limits were skipped or cut short\n", inv.SizeLimited)
	}
	if n > 0 {
		return errLint
	}
	return nil
}
