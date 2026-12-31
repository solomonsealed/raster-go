package raster

import (
	"math"
	"slices"
)

// Grid is a float32 grid of W columns and H rows, row-major: cell (r, c) is
// V[r*W+c]. NaN is no value. The zero Grid has no cells.
type Grid struct {
	W, H int
	V    []float32
}

// NewGrid returns a grid of NaN.
func NewGrid(w, h int) *Grid {
	g := &Grid{W: w, H: h, V: make([]float32, w*h)}
	for i := range g.V {
		g.V[i] = float32(math.NaN())
	}
	return g
}

// Clone returns a copy.
func (g *Grid) Clone() *Grid { return &Grid{g.W, g.H, slices.Clone(g.V)} }

// Valid reports whether a cell has a value.
func (g *Grid) Valid(i int) bool { return !isNaN(g.V[i]) }

func isNaN(v float32) bool { return v != v }

// NaN is the float32 no-value.
var NaN = float32(math.NaN())

// Mask is a bool grid, laid out as a Grid is. The zero Mask has no cells.
type Mask struct {
	W, H int
	V    []bool
}

// NewMask returns an empty mask.
func NewMask(w, h int) *Mask { return &Mask{W: w, H: h, V: make([]bool, w*h)} }

// Clone returns a copy.
func (m *Mask) Clone() *Mask { return &Mask{m.W, m.H, slices.Clone(m.V)} }

// Any reports whether any cell is set.
func (m *Mask) Any() bool { return slices.Contains(m.V, true) }

// Count returns the cells set.
func (m *Mask) Count() int {
	n := 0
	for _, v := range m.V {
		if v {
			n++
		}
	}
	return n
}

// Or sets m to m or o, and returns m.
func (m *Mask) Or(o *Mask) *Mask {
	for i, v := range o.V {
		m.V[i] = m.V[i] || v
	}
	return m
}

// AndNot clears in m the cells set in o, and returns m.
func (m *Mask) AndNot(o *Mask) *Mask {
	for i, v := range o.V {
		if v {
			m.V[i] = false
		}
	}
	return m
}

// Not returns the complement.
func (m *Mask) Not() *Mask {
	o := NewMask(m.W, m.H)
	for i, v := range m.V {
		o.V[i] = !v
	}
	return o
}

// Percentiles returns, for each cell of a w × h grid, the p-th percentile (0
// to 100, linear between order statistics, as NumPy's default) of the values
// of the items in it, and NaN where there are none. A p below 0 is taken as 0
// and one above 100 as 100, and a NaN p gives NaN in every cell, however many
// items a cell holds. cell gives each item's cell, or -1 to skip it, and vals
// its value. The answer doesn't depend on the order of the items.
func Percentiles(w, h int, cell []int32, vals []float32, p float64) *Grid {
	g := NewGrid(w, h)
	n := w * h
	start := make([]int32, n+1)
	for _, c := range cell {
		if c >= 0 {
			start[c+1]++
		}
	}
	for i := range n {
		start[i+1] += start[i]
	}
	grouped := make([]float32, start[n])
	pos := slices.Clone(start[:n])
	for i, c := range cell {
		if c >= 0 {
			grouped[pos[c]] = vals[i]
			pos[c]++
		}
	}
	for c := range n {
		s := grouped[start[c]:start[c+1]]
		if len(s) == 0 {
			continue
		}
		g.V[c] = quantile(s, p)
	}
	return g
}

// quantile returns the p-th percentile of vals, which it reorders.
func quantile(vals []float32, p float64) float32 {
	if p != p {
		return NaN
	}
	if len(vals) == 1 {
		return vals[0]
	}
	// Clamping before the arithmetic keeps i within vals, and leaves every
	// p from 0 to 100, -0 included, as it was.
	if p < 0 {
		p = 0
	} else if p > 100 {
		p = 100
	}
	f := p / 100 * float64(len(vals)-1)
	i := min(int(math.Floor(f)), len(vals)-1)
	place(vals, i)
	if i == len(vals)-1 {
		return vals[i]
	}
	t := float32(f - float64(i))
	return vals[i]*(1-t) + vals[i+1]*t
}

