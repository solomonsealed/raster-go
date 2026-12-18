package raster

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"sync"
	"testing"
)

// cells returns rows × cols cells numbered from 0, row-major.
func cells(rows, cols int) []float64 {
	v := make([]float64, rows*cols)
	for i := range v {
		v[i] = float64(i)
	}
	return v
}

func TestMemoryReadsWindows(t *testing.T) {
	ctx := context.Background()
	m, err := NewMemory(3, 4, cells(3, 4))
	if err != nil {
		t.Fatal(err)
	}
	if rows, cols := m.Size(); rows != 3 || cols != 4 {
		t.Fatalf("size %d × %d", rows, cols)
	}
	for _, c := range []struct {
		row, col, rows, cols int
		want                 []float64
	}{
		{0, 0, 3, 4, cells(3, 4)},
		{1, 1, 2, 2, []float64{5, 6, 9, 10}},
		{2, 3, 1, 1, []float64{11}},
		{0, 2, 3, 2, []float64{2, 3, 6, 7, 10, 11}},
		{3, 4, 0, 0, []float64{}}, // empty, at the far corner
		{1, 0, 0, 4, []float64{}},
	} {
		dst := make([]float64, c.rows*c.cols+1)
		dst[len(dst)-1] = -1
		if err := m.ReadWindow(ctx, c.row, c.col, c.rows, c.cols, dst); err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if !slices.Equal(dst[:len(c.want)], c.want) || dst[len(dst)-1] != -1 {
			t.Errorf("%d × %d at %d, %d: got %v want %v, then -1", c.rows, c.cols, c.row, c.col, dst, c.want)
		}
	}
}

func TestMemoryKeepsNaN(t *testing.T) {
	m, err := NewMemory(1, 2, []float64{math.NaN(), 1})
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]float64, 2)
	if err := m.ReadWindow(context.Background(), 0, 0, 1, 2, dst); err != nil {
		t.Fatal(err)
	}
	if !math.IsNaN(dst[0]) || dst[1] != 1 {
		t.Errorf("got %v", dst)
	}
}

func TestMemoryRefuses(t *testing.T) {
	ctx := context.Background()
	m, err := NewMemory(3, 4, cells(3, 4))
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]float64, 12)
	for _, c := range []struct{ row, col, rows, cols int }{
		{-1, 0, 1, 1},
		{0, -1, 1, 1},
		{0, 0, -1, 1},
		{0, 0, 1, -1},
		{0, 0, 4, 1},
		{0, 0, 1, 5},
		{2, 0, 2, 1},
		{0, 3, 1, 2},
		{4, 0, 0, 0},
		{0, 5, 0, 0},
		{math.MaxInt, math.MaxInt, math.MaxInt, math.MaxInt},
		{1, 1, math.MaxInt, math.MaxInt},
	} {
		if err := m.ReadWindow(ctx, c.row, c.col, c.rows, c.cols, dst); !errors.Is(err, ErrBounds) {
			t.Errorf("%d × %d at %d, %d: %v, want ErrBounds", c.rows, c.cols, c.row, c.col, err)
		}
	}
	if err := m.ReadWindow(ctx, 0, 0, 2, 2, dst[:3]); !errors.Is(err, ErrSize) {
		t.Errorf("short dst: %v, want ErrSize", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := m.ReadWindow(cancelled, 0, 0, 1, 1, dst); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestNewMemoryChecksSize(t *testing.T) {
	const half = 1 << (strconv.IntSize / 2)
	for _, c := range []struct {
		rows, cols, n int
		ok            bool
	}{
		{0, 0, 0, true},
		{0, 5, 0, true},
		{2, 3, 6, true},
		{2, 3, 5, false},
		{2, 3, 7, false},
		{-1, -1, 1, false},
		{-2, 3, 0, false},
		{math.MaxInt, 2, 2, false},
		{half, half, 0, false}, // rows × cols overflows to 0
	} {
		_, err := NewMemory(c.rows, c.cols, make([]float64, c.n))
		if c.ok != (err == nil) || (err != nil && !errors.Is(err, ErrSize)) {
			t.Errorf("%d × %d with %d values: %v", c.rows, c.cols, c.n, err)
		}
	}
}

// Readers are read in parallel, each call into its own dst; the race detector
// checks that Memory allows it.
func TestMemoryConcurrentReads(t *testing.T) {
	m, err := NewMemory(64, 64, cells(64, 64))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			dst := make([]float64, 8*8)
			for i := range 50 {
				row, col := (g*7+i)%56, (g*3+i*5)%56
				if err := m.ReadWindow(context.Background(), row, col, 8, 8, dst); err != nil {
					t.Error(err)
					return
				}
				if dst[0] != float64(row*64+col) || dst[63] != float64((row+7)*64+col+7) {
					t.Errorf("window at %d, %d: corners %v, %v", row, col, dst[0], dst[63])
					return
				}
			}
		})
	}
	wg.Wait()
}
