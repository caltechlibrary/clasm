package clasm

import (
	"strings"
	"testing"
)

// Topic pages live in help/ as pandoc man-page source named
// <command>-<topic>.<section>.md (clasm-compute.1.md, clasm-exit-codes.7.md).

func TestTopics_AreParsedFromTheirFileNames(t *testing.T) {
	for _, command := range []string{"clasm", "clmpm"} {
		topics := Topics(command)
		if len(topics) == 0 {
			t.Fatalf("no topic pages for %s", command)
		}
		prev := ""
		for _, tp := range topics {
			if tp.Command != command {
				t.Errorf("%s: topic %q belongs to %q", command, tp.Name, tp.Command)
			}
			if tp.Section != 1 && tp.Section != 7 {
				t.Errorf("%s %s: section %d, want 1 (a subcommand) or 7 (a concept)", command, tp.Name, tp.Section)
			}
			if tp.Name <= prev {
				t.Errorf("%s: topics are not sorted and unique at %q after %q", command, tp.Name, prev)
			}
			prev = tp.Name
		}
	}
}

func TestTopics_FindAndNames(t *testing.T) {
	names := TopicNames("clmpm")
	if len(names) == 0 {
		t.Fatal("no clmpm topic names")
	}
	tp, ok := FindTopic("clmpm", names[0])
	if !ok || tp.Name != names[0] {
		t.Fatalf("FindTopic(clmpm, %q) = %+v, %v", names[0], tp, ok)
	}
	if _, ok := FindTopic("clmpm", "no-such-topic"); ok {
		t.Error("FindTopic found a topic that does not exist")
	}
	if _, ok := FindTopic("clasm", ""); ok {
		t.Error("the empty name is the general page, not a topic")
	}
	if _, ok := FindTopic("nosuchcommand", names[0]); ok {
		t.Error("a topic is only found under its own command")
	}
}

func TestTopics_EveryPageIsAManPageForItsOwnName(t *testing.T) {
	for _, command := range []string{"clasm", "clmpm"} {
		for _, tp := range Topics(command) {
			src := tp.Text("0.0.0", "2026-01-01", "abc1234")
			lines := strings.Split(src, "\n")
			want := "%" + command + "-" + tp.Name + "(" + string(rune('0'+tp.Section)) + ") user manual | version 0.0.0 abc1234"
			if lines[0] != want {
				t.Errorf("%s-%s: first line %q, want %q", command, tp.Name, lines[0], want)
			}
			if !strings.HasPrefix(lines[1], "% ") || lines[2] != "% 2026-01-01" {
				t.Errorf("%s-%s: lines 2 and 3 should be the author and the date, got %q %q", command, tp.Name, lines[1], lines[2])
			}
			for _, h := range []string{"# NAME", "# DESCRIPTION"} {
				if !strings.Contains(src, "\n"+h+"\n") {
					t.Errorf("%s-%s: missing %q", command, tp.Name, h)
				}
			}
			if strings.Contains(src, "{version}") || strings.Contains(src, "{release_hash}") || strings.Contains(src, "{release_date}") {
				t.Errorf("%s-%s: an unfilled placeholder remains", command, tp.Name)
			}
			if strings.Contains(src, "SEE ALSO") && !strings.Contains(src, command+"(1)") {
				t.Errorf("%s-%s: SEE ALSO should point back to %s(1)", command, tp.Name, command)
			}
		}
	}
}

// help, version and license are reserved words in every tool we build.
func TestReservedWords(t *testing.T) {
	for _, w := range []string{"help", "version", "license"} {
		if !IsReservedWord(w) {
			t.Errorf("%q should be reserved", w)
		}
	}
	for _, w := range []string{"", "compute", "-help", "Help", "list-instances"} {
		if IsReservedWord(w) {
			t.Errorf("%q should not be reserved", w)
		}
	}
	for _, command := range []string{"clasm", "clmpm"} {
		for _, name := range TopicNames(command) {
			if IsReservedWord(name) {
				t.Errorf("%s: topic %q uses a reserved word", command, name)
			}
		}
	}
}

func runInfo(flags InfoFlags, args ...string) (handled bool, code int, out, errOut string) {
	var o, e strings.Builder
	handled, code = RunInfo(InfoRequest{
		App: "clmpm", Command: "clmpm", General: "GENERAL PAGE",
		Version: "1.2.3", ReleaseDate: "2026-01-01", ReleaseHash: "abc1234", License: "THE LICENSE",
	}, flags, args, &o, &e)
	return handled, code, o.String(), e.String()
}

