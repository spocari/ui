package ui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
)

// Style is an element's computed style. Properties (CSS names):
//
//	display          block | flex | grid | table | none  (a table's
//	                 children are its rows, theirs its cells; each column
//	                 is as wide as its widest cell, a cell's colspan
//	                 attribute spans several, gap goes between columns)
//	flex-direction   row | column
//	flex-wrap        nowrap | wrap  (items go on to further lines, gap
//	                 apart, when the next doesn't fit: rows across the
//	                 width, columns down a set height, else one column)
//	grid-columns     N  (also grid-template-columns: repeat(N, ...))
//	justify-content  start | center | end | space-between  (flex main axis)
//	align-items      stretch | start | center | end  (flex cross axis)
//	width, height, min-width, min-height, max-width, max-height
//	                 px | % | auto
//	overflow-y       visible | hidden | scroll | auto  (also overflow):
//	                 hidden clips what is drawn of its descendants to its
//	                 padding box (and they can't be pointed at outside
//	                 it); scroll and auto clip and scroll down through
//	                 content taller than the box (Element.ScrollY,
//	                 Document.Scroll, ScrollIntoView), with a scrollbar
//	                 at the right of its padding box while it overflows
//	scrollbar-color  <thumb> [<track>]: the scrollbar's colours
//	scrollbar-width  px: the scrollbar's width (default 3)
//	padding, margin  1, 2 or 4 lengths in px
//	gap              px between flex items and grid cells
//	background       colour (also background-color)
//	border           <width> [solid] <colour> (also border-width, border-color)
//	color            text colour (inherited)
//	text-align       left | center | right (inherited)
//	position         static | absolute (absolute is placed on the screen)
//	left, top, right, bottom   px | %  (absolute elements)
//	translate        <x> [<y>], px or % of the element's own size
//	visibility       visible | hidden (hidden still takes up space)
//	opacity          0..1, applies to the element and its contents
//	pointer-events   auto | none (none: invisible to the cursor)
//	z-index          an integer: above 0, the element and what is in it
//	                 are painted on top (Document.DrawTop), after
//	                 everything else, other documents too (tooltips)
//
// Colours: #rgb, #rgba, #rrggbb, #rrggbbaa, rgb(r,g,b), rgba(r,g,b,a) or a
// few names (transparent, black, white, gray, red, green, blue, yellow,
// orange). Boxes use border-box sizing: width and height include padding
// and border. Text uses a pixel font 8 pixels wide on 13-pixel lines (font.go).
type Style struct {
	Display        string
	FlexDirection  string
	FlexWrap       bool // flex-wrap: wrap (columns only with a height)
	GridColumns    int
	JustifyContent string
	AlignItems     string

	Width, Height, MinWidth, MinHeight, MaxWidth, MaxHeight Length
	Padding, Margin                                         Edges
	Gap                                                     float64

	// OverflowY is visible, hidden, scroll or auto (see clips, scrolls);
	// the scrollbar's thumb and track colours and its width.
	OverflowY                      string
	ScrollbarThumb, ScrollbarTrack color.RGBA
	ScrollbarWidth                 float64

	Background  color.RGBA
	BorderWidth float64
	BorderColor color.RGBA
	Color       color.RGBA
	TextAlign   string

	Position                 string
	Left, Top, Right, Bottom Length
	TranslateX, TranslateY   Length

	Hidden        bool
	Opacity       float64
	PointerEvents bool
	ZIndex        int // above 0: painted on top (DrawTop); not inherited

	// Vars are the custom properties ("--name": value) set on the
	// element or inherited, their own var()s already substituted. Shared
	// with the parent's until the element sets one of its own.
	Vars map[string]string
}

// Length is a CSS length: unset/auto, pixels or a percentage.
type Length struct {
	V    float64
	Unit byte // 0 = auto/unset, 'p' = px, '%' = percent
}

// Set reports whether the length has a value.
func (l Length) Set() bool { return l.Unit != 0 }

// Of resolves the length against a reference size (for percentages).
func (l Length) Of(ref float64) float64 {
	if l.Unit == '%' {
		return l.V / 100 * ref
	}
	return l.V
}

// Edges are per-side lengths in pixels.
type Edges struct{ Top, Right, Bottom, Left float64 }

func defaultStyle(parent *Style) Style {
	s := Style{
		Display:        "block",
		FlexDirection:  "row",
		GridColumns:    1,
		JustifyContent: "start",
		AlignItems:     "stretch",
		Color:          color.RGBA{230, 230, 230, 255},
		TextAlign:      "left",
		Position:       "static",
		Opacity:        1,
		PointerEvents:  true,
		OverflowY:      "visible",
		ScrollbarThumb: color.RGBA{160, 160, 160, 200},
		ScrollbarWidth: 3,
	}
	if parent != nil {
		// Inherited, as in CSS.
		s.Color, s.TextAlign = parent.Color, parent.TextAlign
		s.Hidden, s.PointerEvents = parent.Hidden, parent.PointerEvents
		s.Vars = parent.Vars
	}
	return s
}

