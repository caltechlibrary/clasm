package tui

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func TestTheme_NonNilAndCarriesSharedAccent(t *testing.T) {
	th := Theme()
	if th == nil {
		t.Fatal("Theme() returned nil")
	}
	for _, isDark := range []bool{true, false} {
		st := th.Theme(isDark)
		if st == nil {
			t.Fatalf("Theme().Theme(%v) returned nil", isDark)
		}
		if got, want := st.Focused.Title.GetForeground(), accentFor(isDark); got != want {
			t.Errorf("isDark=%v: Focused.Title foreground = %v, want shared accent %v", isDark, got, want)
		}
		if got, want := st.Blurred.Base.GetBorderStyle(), lipgloss.HiddenBorder(); got != want {
			t.Errorf("isDark=%v: Blurred.Base border style = %+v, want hidden border %+v", isDark, got, want)
		}
	}
}

// v1's AdaptiveColor{Light: "#5A56E0", Dark: "#7571F9"} survives as the
// pair accentFor picks from.
func TestAccentFor_LightAndDarkDiffer(t *testing.T) {
	if accentFor(true) == accentFor(false) {
		t.Error("accentFor(true) == accentFor(false), want the light and dark indigos")
	}
	if got, want := accentFor(true), lipgloss.Color("#7571F9"); got != want {
		t.Errorf("dark accent = %v, want %v", got, want)
	}
	if got, want := accentFor(false), lipgloss.Color("#5A56E0"); got != want {
		t.Errorf("light accent = %v, want %v", got, want)
	}
}
