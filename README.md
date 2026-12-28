# ui

A small retained-mode UI toolkit for [Ebitengine](https://ebitengine.org),
driven by HTML-like markup and CSS-like style sheets.

- Markup with tags, ids, classes, attributes and text; code can change the
  tree at any time.
- Selectors by tag, `#id`, `.class`, `:hover` and `:root`, with descendant
  and child combinators; custom properties and `var()`.
- Block, flex, grid and table layout, absolute positioning, scrolling boxes
  with scrollbars, opacity, and a top layer (`z-index`) for tooltips.
- Pixel fonts built in: Latin, Cyrillic and kana, with Japanese and Chinese
  in an optional package.

It is a subset of HTML and CSS made for game interfaces, not a browser. The
supported properties are listed in the documentation of `Style`, the
selectors in that of `ParseCSS`.

## Use

```sh
go get github.com/spocari/ui
```

```go
doc, err := ui.NewDocument(
	`<div id="win"><div class="button" id="ok">OK</div></div>`,
	`#win { padding: 8px; background: #223; }
	 .button:hover { background: #668; }`)

// Each frame, in Update:
x, y := ebiten.CursorPosition()
doc.Update(screenW, screenH, x, y)
if clicked && doc.ByID("ok").Hovered() {
	// ...
}

// In Draw. With several documents, call DrawTop on each once all are drawn.
doc.Draw(screen)
doc.DrawTop(screen)
```

The library handles no clicks or keys itself: ask it what is under the
cursor (`Document.At`, `Hover`, `Element.Hovered`) and act on it.
`examples/hello` is a whole program: `go run ./examples/hello`.

Two package variables connect a document to your program: `ui.Images` gives
the picture for an `<img src>`, and `ui.Translate` the text for a
`data-l10n` attribute.

## Japanese and Chinese

```go
import _ "github.com/spocari/ui/cjk"
```

adds chains for `ui.SetLanguage("ja")` and `ui.SetLanguage("zh")`, and a last
resort for characters the body font lacks in every language. It adds about
10 MB to a program, so leave it out if you don't need it.

## Fonts and their licences

The fonts have their own licences, and their authors keep the copyright.
Sources and terms are in [fonts/README.md](fonts/README.md) and
[cjk/fonts/README.md](cjk/fonts/README.md). The `cjk` package includes fonts
under the SIL Open Font License, whose `cjk/fonts/OFL-*.txt` files must ship
with programs that use it.

## Licence

The code is under the MIT licence ([LICENSE](LICENSE)). The fonts are not: see
above.
