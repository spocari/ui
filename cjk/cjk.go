// Package cjk adds pixel fonts for Japanese and Chinese to package ui.
// Import it for its side effects:
//
//	import _ "github.com/spocari/ui/cjk"
//
// It gives ui.Languages the chains "ja" and "zh", and ends every chain,
// "en"'s too, with a font that has nearly every other character (« », №,
// hangul...). It adds about 10 MB to a program.
package cjk

import (
	_ "embed"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/spocari/ui"
)

// The fonts (fonts/README.md has their sources and licences):
//
//   - x8y12pxDenkiChip: Japanese (kana and the common kanji, 10 wide),
//     bold like the body font.
//   - x12y12pxMaruMinyaM: the rarer kanji DenkiChip lacks (thin).
//   - Fusion Pixel 12px (simplified Chinese): Chinese, and the last
//     resort for everything else.
//
// Chinese and Japanese draw many of the same characters differently, so
// each takes its CJK characters and punctuation from its own font. Every
// chain ends with Fusion: a character no font has would be drawn as a box
// of fractional width, knocking the rest of the line off the pixel grid.
var (
	//go:embed fonts/x8y12pxDenkiChip.ttf
	denkiTTF []byte
	//go:embed fonts/x12y12pxMaruMinyaM.ttf
	maruTTF []byte
	//go:embed fonts/fusion-pixel-12px-monospaced-zh_hans.ttf
	fusionTTF []byte
)

var (
	denkiFace  = ui.LoadFace(denkiTTF)
	maruFace   = ui.LoadFace(maruTTF)
	fusionFace = ui.LoadFace(fusionTTF)
)

// limit limits f to CJK characters and punctuation, kana and full-width
// forms, plus extra ranges (pairs of first and last).
func limit(f text.Face, extra ...rune) text.Face {
	l := text.NewLimitedFace(f)
	l.AddUnicodeRange(0x3000, 0x30FF) // CJK punctuation, kana
	l.AddUnicodeRange(0x3400, 0x4DBF) // ideographs, extension A
	l.AddUnicodeRange(0x4E00, 0x9FFF) // ideographs
	l.AddUnicodeRange(0xF900, 0xFAFF) // compatibility ideographs
	l.AddUnicodeRange(0xFF00, 0xFFEF) // full-width forms
	for i := 0; i+1 < len(extra); i += 2 {
		l.AddUnicodeRange(extra[i], extra[i+1])
	}
	return l
}

func init() {
	// Latin and Cyrillic come from the body font.
	ui.Languages["en"] = func() text.Face {
		return ui.Chain(ui.BodyFace(), ui.LatinFace(), fusionFace())
	}
	ui.Languages["ja"] = func() text.Face {
		return ui.Chain(limit(denkiFace()), ui.BodyFace(), ui.LatinFace(), maruFace(), fusionFace())
	}
	// Chinese quotes, dashes and ellipses are full width.
	ui.Languages["zh"] = func() text.Face {
		return ui.Chain(limit(fusionFace(), 0x2014, 0x2014, 0x2018, 0x201F, 0x2026, 0x2026), ui.BodyFace(), ui.LatinFace(), fusionFace())
	}
	if err := ui.SetLanguage(ui.Language()); err != nil { // take the new chain up
		panic("cjk: " + err.Error())
	}
}