// few is the number of values up to which sorting is as fast as selecting.
const few = 12

// place reorders vals so that the values at i and i+1 are the ones that
// slices.Sort would put there.
func place(vals []float32, i int) {
	if len(vals) <= few {
		slices.Sort(vals)
		return
	}
	if slices.IsSorted(vals) {
		return
	}
	for _, v := range vals {
		// Only the sort can tell in which order it leaves 0 and -0, or NaN of
		// different bits.
		if isNaN(v) || v == 0 && math.Signbit(float64(v)) {
			slices.Sort(vals)
			return
		}
	}
	selectNth(vals, i)
	// The next value is the least of those after it.
	for j := i + 2; j < len(vals); j++ {
		if vals[j] < vals[i+1] {
			vals[j], vals[i+1] = vals[i+1], vals[j]
		}
	}
}

// selectNth reorders s, which holds no NaN, so that s[n] is the value that
// sorting would put there, with none larger before it and none smaller after
// it. It is Hoare's selection: move the values below a pivot to the front and
// those above it to the back, and go on in the part that holds n. That looks at
// each value about three times. After eight, it sorts what is left, so no order
// of the values takes quadratic time.
func selectNth(s []float32, n int) {
	for looks := 8 * len(s); len(s) > few && looks > 0; looks -= len(s) {
		a, b, c := s[len(s)/4], s[len(s)/2], s[len(s)*3/4]
		pivot := max(min(a, b), min(max(a, b), c)) // the median of the three
		i, j := 0, len(s)-1
		for i <= j {
			for s[i] < pivot {
				i++
			}
			for s[j] > pivot {
				j--
			}
			if i <= j {
				s[i], s[j] = s[j], s[i]
				i++
				j--
			}
		}
		if n <= j {
			s = s[:j+1]
		} else if n >= i {
			s, n = s[i:], n-i
		} else {
			return // s[n] is the pivot, between the two parts
		}
	}
	slices.Sort(s)
}

// Quantile returns the p-th percentile of values, as Percentiles computes it
// for a cell, and NaN for none. A p below 0 is taken as 0 and one above 100 as
// 100, and a NaN p gives NaN. It reorders a copy of vals.
func Quantile(vals []float32, p float64) float32 {
	if len(vals) == 0 {
		return NaN
	}
	return quantile(slices.Clone(vals), p)
}

// edt1 is Felzenszwalb and Huttenlocher's 1-D squared distance transform of f,
// with the index of each nearest source.
func edt1(f []float64, d []float64, idx []int, v []int, z []float64) {
	n := len(f)
	k := 0
	v[0] = 0
	z[0], z[1] = math.Inf(-1), math.Inf(1)
	for q := 1; q < n; q++ {
		if math.IsInf(f[q], 1) {
			continue
		}
		if math.IsInf(f[v[k]], 1) {
			v[k] = q
			continue
		}
		s := ((f[q] + float64(q*q)) - (f[v[k]] + float64(v[k]*v[k]))) / float64(2*q-2*v[k])
		for s <= z[k] {
			k--
			if k < 0 {
				break
			}
			s = ((f[q] + float64(q*q)) - (f[v[k]] + float64(v[k]*v[k]))) / float64(2*q-2*v[k])
		}
		k++
		v[k] = q
		z[k], z[k+1] = s, math.Inf(1)
	}
	k = 0
	for q := range n {
		for z[k+1] < float64(q) {
			k++
		}
		if math.IsInf(f[v[k]], 1) {
			d[q], idx[q] = math.Inf(1), -1
			continue
		}
		d[q] = float64((q-v[k])*(q-v[k])) + f[v[k]]
		idx[q] = v[k]
	}
}

// Distance returns, for every cell, the Euclidean distance in cells to the
// nearest cell of src, and that cell's index: an exact transform, as SciPy's
// distance_transform_edt. Cells with no source anywhere get +Inf and -1. src
// has at least one row and one column. It allocates its results, 16 bytes a
// cell, and 64 bytes a column.
func Distance(src *Mask) (dist []float64, nearest []int) {
	dist, nearest = make([]float64, src.W*src.H), make([]int, src.W*src.H)
	eachDistance(src, func(i int, d float64, j int) { dist[i], nearest[i] = d, j })
	return dist, nearest
}

