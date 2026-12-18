// Package raster holds grid kernels for rasters, and an interface for reading
// a rectangular window of a raster's cells.
//
// A Grid is row-major float32 cells, W columns by H rows, with NaN for no
// value, and a Mask the same layout of bools. The kernels take grids and masks
// of one width and height: percentiles of the points in each cell
// (Percentiles), an exact Euclidean distance transform (Distance), morphology
// with a disc (Dilate, Erode, Open, Close), 8-connected components
// (Components, RemoveSmall, FillHoles), rank filters (MinFilter, MaxFilter,
// GreyOpen), a median within a mask (MaskedMedian), and gap filling
// (FillNearest, FillHarmonic). Distances, radii and filter sides are in cells:
// cells are square, and their centres one unit apart.
//
// A Reader reads a window of a raster as float64 cells, NaN where there is no
// data. Memory is a Reader over cells in memory. Readers of Cloud Optimized
// GeoTIFFs and Zarr arrays live outside this module, which needs nothing
// outside the standard library.
//
// Package overview reduces blocks of fine cells to coarse ones, for image
// pyramids: mean, mode and sum.
//
// Nothing here keeps state between calls, so kernels can run concurrently on
// grids that no call is writing. FillNearest and FillHarmonic write the grid
// they are given, and Mask.Or and Mask.AndNot their receiver. The other kernels
// return new grids, masks and slices, and leave their arguments as they were.
// Sizes aren't checked: give a kernel grids and masks of one size, each with W
// × H cells in V, or it can panic.
package raster
