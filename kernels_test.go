package raster

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// mask reads rows of # (set) and . (clear).
func mask(rows ...string) *Mask {
	m := NewMask(len(rows[0]), len(rows))
	for r, row := range rows {
		for c, ch := range row {
			m.V[r*m.W+c] = ch == '#'
		}
	}
	return m
}

// show writes a mask as mask reads it, rows separated by spaces.
func show(m *Mask) string {
	var b strings.Builder
	for i, v := range m.V {
		if i > 0 && i%m.W == 0 {
			b.WriteByte(' ')
		}
		if v {
			b.WriteByte('#')
		} else {
			b.WriteByte('.')
		}
	}
	return b.String()
}

func sameCells(a, b []float32) bool {
	return slices.EqualFunc(a, b, func(x, y float32) bool { return x == y || (isNaN(x) && isNaN(y)) })
}

func TestGridAndMask(t *testing.T) {
	g := NewGrid(3, 2)
	if len(g.V) != 6 || g.Valid(0) {
		t.Fatalf("new grid %v", g.V)
	}
	c := g.Clone()
	c.V[1] = 4
	if g.Valid(1) || !c.Valid(1) {
		t.Errorf("clone shares cells: %v, %v", g.V, c.V)
	}

	m := mask("#..", ".#.")
	if !m.Any() || m.Count() != 2 || NewMask(3, 2).Any() {
		t.Errorf("Any or Count of %s", show(m))
	}
	if got := show(m.Not()); got != ".## #.#" {
		t.Errorf("Not: %s", got)
	}
	if got := show(m.Clone().Or(mask("..#", "..."))); got != "#.# .#." {
		t.Errorf("Or: %s", got)
	}
	if got := show(m.Clone().AndNot(mask("#.#", "..."))); got != "... .#." {
		t.Errorf("AndNot: %s", got)
	}
	if got := show(m); got != "#.. .#." {
		t.Errorf("a clone's changes reached the mask: %s", got)
	}
}

func TestQuantile(t *testing.T) {
	if q := Quantile(nil, 50); !isNaN(q) {
		t.Errorf("of none: %v", q)
	}
	vals := []float32{4, 1, 3, 2}
	for _, c := range []struct{ p, want float64 }{{0, 1}, {25, 1.75}, {50, 2.5}, {100, 4}} {
		if q := Quantile(vals, c.p); float64(q) != c.want {
			t.Errorf("%vth: got %v want %v", c.p, q, c.want)
		}
	}
	if !slices.Equal(vals, []float32{4, 1, 3, 2}) {
		t.Errorf("vals reordered: %v", vals)
	}
}

// Selecting gives the bits that sorting gives, whatever the values are and
// whatever their order: 0 beside -0, ties, NaN and infinite values.
func TestQuantileAsSorted(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 9))
	inf, negZero := float32(math.Inf(1)), float32(math.Copysign(0, -1))
	kinds := [][]float32{nil, {1, 2, 3, 4}, {0, negZero, 1, -1}, {inf, -inf, 1, 2, 3}, {NaN, 0, 1, 2}}
	for iter := range 5000 {
		vals := make([]float32, 1+r.IntN(200))
		kind := kinds[iter%len(kinds)]
		for i := range vals {
			if vals[i] = r.Float32(); kind != nil {
				vals[i] = kind[r.IntN(len(kind))]
			}
		}
		switch r.IntN(4) {
		case 0:
			slices.Sort(vals)
		case 1:
			slices.Sort(vals)
			slices.Reverse(vals)
		}
		sorted := slices.Clone(vals)
		slices.Sort(sorted)
		for _, p := range []float64{0, 10, 50, 95, 100, 100 * r.Float64()} {
			got, want := Quantile(vals, p), quantile(sorted, p)
			if math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("%vth percentile of %v: got %v, sorted %v", p, vals, got, want)
			}
		}
	}
}

// A percentile takes a fraction of the time of sorting the values (issue #9),
// and no order of the values makes it take many times as long. The fastest of
// several runs in turn counts, so that a busy machine doesn't decide the test.
func TestQuantileTime(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	random := make([]float32, 200_000)
	for i := range random {
		random[i] = r.Float32()
	}
	for _, c := range []struct {
		name string
		vals []float32
		most float64 // of the time of sorting
	}{{"random", random, 0.5}, {"worst", worstOrder(len(random)), 5}} {
		sorting, selecting := time.Hour, time.Hour
		for range 5 {
			start := time.Now()
			slices.Sort(slices.Clone(c.vals))
			sorting = min(sorting, time.Since(start))
			start = time.Now()
			Quantile(c.vals, 50)
			selecting = min(selecting, time.Since(start))
		}
		if float64(selecting) > c.most*float64(sorting) {
			t.Errorf("%s order: the median took %v, sorting %v", c.name, selecting, sorting)
		}
	}
}

