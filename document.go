package ui

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Document is a UI tree with its style sheet. Each frame, call Update
// (with the cursor position) and then Draw.
type Document struct {
	Root  *Element
	Sheet *Sheet

	order []*Element   // paint order of the last layout
	paint []paintEntry // what Draw draws, in order: order and scrollbars
	hover *Element     // topmost element under the cursor
	// held: Draw has left its top layer (z-index above 0) for DrawTop.
	held bool
}

// paintEntry is an element to draw, or (bar) its scrollbar, drawn over
// its content; top: it is in the top layer (DrawTop).
type paintEntry struct {
	e   *Element
	bar bool
	top bool
}

// Translate, if set, gives the text of a message id in the player's
// language: an element with a data-l10n="message-id" attribute has its text
// replaced by Translate(id) when NewDocument builds it; the markup's own
// text (the English) stays if Translate is nil or gives "". The application sets it, so this
// package needs no translations of its own.
var Translate func(id string) string

// Images, if set, gives the picture an <img src="..."> shows (nil: none
// yet, and the img is empty, as wide and tall as its width and height
// say). The application sets it and says what src names (a
// file, a texture id); it is asked at every layout and draw, so it should be
// cheap. An img's size is its picture's, or its width and height, or one
// of them with the picture's proportions; the picture is stretched over
// its content box, pixels kept sharp.
var Images func(src string) *ebiten.Image

// image is the picture an img element shows, or nil.
func (e *Element) image() *ebiten.Image {
	if e.Tag != "img" || Images == nil {
		return nil
	}
	if src := e.Attr("src"); src != "" {
		return Images(src)
	}
	return nil
}

// HasImage reports whether e is an img with a picture to show now.
func (e *Element) HasImage() bool { return e.image() != nil }

// NewDocument parses markup and a style sheet. Elements with a data-l10n
// attribute get their text from Translate.
func NewDocument(markup, css string) (*Document, error) {
	root, err := Parse(markup)
	if err != nil {
		return nil, err
	}
	if Translate != nil {
		root.walk(func(e *Element) {
			if id := e.Attr("data-l10n"); id != "" {
				if t := Translate(id); t != "" {
					e.Text = t
				}
			}
		})
	}
	sheet, err := ParseCSS(css)
	if err != nil {
		return nil, err
	}
	return &Document{Root: root, Sheet: sheet}, nil
}

// ByID returns the element with the given id, or nil.
func (d *Document) ByID(id string) *Element {
	var found *Element
	d.Root.walk(func(e *Element) {
		if found == nil && e.ID == id {
			found = e
		}
	})
	return found
}

// Query returns the elements matching a selector list, in document order.
func (d *Document) Query(sel string) []*Element {
	out, _ := Query(d.Root, sel)
	return out
}

// Update recomputes hover state from the cursor at (mx, my), then styles
// and layout for a w×h viewport.
func (d *Document) Update(w, h, mx, my int) {
	// Hover uses the previous layout: what the user is pointing at now.
	d.Root.walk(func(e *Element) { e.hovered = false })
	d.hover = d.At(mx, my)
	for e := d.hover; e != nil; e = e.Parent {
		e.hovered = true
	}
	d.Layout(w, h)
}

// Hover returns the topmost element under the cursor at the last Update.
func (d *Document) Hover() *Element { return d.hover }

