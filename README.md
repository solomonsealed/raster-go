# raster-go

Grid kernels for rasters in Go, and an interface for reading a window of a
raster's cells:

- **grids and masks**: row-major float32 cells with NaN for no value, and bool
  masks of the same layout;
- **points to cells**: the p-th percentile of the values in each cell, as
  NumPy's `percentile` computes it;
- **distance and morphology**: an exact Euclidean distance transform, as
  SciPy's `distance_transform_edt`, and dilation, erosion, opening and closing
  with a disc;
- **components**: 8-connected labels, removing small components and filling
  small holes;
- **filters**: minimum, maximum, grey opening, and a median within a mask;
- **gap filling**: from the nearest cell with a value, or with a harmonic
  surface through the cells around a gap;
- **overviews**: the mean, mode or sum of each block of cells, for image
  pyramids, with the mean and mode checked against gdaladdo;
- **windows**: `Reader` reads a rectangle of a raster as float64 cells, and
  `Memory` is one over cells in memory.

It is pure Go, needs nothing outside the standard library, and builds for
WebAssembly.

```sh
go get github.com/solomonsealed/raster-go
```

```go
import (
	raster "github.com/solomonsealed/raster-go"
	"github.com/solomonsealed/raster-go/overview"
)
```

## Quick start

From [`Example`](example_test.go), which `go test` runs: points binned into a
3 × 3 grid, none of them in the centre cell.

```go
// Each point's cell, row-major, or -1 for a point off the grid, and its
// elevation in metres.
cell := []int32{0, 0, 1, 2, 3, 5, 6, 7, 8, 8, -1}
z := []float32{10, 12, 12, 14, 15, 19, 20, 22, 23, 25, 99}
g := raster.Percentiles(3, 3, cell, z, 50)
fmt.Println(g.V) // [11 12 14 15 NaN 19 20 22 24]

holes := raster.NewMask(3, 3)
holes.V[4] = true
raster.FillHarmonic(g, holes, 100)
fmt.Printf("%.2f\n", g.V[4]) // 17.00
```

## Packages

| Package | Contents |
| --- | --- |
| `raster` (root) | `Grid`, `Mask`, `Percentiles`, `Quantile`, `Distance`, `Dilate`, `Erode`, `Open`, `Close`, `Components`, `RemoveSmall`, `FillHoles`, `MinFilter`, `MaxFilter`, `GreyOpen`, `MaskedMedian`, `FillNearest`, `FillHarmonic`; `Reader`, `Memory` |
| `overview` | `Mean`, `Mode` and `Sum` of factor × factor blocks |

A `Reader` reads `rows × cols` cells from `row, col` into a buffer the caller
owns, with a context first. Windows lie within the raster, or the read fails
with `ErrBounds`. Readers are safe for concurrent use. There are no Readers of
Cloud Optimized GeoTIFFs or Zarr arrays yet: the root module imports only the
standard library, so they will be modules of their own, or part of geotiff-go
and zarr-go.

## Limits

- **Memory.** Every kernel holds whole grids. A `Grid` is 4 bytes a cell and a
  `Mask` 1. `Distance` allocates 16 bytes a cell, its results. `Dilate` takes 1
  byte a cell, `Erode`, `FillNearest` and `FillHarmonic` 2, and `Open` and
  `Close` 3. `FillHarmonic` takes 16 more a cell it fills. All of these also
  take 64 bytes a column. `Percentiles` takes 12 bytes a cell and 4 an item.
- **No value.** NaN is no value. `Percentiles` gives NaN to a cell with no item.
  The filters and `MaskedMedian` leave out cells without a value, and the
  filters give NaN where a square has none. `FillNearest` and `FillHarmonic`
  write only cells without a value. An item given to `Percentiles` with a NaN
  value sorts first, so give it cell -1 instead.
- **Overviews.** `Mean` and `Mode` give a value where at least half a block's
  cells have one, `Sum` where any does. On a tie, `Mode` takes the value that
  reached the top count first, as GDAL does.
- **Units.** Distances, radii and filter sides are in cells, and cells are
  square. Filter sides are odd, and percentiles run from 0 to 100: a `p`
  outside is taken as the nearer end, and a NaN `p` gives NaN.
- **Sizes aren't checked.** Arguments of different sizes, a `V` that doesn't
  hold `W × H` cells, or a grid with no rows or no columns can make a kernel
  panic.
- **float64 windows.** A `Reader`'s cells are float64, so int64 and uint64
  values past 2^53 round.

## Tests

See [Contributing](CONTRIBUTING.md) for the checks and PR workflow.

`./scripts/check` runs CI's offline checks from any directory: formatting,
module tidiness, vet, the js/wasm and wasip1/wasm builds, and the tests under
the race detector, which replay gdaladdo's recorded overviews. It needs no GDAL
and changes no files.

## Releases and issues

There is no tagged release yet: pin a commit, such as
`go get github.com/solomonsealed/raster-go@main`, which records its
pseudo-version in go.mod. Releases will be listed on the
[releases page](https://github.com/solomonsealed/raster-go/releases). Report bugs
and ask for kernels in [issues](https://github.com/solomonsealed/raster-go/issues).

## License

MIT; see [LICENSE](LICENSE).
