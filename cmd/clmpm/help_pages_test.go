package main

import (
	"flag"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/caltechlibrary/clasm"
)

// `clmpm help TOPIC` prints one page: a verb's, or a concept's (verbs, restore,
// preflight, sizing, exit-codes). The pages are man pages that ship with the
// program, so they must not drift from the verbs table.

var conceptPages = []string{"exit-codes", "preflight", "restore", "sizing", "verbs"}

func TestHelpWords_MatchTheirFlagForms(t *testing.T) {
	for _, c := range []struct{ word, flag string }{
		{"help", "-help"}, {"version", "-version"}, {"license", "-license"},
		{"help", "--help"}, {"version", "--version"}, {"license", "--license"}, {"help", "-h"},
	} {
		wc, wo, we := do(t, newMP(), nil, c.word)
		fc, fo, fe := do(t, newMP(), nil, c.flag)
		if wc != fc || wo != fo || we != fe || wc != 0 || wo == "" {
			t.Errorf("%s (%d %.40q %q) must match %s (%d %.40q %q) and succeed", c.word, wc, wo, we, c.flag, fc, fo, fe)
		}
	}
}

func TestHelpWords_HelpWithNoTopicIsTheGeneralPageOnly(t *testing.T) {
	_, out, _ := do(t, newMP(), nil, "help")
	if !strings.HasPrefix(out, "%clmpm") || !strings.Contains(strings.SplitN(out, "\n", 2)[0], "(1) user manual | version ") || strings.HasPrefix(out, "%clmpm-") {
		t.Fatalf("not the general page: %.80q", out)
	}
	for _, other := range []string{"clmpm-exit-codes", "clmpm-sizing(7)", "Other chapters"} {
		if strings.Contains(out, other) {
			t.Errorf("the general page should not point at other chapters, found %q", other)
		}
	}
}

func TestHelpTopics_EveryVerbAndConceptHasAPage(t *testing.T) {
	for _, name := range append(verbNames(), conceptPages...) {
		for _, args := range [][]string{{"help", name}, {"-help", name}} {
			code, out, errOut := do(t, newMP(), nil, args...)
			want := "%clmpm-" + name + "("
			if code != 0 || errOut != "" || !strings.HasPrefix(out, want) {
				t.Errorf("clmpm %v: code=%d err=%q out=%.60q, want a page starting %q", args, code, errOut, out, want)
			}
		}
	}
}

func TestHelpTopics_NoOrphanPages(t *testing.T) {
	ok := map[string]bool{}
	for _, n := range append(verbNames(), conceptPages...) {
		ok[n] = true
	}
	for _, n := range clasm.TopicNames("clmpm") {
		if !ok[n] {
			t.Errorf("page %q is neither a verb nor a concept page", n)
		}
	}
}