// eachDistance calls f for every cell i, row by row, with what Distance returns
// for it. It holds the distances of one row at a time.
func eachDistance(src *Mask, f func(i int, dist float64, nearest int)) {
	w, h := src.W, src.H
	// For each column, the row of the last source above row r, -1 for none, and
	// of the first one from r on, h for none.
	above, below := make([]int, w), make([]int, w)
	for c := range w {
		above[c], below[c] = -1, -1
	}
	near, sq := make([]int, w), make([]float64, w) // the nearer one, and its distance squared
	d := make([]float64, w)
	idx, v, z := make([]int, w), make([]int, w), make([]float64, w+1)
	for r := range h {
		// Along the columns: the nearest row, the one above if both are as near,
		// and the squared distance to it. Then along the row.
		for c := range w {
			if below[c] < r {
				n := r
				for n < h && !src.V[n*w+c] {
					n++
				}
				above[c], below[c] = below[c], n
			}
			row := below[c]
			if a := above[c]; row == h || a >= 0 && r-a <= row-r {
				row = a
			}
			near[c], sq[c] = row, math.Inf(1)
			if row >= 0 {
				sq[c] = float64((r - row) * (r - row))
			}
		}
		edt1(sq, d, idx, v, z)
		for c, k := range idx {
			nearest := -1
			if k >= 0 {
				nearest = near[k]*w + k
			}
			f(r*w+c, math.Sqrt(d[c]), nearest)
		}
	}
}

// Dilate returns the cells within radius cells of the mask (a disc).
func Dilate(m *Mask, radius float64) *Mask {
	o := NewMask(m.W, m.H)
	eachDistance(m, func(i int, d float64, _ int) { o.V[i] = d <= radius })
	return o
}

// Erode returns the cells further than radius cells from outside the mask.
// Cells past the grid's edge count as set, so a mask touching the edge isn't
// eaten from it: the halo is what keeps edges honest.
func Erode(m *Mask, radius float64) *Mask {
	o := NewMask(m.W, m.H)
	eachDistance(m.Not(), func(i int, d float64, _ int) { o.V[i] = d > radius })
	return o
}

// Close dilates then erodes: it fills gaps and holes up to twice radius wide.
func Close(m *Mask, radius float64) *Mask { return Erode(Dilate(m, radius), radius) }

// Open erodes then dilates: it removes parts narrower than twice radius.
func Open(m *Mask, radius float64) *Mask { return Dilate(Erode(m, radius), radius) }

// Components labels 8-connected components of a mask from 1, in the order of
// their first cells, and returns their sizes in cells (sizes[0] is unused).
// Cells the mask doesn't set have label 0.
func Components(m *Mask) (labels []int32, sizes []int) {
	w, h := m.W, m.H
	labels = make([]int32, w*h)
	sizes = []int{0}
	stack := []int{}
	for s := range m.V {
		if !m.V[s] || labels[s] != 0 {
			continue
		}
		id := int32(len(sizes))
		sizes = append(sizes, 0)
		labels[s] = id
		stack = append(stack[:0], s)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			sizes[id]++
			r, c := i/w, i%w
			for dr := -1; dr <= 1; dr++ {
				for dc := -1; dc <= 1; dc++ {
					rr, cc := r+dr, c+dc
					if rr < 0 || rr >= h || cc < 0 || cc >= w {
						continue
					}
					j := rr*w + cc
					if m.V[j] && labels[j] == 0 {
						labels[j] = id
						stack = append(stack, j)
					}
				}
			}
		}
	}
	return labels, sizes
}

// RemoveSmall clears components smaller than minCells, in a copy.
func RemoveSmall(m *Mask, minCells int) *Mask {
	labels, sizes := Components(m)
	o := m.Clone()
	for i, l := range labels {
		if l != 0 && sizes[l] < minCells {
			o.V[i] = false
		}
	}
	return o
}

