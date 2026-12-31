package ui

import (
	"image"
	"math"
	"strconv"
	"strings"
)

// box is an element's border box in floating-point screen coordinates.
type box struct{ x, y, w, h float64 }

// layoutState is per-element layout output, kept on the element.
type layoutState struct {
	box     box
	opacity float64 // effective: own opacity times every ancestor's
	top     bool    // in the top layer: it or an ancestor has z-index above 0
	// clip is the part of the screen it may be drawn and pointed at in:
	// its clipping ancestors' padding boxes (noClip: all of it).
	clip image.Rectangle
	// scrollMax is how far a scrolling element can scroll (0: its content
	// fits).
	scrollMax float64
}

// noClip is the clip of what no ancestor clips.
var noClip = image.Rect(-1<<24, -1<<24, 1<<24, 1<<24)

// clips reports whether e clips its descendants to its padding box.
func (e *Element) clips() bool { return e.Style.OverflowY != "visible" && e.Style.OverflowY != "" }

// scrolls reports whether e scrolls content taller than it.
func (e *Element) scrolls() bool { return e.Style.OverflowY == "scroll" || e.Style.OverflowY == "auto" }

// ScrollMax is how far e can scroll down, as last laid out (0: its
// content fits, or it doesn't scroll).
func (e *Element) ScrollMax() float64 { return e.scrollMax }

// paddingBox is e's padding box: its border box less its border.
func (e *Element) paddingBox() box {
	b, bw := e.box, e.Style.BorderWidth
	return box{b.x + bw, b.y + bw, max(0, b.w-2*bw), max(0, b.h-2*bw)}
}

func (e *Element) displayed() bool { return e.Style.Display != "none" }
func (e *Element) absolute() bool  { return e.Style.Position == "absolute" }

// flowChildren are the children laid out inside e (not absolute, not
// display: none).
func (e *Element) flowChildren() []*Element {
	var out []*Element
	for _, c := range e.Children {
		if c.displayed() && !c.absolute() {
			out = append(out, c)
		}
	}
	return out
}

type layouter struct {
	vw, vh float64 // viewport
}

// intrinsic is e's shrink-to-fit border-box width: its widest text line
// or the space its children want, plus padding and border.
func (l *layouter) intrinsic(e *Element) float64 {
	st := &e.Style
	if st.Width.Unit == 'p' {
		return l.clampW(e, st.Width.V, l.vw)
	}
	if e.Tag == "img" {
		w, _ := l.imgSize(e, l.vw)
		return l.clampW(e, w+st.Padding.Left+st.Padding.Right+2*st.BorderWidth, l.vw)
	}
	cw := 0.0
	for _, line := range strings.Split(e.Text, "\n") {
		cw = max(cw, textWidth(line))
	}
	kids := e.flowChildren()
	outer := func(c *Element) float64 { return l.intrinsic(c) + c.Style.Margin.Left + c.Style.Margin.Right }
	switch {
	case st.Display == "table":
		cols := l.tableColumns(st, kids)
		row := 0.0
		for _, r := range kids {
			row = max(row, r.Style.Margin.Left+r.Style.Margin.Right+r.Style.Padding.Left+r.Style.Padding.Right+2*r.Style.BorderWidth)
		}
		cw = max(cw, row+spanWidth(cols, 0, len(cols), st.Gap))
	case st.Display == "grid":
		n := min(st.GridColumns, len(kids))
		colW := 0.0
		for _, c := range kids {
			colW = max(colW, outer(c))
		}
		if n > 0 {
			cw = max(cw, float64(n)*colW+float64(n-1)*st.Gap)
		}
	case st.Display == "flex" && st.FlexDirection == "row":
		sum := 0.0
		for i, c := range kids {
			if i > 0 {
				sum += st.Gap
			}
			sum += outer(c)
		}
		cw = max(cw, sum)
	case l.wrapsColumns(e):
		if cols := l.flexColumns(e, kids, 0); len(cols) > 0 {
			sum := float64(len(cols)-1) * st.Gap
			for _, c := range cols {
				sum += c.w
			}
			cw = max(cw, sum)
		}
	default:
		for _, c := range kids {
			cw = max(cw, outer(c))
		}
	}
	w := cw + st.Padding.Left + st.Padding.Right + 2*st.BorderWidth
	return l.clampW(e, w, l.vw)
}

