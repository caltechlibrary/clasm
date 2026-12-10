package workflow

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/caltechlibrary/clasm/internal/tui"
)

// guardAround wraps the real pickComparable field (newMenuSelect) in the same
// guard runMenuField uses, so the tests render what a user sees.
func guardAround(t *testing.T, n int) (*quitKeyGuard, []string) {
	t.Helper()
	labels := make([]string, n)
	for i := range labels {
		labels[i] = fmt.Sprintf("option-%02d", i+1)
	}
	var picked string
	field := newMenuSelect("Pick one", "A description.", labels, func(s string) string { return s }, &picked)
	keymap := menuQuitKeyMap()
	form := huh.NewForm(huh.NewGroup(field)).WithKeyMap(keymap).WithTheme(tui.Theme())
	form.SubmitCmd = tea.Quit
	form.CancelCmd = tea.Quit
	return &quitKeyGuard{Form: form, setQuitEnabled: keymap.Quit.SetEnabled, filtering: func() bool { return false }}, labels
}

// visible counts how many of the labels appear in the rendered view.
func visible(view string, labels []string) int {
	n := 0
	for _, l := range labels {
		if strings.Contains(view, l) {
			n++
		}
	}
	return n
}

// A list of 12 (Tag Management's kind picker) used to show only 10 on any
// terminal, because pickComparable capped every list over 10 rows at 10
// whatever the window; the other two sat behind a scroll nobody expected
// (found 2026-10-19). On a window tall enough for all 12 it must show all 12.
func TestMenuSelect_TallTerminalShowsEveryOptionOfAMidSizedList(t *testing.T) {
	guard, labels := guardAround(t, 12)
	m, _ := guard.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	guard = m.(*quitKeyGuard)
	if got := visible(guard.View().Content, labels); got != 12 {
		t.Errorf("12 options at terminal height 40: %d visible, want all 12\n%s", got, guard.View().Content)
	}
}

// A long, unbounded list (an account's buckets) uses the window it has, not a
// fixed 10 rows, and still never renders taller than the terminal.
func TestMenuSelect_LongListWindowsToTheTerminal(t *testing.T) {
	guard, labels := guardAround(t, 75)
	m, _ := guard.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	guard = m.(*quitKeyGuard)
	view := guard.View().Content
	if got := visible(view, labels); got <= 10 {
		t.Errorf("75 options at terminal height 40: only %d visible, want the window used (well over 10)", got)
	}
	if total := strings.Count(view, "\n") + 1 + 1; total > 40 {
		t.Errorf("rendered %d lines (hint included) in a 40-line terminal", total)
	}
}

// On a short window the list still fits the terminal and scrolls.
func TestMenuSelect_ShortTerminalStillFits(t *testing.T) {
	for _, height := range []int{8, 12, 16} {
		guard, labels := guardAround(t, 12)
		m, _ := guard.Update(tea.WindowSizeMsg{Width: 80, Height: height})
		guard = m.(*quitKeyGuard)
		view := guard.View().Content
		if total := strings.Count(view, "\n") + 1 + 1; total > height {
			t.Errorf("terminal height %d: rendered %d lines (hint included), taller than the terminal\n%s", height, total, view)
		}
		if visible(view, labels) == 0 {
			t.Errorf("terminal height %d: no option visible at all\n%s", height, view)
		}
	}
}

// A short list is unaffected: every option shows, nothing scrolls.
func TestMenuSelect_ShortListShowsEverything(t *testing.T) {
	guard, labels := guardAround(t, 4)
	m, _ := guard.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	guard = m.(*quitKeyGuard)
	if got := visible(guard.View().Content, labels); got != 4 {
		t.Errorf("4 options: %d visible, want 4", got)
	}
}
