package ui

import (
	"fmt"
	"strings"
)

// Sheet is a parsed style sheet.
type Sheet struct {
	rules []rule
}

type rule struct {
	sel   selector
	decls map[string]string
	order int // position in the sheet; later rules win ties
}

// selector is a complex selector: compound parts joined by combinators,
// stored right to left (parts[0] is the element being matched).
type selector struct {
	parts []compound
	// combs[i] joins parts[i] to parts[i+1]: ' ' (descendant) or '>'
	// (child).
	combs []byte
	spec  [3]int // ids, classes + pseudo-classes, tags
}

type compound struct {
	tag     string // "" or "*" = any
	id      string
	classes []string
	hover   bool
	root    bool // :root, the document's root element
}

// ParseCSS parses a style sheet. Supported:
//
//   - rules "selectors { property: value; ... }" and /* comments */
//   - selector lists separated by commas
//   - compound selectors of a tag (or *), #id, .class, :hover and :root,
//     e.g. "div.slot:hover"
//   - custom properties, "--name: value", used as var(--name) or
//     var(--name, fallback) (vars.go)
//   - descendant ("a b") and child ("a > b") combinators
//
// Specificity and order decide between rules as in CSS: ids beat classes
// beat tags, and later rules win ties. Inline styles beat every rule, and
// a value marked "!important" beats every value that is not. See Style for
// the properties.
func ParseCSS(src string) (*Sheet, error) {
	sh := &Sheet{}
	if err := sh.Add(src); err != nil {
		return nil, err
	}
	return sh, nil
}

// Add parses more rules into the sheet, after the existing ones.
func (sh *Sheet) Add(src string) error {
	src = stripComments(src)
	for {
		open := strings.IndexByte(src, '{')
		if open < 0 {
			if strings.TrimSpace(src) != "" {
				return fmt.Errorf("css: trailing text %q", strings.TrimSpace(src))
			}
			return nil
		}
		close := strings.IndexByte(src[open:], '}')
		if close < 0 {
			return fmt.Errorf("css: missing } after %q", strings.TrimSpace(src[:open]))
		}
		decls := parseDecls(src[open+1 : open+close])
		for _, s := range strings.Split(src[:open], ",") {
			sel, err := parseSelector(s)
			if err != nil {
				return err
			}
			sh.rules = append(sh.rules, rule{sel: sel, decls: decls, order: len(sh.rules)})
		}
		src = src[open+close+1:]
	}
}

func stripComments(s string) string {
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + " " + s[i+2+j+2:]
	}
}

// parseDecls parses "prop: value; prop: value" into a map.
func parseDecls(s string) map[string]string {
	out := map[string]string{}
	for _, d := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !isCustom(k) { // custom properties' names are case-sensitive
			k = strings.ToLower(k)
		}
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func parseSelector(s string) (selector, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ">", " > "))
	if s == "" {
		return selector{}, fmt.Errorf("css: empty selector")
	}
	var parts []compound
	var combs []byte
	next := byte(' ')
	for _, tok := range strings.Fields(s) {
		if tok == ">" {
			if len(parts) == 0 {
				return selector{}, fmt.Errorf("css: selector %q starts with >", s)
			}
			next = '>'
			continue
		}
		c, err := parseCompound(tok)
		if err != nil {
			return selector{}, err
		}
		if len(parts) > 0 {
			combs = append(combs, next)
		}
		parts = append(parts, c)
		next = ' '
	}
	if next == '>' {
		return selector{}, fmt.Errorf("css: selector %q ends with >", s)
	}
	sel := selector{}
	// Store right to left: the subject comes first.
	for i := len(parts) - 1; i >= 0; i-- {
		sel.parts = append(sel.parts, parts[i])
		c := parts[i]
		if c.id != "" {
			sel.spec[0]++
		}
		sel.spec[1] += len(c.classes)
		if c.hover {
			sel.spec[1]++
		}
		if c.root {
			sel.spec[1]++
		}
		if c.tag != "" && c.tag != "*" {
			sel.spec[2]++
		}
	}
	for i := len(combs) - 1; i >= 0; i-- {
		sel.combs = append(sel.combs, combs[i])
	}
	return sel, nil
}

func parseCompound(tok string) (compound, error) {
	var c compound
	i := 0
	read := func() string {
		start := i
		for i < len(tok) && isNameChar(tok[i]) && tok[i] != ':' {
			i++
		}
		return tok[start:i]
	}
	if i < len(tok) && tok[i] == '*' {
		c.tag = "*"
		i++
	} else {
		c.tag = strings.ToLower(read())
	}
	for i < len(tok) {
		kind := tok[i]
		i++
		name := read()
		if name == "" {
			return c, fmt.Errorf("css: bad selector %q", tok)
		}
		switch kind {
		case '#':
			c.id = name
		case '.':
			c.classes = append(c.classes, name)
		case ':':
			switch name {
			case "hover":
				c.hover = true
			case "root":
				c.root = true
			default:
				return c, fmt.Errorf("css: unsupported pseudo-class :%s", name)
			}
		default:
			return c, fmt.Errorf("css: bad selector %q", tok)
		}
	}
	return c, nil
}

func (c *compound) matches(e *Element) bool {
	if c.tag != "" && c.tag != "*" && c.tag != e.Tag {
		return false
	}
	if c.id != "" && c.id != e.ID {
		return false
	}
	for _, cl := range c.classes {
		if !e.HasClass(cl) {
			return false
		}
	}
	if c.root && e.Parent != nil {
		return false
	}
	return !c.hover || e.hovered
}

func (s *selector) matches(e *Element) bool { return s.matchFrom(0, e) }

func (s *selector) matchFrom(i int, e *Element) bool {
	if !s.parts[i].matches(e) {
		return false
	}
	if i == len(s.parts)-1 {
		return true
	}
	if s.combs[i] == '>' {
		return e.Parent != nil && s.matchFrom(i+1, e.Parent)
	}
	for a := e.Parent; a != nil; a = a.Parent {
		if s.matchFrom(i+1, a) {
			return true
		}
	}
	return false
}

// Query returns the elements under root (inclusive) matching a selector
// list, in document order.
func Query(root *Element, sel string) ([]*Element, error) {
	var sels []selector
	for _, s := range strings.Split(sel, ",") {
		ps, err := parseSelector(s)
		if err != nil {
			return nil, err
		}
		sels = append(sels, ps)
	}
	var out []*Element
	root.walk(func(e *Element) {
		for i := range sels {
			if sels[i].matches(e) {
				out = append(out, e)
				return
			}
		}
	})
	return out, nil
}