func (l *layouter) clampW(e *Element, w, avail float64) float64 {
	st := &e.Style
	if st.MaxWidth.Set() {
		w = min(w, st.MaxWidth.Of(avail))
	}
	if st.MinWidth.Set() {
		w = max(w, st.MinWidth.Of(avail))
	}
	return w
}

// layout places e's margin box at (x, y) within availW of width. With
// fill, an auto width takes all of availW; otherwise it shrinks to fit.
// It returns the margin box size.
func (l *layouter) layout(e *Element, x, y, availW float64, fill bool) (float64, float64) {
	st := &e.Style
	m, p, b := st.Margin, st.Padding, st.BorderWidth
	if e.Tag == "img" { // a picture: its own size, never filling
		w, h := l.imgSize(e, availW)
		bw := max(0, l.clampW(e, w+p.Left+p.Right+2*b, availW))
		bh := h + p.Top + p.Bottom + 2*b
		if st.MinHeight.Set() {
			bh = max(bh, st.MinHeight.Of(l.vh))
		}
		e.lines = nil
		e.box = box{x + m.Left, y + m.Top, bw, bh}
		return bw + m.Left + m.Right, bh + m.Top + m.Bottom
	}
	var bw float64
	switch {
	case st.Width.Set():
		bw = st.Width.Of(availW)
	case fill:
		bw = availW - m.Left - m.Right
	default:
		bw = l.intrinsic(e)
	}
	bw = max(0, l.clampW(e, bw, availW))
	innerW := max(0, bw-p.Left-p.Right-2*b)
	cx, cy := x+m.Left+b+p.Left, y+m.Top+b+p.Top

	e.lines = wrap(e.Text, innerW)
	contentH := float64(len(e.lines) * LineH)
	top := cy + contentH // where children start
	kids := e.flowChildren()

	switch {
	case st.Display == "table" && len(kids) > 0:
		contentH += l.table(st, kids, cx, top, innerW)

	case st.Display == "grid" && len(kids) > 0:
		n := st.GridColumns
		cellW := max(0, (innerW-float64(n-1)*st.Gap)/float64(n))
		rowY, rowH := top, 0.0
		for i, c := range kids {
			col := i % n
			if col == 0 && i > 0 {
				rowY += rowH + st.Gap
				rowH = 0
			}
			_, h := l.layout(c, cx+float64(col)*(cellW+st.Gap), rowY, cellW, true)
			rowH = max(rowH, h)
		}
		contentH += rowY + rowH - top

	case st.Display == "flex" && st.FlexDirection == "row" && len(kids) > 0:
		contentH += l.flexRow(st, kids, cx, top, innerW)

	case l.wrapsColumns(e) && len(kids) > 0:
		contentH += l.wrapColumns(e, kids, cx, top, contentH)

	default: // block, or a flex column
		col := st.Display == "flex"
		gap := 0.0
		if col {
			gap = st.Gap
		}
		yy := top
		for i, c := range kids {
			if i > 0 {
				yy += gap
			}
			stretch := !col || st.AlignItems == "stretch"
			w, h := l.layout(c, cx, yy, innerW, stretch)
			if col {
				switch st.AlignItems {
				case "center":
					offset(c, (innerW-w)/2, 0)
				case "end":
					offset(c, innerW-w, 0)
				}
			}
			yy += h
		}
		contentH += yy - top
	}

	bh := contentH + p.Top + p.Bottom + 2*b
	if st.Height.Set() {
		bh = st.Height.Of(l.vh)
	}
	if st.MaxHeight.Set() {
		bh = min(bh, st.MaxHeight.Of(l.vh))
	}
	if st.MinHeight.Set() {
		bh = max(bh, st.MinHeight.Of(l.vh))
	}
	e.box = box{x + m.Left, y + m.Top, bw, bh}
	e.scrollMax = 0
	if e.scrolls() {
		// Its content scrolls up by ScrollY, within what overflows.
		e.scrollMax = max(0, contentH-(bh-p.Top-p.Bottom-2*b))
		e.ScrollY = max(0, min(e.ScrollY, e.scrollMax))
		for _, c := range kids {
			offset(c, 0, -e.ScrollY)
		}
	}
	return bw + m.Left + m.Right, bh + m.Top + m.Bottom
}

// colspan is how many columns a table cell spans (its colspan attribute;
// 1 unless more).
func colspan(c *Element) int {
	if n, err := strconv.Atoi(c.Attrs["colspan"]); err == nil && n > 1 {
		return n
	}
	return 1
}

