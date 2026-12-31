package raster_test

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"strconv"
	"testing"

	raster "github.com/solomonsealed/raster-go"
)

// The same bits as the first of the best values of each square, row by row: a 0
// that comes before a -0 stays 0, and no value is always the same NaN.
func TestRankFiltersMatchBruteForce(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	same := func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }
	special := []float32{0, float32(math.Copysign(0, -1)), float32(math.Inf(1)), float32(math.Inf(-1)), math.Float32frombits(0xffc00001)}
	for iter := 0; iter < 3000; iter++ {
		w, h := r.Intn(13), r.Intn(13)
		g := raster.NewGrid(w, h)
		for i := range g.V {
			switch p := r.Float64(); {
			case p < 0.1*float64(iter%7):
				g.V[i] = special[r.Intn(len(special))]
			case p < 0.7:
				g.V[i] = float32(r.Intn(100))
			}
		}
		k := []int{1, 3, 5, 7, 11, 25, 101, math.MaxInt, 2, 4, 0, -1, -2}[r.Intn(13)]
		mn, mx := raster.MinFilter(g, k), raster.MaxFilter(g, k)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				lo, hi := raster.NaN, raster.NaN
				for yy := max(y-k/2, 0); yy <= min(y+k/2, h-1); yy++ {
					for xx := max(x-k/2, 0); xx <= min(x+k/2, w-1); xx++ {
						v := g.V[yy*w+xx]
						if v != v {
							continue
						}
						if lo != lo || v < lo {
							lo = v
						}
						if hi != hi || v > hi {
							hi = v
						}
					}
				}
				if !same(mn.V[y*w+x], lo) || !same(mx.V[y*w+x], hi) {
					t.Fatalf("%dx%d k=%d at (%d,%d): min %v max %v, brute force %v %v", w, h, k, x, y, mn.V[y*w+x], mx.V[y*w+x], lo, hi)
				}
			}
		}
	}
}

func TestFillHarmonicMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	worst := 0.0
	for iter := 0; iter < 60; iter++ {
		w, h := 3+r.Intn(14), 3+r.Intn(14)
		g := raster.NewGrid(w, h)
		target := raster.NewMask(w, h)
		anyVal := false
		for i := range g.V {
			switch p := r.Float64(); {
			case p < 0.55:
				g.V[i], anyVal = float32(r.Float64()*100), true
			case p < 0.9:
				target.V[i] = true
			}
		}
		if !anyVal {
			continue
		}
		hole := make([]bool, len(g.V))
		for i, v := range g.V {
			hole[i] = target.V[i] && v != v
		}
		raster.FillHarmonic(g, target, 100000)
		ref := make([]float64, len(g.V))
		for i, v := range g.V {
			ref[i] = float64(v)
		}
		for sweep := 0; sweep < 50000; sweep++ {
			change := 0.0
			for i := range ref {
				if !hole[i] {
					continue
				}
				x, y := i%w, i/w
				sum, n := 0.0, 0
				for _, d := range [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
					xx, yy := x+d[0], y+d[1]
					if xx < 0 || xx >= w || yy < 0 || yy >= h {
						continue
					}
					if v := ref[yy*w+xx]; v == v {
						sum += v
						n++
					}
				}
				if n == 0 {
					continue
				}
				nv := sum / float64(n)
				change = max(change, math.Abs(nv-ref[i]))
				ref[i] = nv
			}
			if change < 1e-12 {
				break
			}
		}
		for i := range ref {
			if hole[i] {
				if g.V[i] != g.V[i] {
					t.Fatalf("%dx%d: hole %d left NaN", w, h, i)
				}
				worst = max(worst, math.Abs(ref[i]-float64(g.V[i])))
			}
		}
	}
	t.Logf("FillHarmonic against a float64 Gauss-Seidel solve of the same equations: worst difference %.2g (values 0 to 100)", worst)
	if worst > 0.05 {
		t.Errorf("FillHarmonic is %.3g from the harmonic surface", worst)
	}
}

func TestMemoryWindowsExhaustive(t *testing.T) {
	ctx := context.Background()
	rows, cols := 5, 7
	v := make([]float64, rows*cols)
	for i := range v {
		v[i] = float64(i)
	}
	m, err := raster.NewMemory(rows, cols, v)
	if err != nil {
		t.Fatal(err)
	}
	cands := []int{math.MinInt, -1, 0, 1, 2, 4, 5, 6, 7, 8, math.MaxInt - 1, math.MaxInt}
	dst := make([]float64, rows*cols)
	n := 0
	for _, r0 := range cands {
		for _, c0 := range cands {
			for _, nr := range cands {
				for _, nc := range cands {
					func() {
						defer func() {
							if p := recover(); p != nil {
								t.Errorf("panic for window at %d,%d of %d x %d: %v", r0, c0, nr, nc, p)
							}
						}()
						err := m.ReadWindow(ctx, r0, c0, nr, nc, dst)
						inside := r0 >= 0 && c0 >= 0 && nr >= 0 && nc >= 0 && r0 <= rows && c0 <= cols && nr <= rows-r0 && nc <= cols-c0
						if inside != (err == nil) || (err != nil && !errors.Is(err, raster.ErrBounds)) {
							t.Errorf("window at %d,%d of %d x %d: inside=%v err=%v", r0, c0, nr, nc, inside, err)
							return
						}
						if err != nil {
							return
						}
						n++
						for r := 0; r < nr; r++ {
							for c := 0; c < nc; c++ {
								if dst[r*nc+c] != v[(r0+r)*cols+c0+c] {
									t.Errorf("window at %d,%d of %d x %d: cell %d,%d = %v", r0, c0, nr, nc, r, c, dst[r*nc+c])
								}
							}
						}
					}()
				}
			}
		}
	}
	t.Logf("%d windows inside read correctly; every other combination returned ErrBounds without a panic", n)
	if err := m.ReadWindow(ctx, 0, 0, 2, 2, make([]float64, 3)); !errors.Is(err, raster.ErrSize) {
		t.Errorf("short dst: %v", err)
	}
	for _, d := range [][2]int{{math.MaxInt, 2}, {1 << (strconv.IntSize / 2), 1 << (strconv.IntSize / 2)}, {-1, 0}, {3, math.MaxInt}} {
		if _, err := raster.NewMemory(d[0], d[1], nil); !errors.Is(err, raster.ErrSize) {
			t.Errorf("NewMemory(%d, %d, nil): %v", d[0], d[1], err)
		}
	}
}