func TestHelpTopics_UnknownTopicIsAUsageErrorListingTheTopics(t *testing.T) {
	m := newMP()
	code, out, errOut := do(t, m, nil, "help", "nonesuch")
	if code != 2 || out != "" || !strings.Contains(errOut, `"nonesuch"`) || !strings.Contains(errOut, "restore-sql") || !strings.Contains(errOut, "exit-codes") {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if len(m.calls) != 0 {
		t.Errorf("multipass must not run: %v", m.calls)
	}
}

func TestHelpTopics_VersionAndLicenseTakeNoArguments(t *testing.T) {
	for _, w := range []string{"version", "license", "-version", "-license"} {
		if code, out, _ := do(t, newMP(), nil, w, "x"); code != 2 || out != "" {
			t.Errorf("%s x: code=%d out=%q, want a usage error", w, code, out)
		}
	}
}

func TestReserved_NoVerbIsAReservedWord(t *testing.T) {
	for name := range verbs {
		if clasm.IsReservedWord(name) {
			t.Errorf("verb %q is a reserved word", name)
		}
	}
}

func verbNames() []string {
	var names []string
	for n := range verbs {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func verbPage(t *testing.T, name string) string {
	t.Helper()
	code, out, _ := do(t, newMP(), nil, "help", name)
	if code != 0 {
		t.Fatalf("help %s exited %d", name, code)
	}
	return out
}

// The SYNOPSIS is the verb's own usage line, and the OPTIONS document every flag the
// usage line shows and name only flags the verb really has.
func TestVerbPages_SynopsisAndOptionsMatchTheVerb(t *testing.T) {
	flagRe := regexp.MustCompile(`(?m)^-([a-z][a-z-]*)`)
	usageFlagRe := regexp.MustCompile(`-([a-z][a-z-]*)`)
	for name, h := range verbs {
		page := verbPage(t, name)
		synopsis := strings.TrimSpace(section(t, page, "SYNOPSIS"))
		want := strings.TrimSpace("clmpm " + name + " [-text|-json] " + h.usage)
		if synopsis != want {
			t.Errorf("%s: SYNOPSIS %q, want %q", name, synopsis, want)
		}
		options := section(t, page, "OPTIONS")
		documented := map[string]bool{}
		for _, m := range flagRe.FindAllStringSubmatch(options, -1) {
			documented[m[1]] = true
		}
		// "-text, -json" is one term; the second name is not at a line start.
		for _, m := range regexp.MustCompile(`, -([a-z][a-z-]*)`).FindAllStringSubmatch(options, -1) {
			documented[m[1]] = true
		}
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		fs.SetOutput(&strings.Builder{})
		fs.Bool("json", false, "")
		fs.Bool("text", false, "")
		if h.flags != nil {
			h.flags(fs, &options0)
		}
		for _, m := range usageFlagRe.FindAllStringSubmatch(h.usage, -1) {
			if !documented[m[1]] {
				t.Errorf("%s: the usage line shows -%s but OPTIONS does not document it", name, m[1])
			}
		}
		for f := range documented {
			if fs.Lookup(f) == nil {
				t.Errorf("%s: OPTIONS documents -%s, which the verb does not have", name, f)
			}
		}
	}
}

var options0 options

// Every example in a verb page must be valid for the verb it names.
func TestVerbPages_EveryExampleParses(t *testing.T) {
	for name := range verbs {
		page := verbPage(t, name)
		ex := section(t, page, "EXAMPLES")
		n := 0
		for _, line := range strings.Split(ex, "\n") {
			if !strings.HasPrefix(line, "    clmpm ") {
				continue
			}
			n++
			checkExample(t, name+" page", line)
		}
		if n == 0 {
			t.Errorf("%s: no example", name)
		}
	}
	for _, name := range append([]string{}, conceptPages...) {
		ex := section(t, verbPage(t, name), "EXAMPLES")
		for _, line := range strings.Split(ex, "\n") {
			if strings.HasPrefix(line, "    clmpm ") {
				checkExample(t, name+" page", line)
			}
		}
	}
}

func checkExample(t *testing.T, where, line string) {
	t.Helper()
	words := strings.Fields(strings.TrimPrefix(line, "    clmpm "))
	if words[0] == "help" {
		return
	}
	h, ok := verbs[words[0]]
	if !ok {
		t.Errorf("%s: example %q names no verb", where, line)
		return
	}
	fs := flag.NewFlagSet(words[0], flag.ContinueOnError)
	fs.SetOutput(&strings.Builder{})
	fs.Bool("json", false, "")
	fs.Bool("text", false, "")
	if h.flags != nil {
		h.flags(fs, &options{})
	}
	if err := fs.Parse(words[1:]); err != nil {
		t.Errorf("%s: example %q: %v", where, line, err)
		return
	}
	if fs.NArg() < h.minArgs || fs.NArg() > h.maxArgs {
		t.Errorf("%s: example %q: %d arguments after the options, want %d to %d", where, line, fs.NArg(), h.minArgs, h.maxArgs)
	}
}

// Every verb is named in the verbs page and in the restore page only when it is part
// of the restore.
func TestConceptPages_VerbsPageNamesEveryVerb(t *testing.T) {
	page := verbPage(t, "verbs")
	for name := range verbs {
		if !strings.Contains(page, "\n"+name) {
			t.Errorf("the verbs page does not list %s", name)
		}
	}
}

func TestConceptPages_ExitCodesPageNamesEveryCode(t *testing.T) {
	page := verbPage(t, "exit-codes")
	for _, c := range []int{exitOK, exitNegative, exitUsage, exitData, exitNoInput, exitUnavailable, exitInternal, exitTempFail, exitConfig} {
		if !strings.Contains(page, "\n"+strconv.Itoa(c)+"\n") {
			t.Errorf("the exit-codes page lacks code %d", c)
		}
	}
}

// The general page documents the word forms and the topic argument, without listing
// the other pages.
func TestHelpWords_GeneralPageDocumentsThem(t *testing.T) {
	help := helpText2(t)
	syn := section(t, help, "SYNOPSIS")
	for _, want := range []string{"help [TOPIC]", "version", "license"} {
		if !strings.Contains(syn, want) {
			t.Errorf("SYNOPSIS lacks %q:\n%s", want, syn)
		}
	}
	opts := section(t, help, "OPTIONS")
	if !strings.Contains(opts, "-help [TOPIC]") || !strings.Contains(opts, "reserved") {
		t.Errorf("OPTIONS should document -help [TOPIC] and that the words are reserved:\n%s", opts)
	}
}
