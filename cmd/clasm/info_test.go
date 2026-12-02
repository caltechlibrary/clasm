package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/caltechlibrary/clasm"
	"github.com/caltechlibrary/clasm/internal/workflow"
)

// info runs clasm's informational forms the way main does.
func info(flags clasm.InfoFlags, args ...string) (handled bool, code int, out, errOut string) {
	var o, e bytes.Buffer
	handled, code = infoCommand("clasm", flags, args, &o, &e)
	return handled, code, o.String(), e.String()
}

func TestInfoCommand_WordFormsMatchFlagForms(t *testing.T) {
	for _, c := range []struct {
		word  string
		flags clasm.InfoFlags
	}{
		{"help", clasm.InfoFlags{Help: true}},
		{"version", clasm.InfoFlags{Version: true}},
		{"license", clasm.InfoFlags{License: true}},
	} {
		fh, fc, fo, fe := info(c.flags)
		wh, wc, wo, we := info(clasm.InfoFlags{}, c.word)
		if !fh || !wh || fc != wc || fo != wo || fe != we || fc != 0 || fo == "" {
			t.Errorf("%s: flag (%v %d %.40q %q) and word (%v %d %.40q %q) must match and succeed", c.word, fh, fc, fo, fe, wh, wc, wo, we)
		}
	}
}

func TestInfoCommand_HelpIsTheGeneralPageAndTopicsAreTheDomains(t *testing.T) {
	_, _, general, _ := info(clasm.InfoFlags{}, "help")
	if !strings.HasPrefix(general, "%clasm(1) user manual | version "+clasm.Version) {
		t.Fatalf("clasm help is not the general man page: %.80q", general)
	}
	if strings.Contains(general, "clasm-compute") || strings.Contains(general, "exit-codes") {
		t.Error("the general page should not list the other chapters")
	}
	for _, d := range workflow.DomainCLISlugs() {
		for _, c := range [][]string{{"help", d}} {
			handled, code, out, errOut := info(clasm.InfoFlags{}, c...)
			if !handled || code != 0 || errOut != "" || !strings.HasPrefix(out, "%clasm-"+d+"(1) ") {
				t.Errorf("clasm help %s: handled=%v code=%d err=%q out=%.60q", d, handled, code, errOut, out)
			}
		}
		_, _, viaFlag, _ := info(clasm.InfoFlags{Help: true}, d)
		_, _, viaWord, _ := info(clasm.InfoFlags{}, "help", d)
		if viaFlag != viaWord {
			t.Errorf("-help %s and help %s differ", d, d)
		}
	}
}

func TestInfoCommand_UnknownTopicIsAUsageError(t *testing.T) {
	handled, code, out, errOut := info(clasm.InfoFlags{}, "help", "nonesuch")
	if !handled || code != 2 || out != "" || !strings.Contains(errOut, `"nonesuch"`) || !strings.Contains(errOut, "exit-codes") {
		t.Errorf("handled=%v code=%d out=%q err=%q", handled, code, out, errOut)
	}
}

func TestInfoCommand_OtherArgumentsAreLeftToTheDispatcher(t *testing.T) {
	for _, args := range [][]string{nil, {"compute"}, {"iam", "show-roles"}} {
		if handled, _, out, errOut := info(clasm.InfoFlags{}, args...); handled || out != "" || errOut != "" {
			t.Errorf("%v: should not be handled", args)
		}
	}
}

// help, version and license are reserved: no domain or action may use them, so the
// dispatcher can never mistake one for the other.
func TestReservedWordsAreNotDomainsOrActions(t *testing.T) {
	for _, w := range []string{"help", "version", "license"} {
		if workflow.DomainCLISlugExists(w) {
			t.Errorf("%q is a domain", w)
		}
		for _, d := range workflow.DomainCLISlugs() {
			if workflow.LeafCLISlugExists(d, w) {
				t.Errorf("%q is an action under %s", w, d)
			}
		}
	}
}

// The pages are what `clasm help DOMAIN` prints, so they must not drift from the code:
// every domain has a page and the page names every action the domain has.
func TestHelpPages_EveryDomainHasAPageNamingItsActions(t *testing.T) {
	for _, d := range workflow.DomainCLISlugs() {
		topic, ok := clasm.FindTopic("clasm", d)
		if !ok {
			t.Errorf("domain %s has no help page (help/clasm-%s.1.md)", d, d)
			continue
		}
		if topic.Section != 1 {
			t.Errorf("%s: a domain page is section 1, got %d", d, topic.Section)
		}
		text := topic.Text(clasm.Version, clasm.ReleaseDate, clasm.ReleaseHash)
		for _, leaf := range workflow.LeafCLISlugs(d) {
			if !strings.Contains(text, leaf) {
				t.Errorf("clasm help %s does not mention the action %s", d, leaf)
			}
		}
	}
	for _, name := range []string{"cli", "exit-codes"} {
		if tp, ok := clasm.FindTopic("clasm", name); !ok || tp.Section != 7 {
			t.Errorf("clasm help %s should be a section 7 page", name)
		}
	}
}

// Every topic is either a domain or one of the two concept pages; nothing is orphaned.
func TestHelpPages_NoOrphanTopics(t *testing.T) {
	for _, name := range clasm.TopicNames("clasm") {
		if name == "cli" || name == "exit-codes" || workflow.DomainCLISlugExists(name) {
			continue
		}
		t.Errorf("help page %q is neither a domain nor a concept page", name)
	}
}

func TestHelpPages_ExitCodesPageNamesEveryCode(t *testing.T) {
	topic, _ := clasm.FindTopic("clasm", "exit-codes")
	text := topic.Text(clasm.Version, clasm.ReleaseDate, clasm.ReleaseHash)
	for _, code := range []string{"\n0\n", "\n1\n", "\n2\n", "\n65\n", "\n66\n", "\n69\n", "\n70\n", "\n75\n", "\n78\n"} {
		if !strings.Contains(text, code) {
			t.Errorf("exit-codes page lacks the term %q", strings.TrimSpace(code))
		}
	}
}

// The general page documents the word forms and the topic argument.
func TestInfoCommand_GeneralPageDocumentsTheWordForms(t *testing.T) {
	_, _, general, _ := info(clasm.InfoFlags{}, "help")
	var syn, opts string
	for _, part := range strings.Split(general, "\n# ") {
		switch {
		case strings.HasPrefix(part, "SYNOPSIS"):
			syn = part
		case strings.HasPrefix(part, "OPTIONS"):
			opts = part
		}
	}
	for _, want := range []string{"help [TOPIC]", "version", "license"} {
		if !strings.Contains(syn, want) {
			t.Errorf("SYNOPSIS lacks %q:\n%s", want, syn)
		}
	}
	if !strings.Contains(opts, "-help [TOPIC]") || !strings.Contains(opts, "reserved") {
		t.Errorf("OPTIONS should document -help [TOPIC] and the reserved words:\n%s", opts)
	}
}
