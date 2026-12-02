package main

import (
	"io"
	"strings"

	"github.com/caltechlibrary/clasm"
)

// infoCommand answers the informational forms: -help (also --help and -h), -version
// and -license (also with two dashes), and their word forms help, version and license
// (reserved in every tool we build). `help TOPIC` prints the page of a verb or of a
// concept (verbs, restore, preflight, sizing, exit-codes). handled is false when the
// command line is a verb.
func infoCommand(appName string, args []string, out, errOut io.Writer) (handled bool, code int) {
	var flags clasm.InfoFlags
	if len(args) > 0 {
		switch strings.TrimLeft(args[0], "-") {
		case "help", "h":
			if args[0] != "help" {
				flags.Help, args = true, args[1:]
			}
		case "version":
			if args[0] != "version" {
				flags.Version, args = true, args[1:]
			}
		case "license":
			if args[0] != "license" {
				flags.License, args = true, args[1:]
			}
		}
	}
	return clasm.RunInfo(clasm.InfoRequest{
		App:         appName,
		Command:     "clmpm",
		General:     clasm.FmtHelp(helpText, appName, clasm.Version, clasm.ReleaseDate, clasm.ReleaseHash),
		Version:     clasm.Version,
		ReleaseDate: clasm.ReleaseDate,
		ReleaseHash: clasm.ReleaseHash,
		License:     clasm.LicenseText,
	}, flags, args, out, errOut)
}
