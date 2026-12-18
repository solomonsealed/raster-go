package raster

import (
	"context"
	"errors"
	"fmt"
)

// Errors that Reader implementations wrap, for errors.Is.
var (
	// ErrBounds means a window doesn't lie within the raster, or has a
	// negative size.
	ErrBounds = errors.New("raster: window outside the raster")
	// ErrSize means values don't fit the cells they are for: a dst shorter
	// than a window, or a slice that isn't rows × cols.
	ErrSize = errors.New("raster: values don't fit the cells")
)

// A Reader reads rectangular windows of one band of a raster as float64 cells,
// NaN where there is no data. float64 holds every integer up to 2^53 and every
// float32 exactly, so one interface serves any sample type a GeoTIFF or a Zarr
// array stores. An implementation turns its own no-data or fill value into
// NaN.
//
// Implementations are safe for concurrent use: callers read windows in
// parallel, each into its own dst.
type Reader interface {
	// Size returns the raster's rows and columns.
	Size() (rows, cols int)
	// ReadWindow reads the rows × cols cells from row, col into
	// dst[:rows*cols], row-major. Rows and columns count from 0 in the
	// raster's own order. A window that doesn't lie within the raster
	// returns an error wrapping ErrBounds, and a dst too short for it one
	// wrapping ErrSize. A window with no rows or no columns reads nothing.
	// ReadWindow doesn't keep dst, and what dst holds after an error is
	// undefined. A done ctx ends the read with ctx's error.
	ReadWindow(ctx context.Context, row, col, rows, cols int, dst []float64) error
}

// Memory is a Reader over cells held in memory. It is safe for concurrent use
// while nothing writes its cells.
type Memory struct {
	rows, cols int
	v          []float64
}

var _ Reader = (*Memory)(nil)

// NewMemory returns a Reader over v, rows × cols cells, row-major, NaN for no
// data. It keeps v without copying it, so a change to v shows in later reads.
// A v that doesn't hold rows × cols cells returns an error wrapping ErrSize.
func NewMemory(rows, cols int, v []float64) (*Memory, error) {
	if rows < 0 || cols < 0 || (rows > 0 && cols > len(v)/rows) || len(v) != rows*cols {
		return nil, fmt.Errorf("%w: %d values for %d × %d cells", ErrSize, len(v), rows, cols)
	}
	return &Memory{rows: rows, cols: cols, v: v}, nil
}

// Size returns the rows and columns.
func (m *Memory) Size() (rows, cols int) { return m.rows, m.cols }

// ReadWindow copies a window of the cells into dst.
func (m *Memory) ReadWindow(ctx context.Context, row, col, rows, cols int, dst []float64) error {
	if err := checkWindow(m.rows, m.cols, row, col, rows, cols, len(dst)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for r := range rows {
		copy(dst[r*cols:(r+1)*cols], m.v[(row+r)*m.cols+col:])
	}
	return nil
}

// checkWindow checks a window of wrows × wcols cells at row, col against a
// raster of rows × cols, and n values for it. The window's size is multiplied
// only once it lies within the raster, so for cells that fit in a slice it
// can't overflow.
func checkWindow(rows, cols, row, col, wrows, wcols, n int) error {
	if row < 0 || col < 0 || wrows < 0 || wcols < 0 || row > rows-wrows || col > cols-wcols {
		return fmt.Errorf("%w: %d × %d cells at row %d, column %d of %d × %d", ErrBounds, wrows, wcols, row, col, rows, cols)
	}
	if n < wrows*wcols {
		return fmt.Errorf("%w: %d values for %d × %d cells", ErrSize, n, wrows, wcols)
	}
	return nil
}