// FillHoles sets, in a copy, the holes in a mask of at most maxCells cells:
// 8-connected components of its complement that don't touch the grid's edge.
// m has at least one row and one column.
func FillHoles(m *Mask, maxCells int) *Mask {
	inv := m.Not()
	labels, sizes := Components(inv)
	edge := map[int32]bool{}
	w, h := m.W, m.H
	for c := range w {
		edge[labels[c]], edge[labels[(h-1)*w+c]] = true, true
	}
	for r := range h {
		edge[labels[r*w]], edge[labels[r*w+w-1]] = true, true
	}
	o := m.Clone()
	for i, l := range labels {
		if l != 0 && !edge[l] && sizes[l] <= maxCells {
			o.V[i] = true
		}
	}
	return o
}

// MinFilter and MaxFilter take the minimum or maximum over a square of side k
// (odd), ignoring NaN. They make grey opening and closing. The square stops at
// the grid's edge, and a cell whose square holds no value gets NaN. The time
// they take grows with the logarithm of k.
func MinFilter(g *Grid, k int) *Grid { return rank(g, k, minInto) }

// MaxFilter takes the maximum over a square of side k.
func MaxFilter(g *Grid, k int) *Grid { return rank(g, k, maxInto) }

// minInto sets each value of best to the smaller of itself and the one of v at
// the same index, ignoring NaN. v can be a later part of best: each of its
// values is read before it is set.
func minInto(best, v []float32) {
	best = best[:len(v)]
	for i, x := range v {
		if b := best[i]; x < b || isNaN(b) {
			best[i] = x
		}
	}
}

// maxInto is minInto for the larger value.
func maxInto(best, v []float32) {
	best = best[:len(v)]
	for i, x := range v {
		if b := best[i]; x > b || isNaN(b) {
			best[i] = x
		}
	}
}

// rank gives each cell the best value of the square around it: the best of each
// row of the square, and then the best of those. Of equal values, such as 0 and
// -0, the first counts.
func rank(g *Grid, k int, into func(best, v []float32)) *Grid {
	reach := k / 2
	if reach < 0 { // a square without cells
		return NewGrid(g.W, g.H)
	}
	// window looks to the right and down only. With cells without a value left
	// of the grid and above it, the square around cell (r, c) of the grid starts
	// at (r, c) of the larger one.
	left, up := min(reach, g.W), min(reach, g.H)
	line := make([]float32, left+g.W)
	out := NewGrid(g.W, up+g.H)
	for r := range g.H {
		for i := range line {
			line[i] = NaN
		}
		for c := range g.W {
			if v := g.V[r*g.W+c]; !isNaN(v) {
				line[left+c] = v
			}
		}
		window(line, 1, 2*left+1, into)
		copy(out.V[(up+r)*g.W:], line[:g.W])
	}
	window(out.V, g.W, 2*up+1, into)
	return &Grid{g.W, g.H, slices.Clip(out.V[:g.W*g.H])}
}

// window sets each value of v to the best of the k values from it on, step
// apart, or of as many as v has. It finds the best of 2, of 4, of 8 and so on
// up to k, each from two shorter windows, of which the last two may overlap.
func window(v []float32, step, k int, into func(best, v []float32)) {
	for n := 1; n < k; {
		more := min(n, k-n)
		into(v, v[more*step:])
		n += more
	}
}

// GreyOpen is a minimum then a maximum filter: it lowers peaks narrower than k.
func GreyOpen(g *Grid, k int) *Grid { return MaxFilter(MinFilter(g, k), k) }

// MaskedMedian replaces every cell of within by the median of the cells of
// within, with values, in the k × k square around it (k odd). Cells outside
// within keep their values, so an edge never mixes a roof with the street
// beside it. Cells without a value stay NaN. It returns a new grid.
func MaskedMedian(g *Grid, within *Mask, k int) *Grid {
	h := k / 2
	out := g.Clone()
	buf := make([]float32, 0, k*k)
	for r := range g.H {
		for c := range g.W {
			i := r*g.W + c
			if !within.V[i] || isNaN(g.V[i]) {
				continue
			}
			buf = buf[:0]
			for rr := max(r-h, 0); rr <= min(r+h, g.H-1); rr++ {
				for cc := max(c-h, 0); cc <= min(c+h, g.W-1); cc++ {
					j := rr*g.W + cc
					if within.V[j] && !isNaN(g.V[j]) {
						buf = append(buf, g.V[j])
					}
				}
			}
			out.V[i] = quantile(buf, 50)
		}
	}
	return out
}

