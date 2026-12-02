package clasm

import (
	"embed"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Topic pages are pandoc man-page source kept in help/, one file per page,
// named <command>-<topic>.<section>.md: clasm-compute.1.md is `clasm help
// compute` and the man page clasm-compute(1); clasm-exit-codes.7.md is
// `clasm help exit-codes` and clasm-exit-codes(7). A subcommand's page is in
// section 1 and a concept's in section 7, the way git names git-commit(1) and
// gitcli(7). `make build` writes each one into docs/ and man/.
//
//go:embed help/*.md
var helpFS embed.FS

// Topic is one help page.
type Topic struct {
	Command string // clasm or clmpm
	Name    string // compute, exit-codes, list-instances
	Section int    // 1 or 7
	source  string
}

// Topics returns the help pages of one command, sorted by name.
func Topics(command string) []Topic {
	entries, err := helpFS.ReadDir("help")
	if err != nil {
		return nil
	}
	var topics []Topic
	for _, e := range entries {
		base := strings.TrimSuffix(e.Name(), ".md")
		dot := strings.LastIndex(base, ".")
		dash := strings.Index(base, "-")
		if dot < 0 || dash < 0 || dash > dot {
			continue
		}
		section, err := strconv.Atoi(base[dot+1:])
		if err != nil || base[:dash] != command {
			continue
		}
		src, err := helpFS.ReadFile("help/" + e.Name())
		if err != nil {
			continue
		}
		topics = append(topics, Topic{Command: command, Name: base[dash+1 : dot], Section: section, source: string(src)})
	}
	sort.Slice(topics, func(i, j int) bool { return topics[i].Name < topics[j].Name })
	return topics
}

// TopicNames returns the names of a command's help pages, sorted.
func TopicNames(command string) []string {
	var names []string
	for _, t := range Topics(command) {
		names = append(names, t.Name)
	}
	return names
}

// FindTopic returns the page for name under command. The empty name is the
// general page, which is the command's own, not a topic.
func FindTopic(command, name string) (Topic, bool) {
	if name == "" {
		return Topic{}, false
	}
	for _, t := range Topics(command) {
		if t.Name == name {
			return t, true
		}
	}
	return Topic{}, false
}

// Text is the page's source with the version, date and release hash filled in.
func (t Topic) Text(version, releaseDate, releaseHash string) string {
	return FmtHelp(t.source, t.Command, version, releaseDate, releaseHash)
}

// reservedWords are the words every tool we build keeps for its informational
// forms: `tool help` is `tool -help`, `tool version` is `tool -version` and
// `tool license` is `tool -license`. No domain, verb, subcommand or topic may
// use one.
var reservedWords = []string{"help", "version", "license"}

// IsReservedWord reports whether w is one of the reserved words.
func IsReservedWord(w string) bool {
	for _, r := range reservedWords {
		if w == r {
			return true
		}
	}
	return false
}

// InfoFlags are the informational flags a command parsed.
type InfoFlags struct {
	Help, License, Version bool
}

// InfoRequest is what RunInfo needs to know about the command.
type InfoRequest struct {
	App         string // the name the user typed, for messages
	Command     string // clasm or clmpm, to find the topic pages
	General     string // the general help page, already filled in
	Version     string
	ReleaseDate string
	ReleaseHash string
	License     string
}

// RunInfo answers the informational forms: -help, -version and -license and
// their word forms help, version and license (`tool help` is `tool -help`).
// `help` and `-help` take at most one argument, a topic; with none they print
// the general page, as man would. An unknown topic is a usage error (exit 2)
// that lists the valid topics. version and license take no argument. handled
// is false when args and flags ask for none of these and the caller carries on.
func RunInfo(r InfoRequest, f InfoFlags, args []string, out, errOut io.Writer) (handled bool, code int) {
	if !f.Help && !f.License && !f.Version && len(args) > 0 && IsReservedWord(args[0]) {
		switch args[0] {
		case "help":
			f.Help = true
		case "license":
			f.License = true
		case "version":
			f.Version = true
		}
		args = args[1:]
	}
	switch {
	case f.Help:
		switch len(args) {
		case 0:
			fmt.Fprintf(out, "%s\n", r.General)
			return true, 0
		case 1:
			t, ok := FindTopic(r.Command, args[0])
			if !ok {
				fmt.Fprintf(errOut, "%s: no help topic %q; the topics are: %s\n", r.App, args[0], strings.Join(TopicNames(r.Command), ", "))
				return true, 2
			}
			fmt.Fprintf(out, "%s\n", t.Text(r.Version, r.ReleaseDate, r.ReleaseHash))
			return true, 0
		}
		fmt.Fprintf(errOut, "%s: help takes at most one topic\n", r.App)
		return true, 2
	case f.License, f.Version:
		word := "version"
		if f.License {
			word = "license"
		}
		if len(args) > 0 {
			fmt.Fprintf(errOut, "%s: %s takes no arguments\n", r.App, word)
			return true, 2
		}
		if f.License {
			fmt.Fprintf(out, "%s\n", r.License)
		} else {
			fmt.Fprintf(out, "%s %s %s\n", r.App, r.Version, r.ReleaseHash)
		}
		return true, 0
	}
	return false, 0
}
