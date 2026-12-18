# Contributing to raster-go

Use the Go version in [go.mod](go.mod). The [quick start](README.md#quick-start)
comes from [`Example`](example_test.go), which `go test` runs.

## Run the checks

From a clean checkout, run the shared offline check.

```sh
./scripts/check
```

It checks formatting, module tidiness and vet, builds for js/wasm and
wasip1/wasm, and runs the tests under the race detector with `GOWORK=off`. The
overview tests replay gdaladdo's recorded answers from
[overview/testdata](overview/testdata), so they need no GDAL.

CI's `verify` job also runs Staticcheck. Use the same pinned version locally
with `GOWORK=off go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`.

## Review a change

- A kernel's results are a contract: consumers build terrain and pyramids from
  them and compare their outputs bit for bit. Say which kernels a change gives
  different cells, show the cells before and after, and name the consumers to
  recheck. A change that only speeds a kernel up keeps every result.
- Keep each kernel's value type and arithmetic. [DECISIONS.md](DECISIONS.md)
  says why `Grid` is float32 and `overview` float64.
- State units, the NaN rule, who owns each buffer and what may run
  concurrently in the doc comment of anything new.
- A new kernel comes with a consumer that needs it, and a test of its results
  worked out by hand, by brute force or by a reference library. Record where a
  reference's answers came from beside them.
- The root module imports only the standard library. A Reader for a format
  belongs with that format's library, or in a module of its own here.
- CI actions are pinned to release commits with the release in a comment, and
  Dependabot proposes updates weekly. Pin a new action the same way, and review
  a pin update as [ci.yml](.github/workflows/ci.yml) describes.
- Target `main` for independent PRs. Target the parent branch for a dependent
  PR and say which PR merges first. After the parent lands, recheck the base,
  incremental diff and tests. For changes spanning repos, link the provider PR
  and test the consumer with a fetchable module version and `GOWORK=off`.
