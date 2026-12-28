// Package nocjk tests package ui as a program that doesn't import the cjk
// package gets it (ui's own tests do import it).
package nocjk

import (
	"testing"

	"github.com/spocari/ui"
)

func TestBuiltInFonts(t *testing.T) {
	if len(ui.Languages) != 1 {
		t.Errorf("%d languages, want only en", len(ui.Languages))
	}
	if ui.CharW != 8 || ui.LineH != 13 {
		t.Errorf("CharW %d, LineH %d", ui.CharW, ui.LineH)
	}
	for s, w := range map[string]int{"Lift": 32, "é": 8, "ğ": 8, "Ж": 8, "あ": 8} {
		if got := ui.TextWidth(s); got != w {
			t.Errorf("%q is %d wide, want %d", s, got, w)
		}
	}
	// A language without a chain draws with en's.
	if err := ui.SetLanguage("ja"); err != nil {
		t.Error(err)
	}
	if got := ui.TextWidth("abc"); got != 24 {
		t.Errorf("abc is %d wide in ja, want 24", got)
	}
}
