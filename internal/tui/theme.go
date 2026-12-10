package tui

import (
	"image/color"
	"os"
	"sync"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"golang.org/x/term"
)

var (
	darkOnce sync.Once
	darkBG   = true
)

// isDarkBackground reports whether the terminal has a dark background,
// asked of the terminal once and only when both stdin and stdout are
// terminals (lipgloss v2 no longer picks a light or dark color for us the
// way v1's AdaptiveColor did). Anywhere else, and when the terminal does
// not answer, it is dark, which was v1's default too.
func isDarkBackground() bool {
	darkOnce.Do(func() {
		if term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
			darkBG = lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
		}
	})
	return darkBG
}

// accentFor is the one color every screen in clasm shares -- the
// indigo huh's own default ThemeCharm uses for focused titles/borders,
// reused here (not reinvented) so every screen traces back to the same
// accent regardless of which UI tier it's built on (DECISIONS.md,
// "Chrome standardization: one shared indigo accent via lipgloss"). The
// light and dark values are v1's AdaptiveColor pair.
func accentFor(isDark bool) color.Color {
	return lipgloss.LightDark(isDark)(lipgloss.Color("#5A56E0"), lipgloss.Color("#7571F9"))
}

// accentColor is the accent for the terminal's actual background.
func accentColor() color.Color { return accentFor(isDarkBackground()) }

// borderStyle renders box.go's box-drawing characters in the shared
// accent.
func borderStyle() lipgloss.Style { return lipgloss.NewStyle().Foreground(accentColor()) }

// titleStyle renders a box's title text (TopBorder) in the shared
// accent, bold -- the same treatment Theme gives a focused huh field's
// title, so a List/Picker/Manager screen's banner and a Menu-tier
// huh.Select's title read as the same visual element.
func titleStyle() lipgloss.Style { return lipgloss.NewStyle().Foreground(accentColor()).Bold(true) }

// Theme returns the huh.Theme every huh.NewForm(...) in clasm uses
// (DESIGN.md, "Chrome Standardization: A Shared lipgloss Palette"): a
// restrained subset of huh.ThemeCharm carrying only the shared indigo
// accent -- applied to focused titles, borders, the selection
// indicator/marker, and the confirm/submit button -- deliberately
// omitting ThemeCharm's fuchsia highlight, cream backgrounds, and
// green/red confirm-button colors, which suit a colorful consumer CLI
// better than an internal ops tool. Every clasm form is a single field
// in a single group (no multi-field forms exist in this codebase), so
// the blurred-state styling below is mostly theoretical, but is set to
// the same conventional shape huh's own themes use (hide the border)
// for correctness.
//
// Focused.Base gets a full four-sided lipgloss.NormalBorder() -- the
// same ┌─┐│ │└─┘ characters box.go draws -- replacing huh.ThemeBase's
// default left-only ThickBorder bar, so a huh field and a Picker/List/
// Manager screen read as the same kind of window, not two different
// visual languages (DECISIONS.md, "huh fields get a full box border to
// match tui's chrome"). Padding(0, 1) replaces ThemeBase's PaddingLeft
// (1) (which existed only to clear that one left bar) with balanced
// left/right breathing room, matching box.go's BoxLine's own "│
// content │" convention.
func Theme() huh.Theme { return huh.ThemeFunc(themeStyles) }

// themeStyles builds the styles for Theme; huh v2 hands it whether the
// terminal background is dark.
func themeStyles(isDark bool) *huh.Styles {
	accentColor := accentFor(isDark)
	t := huh.ThemeBase(isDark)

	t.Focused.Base = t.Focused.Base.
		Border(lipgloss.NormalBorder()).
		BorderForeground(accentColor).
		Padding(0, 1)
	t.Focused.Card = t.Focused.Base
	t.Focused.Title = t.Focused.Title.Foreground(accentColor).Bold(true)
	t.Focused.NoteTitle = t.Focused.NoteTitle.Foreground(accentColor).Bold(true)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(accentColor)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(accentColor)
	t.Focused.SelectedPrefix = t.Focused.SelectedPrefix.Foreground(accentColor)
	t.Focused.FocusedButton = t.Focused.FocusedButton.Foreground(lipgloss.Color("255")).Background(accentColor)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(accentColor)
	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(accentColor)

	t.Blurred = t.Focused
	t.Blurred.Base = t.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	t.Blurred.Card = t.Blurred.Base

	t.Group.Title = t.Focused.Title
	return t
}

// SpinnerStyle returns the style a bubbles/spinner.Model should render
// its glyph in, so the one animated indicator in clasm (the progress
// ticker's inline spinner) uses the same shared accent as every box
// border and huh field (DESIGN.md, "Progress ticker becomes a real
// spinner").
func SpinnerStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(accentColor())
}
