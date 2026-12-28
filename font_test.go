package ui_test

import (
	"math"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/spocari/ui"
	_ "github.com/spocari/ui/cjk"
)

// setLanguage switches the font chain for one test.
func setLanguage(t *testing.T, code string) {
	t.Helper()
	old := ui.Language()
	if err := ui.SetLanguage(code); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ui.SetLanguage(old) })
}

// Every chain draws text of every language at whole-pixel widths (a
// missing character would be a box of fractional width, blurring the rest
// of the line), with the widths each font is designed for.
func TestFontChains(t *testing.T) {
	samples := []string{
		"pat throws dagger at rat 1.",
		"Гном: «Я потерял тут своё золото.» №3",
		"パットは鼠1に短剣を投げた。隕石の巻物",
		"矮人说：“我的金币在这里丢了！”（生命 14/14）",
		"한국어 · • …",
		"Şahmaran ığdır: İĞÜŞÖÇ ğüşöç âîû",
	}
	for code := range ui.Languages {
		setLanguage(t, code)
		for _, s := range samples {
			for _, r := range s {
				if a := text.Advance(string(r), ui.Face()); a != math.Trunc(a) || a <= 0 {
					t.Errorf("%s: %q is %v wide", code, r, a)
				}
			}
		}
	}
	for _, c := range []struct {
		lang, s string
		w       int
	}{
		{"en", "M", 8}, {"en", "Ж", 8}, {"en", "あ", 8}, {"en", "a あ", 24},
		{"ja", "あ", 8}, {"ja", "鼠", 10}, {"ja", "隕", 12}, // DenkiChip; MaruMinyaM for the rarer
		{"zh", "头", 12}, {"zh", "。", 12}, {"zh", "“", 12}, {"zh", "a1", 16},
		{"tr", "ğ", 8}, {"tr", "İı", 16}, {"tr", "Ş", 8},
		{"ru-RU", "Ж", 8}, {"zh-Hans", "。", 12}, {"JA", "鼠", 10},
	} {
		setLanguage(t, c.lang)
		if w := ui.TextWidth(c.s); w != c.w {
			t.Errorf("%s: %q is %d wide, want %d", c.lang, c.s, w, c.w)
		}
	}
}

func TestWrapCJK(t *testing.T) {
	setLanguage(t, "ja")
	s := "ドワーフ「ここで金貨をなくしたんだ。」パットは鼠1に短剣を投げた。"
	for w := 40; w <= 200; w += 7 {
		lines := ui.Wrap(s, float64(w))
		if strings.Join(lines, "") != s {
			t.Fatalf("w %d: %q lost text", w, lines)
		}
		for i, l := range lines {
			if ui.TextWidthF(l) > float64(w) && len([]rune(l)) > 2 {
				t.Errorf("w %d: %q is %v wide", w, l, ui.TextWidthF(l))
			}
			rs := []rune(l)
			if i > 0 && strings.ContainsRune(ui.NoLineStart, rs[0]) {
				t.Errorf("w %d: line %q starts with %q", w, l, rs[0])
			}
			if i < len(lines)-1 && strings.ContainsRune(ui.NoLineEnd, rs[len(rs)-1]) {
				t.Errorf("w %d: line %q ends with %q", w, l, rs[len(rs)-1])
			}
		}
	}
	// Latin words beside CJK text still stay whole, and spaces still
	// break.
	setLanguage(t, "zh")
	lines := ui.Wrap("狗头人 picked up dagger。", 80)
	want := []string{"狗头人", "picked up", "dagger。"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("wrap = %q, want %q", lines, want)
	}
}

func TestTruncate(t *testing.T) {
	setLanguage(t, "ja")
	if s := ui.Truncate("短い", 100); s != "短い" {
		t.Errorf("Truncate cut %q", s)
	}
	s := ui.Truncate("ドワーフ「ここで金貨をなくしたんだ。」", 80)
	if !strings.HasSuffix(s, "...") || ui.TextWidth(s) > 80 {
		t.Errorf("Truncate = %q, %d wide", s, ui.TextWidth(s))
	}
}
