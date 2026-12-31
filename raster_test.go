package raster

import (
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
)

// Of sources that are as near as each other, the one furthest left counts, and
// the upper one of those in a column.
func TestDistanceMatchesBruteForce(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for iter := 0; iter < 400; iter++ {
		w, h := 1+r.IntN(24), 1+r.IntN(24)
		switch iter % 10 {
		case 0:
			w = 1
		case 1:
			h = 1
		}
		m := NewMask(w, h)
		density := []float64{0, 0.01, 0.05, 0.3, 0.9}[r.IntN(5)]
		for i := range m.V {
			m.V[i] = r.Float64() < density
		}
		dist, nearest := Distance(m)
		for i := range m.V {
			best, want := math.Inf(1), -1
			for j, s := range m.V {
				if !s {
					continue
				}
				x, y := j%w-i%w, j/w-i/w
				if d := math.Sqrt(float64(x*x + y*y)); d < best || d == best && j%w < want%w {
					best, want = d, j
				}
			}
			if dist[i] != best || nearest[i] != want {
				t.Fatalf("%dx%d cell %d: distance %v nearest %d, brute force %v, %d", w, h, i, dist[i], nearest[i], best, want)
			}
		}
	}
}

// The bytes a cell that README.md gives, on a grid where the few rows that the
// kernels hold as well don't count.
func TestBytesPerCell(t *testing.T) {
	const side = 1000
	m, none, g := NewMask(side, side), NewMask(side, side), NewGrid(side, side)
	m.V[0], g.V[0] = true, 1
	for _, c := range []struct {
		name string
		want float64
		f    func()
	}{
		{"Distance", 16, func() { Distance(m) }},
		{"Dilate", 1, func() { Dilate(m, 3) }},
		{"Erode", 2, func() { Erode(m, 3) }},
		{"Open", 3, func() { Open(m, 3) }},
		{"Close", 3, func() { Close(m, 3) }},
		{"FillNearest", 2, func() { FillNearest(g, none, 3) }},
		{"FillHarmonic", 2, func() { FillHarmonic(g, none, 1) }},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		c.f()
		runtime.ReadMemStats(&after)
		if got := float64(after.TotalAlloc-before.TotalAlloc) / (side * side); got > c.want+0.2 {
			t.Errorf("%s allocates %.1f bytes a cell, want %v", c.name, got, c.want)
		}
	}
}

func TestPercentilesAsNumPy(t *testing.T) {
	cell := []int32{0, 0, 0, 0, 1, -1, 2, 2}
	vals := []float32{1, 2, 3, 4, 7, 99, 10, 20}
	g := Percentiles(2, 2, cell, vals, 50)
	want := []float32{2.5, 7, 15}
	for i, w := range want {
		if g.V[i] != w {
			t.Errorf("cell %d: got %v want %v", i, g.V[i], w)
		}
	}
	if !math.IsNaN(float64(g.V[3])) {
		t.Errorf("empty cell got %v", g.V[3])
	}
	if p := Percentiles(1, 1, []int32{0, 0, 0, 0, 0}, []float32{5, 1, 4, 2, 3}, 90).V[0]; math.Abs(float64(p-4.6)) > 1e-6 {
		t.Errorf("90th percentile got %v want 4.6", p)
	}
}

func TestFillHarmonicKeepsAPlane(t *testing.T) {
	w, h := 30, 20
	g := NewGrid(w, h)
	hole := NewMask(w, h)
	for r := range h {
		for c := range w {
			i := r*w + c
			if r > 4 && r < 15 && c > 5 && c < 25 {
				hole.V[i] = true
				continue
			}
			g.V[i] = float32(0.3*float64(c) - 0.2*float64(r) + 10)
		}
	}
	FillHarmonic(g, hole, 2000)
	for i, in := range hole.V {
		if !in {
			continue
		}
		r, c := i/w, i%w
		want := float32(0.3*float64(c) - 0.2*float64(r) + 10)
		if math.Abs(float64(g.V[i]-want)) > 0.01 {
			t.Fatalf("(%d,%d): got %v want %v", r, c, g.V[i], want)
		}
	}
}