// worstOrder returns 1 to n in the order in which each pivot of selectNth is
// the second smallest of the values left, so that it sets only two aside.
func worstOrder(n int) []float32 {
	vals := make([]float32, n)
	at := make([]int, n) // where the value that is now at i began
	for i := range at {
		at[i] = i
	}
	next := float32(1)
	for ; len(at) > few; at = at[2:] {
		a, b := len(at)/4, len(at)/2 // two of the three that the pivot comes from
		vals[at[a]], vals[at[b]] = next, next+1
		next += 2
		at[0], at[b] = at[b], at[0] // as the partition swaps them
		at[1], at[a] = at[a], at[1]
	}
	for _, i := range at {
		vals[i] = next
		next++
	}
	return vals
}

// A p below 0 is taken as 0 and one above 100 as 100, and a NaN p gives NaN,
// whether a cell holds no value, one or many (issue #2: two or more values
// panicked for a negative or NaN p, and on amd64 for p = +Inf or 1e300).
func TestQuantileOutOfRange(t *testing.T) {
	nan := float32(math.NaN())
	same := func(a, b float32) bool { return a == b || (isNaN(a) && isNaN(b)) }
	call := func(t *testing.T, name string, f func() []float32) (got []float32) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s panicked: %v", name, r)
			}
		}()
		return f()
	}
	for _, c := range []struct {
		p         float64
		four, one float32 // of 4 1 3 2, and of 7
	}{
		{-1, 1, 7},
		{-1e-9, 1, 7},
		{math.Inf(-1), 1, 7},
		{100.0001, 4, 7},
		{150, 4, 7},
		{1e300, 4, 7},
		{math.Inf(1), 4, 7},
		{math.NaN(), nan, nan},
	} {
		t.Run(fmt.Sprint(c.p), func(t *testing.T) {
			want := []float32{c.four, c.one, nan}
			got := call(t, "Quantile", func() []float32 {
				return []float32{Quantile([]float32{4, 1, 3, 2}, c.p), Quantile([]float32{7}, c.p), Quantile(nil, c.p)}
			})
			if got != nil && !slices.EqualFunc(got, want, same) {
				t.Errorf("Quantile of 4 1 3 2, of 7 and of none: got %v want %v", got, want)
			}
			got = call(t, "Percentiles", func() []float32 {
				return Percentiles(3, 1, []int32{0, 1, 0, 0, 0}, []float32{4, 7, 1, 3, 2}, c.p).V
			})
			if got != nil && !slices.EqualFunc(got, want, same) {
				t.Errorf("Percentiles of cells holding 4 1 3 2, 7 and none: got %v want %v", got, want)
			}
		})
	}
}

func TestDilateIsADisc(t *testing.T) {
	m := NewMask(7, 7)
	m.V[3*7+3] = true
	for _, c := range []struct {
		radius float64
		cells  int
	}{{0, 1}, {1, 5}, {1.5, 9}, {2, 13}} {
		d := Dilate(m, c.radius)
		if d.Count() != c.cells {
			t.Errorf("radius %v: %d cells, want %d", c.radius, d.Count(), c.cells)
		}
		for i, set := range d.V {
			if in := math.Hypot(float64(i/7-3), float64(i%7-3)) <= c.radius; set != in {
				t.Errorf("radius %v: cell %d is %v", c.radius, i, set)
			}
		}
	}
}

func TestErodeKeepsEdges(t *testing.T) {
	square := mask(
		".......",
		".#####.",
		".#####.",
		".#####.",
		".#####.",
		".#####.",
		".......",
	)
	if got := show(Erode(square, 1)); got != "....... ....... ..###.. ..###.. ..###.. ....... ......." {
		t.Errorf("square: %s", got)
	}
	// Past the edge counts as set: only the side facing clear cells erodes.
	left := mask("###..", "###..", "###..")
	if got := show(Erode(left, 1)); got != "##... ##... ##..." {
		t.Errorf("against the edge: %s", got)
	}
	full := NewMask(4, 3).Not()
	if got := Erode(full, 10).Count(); got != 12 {
		t.Errorf("a full mask eroded to %d cells", got)
	}
}

func TestOpenAndClose(t *testing.T) {
	if got := show(Close(mask("###.###"), 1)); got != "#######" {
		t.Errorf("Close: %s", got)
	}
	line := mask(".....", "#####", ".....")
	if got := Open(line, 1).Count(); got != 0 {
		t.Errorf("Open kept %d cells of a line one cell wide", got)
	}
	wide := mask("#####", "#####", "#####")
	if got := Open(wide, 1).Count(); got != 15 {
		t.Errorf("Open kept %d of 15 cells", got)
	}
}

