package raster_test

import (
	"context"
	"errors"
	"fmt"
	"math"

	raster "github.com/solomonsealed/raster-go"
)

// Points on a 3 × 3 grid, none of them in the centre cell: the median of each
// cell, then the centre filled from the cells around it.
func Example() {
	// Each point's cell, row-major, or -1 for a point off the grid, and its
	// elevation in metres.
	cell := []int32{0, 0, 1, 2, 3, 5, 6, 7, 8, 8, -1}
	z := []float32{10, 12, 12, 14, 15, 19, 20, 22, 23, 25, 99}
	g := raster.Percentiles(3, 3, cell, z, 50)
	fmt.Println(g.V)

	holes := raster.NewMask(3, 3)
	holes.V[4] = true
	raster.FillHarmonic(g, holes, 100)
	fmt.Printf("%.2f\n", g.V[4])
	// Output:
	// [11 12 14 15 NaN 19 20 22 24]
	// 17.00
}

// A window of cells held in memory, read as any Reader is.
func ExampleMemory() {
	cells := []float64{
		1, 2, 3, 4,
		5, 6, 7, 8,
		9, 10, 11, math.NaN(),
	}
	r, err := raster.NewMemory(3, 4, cells)
	if err != nil {
		panic(err)
	}
	ctx := context.Background()
	dst := make([]float64, 2*2)
	if err := r.ReadWindow(ctx, 1, 2, 2, 2, dst); err != nil {
		panic(err)
	}
	fmt.Println(dst)

	err = r.ReadWindow(ctx, 2, 3, 2, 2, dst)
	fmt.Println(errors.Is(err, raster.ErrBounds))
	// Output:
	// [7 8 11 NaN]
	// true
}
