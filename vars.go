package ui

import (
	"image/color"
	"strings"
)

// Custom properties, as in CSS: "--name: value" sets one on the elements
// a rule matches, their descendants inherit it, and "var(--name)" or
// "var(--name, fallback)" in any value puts it there (nested var()s and
// custom properties made of others too). A value naming one that is unset
// and has no fallback, or one that refers to itself, is ignored, as an
// invalid value is. Names are case-sensitive; ":root" matches the
// document's root, the place for a sheet's shared values.

// maxVarDepth bounds how deeply var()s nest, cycles included.
const maxVarDepth = 16

// isCustom says whether a property is a custom one ("--name").
func isCustom(prop string) bool { return strings.HasPrefix(prop, "--") }

// customDecls copies decls' custom properties marked !important, or
// those not, into own, later ones replacing earlier.
func customDecls(own, decls map[string]string, important bool) {
	for k, v := range decls {
		if !isCustom(k) {
			continue
		}
		if v, imp := cutImportant(v); imp == important {
			own[k] = strings.TrimSpace(v)
		}
	}
}

// resolveCustom gives the custom properties an element has: inherited
// (already resolved) with its own over them, each own one's var()s
// substituted from the same set, so they may refer to one another in any
// order. An own one that can't be resolved is left out.
func resolveCustom(own, inherited map[string]string) map[string]string {
	out := make(map[string]string, len(inherited)+len(own))
	for k, v := range inherited {
		out[k] = v
	}
	for k := range own {
		delete(out, k) // own ones are resolved below, never the inherited
	}
	var resolve func(name string, depth int) (string, bool)
	resolve = func(name string, depth int) (string, bool) {
		if v, ok := out[name]; ok {
			return v, true
		}
		raw, ok := own[name]
		if !ok || depth > maxVarDepth {
			return "", false
		}
		v, ok := substituteWith(raw, func(n string) (string, bool) { return resolve(n, depth+1) }, depth)
		if ok {
			out[name] = v
		}
		return v, ok
	}
	for k := range own {
		resolve(k, 0)
	}
	return out
}

// substitute replaces every var() in v from vars.
func substitute(v string, vars map[string]string, depth int) (string, bool) {
	if !strings.Contains(v, "var(") {
		return v, true
	}
	return substituteWith(v, func(n string) (string, bool) {
		s, ok := vars[n]
		return s, ok
	}, depth)
}

// substituteWith replaces every var(--name[, fallback]) in v by what get
// gives for the name, else its fallback (itself substituted); false if
// one has neither or they nest too deeply.
func substituteWith(v string, get func(string) (string, bool), depth int) (string, bool) {
	if depth > maxVarDepth {
		return "", false
	}
	var b strings.Builder
	for {
		i := strings.Index(v, "var(")
		if i < 0 {
			b.WriteString(v)
			return b.String(), true
		}
		b.WriteString(v[:i])
		// The matching ")" and the first "," at this level.
		level, comma, end := 0, -1, -1
		for j := i + 4; j < len(v) && end < 0; j++ {
			switch v[j] {
			case '(':
				level++
			case ')':
				if level == 0 {
					end = j
				}
				level--
			case ',':
				if level == 0 && comma < 0 {
					comma = j
				}
			}
		}
		if end < 0 {
			return "", false
		}
		name, fallback := v[i+4:end], ""
		hasFallback := comma >= 0
		if hasFallback {
			name, fallback = v[i+4:comma], v[comma+1:end]
		}
		name = strings.TrimSpace(name)
		if !isCustom(name) {
			return "", false
		}
		got, ok := get(name)
		if !ok {
			if !hasFallback {
				return "", false
			}
			if got, ok = substituteWith(strings.TrimSpace(fallback), get, depth+1); !ok {
				return "", false
			}
		}
		b.WriteString(got)
		v = v[end+1:]
	}
}

// Vars gives the custom properties a sheet's ":root" rules set (each
// resolved, var()s and all): its shared values, for code that draws by
// itself to take its colours from the same place as the documents.
func (sh *Sheet) Vars() map[string]string {
	root := &Element{}
	sh.computeStyles(root)
	return root.Style.Vars
}

// ParseColor parses a CSS colour: a name, #rgb, #rgba, #rrggbb,
// #rrggbbaa, rgb() or rgba(). The numbers come back as written (not
// premultiplied).
func ParseColor(v string) (color.RGBA, bool) {
	return parseColor(strings.ToLower(strings.TrimSpace(v)))
}