func TestComponentsAreEightConnected(t *testing.T) {
	labels, sizes := Components(mask(
		"#..#",
		".#.#",
		"....",
	))
	want := []int32{1, 0, 0, 2, 0, 1, 0, 2, 0, 0, 0, 0}
	if !slices.Equal(labels, want) || !slices.Equal(sizes, []int{0, 2, 2}) {
		t.Errorf("labels %v sizes %v", labels, sizes)
	}
}

func TestRemoveSmall(t *testing.T) {
	m := mask("##..#", "#....")
	if got := show(RemoveSmall(m, 2)); got != "##... #...." {
		t.Errorf("min 2: %s", got)
	}
	if got := RemoveSmall(m, 4).Count(); got != 0 {
		t.Errorf("min 4 kept %d cells", got)
	}
	if got := show(m); got != "##..# #...." {
		t.Errorf("mask changed: %s", got)
	}
}

func TestFillHoles(t *testing.T) {
	ring := mask(
		".....",
		".###.",
		".#.#.",
		".###.",
		".....",
	)
	if got := FillHoles(ring, 1).Count(); got != 9 {
		t.Errorf("max 1: %d cells", got)
	}
	if got := FillHoles(ring, 0).Count(); got != 8 {
		t.Errorf("max 0: %d cells", got)
	}
	// A gap open to the edge isn't a hole.
	cup := mask("#.#", "#.#", "###")
	if got := show(FillHoles(cup, 10)); got != "#.# #.# ###" {
		t.Errorf("cup: %s", got)
	}
}

func TestRankFilters(t *testing.T) {
	n := NaN
	g := &Grid{W: 5, H: 1, V: []float32{5, n, 1, 7, 3}}
	if got := MinFilter(g, 3).V; !sameCells(got, []float32{5, 1, 1, 1, 3}) {
		t.Errorf("min %v", got)
	}
	if got := MaxFilter(g, 3).V; !sameCells(got, []float32{5, 5, 7, 7, 7}) {
		t.Errorf("max %v", got)
	}
	gap := &Grid{W: 4, H: 1, V: []float32{n, n, n, 4}}
	if got := MinFilter(gap, 3).V; !sameCells(got, []float32{n, n, 4, 4}) {
		t.Errorf("a square with no value: %v", got)
	}
	// Rows, then columns: the square, not a cross.
	corner := NewGrid(3, 3)
	corner.V[0] = 2
	if got := MaxFilter(corner, 3).V; !sameCells(got, []float32{2, 2, n, 2, 2, n, n, n, n}) {
		t.Errorf("corner %v", got)
	}
	if got := GreyOpen(&Grid{W: 5, H: 1, V: []float32{1, 1, 9, 1, 1}}, 3).V; !sameCells(got, []float32{1, 1, 1, 1, 1}) {
		t.Errorf("narrow peak %v", got)
	}
	if got := GreyOpen(&Grid{W: 5, H: 1, V: []float32{1, 9, 9, 9, 1}}, 3).V; !sameCells(got, []float32{1, 9, 9, 9, 1}) {
		t.Errorf("wide peak %v", got)
	}
}

// The comparisons for a cell grow with the logarithm of k, not with k (issue #8:
// a square of side 101 took 23 times those of one of side 5).
func TestRankFilterWork(t *testing.T) {
	g := NewGrid(300, 300)
	work := func(k int) (n int) {
		rank(g, k, func(best, v []float32) { n += len(v) })
		return n
	}
	if small, large := work(5), work(101); large > 4*small {
		t.Errorf("%d comparisons for k = 5 and %d for k = 101", small, large)
	}
}

func TestFillNearest(t *testing.T) {
	n := NaN
	g := &Grid{W: 6, H: 1, V: []float32{1, n, n, n, n, 9}}
	filled := FillNearest(g, NewMask(6, 1).Not(), 1.5)
	if !sameCells(g.V, []float32{1, 1, n, n, 9, 9}) || show(filled) != ".#..#." {
		t.Errorf("got %v, filled %s", g.V, show(filled))
	}
	g = &Grid{W: 6, H: 1, V: []float32{1, n, n, n, n, 9}}
	filled = FillNearest(g, mask("##...."), 10)
	if !sameCells(g.V, []float32{1, 1, n, n, n, 9}) || show(filled) != ".#...." {
		t.Errorf("target: got %v, filled %s", g.V, show(filled))
	}
}

func TestFillHarmonicWithNoValues(t *testing.T) {
	g := NewGrid(3, 3)
	FillHarmonic(g, NewMask(3, 3).Not(), 100)
	if !sameCells(g.V, NewGrid(3, 3).V) {
		t.Errorf("got %v", g.V)
	}
}
