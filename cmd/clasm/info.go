package main

import (
	"io"

	"github.com/caltechlibrary/clasm"
)

// infoCommand answers -help, -version and -license and their word forms (help,
// version, license), and `help TOPIC`, which prints a domain's or a concept's page.
// handled is false when the command line asks for none of them.
func infoCommand(appName string, flags clasm.InfoFlags, args []string, out, errOut io.Writer) (handled bool, code int) {
	return clasm.RunInfo(clasm.InfoRequest{
		App:         appName,
		Command:     "clasm",
		General:     clasm.FmtHelp(clasm.ClasmHelpText, appName, clasm.Version, clasm.ReleaseDate, clasm.ReleaseHash),
		Version:     clasm.Version,
		ReleaseDate: clasm.ReleaseDate,
		ReleaseHash: clasm.ReleaseHash,
		License:     clasm.LicenseText,
	}, flags, args, out, errOut)
}