func TestRunInfo_NothingToDo(t *testing.T) {
	for _, args := range [][]string{nil, {"list-instances"}, {"compute", "x"}} {
		if handled, _, out, errOut := runInfo(InfoFlags{}, args...); handled || out != "" || errOut != "" {
			t.Errorf("args %v: handled=%v out=%q err=%q, want untouched", args, handled, out, errOut)
		}
	}
}

// The word forms behave exactly like the flags: same output, same exit code.
func TestRunInfo_WordFormsMatchFlagForms(t *testing.T) {
	cases := []struct {
		word  string
		flags InfoFlags
	}{
		{"help", InfoFlags{Help: true}},
		{"version", InfoFlags{Version: true}},
		{"license", InfoFlags{License: true}},
	}
	for _, c := range cases {
		fh, fc, fo, fe := runInfo(c.flags)
		wh, wc, wo, we := runInfo(InfoFlags{}, c.word)
		if !fh || !wh || fc != wc || fo != wo || fe != we {
			t.Errorf("%s: flag (%v %d %q %q) differs from word (%v %d %q %q)", c.word, fh, fc, fo, fe, wh, wc, wo, we)
		}
		if fc != 0 || fo == "" {
			t.Errorf("%s: want exit 0 and output, got %d %q", c.word, fc, fo)
		}
	}
}

func TestRunInfo_Outputs(t *testing.T) {
	_, _, out, _ := runInfo(InfoFlags{}, "help")
	if out != "GENERAL PAGE\n" {
		t.Errorf("help with no topic = %q, want the general page only", out)
	}
	_, _, out, _ = runInfo(InfoFlags{}, "version")
	if out != "clmpm 1.2.3 abc1234\n" {
		t.Errorf("version = %q", out)
	}
	_, _, out, _ = runInfo(InfoFlags{}, "license")
	if out != "THE LICENSE\n" {
		t.Errorf("license = %q", out)
	}
}

func TestRunInfo_HelpTopic(t *testing.T) {
	name := TopicNames("clmpm")[0]
	for _, c := range []struct {
		flags InfoFlags
		args  []string
	}{
		{InfoFlags{}, []string{"help", name}},
		{InfoFlags{Help: true}, []string{name}},
	} {
		handled, code, out, errOut := runInfo(c.flags, c.args...)
		if !handled || code != 0 || errOut != "" {
			t.Fatalf("%v %v: handled=%v code=%d err=%q", c.flags, c.args, handled, code, errOut)
		}
		if !strings.HasPrefix(out, "%clmpm-"+name+"(") || !strings.Contains(out, "version 1.2.3 abc1234") {
			t.Errorf("%v %v: not the %s page: %.80q", c.flags, c.args, name, out)
		}
	}
}

func TestRunInfo_UnknownTopicIsAUsageErrorNamingTheTopics(t *testing.T) {
	for _, args := range [][]string{{"help", "nonesuch"}, {"-help-topic-via-flag", "nonesuch"}} {
		flags := InfoFlags{}
		if args[0] != "help" {
			flags, args = InfoFlags{Help: true}, args[1:]
		}
		handled, code, out, errOut := runInfo(flags, args...)
		if !handled || code != 2 || out != "" {
			t.Fatalf("%v: handled=%v code=%d out=%q, want a usage error (2) and no stdout", args, handled, code, out)
		}
		if !strings.Contains(errOut, `"nonesuch"`) {
			t.Errorf("stderr should name the topic asked for: %q", errOut)
		}
		for _, n := range TopicNames("clmpm") {
			if !strings.Contains(errOut, n) {
				t.Errorf("stderr should list the valid topic %q: %q", n, errOut)
			}
		}
	}
}

func TestRunInfo_TooManyOrUnwantedArgumentsAreUsageErrors(t *testing.T) {
	name := TopicNames("clmpm")[0]
	for _, c := range []struct {
		flags InfoFlags
		args  []string
	}{
		{InfoFlags{}, []string{"help", name, name}},
		{InfoFlags{}, []string{"version", "x"}},
		{InfoFlags{}, []string{"license", "x"}},
		{InfoFlags{Version: true}, []string{"x"}},
		{InfoFlags{License: true}, []string{"x"}},
	} {
		handled, code, out, _ := runInfo(c.flags, c.args...)
		if !handled || code != 2 || out != "" {
			t.Errorf("%v %v: handled=%v code=%d out=%q, want a usage error", c.flags, c.args, handled, code, out)
		}
	}
}
