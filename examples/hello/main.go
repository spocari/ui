// Command hello shows a window with a button that counts its clicks and a
// list that scrolls.
package main

import (
	"fmt"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/spocari/ui"
)

const markup = `
<div id="win">
	<div class="title">Hello</div>
	<div id="button" class="button">Click me</div>
	<div id="list"></div>
</div>`

const css = `
:root { --accent: #ffcc66; }
#win { position: absolute; left: 50%; top: 50%; translate: -50% -50%;
       width: 200px; padding: 8px; background: #223; border: 1px solid var(--accent);
       display: flex; flex-direction: column; gap: 6px; }
.title { color: var(--accent); text-align: center; }
.button { padding: 4px; background: #446; text-align: center; }
.button:hover { background: #668; }
#list { height: 70px; overflow-y: auto; }`

type game struct {
	doc    *ui.Document
	clicks int
}

func (g *game) Update() error {
	x, y := ebiten.CursorPosition()
	g.doc.Update(320, 240, x, y)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && g.doc.ByID("button").Hovered() {
		g.clicks++
		row := ui.New("div", "row")
		row.Text = fmt.Sprintf("Click %d", g.clicks)
		g.doc.ByID("list").Append(row)
	}
	if _, dy := ebiten.Wheel(); dy != 0 {
		g.doc.Scroll(x, y, -dy*float64(ui.LineH))
	}
	return nil
}

func (g *game) Draw(screen *ebiten.Image) {
	g.doc.Draw(screen)
	g.doc.DrawTop(screen)
}

func (g *game) Layout(w, h int) (int, int) { return 320, 240 }

func main() {
	doc, err := ui.NewDocument(markup, css)
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(960, 720)
	ebiten.SetWindowTitle("ui: hello")
	if err := ebiten.RunGame(&game{doc: doc}); err != nil {
		log.Fatal(err)
	}
}
