package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestFilterableWindowHeight_DescriptionCostsTwoRowsLikeHeader(t *testing.T) {
	base := filterableWindowHeight(24, false, false)
	withHeader := filterableWindowHeight(24, true, false)
	withDescription := filterableWindowHeight(24, false, true)
	withBoth := filterableWindowHeight(24, true, true)

	if base-withHeader != headerChromeRows {
		t.Errorf("header cost = %d rows, want %d", base-withHeader, headerChromeRows)
	}
	if base-withDescription != descriptionChromeRows {
		t.Errorf("description cost = %d rows, want %d", base-withDescription, descriptionChromeRows)
	}
	if base-withBoth != headerChromeRows+descriptionChromeRows {
		t.Errorf("header+description cost = %d rows, want %d", base-withBoth, headerChromeRows+descriptionChromeRows)
	}
}

func TestFilterableWindowHeight_NeverBelowMinimum(t *testing.T) {
	got := filterableWindowHeight(1, true, true)
	if got != minListViewRows {
		t.Errorf("got %d, want the floor %d", got, minListViewRows)
	}
}

// bubbletea v2 names the space bar "space" in KeyPressMsg.String(); a
// filter typed with a space in it must still get the space (from Text).
func TestFilterState_TypingASpaceIsLiteralInput(t *testing.T) {
	f := newFilterState([]string{"foo bar", "foobar"})
	f.filtering = true
	for _, r := range "foo" {
		f.handleFilterKey(key(r))
	}
	f.handleFilterKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if f.filter != "foo " {
		t.Fatalf("filter = %q, want %q", f.filter, "foo ")
	}
	if len(f.visible) != 1 || f.visible[0] != 0 {
		t.Errorf("visible = %v, want only row 0", f.visible)
	}
}
