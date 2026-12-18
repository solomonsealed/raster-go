package raster

import (
	"math"
	"math/rand/v2"
	"testing"
)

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
			x, y := i%w, i/w
			best := math.Inf(1)
			for j, s := range m.V {
				if s {
					best = min(best, math.Hypot(float64(j%w-x), float64(j/w-y)))
				}
			}
			if math.IsInf(best, 1) {
				if !math.IsInf(dist[i], 1) || nearest[i] != -1 {
					t.Fatalf("%dx%d cell %d: no source, got %v, %d", w, h, i, dist[i], nearest[i])
				}
				continue
			}
			n := nearest[i]
			if math.Abs(dist[i]-best) > 1e-9 || n < 0 || n >= len(m.V) || !m.V[n] ||
				math.Abs(math.Hypot(float64(n%w-x), float64(n/w-y))-best) > 1e-9 {
				t.Fatalf("%dx%d cell %d: distance %v nearest %d, brute force %v", w, h, i, dist[i], n, best)
			}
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
