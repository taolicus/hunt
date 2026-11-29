# Produce larger Perlin shapes

Increase the spatial scale of the perlin field so visible high/low regions are
roughly twice as wide, while preserving the seeded, smoothly varying, animated
behaviour.

## Scope

- Increase the grid-cell scale used when sampling perlin noise.
- Update durable feature documentation.
- Keep the world size, viewport, animation timing, movement rules, and SSE
  protocol unchanged.

## Acceptance criteria

- Perlin features are 16 cells (6.4 world units) across instead of 8 cells.
- The generated field still spans `[0,1]`, is reproducible from a seed, varies
  smoothly between neighbours, and evolves smoothly over time.
- `go build ./...`, `go test ./...`, and `go vet ./...` pass.

## Verification

- Run Go build, tests, and vet.
- Inspect the sampling scale and feature documentation.

## Outcome

Doubled the perlin sampling scale from 8 to 16 cells, so features are about
6.4 world units across. Updated the durable feature description to match. World
size, viewport, animation timing, movement rules, and the SSE protocol are
unchanged.

- `go build ./...`, `go test ./...`, and `go vet ./...` pass.