// computeStyles recomputes every element's style from the sheet.
func (sh *Sheet) computeStyles(root *Element) {
	var visit func(e *Element, parent *Style)
	visit = func(e *Element, parent *Style) {
		e.Style = defaultStyle(parent)
		var matched []*rule
		for i := range sh.rules {
			if sh.rules[i].sel.matches(e) {
				matched = append(matched, &sh.rules[i])
			}
		}
		slices.SortStableFunc(matched, func(a, b *rule) int {
			for i := range 3 {
				if a.sel.spec[i] != b.sel.spec[i] {
					return a.sel.spec[i] - b.sel.spec[i]
				}
			}
			return a.order - b.order
		})
		// Custom properties first, cascaded the same way, so every
		// property below may use them.
		own := map[string]string{}
		for _, important := range []bool{false, true} {
			for _, r := range matched {
				customDecls(own, r.decls, important)
			}
			customDecls(own, e.Inline, important)
		}
		if len(own) > 0 {
			e.Style.Vars = resolveCustom(own, e.Style.Vars)
		}
		// Normal declarations by specificity, then inline ones; then the
		// !important ones in the same order, which beat all of those.
		for _, important := range []bool{false, true} {
			for _, r := range matched {
				applyDecls(&e.Style, r.decls, important)
			}
			applyDecls(&e.Style, e.Inline, important)
		}
		for _, c := range e.Children {
			visit(c, &e.Style)
		}
	}
	visit(root, nil)
}

