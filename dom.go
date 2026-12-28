// Package ui is a small retained-mode UI toolkit for Ebitengine, driven by
// HTML-like markup and CSS-like style sheets.
//
// Markup builds a tree of Elements, each with a tag, an optional id, any
// number of classes and attributes, and text. Style sheets assign
// properties to elements by selector, so an element can be styled on its
// own (#id, or an inline style="..." attribute) or as one of a class of
// elements (.class, tag). See ParseCSS for the supported subset.
//
// Code changes the tree (adding elements, toggling classes, setting text)
// and the Document recomputes styles and layout each frame; :hover is
// tracked from the cursor.
package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

// Element is one node of the UI tree.
type Element struct {
	Tag      string
	ID       string
	Classes  []string
	Attrs    map[string]string
	Text     string
	Children []*Element
	Parent   *Element

	// Inline holds this element's own style declarations, which win over
	// every style sheet rule (the style="..." attribute; see SetStyle).
	Inline map[string]string
	// Paint, if set, draws custom content inside the element's content box
	// after its background, border and text.
	Paint func(dst *ebiten.Image, content image.Rectangle)
	// Data is free for the application to attach anything to.
	Data any
	// ScrollY is how far down a scrolling element (overflow-y: scroll or
	// auto) is scrolled, in pixels: 0 at the top. Layout keeps it within
	// 0..ScrollMax; the application may set it (0: back to the top).
	ScrollY float64

	// Computed each frame by the Document.
	Style   Style
	Rect    image.Rectangle // border box, in screen pixels
	hovered bool
	lines   []string // wrapped text
	layoutState
}

// Opacity is the element's effective opacity (its own times its
// ancestors'), for Paint hooks that want to honour it.
func (e *Element) Opacity() float64 { return e.opacity }

// New returns an element with a tag and classes.
func New(tag string, classes ...string) *Element {
	return &Element{Tag: tag, Classes: classes, Attrs: map[string]string{}}
}

// Append adds children to e and returns e.
func (e *Element) Append(children ...*Element) *Element {
	for _, c := range children {
		c.Parent = e
		e.Children = append(e.Children, c)
	}
	return e
}

// Clear removes all of e's children.
func (e *Element) Clear() {
	for _, c := range e.Children {
		c.Parent = nil
	}
	e.Children = nil
}

// HasClass reports whether e has class c.
func (e *Element) HasClass(c string) bool { return slices.Contains(e.Classes, c) }

// SetClass adds class c if on, or removes it if not.
func (e *Element) SetClass(c string, on bool) {
	i := slices.Index(e.Classes, c)
	switch {
	case on && i < 0:
		e.Classes = append(e.Classes, c)
	case !on && i >= 0:
		e.Classes = slices.Delete(e.Classes, i, i+1)
	}
}

// SetStyle sets one inline style property ("" removes it).
func (e *Element) SetStyle(prop, value string) {
	if e.Inline == nil {
		e.Inline = map[string]string{}
	}
	if value == "" {
		delete(e.Inline, prop)
		return
	}
	e.Inline[prop] = value
}

// Attr returns attribute name, or "" if unset.
func (e *Element) Attr(name string) string { return e.Attrs[name] }

// Hovered reports whether the cursor is over e or one of its descendants.
func (e *Element) Hovered() bool { return e.hovered }

// Closest returns e or its nearest ancestor that has attribute attr.
func (e *Element) Closest(attr string) *Element {
	for ; e != nil; e = e.Parent {
		if _, ok := e.Attrs[attr]; ok {
			return e
		}
	}
	return nil
}

// walk calls f for e and its descendants, depth first.
func (e *Element) walk(f func(*Element)) {
	f(e)
	for _, c := range e.Children {
		c.walk(f)
	}
}

// Parse builds an element tree from HTML-like markup. It supports
// elements with attributes (quoted or bare values, or none), self-closing
// tags (<br/>) and void ones that need no closing tag (<img>, <br>), comments, and the entities &lt; &gt; &amp; &quot; &#39;.
// Text is whitespace-collapsed and appended to its element's Text. The
// returned root is a "body" element holding the top-level elements.
func Parse(markup string) (*Element, error) {
	p := &parser{s: markup}
	root := New("body")
	if err := p.children(root); err != nil {
		return nil, err
	}
	if p.i < len(p.s) {
		return nil, p.errorf("unexpected closing tag")
	}
	return root, nil
}