// FillNearest gives every cell of target without a value the value of the
// nearest cell with one, if it is within maxDist cells, and returns the cells
// it filled. It writes g in place.
func FillNearest(g *Grid, target *Mask, maxDist float64) *Mask {
	have := NewMask(g.W, g.H)
	for i := range g.V {
		have.V[i] = !isNaN(g.V[i])
	}
	filled := NewMask(g.W, g.H)
	eachDistance(have, func(i int, d float64, j int) {
		if target.V[i] && !have.V[i] && j >= 0 && d <= maxDist {
			g.V[i] = g.V[j]
			filled.V[i] = true
		}
	})
	return filled
}

// FillHarmonic fills the cells of target that have no value with the harmonic
// surface through the cells around them: Laplace's equation, solved by
// successive over-relaxation from a nearest-neighbour start. It is how ground
// is laid under a building: smooth, and through every measured edge. Cells of
// target with no measured cell anywhere stay NaN. It writes g in place.
// iterations bounds the sweeps over each 4-connected group of holes; a group
// stops sooner once no value in it moves by 1e-4.
func FillHarmonic(g *Grid, target *Mask, iterations int) {
	have := NewMask(g.W, g.H)
	for i := range g.V {
		have.V[i] = !isNaN(g.V[i])
	}
	if !have.Any() {
		return
	}
	var holes []int
	eachDistance(have, func(i int, _ float64, j int) {
		if target.V[i] && !have.V[i] && j >= 0 {
			g.V[i] = g.V[j]
			holes = append(holes, i)
		}
	})
	// Holes that touch only through measured cells don't affect each other,
	// so each 4-connected group of holes relaxes until its own change is
	// small. A hole's value then depends on its group and the cells around
	// it, not on what else in the grid has no value: an area's edge, or a
	// building in another part of the block.
	const omega = 1.85
	w := g.W
	open := make([]bool, len(g.V)) // holes not yet in a group
	for _, i := range holes {
		open[i] = true
	}
	var group []int
	for _, start := range holes {
		if !open[start] {
			continue
		}
		open[start] = false
		group = append(group[:0], start)
		for k := 0; k < len(group); k++ {
			i := group[k]
			r, c := i/w, i%w
			for _, j := range [4]int{i - w, i + w, i - 1, i + 1} {
				if j < 0 || j >= len(g.V) || (j/w != r && j%w != c) || !open[j] {
					continue
				}
				open[j] = false
				group = append(group, j)
			}
		}
		slices.Sort(group)
		relax(g, group, iterations, omega)
	}
}

// relax runs successive over-relaxation over a 4-connected group of holes, in
// index order, until no value moves by 1e-4 or the iterations run out.
func relax(g *Grid, holes []int, iterations int, omega float32) {
	w, v := g.W, g.V
	// The cells left and right of a hole count if they are in its row, so a
	// sweep keeps track of where that starts. In a grid of one column they are
	// the cells above and below, and count again, as if the column were a row.
	length := w
	if w == 1 {
		length = len(v)
	}
	first := holes[0] - holes[0]%length
	for range iterations {
		var change float32
		start := first
		for _, i := range holes {
			if i >= start+length {
				start += length // a connected group skips no row
			}
			var sum float32
			n := 0
			if i >= w {
				sum, n = include(sum, n, v[i-w])
			}
			if i+w < len(v) {
				sum, n = include(sum, n, v[i+w])
			}
			if i > start {
				sum, n = include(sum, n, v[i-1])
			}
			if i+1 < start+length {
				sum, n = include(sum, n, v[i+1])
			}
			if n == 0 {
				continue
			}
			d := omega * (sum/float32(n) - v[i])
			v[i] += d
			change = max(change, float32(math.Abs(float64(d))))
		}
		if change < 1e-4 {
			break
		}
	}
}

// include adds v to the sum of n values, unless it is NaN.
func include(sum float32, n int, v float32) (float32, int) {
	if isNaN(v) {
		return sum, n
	}
	return sum + v, n + 1
}