// Layout recomputes styles and positions for a w×h viewport.
func (d *Document) Layout(w, h int) {
	d.Sheet.computeStyles(d.Root)
	l := &layouter{vw: float64(w), vh: float64(h)}
	d.Root.Style.Width = Length{float64(w), 'p'}
	l.layout(d.Root, 0, 0, float64(w), true)

	// Paint order: the normal flow first, then absolute elements (and
	// their flow content) in document order, so overlays end up on top.
	// What an element clips (overflow) clips its flow descendants, not
	// absolute ones, which are placed on the screen.
	d.order, d.paint = d.order[:0], d.paint[:0]
	var abs []*Element
	var flow func(e *Element, opacity float64, clip image.Rectangle, top bool)
	flow = func(e *Element, opacity float64, clip image.Rectangle, top bool) {
		if !e.displayed() {
			return
		}
		top = top || e.Style.ZIndex > 0
		e.top = top
		e.opacity = opacity * e.Style.Opacity
		e.clip = clip
		d.order = append(d.order, e)
		d.paint = append(d.paint, paintEntry{e: e, top: top})
		inner := clip
		if e.clips() {
			inner = clip.Intersect(e.paddingBox().rect())
		}
		for _, c := range e.Children {
			if c.absolute() && c.displayed() {
				abs = append(abs, c)
				c.opacity = e.opacity // parent's, for when it is reached
				c.top = top
				continue
			}
			flow(c, e.opacity, inner, top)
		}
		if e.scrollMax > 0 {
			d.paint = append(d.paint, paintEntry{e: e, bar: true, top: top})
		}
	}
	flow(d.Root, 1, noClip, false)
	for i := 0; i < len(abs); i++ { // abs grows as nested ones are found
		e := abs[i]
		l.placeAbsolute(e)
		flow(e, e.opacity, noClip, e.top) // its parent's layer, as set above
	}
	for _, e := range d.order {
		e.Rect = e.box.rect()
	}
}

// At returns the topmost element at (x, y) that takes pointer events, or
// nil.
func (d *Document) At(x, y int) *Element {
	pt := image.Pt(x, y)
	for i := len(d.order) - 1; i >= 0; i-- {
		e := d.order[i]
		if e.Style.PointerEvents && !e.Style.Hidden && e != d.Root && pt.In(e.Rect) && pt.In(e.clip) {
			return e
		}
	}
	return nil
}

// Draw paints the document onto dst, what is clipped only within its
// clip, but for its top layer (z-index above 0), left for DrawTop.
func (d *Document) Draw(dst *ebiten.Image) {
	d.draw(dst, false)
	d.held = true
}

// DrawTop paints the top layer Draw left out (tooltips) onto dst, if
// Draw has drawn the document since it was last called: call it for
// every document once all are drawn, so that layer is above them all.
func (d *Document) DrawTop(dst *ebiten.Image) {
	if !d.held {
		return
	}
	d.held = false
	d.draw(dst, true)
}

// draw paints the top layer's entries (top) or the rest.
func (d *Document) draw(dst *ebiten.Image, top bool) {
	for _, p := range d.paint {
		e := p.e
		if e.Style.Hidden || p.top != top {
			continue
		}
		target := dst
		if e.clip != noClip {
			r := e.clip.Intersect(dst.Bounds())
			if r.Empty() {
				continue
			}
			target = dst.SubImage(r).(*ebiten.Image) // same coordinates, drawing kept inside
		}
		if p.bar {
			drawScrollbar(target, e)
		} else {
			drawElement(target, e)
		}
	}
}

// Scroll scrolls the innermost scrolling element under (x, y), as last
// laid out, that can still go that way by dy pixels (down for dy > 0),
// and reports whether one did. It shows at the next layout.
func (d *Document) Scroll(x, y int, dy float64) bool {
	for e := d.At(x, y); e != nil; e = e.Parent {
		if e.scrolls() && (dy > 0 && e.ScrollY < e.scrollMax || dy < 0 && e.ScrollY > 0) {
			e.ScrollY = max(0, min(e.ScrollY+dy, e.scrollMax))
			return true
		}
	}
	return false
}

// ScrollIntoView scrolls e's nearest scrolling ancestor, as last laid
// out, just far enough that e shows whole (its top, if it is taller than
// the view), and reports whether it moved. It shows at the next layout.
func (d *Document) ScrollIntoView(e *Element) bool {
	a := e.Parent
	for a != nil && !a.scrolls() {
		a = a.Parent
	}
	if a == nil {
		return false
	}
	st := &a.Style
	view := a.paddingBox()
	top, bottom := view.y+st.Padding.Top, view.y+view.h-st.Padding.Bottom
	delta := 0.0
	switch {
	case e.box.y < top:
		delta = e.box.y - top
	case e.box.y+e.box.h > bottom:
		delta = min(e.box.y+e.box.h-bottom, e.box.y-top)
	}
	to := max(0, min(a.ScrollY+delta, a.scrollMax))
	moved := to != a.ScrollY
	a.ScrollY = to
	return moved
}

