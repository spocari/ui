package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
)

func TestParseMarkup(t *testing.T) {
	root, err := Parse(`
		<!-- a window -->
		<div id="win" class="window big" data-x='7' hidden>
			<span class=title>Hello &amp; welcome</span>
			<br/>
			<p>two
			   lines</p>
		</div>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(root.Children) != 1 {
		t.Fatalf("root has %d children", len(root.Children))
	}
	win := root.Children[0]
	if win.Tag != "div" || win.ID != "win" || !win.HasClass("big") || win.Attr("data-x") != "7" {
		t.Fatalf("win = %+v", win)
	}
	if _, ok := win.Attrs["hidden"]; !ok {
		t.Fatal("bare attribute lost")
	}
	if len(win.Children) != 3 || win.Children[0].Text != "Hello & welcome" || win.Children[2].Text != "two lines" {
		t.Fatalf("children = %v", win.Children)
	}
	if win.Children[0].Parent != win {
		t.Fatal("parent not set")
	}
	for _, bad := range []string{"<div>", "<div></span>", "</div>", "<div class='x></div>", "<!-- open"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
}

func styled(t *testing.T, markup, css string) *Document {
	t.Helper()
	d, err := NewDocument(markup, css)
	if err != nil {
		t.Fatal(err)
	}
	d.Layout(400, 300)
	return d
}

func TestCascade(t *testing.T) {
	d := styled(t, `
		<div class="slot" id="special"></div>
		<div class="slot"></div>
		<div class="slot" id="inline" style="width: 9px"></div>
		<span></span>`, `
		div { width: 1px }
		#special { width: 3px }  /* id beats class even when earlier */
		.slot { width: 2px; color: #f00 }
		div.slot { color: #0f0 }  /* tag + class beats class */
		#inline { width: 5px }
		span, .nothing { width: 4px }`)
	want := map[string]float64{"special": 3, "inline": 9}
	slots := d.Query(".slot")
	if len(slots) != 3 {
		t.Fatalf("query found %d slots", len(slots))
	}
	for _, e := range slots {
		w := 2.0
		if v, ok := want[e.ID]; ok {
			w = v
		}
		if e.Style.Width.V != w {
			t.Errorf("#%s width = %v, want %v", e.ID, e.Style.Width.V, w)
		}
		if e.Style.Color != (color.RGBA{0, 255, 0, 255}) {
			t.Errorf("#%s color = %v", e.ID, e.Style.Color)
		}
	}
	if d.Query("span")[0].Style.Width.V != 4 {
		t.Error("selector list not applied")
	}
}

func TestCombinatorsAndInheritance(t *testing.T) {
	d := styled(t, `
		<div id="a" class="panel"><div id="b"><span id="c">x</span></div><span id="d">y</span></div>`, `
		.panel { color: rgb(1, 2, 3); text-align: center }
		.panel span { width: 10px }
		.panel > span { height: 20px }`)
	c, dd := d.ByID("c"), d.ByID("d")
	if c.Style.Width.V != 10 || dd.Style.Width.V != 10 {
		t.Error("descendant selector")
	}
	if c.Style.Height.Set() || dd.Style.Height.V != 20 {
		t.Error("child selector")
	}
	if c.Style.Color != (color.RGBA{1, 2, 3, 255}) || c.Style.TextAlign != "center" {
		t.Errorf("inherited color/text-align = %v %v", c.Style.Color, c.Style.TextAlign)
	}
}

func TestGridAndFlexLayout(t *testing.T) {
	d := styled(t, `
		<div id="grid"><div></div><div></div><div></div><div></div></div>
		<div id="row"><div id="r1"></div><div id="r2"></div></div>`, `
		#grid { display: grid; grid-columns: 3; gap: 2px; width: 100px; padding: 4px; border: 1px solid #fff }
		#grid > div { height: 10px }
		#row { display: flex; flex-direction: row; justify-content: end; width: 100px }
		#row > div { width: 20px; height: 5px }`)
	cells := d.ByID("grid").Children
	// Content box: 100 - 2*4 - 2*1 = 90 wide, from x=5; cells (90-4)/3 wide.
	cw := (90.0 - 4) / 3
	if got := cells[1].box; got.x != 5+cw+2 || got.y != 5 || got.w != cw {
		t.Errorf("cell 1 box = %+v", got)
	}
	if got := cells[3].box; got.x != 5 || got.y != 5+10+2 {
		t.Errorf("cell 3 (second row) box = %+v", got)
	}
	if h := d.ByID("grid").box.h; h != 2*10+2+2*4+2 {
		t.Errorf("grid height = %v", h)
	}
	if r2 := d.ByID("r2").box; r2.x != 80 {
		t.Errorf("justify-content: end put r2 at %v", r2.x)
	}
}

func TestFlexWrap(t *testing.T) {
	// 100 wide, items 30 wide 2 apart: three to a line (94), then the
	// fourth and fifth on a second line, each line justified to the end.
	d := styled(t, `
		<div id="wrap"><div></div><div></div><div class="tall"></div><div></div><div></div></div>
		<div id="one"><div></div><div></div><div></div><div></div></div>`, `
		#wrap { display: flex; flex-wrap: wrap; justify-content: end; align-items: start; gap: 2px; width: 100px }
		#wrap > div, #one > div { width: 30px; height: 5px }
		#wrap > .tall { height: 9px }
		#one { display: flex; width: 100px }`)
	kids := d.ByID("wrap").Children
	want := [][2]float64{{6, 0}, {38, 0}, {70, 0}, {38, 11}, {70, 11}}
	for i, k := range kids {
		if k.box.x != want[i][0] || k.box.y != want[i][1] {
			t.Errorf("item %d at (%v, %v), want %v", i, k.box.x, k.box.y, want[i])
		}
	}
	if h := d.ByID("wrap").box.h; h != 9+2+5 {
		t.Errorf("wrapped height = %v, want 16", h)
	}
	// Without flex-wrap, one line however long (overflowing).
	one := d.ByID("one").Children
	if one[3].box.x != 90 || one[3].box.y != one[0].box.y {
		t.Errorf("nowrap: last item at (%v, %v)", one[3].box.x, one[3].box.y)
	}
}

// A table's columns are each as wide as their widest cell, gap apart; a
// spanning cell widens its last column if it needs more; rows span the
// table and are as tall as their tallest cell.
func TestTable(t *testing.T) {
	d := styled(t, `
		<div id="t">
			<div id="r1"><div class="w10"></div><div class="w30"></div><div class="w5"></div></div>
			<div id="r2"><div class="w20 tall"></div><div class="w5"></div><div class="w5"></div></div>
			<div id="r3"><div class="w5"></div><div colspan="2" class="w60"></div></div>
		</div>
		<div id="fit"><div><div class="w10"></div><div class="w5"></div></div><div><div>ab</div></div></div>`, `
		#t { display: table; gap: 4px; width: 200px }
		#fit { display: table; gap: 2px; position: absolute }
		#r2 { padding: 1px }
		.w5 { width: 5px; height: 3px } .w10 { width: 10px; height: 3px }
		.w20 { width: 20px; height: 3px } .w30 { width: 30px; height: 3px }
		.w60 { width: 60px; height: 3px } .tall { height: 8px }`)
	// Columns 20, 30 and 60 - 30 - 4 = 26 wide.
	r1, r2, r3 := d.ByID("r1"), d.ByID("r2"), d.ByID("r3")
	xs := func(r *Element) []float64 {
		var out []float64
		for _, c := range r.Children {
			out = append(out, c.box.x-r.box.x)
		}
		return out
	}
	if got := xs(r1); got[0] != 0 || got[1] != 24 || got[2] != 58 {
		t.Errorf("row 1 cells at %v", got)
	}
	if got := xs(r2); got[1] != 25 || got[2] != 59 { // its padding
		t.Errorf("row 2 cells at %v", got)
	}
	if r3.Children[1].box.w != 30+4+26 {
		t.Errorf("span %v wide", r3.Children[1].box.w)
	}
	if r1.box.w != 200 || r2.box.h != 10 || r3.box.y != r2.box.y+10 {
		t.Errorf("rows: %v wide, row 2 %v tall, row 3 at %v", r1.box.w, r2.box.h, r3.box.y)
	}
	// Unsized cells fill their column: "ab" is 16 wide, so the first
	// column is too.
	fit := d.ByID("fit")
	if w := fit.box.w; w != 16+2+5 {
		t.Errorf("shrunk table %v wide, want 23", w)
	}
	if c := fit.Children[1].Children[0]; c.box.w != 16 {
		t.Errorf("text cell %v wide", c.box.w)
	}
}

func TestFlexWrapColumns(t *testing.T) {
	// 40 tall: items 12 tall 2 apart, three to a column (40); columns as
	// wide as their widest, 4 apart; stretch widens the narrow ones.
	d := styled(t, `
		<div id="cols"><div class="wide"></div><div></div><div></div><div></div><div class="wide"></div></div>
		<div id="shrink"><div></div><div></div><div></div><div></div></div>
		<div id="tall"><div></div><div></div><div></div><div></div></div>`, `
		#cols { display: flex; flex-direction: column; flex-wrap: wrap; gap: 2px; height: 40px; width: 200px }
		#cols > div, #shrink > div, #tall > div { width: auto; min-width: 10px; height: 12px }
		#cols > .wide { min-width: 30px }
		#shrink { position: absolute; left: 0; top: 100px; display: flex; flex-direction: column; flex-wrap: wrap; justify-content: end; align-items: start; gap: 2px; height: 30px }
		#tall { display: flex; flex-direction: column; flex-wrap: wrap; gap: 2px }`)
	kids := d.ByID("cols").Children
	want := [][3]float64{{0, 0, 30}, {0, 14, 30}, {0, 28, 30}, {32, 0, 30}, {32, 14, 30}}
	for i, k := range kids {
		if k.box.x != want[i][0] || k.box.y != want[i][1] || k.box.w != want[i][2] {
			t.Errorf("item %d at (%v, %v) %v wide, want %v", i, k.box.x, k.box.y, k.box.w, want[i])
		}
	}
	// Shrink-to-fit: two columns of two (30 tall) 10 wide, 2 apart, each
	// justified to the bottom (free 30-26 = 4).
	sh := d.ByID("shrink")
	if sh.box.w != 22 {
		t.Errorf("shrink width = %v, want 22", sh.box.w)
	}
	if k := sh.Children[2].box; k.x != 12 || k.y != 104 {
		t.Errorf("shrink item 2 at (%v, %v), want (12, 104)", k.x, k.y)
	}
	// No height: one column, however long.
	tall := d.ByID("tall").Children
	if tall[3].box.x != tall[0].box.x || tall[3].box.y != tall[0].box.y+3*14 {
		t.Errorf("no height: last item at (%v, %v)", tall[3].box.x, tall[3].box.y)
	}
}

func TestImg(t *testing.T) {
	pics := map[string]*ebiten.Image{"wide": ebiten.NewImage(20, 10)}
	Images = func(src string) *ebiten.Image { return pics[src] }
	defer func() { Images = nil }()
	// <img> needs no closing tag; its size is its picture's, or what is set
	// (one side keeping the proportions); without a picture, only what is
	// set.
	d := styled(t, `
		<div id="row"><img id="natural" src="wide"><img id="tall" src="wide"><img id="both" src="wide" style="width: 7px; height: 7px"><img id="none" src="missing"><img id="pad" src="wide"></div>`, `
		#row { display: flex; align-items: start }
		#tall { height: 20px }
		#none { width: 5px }
		#pad { padding: 2px; border: 1px solid #fff; width: 26px }`)
	for _, c := range []struct {
		id   string
		w, h float64
		pic  bool
	}{{"natural", 20, 10, true}, {"tall", 40, 20, true}, {"both", 7, 7, true}, {"none", 5, 0, false}, {"pad", 26, 16, true}} {
		e := d.ByID(c.id)
		if e.box.w != c.w || e.box.h != c.h || e.HasImage() != c.pic {
			t.Errorf("#%s: %vx%v (picture %v), want %vx%v (%v)", c.id, e.box.w, e.box.h, e.HasImage(), c.w, c.h, c.pic)
		}
	}
	if n := len(d.ByID("row").Children); n != 5 {
		t.Errorf("row has %d children: img should be void", n)
	}
}

func TestAbsoluteCentringAndHitTest(t *testing.T) {
	d := styled(t, `
		<div id="win"><div id="inner"></div></div>
		<div id="ghost"></div>`, `
		#win { position: absolute; left: 50%; top: 50%; translate: -50% -50%; width: 100px; height: 60px }
		#inner { width: 10px; height: 10px }
		#ghost { position: absolute; left: 0; top: 0; width: 400px; height: 300px; pointer-events: none }`)
	if r := d.ByID("win").Rect; r != image.Rect(150, 120, 250, 180) {
		t.Fatalf("window rect = %v", r)
	}
	if got := d.At(155, 125); got != d.ByID("inner") {
		t.Fatalf("At = %v, want #inner (and not the pointer-events: none overlay)", got)
	}
	if got := d.At(200, 170); got != d.ByID("win") {
		t.Fatalf("At = %v, want #win", got)
	}
	if d.At(5, 5) != nil {
		t.Fatal("empty space should hit nothing")
	}
}

func TestHover(t *testing.T) {
	d := styled(t, `<div id="a" class="slot"></div><div id="b" class="slot"></div>`, `
		.slot { width: 50px; height: 20px; background: #000 }
		.slot:hover { background: #fff }`)
	d.Update(400, 300, 10, 25) // over #b
	if d.ByID("b").Style.Background != (color.RGBA{255, 255, 255, 255}) || d.ByID("a").Style.Background.R != 0 {
		t.Fatal(":hover not applied to the element under the cursor only")
	}
	if !d.Root.Hovered() {
		t.Fatal("ancestors of the hovered element should be hovered too")
	}
}

func TestShrinkToFitAndWrap(t *testing.T) {
	d := styled(t, `<div id="tip">`+strings.Repeat("word ", 20)+`</div>`, `
		#tip { position: absolute; left: 0; top: 0; max-width: 100px; padding: 2px }`)
	tip := d.ByID("tip")
	if tip.box.w != 100 {
		t.Fatalf("tooltip width = %v, want max-width", tip.box.w)
	}
	perLine := 96 / CharW // 13 chars: two words of "word"
	for _, l := range tip.lines {
		if len(l) > perLine {
			t.Fatalf("line %q is longer than %d chars", l, perLine)
		}
	}
	if tip.box.h != float64(len(tip.lines)*LineH+4) {
		t.Fatalf("height %v for %d lines", tip.box.h, len(tip.lines))
	}
}

func TestBadCSS(t *testing.T) {
	for _, bad := range []string{"div { color: red", "a:visited { }", "> a {}", "x"} {
		if _, err := ParseCSS(bad); err == nil {
			t.Errorf("ParseCSS(%q) should fail", bad)
		}
	}
}

func TestImportant(t *testing.T) {
	d := styled(t, `<div id="x" class="hidden row" style="display: grid"></div>`, `
		.hidden { display: none !important }
		#x.row { display: flex }`)
	if got := d.ByID("x").Style.Display; got != "none" {
		t.Fatalf("display = %q: !important should beat a more specific rule and inline style", got)
	}
	if d.At(0, 0) != nil || len(d.order) != 1 {
		t.Fatal("a display: none element should be neither drawn nor hit")
	}
}

func TestTranslate(t *testing.T) {
	defer func(f func(string) string) { Translate = f }(Translate)
	Translate = func(id string) string {
		if id == "greet" {
			return "Bonjour"
		}
		return ""
	}
	d, err := NewDocument(`<div id="a" data-l10n="greet">Hello</div><div id="b" data-l10n="missing">Bye</div><div id="c">Stay</div>`, "")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"a": "Bonjour", "b": "Bye", "c": "Stay"} {
		if got := d.ByID(id).Text; got != want {
			t.Errorf("#%s text = %q, want %q", id, got, want)
		}
	}
}

// TestVars: custom properties cascade and inherit, var() substitutes them
// (with fallbacks, nested, in any order), and what can't be resolved is
// ignored.
func TestVars(t *testing.T) {
	doc, err := NewDocument(`<div id="a"><div id="b" class="warm"><div id="c"></div></div><div id="d"></div></div>`, `
:root { --line: #102030; --Pad: 3px; --edge: 1px solid var(--line); }
#a, #d { border: var(--edge); }
.warm { --line: #ff0000; --twice: var(--half) var(--half); --half: 2px; }
#c { border: var(--edge); padding: var(--twice); color: var(--none, var(--line)); }
#d { padding: var(--Pad); margin: var(--pad); color: var(--loop); --loop: var(--loop); }
`)
	if err != nil {
		t.Fatal(err)
	}
	doc.Layout(200, 200)
	a, c, d := doc.ByID("a"), doc.ByID("c"), doc.ByID("d")
	if a.Style.BorderWidth != 1 || a.Style.BorderColor != (color.RGBA{0x10, 0x20, 0x30, 255}) {
		t.Errorf("a's border = %v %v", a.Style.BorderWidth, a.Style.BorderColor)
	}
	// --edge was resolved where it was set (the root), so it keeps the
	// root's --line; --line itself is the nearer one.
	if c.Style.BorderColor != (color.RGBA{0x10, 0x20, 0x30, 255}) {
		t.Errorf("c's border colour = %v", c.Style.BorderColor)
	}
	if c.Style.Color != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("c's colour (fallback) = %v", c.Style.Color)
	}
	if c.Style.Padding != (Edges{2, 2, 2, 2}) {
		t.Errorf("c's padding = %v", c.Style.Padding)
	}
	if d.Style.Padding != (Edges{3, 3, 3, 3}) || d.Style.Margin != (Edges{}) {
		t.Errorf("d's padding, margin = %v %v (names are case-sensitive)", d.Style.Padding, d.Style.Margin)
	}
	if d.Style.Color != defaultStyle(nil).Color {
		t.Errorf("d's colour = %v, want the default (a cycle is ignored)", d.Style.Color)
	}
}

// TestSheetVars: a sheet's :root values, resolved, for code to read.
func TestSheetVars(t *testing.T) {
	sh, err := ParseCSS(`:root { --a: #102030; --b: var(--a); --c: #ffd25ac8; } .x { --d: red; }`)
	if err != nil {
		t.Fatal(err)
	}
	v := sh.Vars()
	if v["--b"] != "#102030" || v["--d"] != "" {
		t.Errorf("vars = %v", v)
	}
	if c, ok := ParseColor(v["--c"]); !ok || c != (color.RGBA{255, 210, 90, 200}) {
		t.Errorf("--c = %v %v", c, ok)
	}
}

// A box with max-height and overflow-y scrolls its content: ScrollY
// moves it up within ScrollMax, what is scrolled out can't be pointed
// at, the wheel (Scroll) goes to the innermost box that can still move,
// and ScrollIntoView brings a child into view.
func TestScrolling(t *testing.T) {
	d := styled(t, `
		<div id="list"><div class="row" id="r0"></div><div class="row" id="r1"></div><div class="row" id="r2"></div><div class="row" id="r3"></div><div class="row" id="r4"></div></div>
		<div id="short"><div class="row" id="s0"></div></div>`, `
		#list { max-height: 50px; overflow-y: auto; padding: 5px; border: 1px solid white; scrollbar-color: red blue; scrollbar-width: 4px; }
		#short { max-height: 50px; overflow: hidden scroll; }
		.row { height: 20px; }`)
	list, short := d.ByID("list"), d.ByID("short")
	if list.Rect.Dy() != 50 || list.ScrollMax() != 100-38 {
		t.Fatalf("list %v, scroll max %g", list.Rect, list.ScrollMax())
	}
	if short.ScrollMax() != 0 || short.Style.OverflowY != "scroll" {
		t.Errorf("short: max %g, overflow %q", short.ScrollMax(), short.Style.OverflowY)
	}
	if s := list.Style; s.ScrollbarWidth != 4 || s.ScrollbarThumb != (color.RGBA{220, 50, 50, 255}) || s.ScrollbarTrack != (color.RGBA{60, 100, 220, 255}) {
		t.Errorf("scrollbar %v %v %v", s.ScrollbarWidth, s.ScrollbarThumb, s.ScrollbarTrack)
	}
	r2 := d.ByID("r2")
	// r2 is at 6+40 = 46..66; the list's padding box ends at 49, so it
	// can't be pointed at below that.
	if d.At(10, 55) == r2 || d.At(10, 48) != r2 {
		t.Error("a row scrolled out of view is pointed at")
	}
	if !d.Scroll(10, 10, 30) || d.Scroll(10, 60, 5) {
		t.Fatal("scroll: the list should move, the short box not")
	}
	d.Layout(400, 300)
	if list.ScrollY != 30 || r2.Rect.Min.Y != 16 || d.At(10, 20) != r2 {
		t.Errorf("scrolled 30: y %g, r2 %v, at %v", list.ScrollY, r2.Rect, d.At(10, 20))
	}
	if !d.Scroll(10, 20, 1000) {
		t.Fatal("scroll to the end")
	}
	d.Layout(400, 300)
	if list.ScrollY != list.ScrollMax() || d.Scroll(10, 20, 5) {
		t.Errorf("past the end: %g of %g", list.ScrollY, list.ScrollMax())
	}
	// Back to the first row, then to the last.
	if !d.ScrollIntoView(d.ByID("r0")) {
		t.Fatal("r0 into view")
	}
	d.Layout(400, 300)
	if list.ScrollY != 0 {
		t.Errorf("r0 brought into view at %g", list.ScrollY)
	}
	d.ScrollIntoView(d.ByID("r4"))
	d.Layout(400, 300)
	if r4 := d.ByID("r4").Rect; r4.Max.Y != list.Rect.Max.Y-6 || list.ScrollY != list.ScrollMax() {
		t.Errorf("r4 %v in list %v, scrolled %g", r4, list.Rect, list.ScrollY)
	}
	if d.ScrollIntoView(d.ByID("r4")) || d.ScrollIntoView(d.ByID("s0")) {
		t.Error("nothing to move")
	}
	// The scrollbar is painted after the rows, over them.
	if p := d.paint; len(p) == 0 || !slices.ContainsFunc(p, func(e paintEntry) bool { return e.bar && e.e == list }) {
		t.Error("no scrollbar")
	}
	d.Draw(ebiten.NewImage(400, 300)) // drawing clipped doesn't fail
}

// An element with z-index above 0, and what is in it, absolute or not,
// is left by Draw for DrawTop, which paints it once for each Draw.
func TestZIndexTopLayer(t *testing.T) {
	d, err := NewDocument(`<div id="win"><div id="text">hi</div></div>
<div id="tip"><div id="name">tip</div><div id="pop"></div></div>`,
		`#tip { position: absolute; left: 10px; top: 10px; z-index: 5; } #pop { position: absolute; left: 0; top: 0; }`)
	if err != nil {
		t.Fatal(err)
	}
	d.Layout(200, 100)
	top := map[string]bool{}
	for _, p := range d.paint {
		if p.e.ID != "" {
			top[p.e.ID] = p.top
		}
	}
	want := map[string]bool{"win": false, "text": false, "tip": true, "name": true, "pop": true}
	for id, w := range want {
		if top[id] != w {
			t.Errorf("%s in the top layer: %v, want %v", id, top[id], w)
		}
	}
	dst := ebiten.NewImage(200, 100)
	if d.DrawTop(dst); d.held {
		t.Error("DrawTop with nothing drawn left something held")
	}
	d.Draw(dst)
	if !d.held {
		t.Fatal("Draw held nothing back")
	}
	d.DrawTop(dst)
	if d.held {
		t.Error("DrawTop left the top layer held")
	}
}

// A window centred in an odd-sized viewport lies on whole pixels, so that
// what clips its text does not cut off the first column of it.
func TestCentredOnWholePixels(t *testing.T) {
	const css = `#w { position: absolute; left: 50%; top: 50%; translate: -50% -50%; width: 50px; height: 20px; }`
	d, err := NewDocument(`<div id="w"></div>`, css)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{100, 101} {
		d.Update(size, size, -1, -1)
		b := d.ByID("w").box
		if b.x != 25 || b.y != float64((size-20)/2) {
			t.Errorf("in %d: at %v, %v", size, b.x, b.y)
		}
	}
}