// spanWidth is how wide columns from..to of cols are with gap between.
func spanWidth(cols []float64, from, to int, gap float64) float64 {
	w := 0.0
	for i := from; i < min(to, len(cols)); i++ {
		if i > from {
			w += gap
		}
		w += cols[i]
	}
	return w
}

// tableColumns are a table's column widths: each its widest cell's
// (margin box), then widened where a spanning cell needs more.
func (l *layouter) tableColumns(st *Style, rows []*Element) []float64 {
	var cols []float64
	outer := func(c *Element) float64 { return l.intrinsic(c) + c.Style.Margin.Left + c.Style.Margin.Right }
	for pass := 0; pass < 2; pass++ { // single cells first, then spans
		for _, r := range rows {
			i := 0
			for _, c := range r.flowChildren() {
				n := colspan(c)
				for len(cols) < i+n {
					cols = append(cols, 0)
				}
				switch {
				case pass == 0 && n == 1:
					cols[i] = max(cols[i], outer(c))
				case pass == 1 && n > 1:
					if more := outer(c) - spanWidth(cols, i, i+n, st.Gap); more > 0 {
						cols[i+n-1] += more
					}
				}
				i += n
			}
		}
	}
	return cols
}

// table lays out a table's rows from y down, each across the table's
// width with its cells in the columns, and returns their height.
func (l *layouter) table(st *Style, rows []*Element, x, y, innerW float64) float64 {
	cols := l.tableColumns(st, rows)
	yy := y
	for _, r := range rows {
		rs := &r.Style
		m, p, b := rs.Margin, rs.Padding, rs.BorderWidth
		cx, cy := x+m.Left+p.Left+b, yy+m.Top+p.Top+b
		h, i := 0.0, 0
		for _, c := range r.flowChildren() {
			n := colspan(c)
			_, ch := l.layout(c, cx+spanWidth(cols, 0, i, st.Gap)+gapBefore(i, st.Gap), cy, spanWidth(cols, i, i+n, st.Gap), true)
			h = max(h, ch)
			i += n
		}
		if rs.MinHeight.Set() {
			h = max(h, rs.MinHeight.Of(l.vh)-p.Top-p.Bottom-2*b)
		}
		r.lines = nil
		r.box = box{x + m.Left, yy + m.Top, max(0, innerW-m.Left-m.Right), h + p.Top + p.Bottom + 2*b}
		yy += r.box.h + m.Top + m.Bottom
	}
	return yy - y
}

// gapBefore is the gap before column i (none before the first).
func gapBefore(i int, gap float64) float64 {
	if i == 0 {
		return 0
	}
	return gap
}

// placeAbsolute lays out an absolute element against the viewport.
func (l *layouter) placeAbsolute(e *Element) {
	st := &e.Style
	fill := st.Left.Set() && st.Right.Set() && !st.Width.Set()
	avail := l.vw
	if fill {
		avail = l.vw - st.Left.Of(l.vw) - st.Right.Of(l.vw)
	}
	w, h := l.layout(e, 0, 0, avail, fill)
	var x, y float64
	switch {
	case st.Left.Set():
		x = st.Left.Of(l.vw)
	case st.Right.Set():
		x = l.vw - st.Right.Of(l.vw) - w
	}
	switch {
	case st.Top.Set():
		y = st.Top.Of(l.vh)
	case st.Bottom.Set():
		y = l.vh - st.Bottom.Of(l.vh) - h
	}
	x += st.TranslateX.Of(e.box.w)
	y += st.TranslateY.Of(e.box.h)
	// On whole pixels: centred in an odd-sized viewport it would lie at
	// half of one, where text (rounded down) and clips (rounded) part.
	offset(e, math.Floor(x), math.Floor(y))
}

// offset moves e and its flow descendants (absolute ones are placed on
// their own).
func offset(e *Element, dx, dy float64) {
	if dx == 0 && dy == 0 {
		return
	}
	e.box.x += dx
	e.box.y += dy
	for _, c := range e.Children {
		if !c.absolute() {
			offset(c, dx, dy)
		}
	}
}

// textWidth is how wide s is drawn (see font.go).
func textWidth(s string) float64 { return float64(TextWidth(s)) }

