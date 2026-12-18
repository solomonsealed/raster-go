package overview_test

import (
	"fmt"
	"math"

	"github.com/solomonsealed/raster-go/overview"
)

// Two 2 × 2 blocks, the second with three cells of no data: too few for a
// mean.
func ExampleMean() {
	n := math.NaN()
	src := []float64{
		1, 2, 5, n,
		3, 4, n, n,
	}
	dst := make([]float64, 2)
	overview.Mean(src, 2, 4, 2, dst)
	fmt.Println(dst)
	// Output: [2.5 NaN]
}

// Classes in two 2 × 2 blocks. In the first, 1 and 2 tie, and 1 reached two
// first; the second has two cells of four, enough for a value.
func ExampleMode() {
	n := math.NaN()
	src := []float64{
		1, 1, 3, n,
		2, 2, 3, n,
	}
	dst := make([]float64, 2)
	overview.Mode(src, 2, 4, 2, dst)
	fmt.Println(dst)
	// Output: [1 3]
}
