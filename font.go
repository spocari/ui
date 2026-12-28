package ui

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/color"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Text is drawn through a chain of pixel fonts, all drawn at their design
// size (12) so every pixel lands on a screen pixel; each character comes
// from the first font in the chain that has it (fonts/README.md has their
// sources and licences):
//
//   - x8y12pxTheStrongGamer, the body font: Latin, Cyrillic and kana,
//     8 pixels wide on a 12-pixel line, bold.
//   - x8y12pxTheStrongGamer-latin: the accented Latin letters the body
//     font lacks (Turkish ç ğ ı İ ö ş ü, French, German...), made from
//     its own letters (fonts/latin.py); after the body font everywhere.
//
// Importing the cjk package adds fonts for Japanese and Chinese, and a
// last resort for everything else. They are kept apart because they add
// about 10 MB to a program. Without them a character neither font has is
// drawn as a box.
//
// Which chain is used depends on the language (SetLanguage, Languages).

var (
	//go:embed fonts/x8y12pxTheStrongGamer.ttf
	bodyFontTTF []byte
	//go:embed fonts/x8y12pxTheStrongGamer-latin.ttf
	latinTTF []byte
)

// fontSize is the size the fonts are designed for: one font pixel per
// screen pixel.
const fontSize = 12

// LoadFace gives a function that parses a TrueType font once, when first
// called, and returns it at the size text is drawn at (12 pixels): for
// fonts added to Languages. The function panics if ttf is not a font.
func LoadFace(ttf []byte) func() *text.GoTextFace {
	return sync.OnceValue(func() *text.GoTextFace {
		src, err := text.NewGoTextFaceSource(bytes.NewReader(ttf))
		if err != nil {
			panic("ui: font: " + err.Error()) // embedded: a bug
		}
		return &text.GoTextFace{Source: src, Size: fontSize}
	})
}

var (
	bodyFace  = LoadFace(bodyFontTTF)
	latinFace = LoadFace(latinTTF)
)

// BodyFace is the body font, for building the chains of Languages.
func BodyFace() text.Face { return bodyFace() }

// LatinFace is the body font's companion of accented Latin letters, for
// building the chains of Languages.
func LatinFace() text.Face { return latinFace() }

// Chain is a face that draws each character with the first of fs that
// has it.
func Chain(fs ...text.Face) text.Face {
	m, err := text.NewMultiFace(fs...)
	if err != nil {
		panic("ui: font chain: " + err.Error())
	}
	return m
}

// Languages lists the languages with a font chain of their own and how to
// make each. Anything else uses "en"'s, which must be there. The cjk
// package adds "ja" and "zh"; an application may add more, or replace
// "en"'s, and then call SetLanguage for the change to show.
var Languages = map[string]func() text.Face{
	"en": func() text.Face { return Chain(BodyFace(), LatinFace()) }, // Cyrillic too
}

// face is the font chain text is drawn in.
var face = Languages["en"]()

// language is the code SetLanguage was last given.
var language = "en"

// SetLanguage picks the font chain for a language: a code like "en",
// "ja", "zh" or "zh-Hans" (only the part before '-' or '_' counts; case is
// ignored). Codes without a chain of their own (ru, de, ...) use "en"'s.
// Call it before drawing any text.
func SetLanguage(code string) error {
	base := strings.ToLower(code)
	if i := strings.IndexAny(base, "-_"); i >= 0 {
		base = base[:i]
	}
	if base == "" {
		return fmt.Errorf("no language given")
	}
	mk, ok := Languages[base]
	if !ok {
		mk = Languages["en"]
	}
	face, language = mk(), base
	return nil
}

// Language is the code SetLanguage was last given (lower case, without a
// region), "en" by default.
func Language() string { return language }

// Text metrics of the body font: the advance of a Latin letter (other
// characters may be wider: kanji are 10 or 12), and the height of a line
// (the fonts' 12 pixels plus one between lines).
var (
	CharW = int(text.Advance("M", bodyFace()))
	LineH = int(bodyFace().Metrics().HAscent+bodyFace().Metrics().HDescent) + 1
)

// TextWidth is how wide s is drawn, in pixels.
func TextWidth(s string) int { return int(text.Advance(s, face)) }

// DrawText draws s with its top-left at (x, y), rounded to whole pixels.
func DrawText(dst *ebiten.Image, s string, x, y int, c color.Color) {
	var op text.DrawOptions
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(c)
	text.Draw(dst, s, face, &op)
}

// DrawTextScaled draws s like DrawText, k times the size, pixels kept
// sharp: for big labels.
func DrawTextScaled(dst *ebiten.Image, s string, x, y int, k float64, c color.Color) {
	var op text.DrawOptions
	op.GeoM.Scale(k, k)
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(c)
	op.Filter = ebiten.FilterNearest
	text.Draw(dst, s, face, &op)
}

// Truncate cuts s so that it draws at most w pixels wide, ending in "..."
// when cut.
func Truncate(s string, w int) string {
	if TextWidth(s) <= w {
		return s
	}
	rs := []rune(s)
	n := len(rs)
	for n > 0 && TextWidth(string(rs[:n])+"...") > w {
		n--
	}
	return strings.TrimRight(string(rs[:n]), " ") + "..."
}
