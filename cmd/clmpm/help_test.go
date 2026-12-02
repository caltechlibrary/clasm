package main

import (
	"flag"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The help text is the man page (make build writes docs/clmpm.1.md from it and
// pandoc turns that into man/man1/clmpm.1), so it has to be pandoc source, and it
// must not drift from the verbs: every verb, every flag and every exit code the
// program has is documented, every example parses, and the mistakes the text warns
// about do what the text says (the TODO of 2026-11-20).

func helpText2(t *testing.T) string {
	t.Helper()
	code, out, _ := do(t, newMP(), nil, "-help")
	if code != 0 {
		t.Fatalf("-help exited %d", code)
	}
	return out
}

// section returns the text under a "# NAME" heading, up to the next "# " heading.
func section(t *testing.T, help, name string) string {
	t.Helper()
	marker := "\n# " + name + "\n"
	i := strings.Index(help, marker)
	if i < 0 {
		t.Fatalf("no %q section in the help:\n%s", name, help)
	}
	rest := help[i+len(marker):]
	if j := strings.Index(rest, "\n# "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func TestHelp_IsAPandocManPageSource(t *testing.T) {
	help := helpText2(t)
	lines := strings.Split(help, "\n")
	if !strings.HasPrefix(lines[0], "%") || !strings.Contains(lines[0], "(1) user manual | version ") {
		t.Errorf("first line %q should be the pandoc title block, like clasm's", lines[0])
	}
	if !strings.HasPrefix(lines[1], "% ") || !strings.HasPrefix(lines[2], "% ") {
		t.Errorf("lines 2 and 3 should be the author and date: %q %q", lines[1], lines[2])
	}
	for _, s := range []string{"NAME", "SYNOPSIS", "DESCRIPTION", "VERBS", "OPTIONS", "SIZING A VIRTUAL MACHINE", "PRE-FLIGHT CHECKS", "EXIT STATUS", "EXAMPLES"} {
		section(t, help, s)
	}
}

func TestHelp_EveryVerbIsDocumentedAsATerm(t *testing.T) {
	verbsText := section(t, helpText2(t), "VERBS")
	for name := range verbs {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `\b`).MatchString(verbsText) {
			t.Errorf("verb %s has no entry in the VERBS section", name)
		}
	}
}

func TestHelp_EveryFlagIsDocumented(t *testing.T) {
	help := helpText2(t)
	seen := map[string]bool{}
	for name, h := range verbs {
		if h.flags == nil {
			continue
		}
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		h.flags(fs, &options{})
		fs.VisitAll(func(f *flag.Flag) { seen[f.Name] = true })
	}
	var missing []string
	for f := range seen {
		if !regexp.MustCompile(`(^|[^-\w])-` + regexp.QuoteMeta(f) + `\b`).MatchString(help) {
			missing = append(missing, "-"+f)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("flags with no mention in the help: %v", missing)
	}
}

func TestHelp_EveryExitCodeIsDocumented(t *testing.T) {
	exit := section(t, helpText2(t), "EXIT STATUS")
	for _, c := range []string{"0", "1", "2", "65", "66", "69", "70", "75", "78"} {
		if !regexp.MustCompile(`(?m)^` + c + `\s`).MatchString(exit) {
			t.Errorf("exit code %s has no line in the EXIT STATUS section:\n%s", c, exit)
		}
	}
}

func TestHelp_PreflightChecksAreAllNamed(t *testing.T) {
	pre := section(t, helpText2(t), "PRE-FLIGHT CHECKS")
	for _, check := range []string{"mail suppression", "no production credentials", "datacite registration blocked", "disk space", "application stopped"} {
		if !strings.Contains(pre, check) {
			t.Errorf("pre-flight check %q is not described", check)
		}
	}
}

func TestHelp_SizingStatesWhatACloudInitFileNeeds(t *testing.T) {
	// Collapse whitespace: where a line wraps is not what is being tested.
	sizing := strings.Join(strings.Fields(section(t, helpText2(t), "SIZING A VIRTUAL MACHINE")), " ")
	for _, want := range []string{"-cpus 4", "-disk 40G", "-memory", "16G", "No space left on device", "OpenSearch"} {
		if !strings.Contains(sizing, want) {
			t.Errorf("the sizing section should mention %q:\n%s", want, sizing)
		}
	}
}

// Every command line shown under EXAMPLES must be valid for the verb it names:
// the flags exist and come before the arguments, and the argument count fits.
func TestHelp_EveryExampleParses(t *testing.T) {
	ex := section(t, helpText2(t), "EXAMPLES")
	n := 0
	for _, line := range strings.Split(ex, "\n") {
		if !strings.HasPrefix(line, "    clmpm ") {
			continue
		}
		n++
		words := strings.Fields(strings.TrimPrefix(line, "    clmpm "))
		h, ok := verbs[words[0]]
		if !ok {
			t.Errorf("example %q names no verb", line)
			continue
		}
		fs := flag.NewFlagSet(words[0], flag.ContinueOnError)
		fs.SetOutput(&strings.Builder{})
		fs.Bool("json", false, "")
		fs.Bool("text", false, "")
		if h.flags != nil {
			h.flags(fs, &options{})
		}
		if err := fs.Parse(words[1:]); err != nil {
			t.Errorf("example %q: %v", line, err)
			continue
		}
		if fs.NArg() < h.minArgs || fs.NArg() > h.maxArgs {
			t.Errorf("example %q: %d arguments after the options, want %d to %d", line, fs.NArg(), h.minArgs, h.maxArgs)
		}
	}
	if n < 8 {
		t.Errorf("only %d examples; a worked example for the common tasks is the point of this section", n)
	}
}

// The help warns that an option after an argument is not an option. It is a usage
// error (exit 2), and nothing runs.
func TestHelp_AnOptionAfterAnArgumentIsAUsageError(t *testing.T) {
	m := newMP()
	code, _, errOut := do(t, m, nil, "restore-sql", "my-vm", "caltechauthors-v13", "-confirm")
	if code != 2 || !strings.Contains(errOut, "usage") {
		t.Errorf("code=%d err=%q, want a usage error (exit 2)", code, errOut)
	}
	if len(m.calls) != 0 {
		t.Errorf("multipass must not run: %v", m.calls)
	}
	if !strings.Contains(helpText2(t), "usage error") {
		t.Error("the help should say that this is a usage error")
	}
}

// A destructive verb is a dry run until -confirm, and the help says which verbs:
// each verb that takes -confirm has -confirm in its own entry (an entry is a block
// of lines up to the next blank line).
func TestHelp_NamesEveryVerbThatNeedsConfirm(t *testing.T) {
	blocks := strings.Split(section(t, helpText2(t), "VERBS"), "\n\n")
	entryOf := func(verb string) string {
		for _, b := range blocks {
			if strings.HasPrefix(strings.TrimSpace(b), verb+" ") || strings.TrimSpace(b) == verb || strings.HasPrefix(strings.TrimSpace(b), verb+"\n") {
				return b
			}
		}
		return ""
	}
	for name, h := range verbs {
		if h.flags == nil {
			continue
		}
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		h.flags(fs, &options{})
		if fs.Lookup("confirm") == nil {
			continue
		}
		entry := entryOf(name)
		if entry == "" {
			t.Errorf("verb %s has no entry", name)
		} else if !strings.Contains(entry, "-confirm") {
			t.Errorf("verb %s takes -confirm but its own entry does not say so:\n%s", name, entry)
		}
	}
}
