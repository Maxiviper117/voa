// Package textdoc implements a line-virtualized editable text document.
// It deliberately does not depend on widgets, platform, or text shaping.
package textdoc

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Line is a stable logical line identity and content revision. Insertion or
// deletion elsewhere cannot invalidate unchanged lines.
type Line struct {
	ID, Revision uint64
	Text         string
}

// Position addresses a UTF-8 byte boundary on a zero-based logical line.
// Grapheme navigation is the caller's responsibility.
type Position struct{ Line, Byte int }

type node struct {
	line        Line
	left, right *node
	n           int
	priority    uint64
}

// Document owns an implicit order-statistic treap of lines. It is single-owner;
// the initial construction is linear and edits touch tree paths and new lines,
// not the entire document.
type Document struct {
	root         *node
	next, random uint64
}

func count(n *node) int {
	if n == nil {
		return 0
	}
	return n.n
}
func update(n *node) { n.n = 1 + count(n.left) + count(n.right) }
func merge(a, b *node) *node {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a.priority > b.priority {
		a.right = merge(a.right, b)
		update(a)
		return a
	}
	b.left = merge(a, b.left)
	update(b)
	return b
}
func split(r *node, k int) (*node, *node) {
	if r == nil {
		return nil, nil
	}
	l := count(r.left)
	if k <= l {
		a, b := split(r.left, k)
		r.left = b
		update(r)
		return a, r
	}
	a, b := split(r.right, k-l-1)
	r.right = a
	update(r)
	return r, b
}
func nth(r *node, index int) *node {
	for r != nil {
		l := count(r.left)
		if index == l {
			return r
		}
		if index < l {
			r = r.left
		} else {
			index -= l + 1
			r = r.right
		}
	}
	return nil
}
func (d *Document) newNode(text string) *node {
	d.next++
	// SplitMix64, deterministic, independent of input text/position.
	d.random += 0x9e3779b97f4a7c15
	z := d.random
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return &node{line: Line{ID: d.next, Revision: 1, Text: text}, priority: z, n: 1}
}
func recompute(n *node) {
	if n != nil {
		recompute(n.left)
		recompute(n.right)
		update(n)
	}
}

// NewLines constructs a document from count individual lines, each without LF.
// The source is called exactly once per line; at least one empty line exists.
func NewLines(length int, source func(int) string) (*Document, error) {
	if length < 0 || (length > 0 && source == nil) {
		return nil, fmt.Errorf("invalid line source")
	}
	d := &Document{}
	if length == 0 {
		d.root = d.newNode("")
		return d, nil
	}
	stack := make([]*node, 0, 64)
	for i := 0; i < length; i++ {
		s := source(i)
		if !utf8.ValidString(s) || strings.ContainsRune(s, '\n') {
			return nil, fmt.Errorf("invalid UTF-8 logical line %d", i)
		}
		v := d.newNode(s)
		for len(stack) > 0 && stack[len(stack)-1].priority < v.priority {
			v.left = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			stack[len(stack)-1].right = v
		}
		stack = append(stack, v)
	}
	d.root = stack[0]
	recompute(d.root)
	return d, nil
}

// New constructs a UTF-8 document, splitting on LF and preserving trailing lines.
func New(text string) (*Document, error) {
	lines := strings.Split(text, "\n")
	return NewLines(len(lines), func(i int) string { return lines[i] })
}

// Len reports the logical line count.
func (d *Document) Len() int { return count(d.root) }

// LineAt looks up a line in logarithmic expected time.
func (d *Document) LineAt(i int) (Line, bool) {
	if i < 0 || i >= d.Len() {
		return Line{}, false
	}
	n := nth(d.root, i)
	return n.line, true
}
func sliceLines(r *node, start, end int, out *[]Line) {
	if r == nil || start >= end {
		return
	}
	l := count(r.left)
	if start < l {
		sliceLines(r.left, start, min(end, l), out)
	}
	if start <= l && end > l {
		*out = append(*out, r.line)
	}
	if end > l+1 {
		sliceLines(r.right, max(0, start-l-1), end-l-1, out)
	}
}

// View appends at most limit visible logical lines. It reads only the tree
// paths and requested range; callers can reuse dst across scroll frames.
func (d *Document) View(dst []Line, start, limit int) []Line {
	start = min(max(start, 0), d.Len())
	limit = min(max(limit, 0), d.Len()-start)
	sliceLines(d.root, start, start+limit, &dst)
	return dst
}
func validByte(s string, i int) bool {
	return i >= 0 && i <= len(s) && (i == len(s) || utf8.RuneStart(s[i]))
}

// Replace atomically replaces [start,end) by UTF-8 text. Unaffected lines keep
// identity; the first touched line keeps identity but gets a new revision.
func (d *Document) Replace(start, end Position, text string) error {
	a, aok := d.LineAt(start.Line)
	b, bok := d.LineAt(end.Line)
	if !aok || !bok || start.Line > end.Line || (start.Line == end.Line && start.Byte > end.Byte) || !validByte(a.Text, start.Byte) || !validByte(b.Text, end.Byte) || !utf8.ValidString(text) {
		return fmt.Errorf("invalid document replacement")
	}
	if start.Line == end.Line && a.Text[start.Byte:end.Byte] == text {
		return nil
	}
	// Build replacement lines before mutating the tree.
	joined := a.Text[:start.Byte] + text + b.Text[end.Byte:]
	lines := strings.Split(joined, "\n")
	left, rest := split(d.root, start.Line)
	_, right := split(rest, end.Line-start.Line+1)
	first := d.newNode(lines[0])
	first.line.ID = a.ID
	first.line.Revision = a.Revision + 1
	var mid *node = first
	for _, s := range lines[1:] {
		mid = merge(mid, d.newNode(s))
	}
	d.root = merge(merge(left, mid), right)
	return nil
}