// applyDecls applies the declarations marked !important, or those not,
// in a stable order (shorthands before longhands, so "border-color"
// refines "border" whatever the map order). Invalid values are ignored,
// as in CSS.
func applyDecls(s *Style, decls map[string]string, important bool) {
	keys := make([]string, 0, len(decls))
	vals := map[string]string{}
	for k, v := range decls {
		if isCustom(k) {
			continue
		}
		v, imp := cutImportant(v)
		if imp == important {
			keys = append(keys, k)
			vals[k] = v
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		if la, lb := strings.Count(a, "-"), strings.Count(b, "-"); la != lb {
			return la - lb
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys {
		if v, ok := substitute(vals[k], s.Vars, 0); ok {
			applyDecl(s, k, v)
		}
	}
}

// cutImportant strips a trailing "!important" from a value.
func cutImportant(v string) (string, bool) {
	t := strings.TrimSpace(v)
	if i := strings.LastIndexByte(t, '!'); i >= 0 && strings.EqualFold(strings.TrimSpace(t[i+1:]), "important") {
		return strings.TrimSpace(t[:i]), true
	}
	return v, false
}

func applyDecl(s *Style, prop, v string) {
	v = strings.ToLower(strings.TrimSpace(v))
	oneOf := func(dst *string, allowed ...string) {
		if slices.Contains(allowed, v) {
			*dst = v
		}
	}
	length := func(dst *Length) {
		if l, ok := parseLength(v); ok {
			*dst = l
		}
	}
	switch prop {
	case "display":
		oneOf(&s.Display, "block", "flex", "grid", "table", "none")
	case "flex-direction":
		oneOf(&s.FlexDirection, "row", "column")
	case "flex-wrap":
		switch v {
		case "wrap":
			s.FlexWrap = true
		case "nowrap":
			s.FlexWrap = false
		}
	case "grid-columns":
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			s.GridColumns = n
		}
	case "grid-template-columns":
		if inner, ok := strings.CutPrefix(v, "repeat("); ok {
			n, _, _ := strings.Cut(inner, ",")
			if n, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && n > 0 {
				s.GridColumns = n
			}
		} else if n := len(strings.Fields(v)); n > 0 {
			s.GridColumns = n
		}
	case "justify-content":
		v = strings.TrimPrefix(v, "flex-")
		oneOf(&s.JustifyContent, "start", "center", "end", "space-between")
	case "align-items":
		v = strings.TrimPrefix(v, "flex-")
		oneOf(&s.AlignItems, "stretch", "start", "center", "end")
	case "width":
		length(&s.Width)
	case "height":
		length(&s.Height)
	case "min-width":
		length(&s.MinWidth)
	case "min-height":
		length(&s.MinHeight)
	case "max-width":
		length(&s.MaxWidth)
	case "max-height":
		length(&s.MaxHeight)
	case "overflow", "overflow-y":
		f := strings.Fields(v)
		if len(f) > 0 {
			v = f[len(f)-1] // "overflow: x y": y's
		}
		oneOf(&s.OverflowY, "visible", "hidden", "scroll", "auto")
	case "scrollbar-color":
		f := strings.Fields(v)
		if len(f) >= 1 {
			if c, ok := parseColor(f[0]); ok {
				s.ScrollbarThumb = c
			}
		}
		if len(f) >= 2 {
			if c, ok := parseColor(f[1]); ok {
				s.ScrollbarTrack = c
			}
		}
	case "scrollbar-width":
		if l, ok := parseLength(v); ok && l.Unit != '%' {
			s.ScrollbarWidth = max(0, l.V)
		}
	case "padding":
		if e, ok := parseEdges(v); ok {
			s.Padding = e
		}
	case "margin":
		if e, ok := parseEdges(v); ok {
			s.Margin = e
		}
	case "gap":
		if l, ok := parseLength(v); ok {
			s.Gap = l.V
		}
	case "background", "background-color":
		if c, ok := parseColor(v); ok {
			s.Background = c
		}
	case "border":
		for _, f := range strings.Fields(v) {
			if c, ok := parseColor(f); ok {
				s.BorderColor = c
			} else if l, ok := parseLength(f); ok {
				s.BorderWidth = l.V
			} else if f == "none" {
				s.BorderWidth = 0
			}
		}
	case "border-width":
		if l, ok := parseLength(v); ok {
			s.BorderWidth = l.V
		}
	case "border-color":
		if c, ok := parseColor(v); ok {
			s.BorderColor = c
		}
	case "color":
		if c, ok := parseColor(v); ok {
			s.Color = c
		}
	case "text-align":
		oneOf(&s.TextAlign, "left", "center", "right")
	case "position":
		oneOf(&s.Position, "static", "absolute")
	case "left":
		length(&s.Left)
	case "top":
		length(&s.Top)
	case "right":
		length(&s.Right)
	case "bottom":
		length(&s.Bottom)
	case "translate":
		f := strings.Fields(v)
		if len(f) >= 1 {
			if l, ok := parseLength(f[0]); ok {
				s.TranslateX = l
			}
		}
		if len(f) >= 2 {
			if l, ok := parseLength(f[1]); ok {
				s.TranslateY = l
			}
		}
	case "visibility":
		s.Hidden = v == "hidden"
	case "opacity":
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			s.Opacity = max(0, min(1, f))
		}
	case "pointer-events":
		s.PointerEvents = v != "none"
	case "z-index":
		if n, err := strconv.Atoi(v); err == nil {
			s.ZIndex = n
		} else if v == "auto" {
			s.ZIndex = 0
		}
	}
}

func parseLength(v string) (Length, bool) {
	switch {
	case v == "auto":
		return Length{}, true
	case strings.HasSuffix(v, "%"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
		return Length{f, '%'}, err == nil
	default:
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
		return Length{f, 'p'}, err == nil
	}
}

func parseEdges(v string) (Edges, bool) {
	var n []float64
	for _, f := range strings.Fields(v) {
		l, ok := parseLength(f)
		if !ok || l.Unit == '%' {
			return Edges{}, false
		}
		n = append(n, l.V)
	}
	switch len(n) {
	case 1:
		return Edges{n[0], n[0], n[0], n[0]}, true
	case 2:
		return Edges{n[0], n[1], n[0], n[1]}, true
	case 3:
		return Edges{n[0], n[1], n[2], n[1]}, true
	case 4:
		return Edges{n[0], n[1], n[2], n[3]}, true
	}
	return Edges{}, false
}

var namedColors = map[string]color.RGBA{
	"transparent": {},
	"black":       {0, 0, 0, 255},
	"white":       {255, 255, 255, 255},
	"gray":        {128, 128, 128, 255},
	"grey":        {128, 128, 128, 255},
	"red":         {220, 50, 50, 255},
	"green":       {60, 180, 75, 255},
	"blue":        {60, 100, 220, 255},
	"yellow":      {240, 220, 60, 255},
	"orange":      {245, 150, 40, 255},
}

// parseColor parses a colour into non-premultiplied RGBA.
func parseColor(v string) (color.RGBA, bool) {
	if c, ok := namedColors[v]; ok {
		return c, true
	}
	if hex, ok := strings.CutPrefix(v, "#"); ok {
		if len(hex) == 3 || len(hex) == 4 {
			var b strings.Builder
			for _, r := range hex {
				b.WriteRune(r)
				b.WriteRune(r)
			}
			hex = b.String()
		}
		if len(hex) == 6 {
			hex += "ff"
		}
		n, err := strconv.ParseUint(hex, 16, 32)
		if err != nil || len(hex) != 8 {
			return color.RGBA{}, false
		}
		return color.RGBA{uint8(n >> 24), uint8(n >> 16), uint8(n >> 8), uint8(n)}, true
	}
	for _, fn := range []string{"rgba(", "rgb("} {
		inner, ok := strings.CutPrefix(v, fn)
		if !ok {
			continue
		}
		inner, ok = strings.CutSuffix(inner, ")")
		parts := strings.Split(inner, ",")
		if !ok || len(parts) < 3 || len(parts) > 4 {
			return color.RGBA{}, false
		}
		var c [4]float64
		c[3] = 1
		for i, p := range parts {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil {
				return color.RGBA{}, false
			}
			c[i] = f
		}
		return color.RGBA{uint8(max(0, min(255, c[0]))), uint8(max(0, min(255, c[1]))), uint8(max(0, min(255, c[2]))), uint8(max(0, min(1, c[3])) * 255)}, true
	}
	return color.RGBA{}, false
}
