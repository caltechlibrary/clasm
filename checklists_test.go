package clasm

import (
	"os"
	"strings"
	"testing"
)

// docs/rdm-instance-checklists.md is hand written and names the clasm version
// it was checked against in its opening paragraph. This test fails when a
// release bumps Version without the checklists being re-read and re-stamped.

const checklistsFile = "docs/rdm-instance-checklists.md"

func TestChecklists_NameTheCurrentVersion(t *testing.T) {
	src, err := os.ReadFile(checklistsFile)
	if err != nil {
		t.Fatal(err)
	}
	// The opening paragraph is the first non-heading block of text.
	var opening string
	for _, block := range strings.Split(string(src), "\n\n") {
		b := strings.TrimSpace(block)
		if b != "" && !strings.HasPrefix(b, "#") && !strings.HasPrefix(b, "---") {
			opening = b
			break
		}
	}
	if want := "clasm v" + Version; !strings.Contains(opening, want) {
		t.Errorf("%s: opening paragraph must say %q (re-check the lists, then update it)", checklistsFile, want)
	}
}

func TestChecklists_HaveTheFourLists(t *testing.T) {
	src, err := os.ReadFile(checklistsFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{
		"## Standing up a v13 instance with the TUI",
		"## Standing up a v13 instance with the command line",
		"## Standing up a v14 instance with the TUI",
		"## Standing up a v14 instance with the command line",
	} {
		if !strings.Contains(string(src), "\n"+h+"\n") {
			t.Errorf("%s: missing heading %q", checklistsFile, h)
		}
	}
}
