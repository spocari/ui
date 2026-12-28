package ui

import "github.com/hajimehoshi/ebiten/v2/text/v2"

// What the tests in package ui_test (which can import cjk) need.
var (
	Wrap       = wrap
	TextWidthF = textWidth
)

const (
	NoLineStart = noLineStart
	NoLineEnd   = noLineEnd
)

func Face() text.Face { return face }
