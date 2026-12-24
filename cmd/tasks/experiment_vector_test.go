package main

// A 32-way persistent vector. Existing snapshots share all unchanged branches;
// writes copy only the leaf and ancestors.
const experimentBranch = 32

type expVecNode[T any] struct {
	children [experimentBranch]*expVecNode[T]
	values   *[experimentBranch]T
}
type expVec[T any] struct {
	root        *expVecNode[T]
	depth, size int
}

func makeExpVec[T any](values []T) expVec[T] {
	d, cap := 0, experimentBranch
	for cap < len(values) {
		d++
		cap *= experimentBranch
	}
	var build func(int, int) *expVecNode[T]
	build = func(start, depth int) *expVecNode[T] {
		if start >= len(values) {
			return nil
		}
		n := new(expVecNode[T])
		if depth == 0 {
			n.values = new([experimentBranch]T)
			copy(n.values[:], values[start:min(start+experimentBranch, len(values))])
		} else {
			step := 1 << (depth * 5)
			for i := 0; i < experimentBranch; i++ {
				n.children[i] = build(start+i*step, depth-1)
			}
		}
		return n
	}
	return expVec[T]{build(0, d), d, len(values)}
}
func (v expVec[T]) get(i int) T {
	if i < 0 || i >= v.size {
		panic("index outside vector")
	}
	n := v.root
	for d := v.depth; d > 0; d-- {
		n = n.children[(i>>(5*d))&31]
	}
	return n.values[i&31]
}
func (v expVec[T]) set(i int, value T) expVec[T] {
	if i < 0 || i >= v.size {
		panic("index outside vector")
	}
	var replace func(*expVecNode[T], int) *expVecNode[T]
	replace = func(old *expVecNode[T], d int) *expVecNode[T] {
		n := *old
		if d == 0 {
			a := *old.values
			a[i&31] = value
			n.values = &a
		} else {
			j := (i >> (5 * d)) & 31
			n.children[j] = replace(old.children[j], d-1)
		}
		return &n
	}
	v.root = replace(v.root, v.depth)
	return v
}

// diffExpVec uses pointer identity to skip entire unchanged chunks. Size changes
// are structural and deliberately handled by the caller's recovery path.
func diffExpVec[T comparable](a, b expVec[T], visit func(T, T), visits *int) {
	if a.size != b.size || a.depth != b.depth {
		panic("structural diff requires recovery")
	}
	var diff func(*expVecNode[T], *expVecNode[T], int, int)
	diff = func(x, y *expVecNode[T], d, start int) {
		*visits++
		if x == y || start >= a.size {
			return
		}
		if d == 0 {
			for i := 0; i < min(32, a.size-start); i++ {
				if x.values[i] != y.values[i] {
					visit(x.values[i], y.values[i])
				}
			}
			return
		}
		step := 1 << (d * 5)
		for i := 0; i < 32 && start+i*step < a.size; i++ {
			diff(x.children[i], y.children[i], d-1, start+i*step)
		}
	}
	diff(a.root, b.root, a.depth, 0)
}
