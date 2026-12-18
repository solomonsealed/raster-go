// Package overview computes coarse cells from the blocks of fine cells under
// them, for image pyramids. Cells are row-major float64, and NaN stands for no
// data.
//
// Each function reads src and writes dst, both the caller's: neither is kept,
// and src is left as it was. Calls with different dst can run concurrently.
package overview

import "slices"

// Mean sets dst to the mean of each factor × factor block of src, valid when at
// least half the block is, so a coarse cell never stands for a block that is
// mostly no data. src is rows × cols, both multiples of factor, and dst
// (rows/factor) × (cols/factor). A nonpositive factor, negative or nonmultiple
// dimension, or a short buffer panics before writing to dst.
func Mean(src []float64, rows, cols, factor int, dst []float64) {
	if !checkBlocks(src, rows, cols, factor, dst) {
		return
	}
	need := (factor*factor + 1) / 2
	each(src, rows, cols, factor, dst, func(block []float64) float64 {
		sum, n := 0.0, 0
		for _, v := range block {
			if v == v {
				sum += v
				n++
			}
		}
		if n < need {
			return nan
		}
		return sum / float64(n)
	})
}

// Mode sets dst to the commonest value of each block, valid when at least half
// the block is, for classes. On a tie the value that reached the top count
// first, reading the block row by row, wins, as in GDAL. It takes Mean's
// arguments.
func Mode(src []float64, rows, cols, factor int, dst []float64) {
	if !checkBlocks(src, rows, cols, factor, dst) {
		return
	}
	need := (factor*factor + 1) / 2
	values := make([]float64, 0, factor*factor)
	counts := make([]int, 0, factor*factor)
	each(src, rows, cols, factor, dst, func(block []float64) float64 {
		values, counts = values[:0], counts[:0]
		best, bestN, n := nan, 0, 0
		for _, v := range block {
			if v != v {
				continue
			}
			n++
			i := slices.Index(values, v)
			if i < 0 {
				i = len(values)
				values, counts = append(values, v), append(counts, 0)
			}
			counts[i]++
			if counts[i] > bestN {
				best, bestN = v, counts[i]
			}
		}
		if n < need {
			return nan
		}
		return best
	})
}

// Sum sets dst to the total of each block's valid cells, for extensive
// quantities. A block with no valid cell has no data. It takes Mean's
// arguments.
func Sum(src []float64, rows, cols, factor int, dst []float64) {
	if !checkBlocks(src, rows, cols, factor, dst) {
		return
	}
	each(src, rows, cols, factor, dst, func(block []float64) float64 {
		sum, n := 0.0, 0
		for _, v := range block {
			if v == v {
				sum += v
				n++
			}
		}
		if n == 0 {
			return nan
		}
		return sum
	})
}

var nan = func() float64 { var z float64; return z / z }()

// checkBlocks validates the dimensions and buffers before allocating or writing,
// and reports whether there are any blocks to reduce. Division avoids overflow
// when checking that the buffers are large enough.
func checkBlocks(src []float64, rows, cols, factor int, dst []float64) bool {
	if factor <= 0 || rows < 0 || cols < 0 || rows%factor != 0 || cols%factor != 0 {
		panic("overview: dimensions must be nonnegative multiples of a positive factor")
	}
	if rows == 0 || cols == 0 {
		return false
	}
	if cols > len(src)/rows || cols/factor > len(dst)/(rows/factor) {
		panic("overview: source or destination buffer is too short for the dimensions")
	}
	return true
}

func each(src []float64, rows, cols, factor int, dst []float64, f func(block []float64) float64) {
	block := make([]float64, factor*factor)
	outCols := cols / factor
	for r := 0; r < rows/factor; r++ {
		for c := range outCols {
			k := 0
			for i := range factor {
				row := src[(r*factor+i)*cols+c*factor:]
				k += copy(block[k:], row[:factor])
			}
			dst[r*outCols+c] = f(block)
		}
	}
}