type parser struct {
	s string
	i int
}

func (p *parser) errorf(format string, args ...any) error {
	line := 1 + strings.Count(p.s[:p.i], "\n")
	return fmt.Errorf("ui markup line %d: %s", line, fmt.Sprintf(format, args...))
}

// children parses content into parent until its closing tag or the end.
func (p *parser) children(parent *Element) error {
	for p.i < len(p.s) {
		switch {
		case strings.HasPrefix(p.s[p.i:], "<!--"):
			end := strings.Index(p.s[p.i:], "-->")
			if end < 0 {
				return p.errorf("unterminated comment")
			}
			p.i += end + 3
		case strings.HasPrefix(p.s[p.i:], "</"):
			return nil
		case p.s[p.i] == '<':
			el, err := p.element()
			if err != nil {
				return err
			}
			parent.Append(el)
		default:
			end := strings.IndexByte(p.s[p.i:], '<')
			if end < 0 {
				end = len(p.s) - p.i
			}
			addText(parent, p.s[p.i:p.i+end])
			p.i += end
		}
	}
	return nil
}

func addText(e *Element, raw string) {
	t := strings.Join(strings.Fields(unescape(raw)), " ")
	if t == "" {
		return
	}
	if e.Text != "" {
		e.Text += " "
	}
	e.Text += t
}

var entities = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&amp;", "&")

func unescape(s string) string { return entities.Replace(s) }

func (p *parser) element() (*Element, error) {
	p.i++ // '<'
	tag := p.name()
	if tag == "" {
		return nil, p.errorf("expected a tag name")
	}
	el := New(strings.ToLower(tag))
	for {
		p.space()
		if p.i >= len(p.s) {
			return nil, p.errorf("unterminated <%s>", el.Tag)
		}
		if strings.HasPrefix(p.s[p.i:], "/>") {
			p.i += 2
			return el, nil
		}
		if p.s[p.i] == '>' {
			p.i++
			if voidTags[el.Tag] {
				return el, nil
			}
			break
		}
		name := strings.ToLower(p.name())
		if name == "" {
			return nil, p.errorf("bad attribute in <%s>", el.Tag)
		}
		val := ""
		p.space()
		if p.i < len(p.s) && p.s[p.i] == '=' {
			p.i++
			p.space()
			var err error
			if val, err = p.value(); err != nil {
				return nil, err
			}
		}
		setAttr(el, name, unescape(val))
	}
	if err := p.children(el); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(p.s[p.i:], "</") {
		return nil, p.errorf("missing </%s>", el.Tag)
	}
	p.i += 2
	if end := strings.ToLower(p.name()); end != el.Tag {
		return nil, p.errorf("</%s> closes <%s>", end, el.Tag)
	}
	p.space()
	if p.i >= len(p.s) || p.s[p.i] != '>' {
		return nil, p.errorf("bad closing tag for <%s>", el.Tag)
	}
	p.i++
	return el, nil
}

// voidTags are elements that never have content, so need no closing tag.
var voidTags = map[string]bool{"img": true, "br": true}

func setAttr(el *Element, name, val string) {
	switch name {
	case "id":
		el.ID = val
	case "class":
		el.Classes = strings.Fields(val)
	case "style":
		for prop, v := range parseDecls(val) {
			el.SetStyle(prop, v)
		}
	}
	el.Attrs[name] = val
}

func (p *parser) name() string {
	start := p.i
	for p.i < len(p.s) && isNameChar(p.s[p.i]) {
		p.i++
	}
	return p.s[start:p.i]
}

func isNameChar(c byte) bool {
	return c == '-' || c == '_' || c == ':' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (p *parser) value() (string, error) {
	if p.i < len(p.s) && (p.s[p.i] == '"' || p.s[p.i] == '\'') {
		q := p.s[p.i]
		end := strings.IndexByte(p.s[p.i+1:], q)
		if end < 0 {
			return "", p.errorf("unterminated attribute value")
		}
		v := p.s[p.i+1 : p.i+1+end]
		p.i += end + 2
		return v, nil
	}
	start := p.i
	for p.i < len(p.s) && p.s[p.i] != '>' && p.s[p.i] != ' ' && p.s[p.i] != '/' {
		p.i++
	}
	return p.s[start:p.i], nil
}

func (p *parser) space() {
	for p.i < len(p.s) && strings.IndexByte(" \t\r\n", p.s[p.i]) >= 0 {
		p.i++
	}
}
