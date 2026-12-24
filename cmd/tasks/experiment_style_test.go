package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/style"
	"math"
)

// Distinct typed families; declaration operands are concrete data, not closures.
type expDp float64
type expToken uint8

const (
	tokenSurface expToken = iota + 1
	tokenText
	tokenBorder
	tokenFocus
	tokenHover
)

type expTheme struct{ colors [6]style.Color }

func taskTheme() expTheme {
	var t expTheme
	for key, name := range map[expToken]string{tokenSurface: "slate-950", tokenText: "slate-100", tokenBorder: "slate-700", tokenFocus: "indigo-400", tokenHover: "slate-800"} {
		t.colors[key], _ = style.NamedColor(name)
	}
	return t
}

type expProp uint8

const (
	propGrow expProp = iota + 1
	propHeight
	propPaddingX
	propFontSize
	propRadius
	propBG
	propFG
	propBorder
)

type expPhase uint8

const (
	expLayout expPhase = 1 << iota
	expGlyph
	expPaint
	expComposite
)

type expCondition uint8

const (
	expFocused expCondition = 1 << iota
	expHovered
)

type expRule struct {
	property expProp
	length   expDp
	token    expToken
	when     expCondition
}

func expHeight(v expDp) expRule                 { return expRule{property: propHeight, length: v} }
func expPadding(v expDp) expRule                { return expRule{property: propPaddingX, length: v} }
func expFont(v expDp) expRule                   { return expRule{property: propFontSize, length: v} }
func expRadius(v expDp) expRule                 { return expRule{property: propRadius, length: v} }
func expBackground(v expToken) expRule          { return expRule{property: propBG, token: v} }
func expForeground(v expToken) expRule          { return expRule{property: propFG, token: v} }
func expBorder(v expToken) expRule              { return expRule{property: propBorder, token: v} }
func expWhen(c expCondition, v expRule) expRule { v.when = c; return v }

// Resolve is a single indexed value read per state given a frozen theme. The
// compilation traverses typed rules once. This small state table is suitable for
// two local flags, not a proposal to enumerate arbitrary condition cross-products.
type compiledEditor struct{ cases [4]style.Style }

func compileEditor(t expTheme, rules ...expRule) (compiledEditor, error) {
	var c compiledEditor
	for mask := range c.cases {
		s := style.Style{Size: 16, FG: t.colors[tokenText], Stroke: t.colors[tokenBorder]}
		for _, r := range rules {
			if expCondition(mask)&r.when != r.when {
				continue
			}
			if math.IsNaN(float64(r.length)) || math.IsInf(float64(r.length), 0) || r.length < 0 {
				return c, fmt.Errorf("illegal length")
			}
			if r.token > 0 && (int(r.token) >= len(t.colors) || t.colors[r.token] == 0) {
				return c, fmt.Errorf("missing theme token")
			}
			switch r.property {
			case propGrow:
				s.Grow = true
			case propHeight:
				s.H = float64(r.length)
			case propPaddingX:
				s.PX = float64(r.length)
			case propFontSize:
				s.Size = float64(r.length)
			case propRadius:
				s.Radius = float64(r.length)
			case propBG:
				s.BG = t.colors[r.token]
			case propFG:
				s.FG = t.colors[r.token]
			case propBorder:
				s.Border = true
				s.BorderWidth = 1
				s.Stroke = t.colors[r.token]
			default:
				return c, fmt.Errorf("unknown property")
			}
		}
		c.cases[mask] = s
	}
	return c, nil
}
func (c compiledEditor) resolve(mask expCondition) style.Style { return c.cases[mask&3] }
func taskEditorProgram() compiledEditor {
	c, e := compileEditor(taskTheme(), expRule{property: propGrow}, expHeight(40), expPadding(12), expFont(14), expRadius(8), expBackground(tokenSurface), expForeground(tokenText), expBorder(tokenBorder), expWhen(expFocused, expBorder(tokenFocus)), expWhen(expHovered, expBackground(tokenHover)))
	if e != nil {
		panic(e)
	}
	return c
}
func editorClass(mask expCondition) string {
	cl := "flex-1 h-10 text-sm rounded-lg px-3 border border-slate-700 bg-slate-950"
	if mask&expFocused != 0 {
		cl += " border-indigo-400"
	}
	if mask&expHovered != 0 {
		cl += " bg-slate-800"
	}
	return cl
}
func phaseDiff(a, b style.Style) expPhase {
	var d expPhase
	if a.W != b.W || a.H != b.H || a.Grow != b.Grow || a.PX != b.PX || a.PY != b.PY || a.Row != b.Row || a.Gap != b.Gap {
		d |= expLayout
	}
	if a.Size != b.Size || a.Bold != b.Bold || a.Mono != b.Mono {
		d |= expGlyph | expLayout | expPaint
	}
	if a.BG != b.BG || a.FG != b.FG || a.Border != b.Border || a.Stroke != b.Stroke || a.Radius != b.Radius || a.BorderWidth != b.BorderWidth || a.RingWidth != b.RingWidth || a.RingColor != b.RingColor {
		d |= expPaint
	}
	return d
}