// wrap breaks text into lines no wider than w. Explicit newlines always
// break; otherwise lines break after spaces and between CJK characters,
// though never before closing punctuation (。、」...) or after opening
// brackets (「...). A piece too long for a line gets a line of its own.
func wrap(text string, w float64) []string {
	if text == "" {
		return nil
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		if w <= 0 || textWidth(para) <= w {
			out = append(out, para)
			continue
		}
		line := ""
		for _, piece := range breakPieces(para) {
			switch {
			case line == "":
				line = strings.TrimLeft(piece, " ")
			case textWidth(strings.TrimRight(line+piece, " ")) <= w:
				line += piece
			default:
				out = append(out, strings.TrimRight(line, " "))
				line = strings.TrimLeft(piece, " ")
			}
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

// breakPieces splits s where a line may break: after a run of spaces, and
// between two characters either of which is CJK, unless the break would
// start a line with closing punctuation or end one with an opening
// bracket.
func breakPieces(s string) []string {
	var pieces []string
	rs := []rune(s)
	start := 0
	for i := 1; i < len(rs); i++ {
		prev, r := rs[i-1], rs[i]
		var brk bool
		switch {
		case prev == ' ':
			brk = r != ' '
		case r == ' ':
			brk = false
		default:
			brk = (isCJK(prev) || isCJK(r)) && !strings.ContainsRune(noLineStart, r) && !strings.ContainsRune(noLineEnd, prev)
		}
		if brk {
			pieces = append(pieces, string(rs[start:i]))
			start = i
		}
	}
	return append(pieces, string(rs[start:]))
}

// Characters a line may not start with (closing punctuation, small kana,
// the long vowel mark) or end with (opening brackets): kinsoku shori.
const (
	noLineStart = "、。，．・：；？！ー―…‥〜～）〕］｝〉》」』】〙〗〟’”»)]}ぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮヵヶ々ゝゞヽヾ,.:;?!%"
	noLineEnd   = "（〔［｛〈《「『【〘〖〝‘“«([{"
)

// isCJK reports whether r is a CJK character, kana or full-width form: text
// that is not spaced into words, so a line may break beside it.
func isCJK(r rune) bool {
	return r >= 0x2E80 && r <= 0x9FFF || r >= 0xAC00 && r <= 0xD7AF ||
		r >= 0xF900 && r <= 0xFAFF || r >= 0xFF00 && r <= 0xFFEF
}

func (b box) rect() image.Rectangle {
	return image.Rect(int(math.Round(b.x)), int(math.Round(b.y)), int(math.Round(b.x+b.w)), int(math.Round(b.y+b.h)))
}

// flexRow lays out kids as a flex row at (x, y), innerW wide: on one
// line, or with flex-wrap on as many as they need (a line takes items
// while they fit, at least one; lines are gap apart), each line justified
// and its items aligned within it. It returns the rows' height.
func (l *layouter) flexRow(st *Style, kids []*Element, x, y, innerW float64) float64 {
	sizes := make([][2]float64, len(kids))
	for i, c := range kids {
		w, h := l.layout(c, x, y, innerW, false)
		sizes[i] = [2]float64{w, h}
	}
	// Lines: [start, end) of kids.
	var lines [][2]int
	start, used := 0, 0.0
	for i := range kids {
		w := sizes[i][0]
		if st.FlexWrap && i > start && used+st.Gap+w > innerW {
			lines = append(lines, [2]int{start, i})
			start, used = i, 0
		}
		if i > start {
			used += st.Gap
		}
		used += w
	}
	lines = append(lines, [2]int{start, len(kids)})

	lineY := y
	for li, ln := range lines {
		if li > 0 {
			lineY += st.Gap
		}
		n := ln[1] - ln[0]
		width, lineH := float64(n-1)*st.Gap, 0.0
		for i := ln[0]; i < ln[1]; i++ {
			width += sizes[i][0]
			lineH = max(lineH, sizes[i][1])
		}
		free := innerW - width
		pos := x
		for k, i := 0, ln[0]; i < ln[1]; k, i = k+1, i+1 {
			c := kids[i]
			dx := 0.0
			switch st.JustifyContent {
			case "center":
				dx = free / 2
			case "end":
				dx = free
			case "space-between":
				if n > 1 {
					dx = free * float64(k) / float64(n-1)
				}
			}
			dy := 0.0
			switch st.AlignItems {
			case "center":
				dy = (lineH - sizes[i][1]) / 2
			case "end":
				dy = lineH - sizes[i][1]
			case "stretch":
				if !c.Style.Height.Set() {
					c.box.h = lineH - c.Style.Margin.Top - c.Style.Margin.Bottom
				}
			}
			offset(c, pos-x+dx, lineY-y+dy)
			pos += sizes[i][0] + st.Gap
		}
		lineY += lineH
	}
	return lineY - y
}

// wrapsColumns reports whether e is a flex column that wraps: flex-wrap
// on and a height set, which says when a column is full.
func (l *layouter) wrapsColumns(e *Element) bool {
	st := &e.Style
	return st.Display == "flex" && st.FlexDirection == "column" && st.FlexWrap && st.Height.Set()
}

// flexColumn is one column of a wrapping flex column: kids [start, end),
// as wide as its widest (w) and as tall as they are with gaps (h).
type flexColumn struct {
	start, end int
	w, h       float64
}

// flexColumns measures kids (shrunk to fit) and puts them into columns
// as tall as e's content box, less textH of its own text: a column takes
// items while they fit, at least one.
func (l *layouter) flexColumns(e *Element, kids []*Element, textH float64) []flexColumn {
	st := &e.Style
	innerH := st.Height.Of(l.vh) - st.Padding.Top - st.Padding.Bottom - 2*st.BorderWidth - textH
	var cols []flexColumn
	cur := flexColumn{}
	for i, c := range kids {
		w, h := l.layout(c, 0, 0, l.vw, false)
		if i > cur.start && cur.h+st.Gap+h > innerH {
			cur.end = i
			cols = append(cols, cur)
			cur = flexColumn{start: i}
		}
		if i > cur.start {
			cur.h += st.Gap
		}
		cur.h += h
		cur.w = max(cur.w, w)
	}
	cur.end = len(kids)
	return append(cols, cur)
}

// wrapColumns lays out kids as a wrapping flex column from (x, y): columns
// gap apart left to right, each justified down e's content box and its
// items aligned (stretch: as wide as the column) within it. It returns the
// tallest column's height.
func (l *layouter) wrapColumns(e *Element, kids []*Element, x, y, textH float64) float64 {
	st := &e.Style
	innerH := st.Height.Of(l.vh) - st.Padding.Top - st.Padding.Bottom - 2*st.BorderWidth - textH
	tallest := 0.0
	colX := x
	for _, col := range l.flexColumns(e, kids, textH) {
		n := col.end - col.start
		free := innerH - col.h
		yy := y
		for k, i := 0, col.start; i < col.end; k, i = k+1, i+1 {
			if k > 0 {
				yy += st.Gap
			}
			dy := 0.0
			switch st.JustifyContent {
			case "center":
				dy = free / 2
			case "end":
				dy = free
			case "space-between":
				if n > 1 {
					dy = free * float64(k) / float64(n-1)
				}
			}
			c := kids[i]
			w, h := l.layout(c, colX, yy+dy, col.w, st.AlignItems == "stretch")
			switch st.AlignItems {
			case "center":
				offset(c, (col.w-w)/2, 0)
			case "end":
				offset(c, col.w-w, 0)
			}
			yy += h
		}
		tallest = max(tallest, col.h)
		colX += col.w + st.Gap
	}
	return tallest
}

// imgSize is an img's content size: width and height if set (each the
// whole box, less padding and border), one of them with its picture's
// proportions, else its picture's size (0 without one).
func (l *layouter) imgSize(e *Element, availW float64) (float64, float64) {
	st := &e.Style
	padW := st.Padding.Left + st.Padding.Right + 2*st.BorderWidth
	padH := st.Padding.Top + st.Padding.Bottom + 2*st.BorderWidth
	var nw, nh float64
	if img := e.image(); img != nil {
		sz := img.Bounds().Size()
		nw, nh = float64(sz.X), float64(sz.Y)
	}
	w, h := nw, nh
	switch ws, hs := st.Width.Set(), st.Height.Set(); {
	case ws && hs:
		w, h = st.Width.Of(availW)-padW, st.Height.Of(l.vh)-padH
	case ws:
		w = st.Width.Of(availW) - padW
		if nw > 0 {
			h = w * nh / nw
		}
	case hs:
		h = st.Height.Of(l.vh) - padH
		if nh > 0 {
			w = h * nw / nh
		}
	}
	return max(0, w), max(0, h)
}