// TestFillHarmonicGroupsAreIndependent fills a hole on its own and then with
// a larger hole elsewhere in the grid, which takes longer to settle: the first
// hole's values must not change.
func TestFillHarmonicGroupsAreIndependent(t *testing.T) {
	w, h := 90, 80
	small := rect{5, 5, 15, 17}  // rows, then columns: a building
	large := rect{20, 5, 75, 80} // another, far bigger
	fill := func(holes ...rect) *Grid {
		g := NewGrid(w, h)
		target := NewMask(w, h)
		for r := range h {
			for c := range w {
				i := r*w + c
				g.V[i] = float32(10 + 0.3*float64(r) + 0.02*float64((c-30)*(c-30)))
				for _, b := range holes {
					if b.has(r, c) {
						g.V[i], target.V[i] = NaN, true
					}
				}
			}
		}
		FillHarmonic(g, target, 2000)
		return g
	}
	alone, both := fill(small), fill(small, large)
	for r := range h {
		for c := range w {
			if i := r*w + c; small.has(r, c) && alone.V[i] != both.V[i] {
				t.Fatalf("(%d,%d): %v filled alone, %v with another hole in the grid", r, c, alone.V[i], both.V[i])
			}
		}
	}
}

// relax gives the bits of the sweep that finds each neighbour by its row and
// column, also where infinite values turn a hole into NaN, at the grid's edges,
// and in a grid of one column, where the cells above and below count twice.
func TestRelaxKeepsBits(t *testing.T) {
	r := rand.New(rand.NewPCG(10, 1))
	inf := float32(math.Inf(1))
	for iter := range 4000 {
		w, h := 1+r.IntN(8), 1+r.IntN(8)
		g := NewGrid(w, h)
		for i := range g.V {
			switch p := r.IntN(20); {
			case p > 2:
				g.V[i] = float32(100 * r.Float64())
			case iter%4 == 0:
				g.V[i] = []float32{inf, -inf, math.MaxFloat32}[p]
			}
		}
		// A connected group of holes, each with a value to start from.
		holes := []int{r.IntN(w * h)}
		for range 2 * w * h {
			i := holes[r.IntN(len(holes))]
			j := i + []int{-w, w, -1, 1}[r.IntN(4)]
			if j >= 0 && j < w*h && (j/w == i/w || j%w == i%w) && !slices.Contains(holes, j) {
				holes = append(holes, j)
			}
		}
		slices.Sort(holes)
		for _, i := range holes {
			if isNaN(g.V[i]) {
				g.V[i] = 1
			}
		}
		want, sweeps := g.Clone(), 1+r.IntN(60)
		relaxByRowAndColumn(want, holes, sweeps, 1.85)
		relax(g, holes, sweeps, 1.85)
		for i, v := range g.V {
			if math.Float32bits(v) != math.Float32bits(want.V[i]) && !(isNaN(v) && isNaN(want.V[i])) {
				t.Fatalf("%dx%d, holes %v, %d sweeps, cell %d: got %v want %v", w, h, holes, sweeps, i, v, want.V[i])
			}
		}
	}
}

func relaxByRowAndColumn(g *Grid, holes []int, iterations int, omega float32) {
	w := g.W
	for range iterations {
		var change float32
		for _, i := range holes {
			r, c := i/w, i%w
			var sum float32
			n := 0
			for _, j := range [4]int{i - w, i + w, i - 1, i + 1} {
				rr, cc := j/w, j%w
				if j < 0 || j >= len(g.V) || (rr != r && cc != c) || isNaN(g.V[j]) {
					continue
				}
				sum += g.V[j]
				n++
			}
			if n == 0 {
				continue
			}
			d := omega * (sum/float32(n) - g.V[i])
			g.V[i] += d
			change = max(change, float32(math.Abs(float64(d))))
		}
		if change < 1e-4 {
			break
		}
	}
}

// rect is rows r0 to r1 and columns c0 to c1, ends excluded.
type rect struct{ r0, c0, r1, c1 int }

func (b rect) has(r, c int) bool { return r >= b.r0 && r < b.r1 && c >= b.c0 && c < b.c1 }

func TestMaskedMedianKeepsEdges(t *testing.T) {
	g := &Grid{W: 4, H: 1, V: []float32{1, 1, 50, 52}}
	roof := &Mask{W: 4, H: 1, V: []bool{false, false, true, true}}
	out := MaskedMedian(g, roof, 3)
	if out.V[1] != 1 || out.V[2] != 51 || out.V[3] != 51 {
		t.Fatalf("got %v", out.V)
	}
}
