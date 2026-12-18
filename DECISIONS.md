# Decisions

Decisions made while building raster-go, with the evidence for the ones that
weren't obvious.

| Date | Decision | Why |
| --- | --- | --- |
| 2026-12-17 | Start from code that exists, is tested and needs only the standard library: geographyart-go's `raster` and icechunk-utm's `overview` | Each already has a consumer, and moving it changes no result. Kernels without a second consumer, such as hillshade and slope, wait for one |
| 2026-12-17 | Each kernel keeps its own value type: `Grid` is float32, `overview` float64, `Reader` float64 | See "Value types" |
| 2026-12-17 | The root package is `raster`, and the block reductions are `overview` | Each consumer's migration is an import swap: `raster.Grid` and `overview.Mean` keep their names and signatures |
| 2026-12-17 | `Reader` reads a window of float64 cells, NaN for no data, into the caller's buffer | See "Reader" |
| 2026-12-17 | The module needs nothing outside the standard library; readers of COGs and Zarr arrays are written elsewhere | A Reader of a COG needs geotiff-go, and one of a Zarr array zarr-go. Either here would make every user fetch both |
| 2026-12-17 | icechunk-utm's `warp` kernels stay in icechunk-utm for now | See "Sampling" |
| 2026-12-17 | MIT, copyright Lucas Bradley | See "Licence" |
| 2026-12-17 | gdaladdo's recorded overviews are copied into `overview/testdata` | The overview tests replay them offline, as they did in icechunk-utm |
| 2026-12-17 | No benchmarks yet | Neither source has one for these kernels, and a figure needs a recorded machine and a consumer's workload |

## Value types

geographyart-go's grids are float32 and icechunk-utm's overviews float64. Both are
kept. Each kernel's arithmetic is unchanged, so each consumer's outputs are the
same bits: a percentile interpolates in float32, and over-relaxation accumulates
in float32, while a mean sums in float64.

Generic kernels over both types were considered and not taken. `raster.Grid`
would become `raster.Grid[float32]` at every call site, so a migration would no
longer be an import swap. The compiler can also contract a multiply and an add
into one fused operation on arm64; moving a function unchanged keeps the
expressions it contracts, and a generic rewrite would need its outputs checked
again on each platform.

## Reader

A Reader reads a window of one band: its top-left cell, its rows and its
columns, into a buffer of float64 the caller owns. The design follows from what
the first adapters will wrap and what kernels need.

- **float64.** It holds every integer up to 2^53 and every float32 exactly, so
  one interface serves the sample types of GeoTIFFs and Zarr arrays. int64 and
  uint64 values past 2^53 round, as they already do through icechunk-utm.
- **NaN for no data.** It is how every kernel here, and icechunk-utm's `warp`,
  marks a missing cell. An adapter turns a GeoTIFF's nodata value or a Zarr
  array's fill value into NaN.
- **The caller's buffer.** A kernel that reads many windows reuses one buffer,
  and nothing is shared after the call.
- **Windows within the raster.** geotiff-go's `Image.Read` and zarr-go's
  `Array.Read` refuse windows past the edge, so an adapter passes a window
  through; a caller that wants a margin clips its window first.
- **Context first, safe for concurrent use.** Reads of a COG or a Zarr array go
  over the network, and icechunk-utm's `warp.Raster.Read` already promises both.

## Sampling

icechunk-utm's `warp` holds three sampling kernels that don't need a CRS: the
nearest cell, bilinear interpolation that is no-data when less than half its
weight is valid, and the commonest value of a supersampled cell. They were left
where they are:

- They are methods of `warp`'s unexported `block`, which also wraps columns
  around the antimeridian for global rasters, and the supersampling loop is
  inside `Fill`, interleaved with the mapping that decides each sub-sample's
  position and count.
- Every test of them goes through `Fill`, with geozarr-go's CRSs and
  icechunk-utm's zones, so none could move with them, and the comparison with
  gdalwarp needs both.
- Their mode breaks a tie with the smallest value, and `overview.Mode` with the
  value that reached the top count first. One package holding both rules needs a
  decision about which callers get which.
- icechunk-utm is their only consumer.

They are worth moving once a second consumer samples a Reader, with tests that
pin `Fill`'s output in icechunk-utm before and after.

## Licence

Everything here was written by Lucas Bradley, in geographyart-go (private, with
no licence file) and icechunk-utm (Apache-2.0). Where a comment names another
library, the code matches that library's results without being a translation of
its source:

- "As NumPy's default": linear interpolation between order statistics, a
  formula.
- "As SciPy's distance_transform_edt": the same distances, by Felzenszwalb and
  Huttenlocher's algorithm from their paper, which SciPy doesn't use.
- "As in GDAL": the tie rule of a mode, a counting loop. The tests compare with
  gdaladdo's output, recorded from a synthetic raster.

icechunk-utm's `overview` said "as utm does" of the half-valid rule. utm is the
owner's own Rust grid, which isn't public, so the comment now gives the rule's
reason instead. There is no third-party code to give notice of, and raster-go
takes the MIT licence of zarr-go, geozarr-go and geotiff-go. NumPy and SciPy are
BSD-licensed and GDAL MIT-licensed in any case, none of them Apache-2.0.
