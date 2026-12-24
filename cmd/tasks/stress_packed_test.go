package main

import (
	"fmt"
	"sort"

	"github.com/Maxiviper117/voa/demo/organisms"
)

const stressPage = 64
const stressBranch = 32

type stressRecord struct {
	title  string
	height uint16
	done   bool
}
type packedLeaf struct {
	title  [stressPage]string
	height [stressPage]uint16
	done   uint64
}
type packedBranch struct {
	child  [stressBranch]*packedNode
	prefix [stressBranch]uint64
}
type packedNode struct {
	leaf   *packedLeaf
	branch *packedBranch
	sum    uint64
}
type packedRows struct {
	root        *packedNode
	size, depth int
}

func makeStressRecord(i int) stressRecord {
	return stressRecord{organisms.TaskTitle(i + 1), uint16(48 + (i%5)*8), i%5 == 4}
}
func buildPacked(n int, record func(int) stressRecord) packedRows {
	depth, cap := 0, stressPage
	for cap < n {
		depth++
		cap *= stressBranch
	}
	var build func(int, int) *packedNode
	build = func(start, d int) *packedNode {
		if start >= n {
			return nil
		}
		if d == 0 {
			p := new(packedLeaf)
			var sum uint64
			for j := 0; j < min(stressPage, n-start); j++ {
				r := record(start + j)
				p.title[j] = r.title
				p.height[j] = r.height
				sum += uint64(r.height)
				if r.done {
					p.done |= 1 << j
				}
			}
			return &packedNode{leaf: p, sum: sum}
		}
		b := new(packedBranch)
		var sum uint64
		step := stressPage << ((d - 1) * 5)
		for j := 0; j < stressBranch; j++ {
			b.child[j] = build(start+j*step, d-1)
			if b.child[j] != nil {
				sum += b.child[j].sum
			}
			b.prefix[j] = sum
		}
		return &packedNode{branch: b, sum: sum}
	}
	return packedRows{build(0, depth), n, depth}
}
func (p packedRows) leaf(i int) *packedLeaf {
	if i < 0 || i >= p.size {
		panic("bad packed index")
	}
	n := p.root
	page := i / stressPage
	for d := p.depth; d > 0; d-- {
		n = n.branch.child[(page>>((d-1)*5))&31]
	}
	return n.leaf
}
func (p packedRows) get(i int) stressRecord {
	l := p.leaf(i)
	j := i % stressPage
	return stressRecord{l.title[j], l.height[j], l.done&(1<<j) != 0}
}
func (p packedRows) set(i int, r stressRecord) packedRows {
	if i < 0 || i >= p.size || r.height == 0 {
		panic("invalid packed write")
	}
	page, j := i/stressPage, i%stressPage
	var replace func(*packedNode, int) *packedNode
	replace = func(old *packedNode, d int) *packedNode {
		if d == 0 {
			l := *old.leaf
			sum := old.sum - uint64(l.height[j]) + uint64(r.height)
			l.title[j], l.height[j] = r.title, r.height
			if r.done {
				l.done |= 1 << j
			} else {
				l.done &^= 1 << j
			}
			return &packedNode{leaf: &l, sum: sum}
		}
		b := *old.branch
		k := (page >> ((d - 1) * 5)) & 31
		before := b.child[k]
		b.child[k] = replace(before, d-1)
		for j := k; j < stressBranch; j++ {
			b.prefix[j] = b.prefix[j] - before.sum + b.child[k].sum
		}
		return &packedNode{branch: &b, sum: b.prefix[stressBranch-1]}
	}
	p.root = replace(p.root, p.depth)
	return p
}
func (p packedRows) total() uint64 { return p.root.sum }
func (p packedRows) offset(i int) uint64 {
	if i < 0 || i > p.size {
		panic("bad offset index")
	}
	if i == p.size {
		return p.total()
	}
	n := p.root
	page, j := i/stressPage, i%stressPage
	var out uint64
	for d := p.depth; d > 0; d-- {
		k := (page >> ((d - 1) * 5)) & 31
		if k > 0 {
			out += n.branch.prefix[k-1]
		}
		n = n.branch.child[k]
	}
	for k := 0; k < j; k++ {
		out += uint64(n.leaf.height[k])
	}
	return out
}

// at uses per-branch prefix sums and at most 64 leaf height reads.
// Returns first visible row and its global content coordinate.
func (p packedRows) at(y uint64) (int, uint64) {
	if y >= p.total() {
		return p.size, p.total()
	}
	n := p.root
	var top uint64
	page := 0
	for d := p.depth; d > 0; d-- {
		k := sort.Search(stressBranch, func(k int) bool { return n.branch.prefix[k] > y })
		if k >= stressBranch {
			panic("bad prefix")
		}
		if k > 0 {
			v := n.branch.prefix[k-1]
			y -= v
			top += v
		}
		page += k << ((d - 1) * 5)
		n = n.branch.child[k]
	}
	j := 0
	for ; j < stressPage && page*stressPage+j < p.size; j++ {
		h := uint64(n.leaf.height[j])
		if y < h {
			break
		}
		y -= h
		top += h
	}
	if j == stressPage {
		panic("bad leaf prefix")
	}
	return page*stressPage + j, top
}

type visibleStressRow struct {
	id     int
	top    uint64
	record stressRecord
}

func (p packedRows) window(y uint64, height uint64) []visibleStressRow {
	i, top := p.at(y)
	out := make([]visibleStressRow, 0, 24)
	for ; i < p.size && top < y+height; i++ {
		r := p.get(i)
		out = append(out, visibleStressRow{i, top, r})
		top += uint64(r.height)
	}
	return out
}

type flatStressRows []stressRecord

func buildFlat(n int) flatStressRows {
	a := make(flatStressRows, n)
	for i := range a {
		a[i] = makeStressRecord(i)
	}
	return a
}
func (a flatStressRows) total() uint64 {
	var size uint64
	for _, r := range a {
		size += uint64(r.height)
	}
	return size
}
func (a flatStressRows) window(offset, height uint64) []visibleStressRow {
	top := uint64(0)
	out := make([]visibleStressRow, 0, 24)
	for i, r := range a {
		if top+uint64(r.height) > offset && top < offset+height {
			out = append(out, visibleStressRow{i, top, r})
		}
		top += uint64(r.height)
		if top >= offset+height {
			break
		}
	}
	return out
}
func (a flatStressRows) get(i int) stressRecord { return a[i] }
func (a flatStressRows) set(i int, r stressRecord) flatStressRows {
	b := append(flatStressRows(nil), a...)
	b[i] = r
	return b
}
func (p packedRows) String() string {
	return fmt.Sprintf("%d rows, %d pixels, depth %d", p.size, p.total(), p.depth)
}