func withAlpha(c color.RGBA, opacity float64) color.NRGBA {
	return color.NRGBA{c.R, c.G, c.B, uint8(float64(c.A) * opacity)}
}

func drawElement(dst *ebiten.Image, e *Element) {
	st := &e.Style
	b := e.box
	x, y, w, h := float32(b.x), float32(b.y), float32(b.w), float32(b.h)
	if st.Background.A > 0 {
		vector.FillRect(dst, x, y, w, h, withAlpha(st.Background, e.opacity), false)
	}
	if bw := float32(st.BorderWidth); bw > 0 && st.BorderColor.A > 0 {
		c := withAlpha(st.BorderColor, e.opacity)
		vector.FillRect(dst, x, y, w, bw, c, false)
		vector.FillRect(dst, x, y+h-bw, w, bw, c, false)
		vector.FillRect(dst, x, y+bw, bw, h-2*bw, c, false)
		vector.FillRect(dst, x+w-bw, y+bw, bw, h-2*bw, c, false)
	}
	p := st.Padding
	cx := b.x + st.BorderWidth + p.Left
	cy := b.y + st.BorderWidth + p.Top
	cw := b.w - 2*st.BorderWidth - p.Left - p.Right
	ch := b.h - 2*st.BorderWidth - p.Top - p.Bottom
	textDst, textY := dst, cy
	if e.scrolls() {
		// Its own text scrolls with its content, inside its padding box.
		r := e.paddingBox().rect().Intersect(dst.Bounds())
		if r.Empty() {
			textDst = nil
		} else {
			textDst, textY = dst.SubImage(r).(*ebiten.Image), cy-e.ScrollY
		}
	}
	for i, line := range e.lines {
		if textDst == nil {
			break
		}
		lx := cx
		switch st.TextAlign {
		case "center":
			lx += (cw - textWidth(line)) / 2
		case "right":
			lx += cw - textWidth(line)
		}
		var op text.DrawOptions
		op.GeoM.Translate(float64(int(lx)), float64(int(textY))+float64(i*LineH))
		op.ColorScale.ScaleWithColor(withAlpha(st.Color, e.opacity))
		text.Draw(textDst, line, face, &op)
	}
	if img := e.image(); img != nil && cw > 0 && ch > 0 {
		sz := img.Bounds().Size()
		var op ebiten.DrawImageOptions
		op.GeoM.Scale(cw/float64(sz.X), ch/float64(sz.Y))
		op.GeoM.Translate(cx, cy)
		op.ColorScale.ScaleAlpha(float32(e.opacity))
		op.Filter = ebiten.FilterNearest
		dst.DrawImage(img, &op)
	}
	if e.Paint != nil {
		e.Paint(dst, box{cx, cy, cw, ch}.rect())
	}
}

// drawScrollbar draws a scrolling element's scrollbar down the right of
// its padding box: the track, and the thumb as long as the part of the
// content shown, as far down as it is scrolled.
func drawScrollbar(dst *ebiten.Image, e *Element) {
	st := &e.Style
	view := e.paddingBox()
	sw := min(st.ScrollbarWidth, view.w)
	if sw <= 0 || view.h <= 0 || e.scrollMax <= 0 {
		return
	}
	x := float32(view.x + view.w - sw)
	if st.ScrollbarTrack.A > 0 {
		vector.FillRect(dst, x, float32(view.y), float32(sw), float32(view.h), withAlpha(st.ScrollbarTrack, e.opacity), false)
	}
	content := view.h + e.scrollMax
	thumb := max(min(6, view.h), view.h*view.h/content)
	y := view.y + (view.h-thumb)*e.ScrollY/e.scrollMax
	vector.FillRect(dst, x, float32(y), float32(sw), float32(thumb), withAlpha(st.ScrollbarThumb, e.opacity), false)
}
