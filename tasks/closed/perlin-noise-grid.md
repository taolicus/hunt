# Perlin noise grid and visualization

Generate one perlin noise value for every cell of the 32x32 server world and
render those values on the client with a colour range. This establishes the
field only; movement speed is deliberately unchanged pending review.

## Scope

- Generate a seeded, static perlin field on the server with one normalized
  `[0,1]` value per grid cell.
- Send the field in the initial SSE state; keep ordinary movement snapshots
  lean because the field does not change.
- Colour each visible cell by its noise value while retaining grid lines, world
  boundary, and player rendering.
- Update tests and durable feature documentation.

## Constraints

- Do not change movement speed, intent handling, or player bounds.
- Keep the existing world/viewport constants and SSE protocol shape.

## Acceptance criteria

- The field has 1024 values, spans the full `[0,1]` range, is reproducible from
  a seed, and varies smoothly between neighbouring cells.
- The initial SSE state includes the field and later broadcasts omit it.
- The client shows a clear low-to-high colour range across cells.
- `go build ./...`, `go test ./...`, `go vet ./...`, and `node --check web/app.js`
  pass.

## Verification

- Run Go build, tests, and vet plus the client syntax check.
- Smoke-check the initial SSE payload and rendered cell colours if practical.

## Outcome

Added a seeded 2D gradient perlin generator in `main.go` and a 1024-cell field
normalized to `[0,1]` with roughly eight-cell features. The hub sends the field
only in the initial SSE state; movement snapshots stay lean. The client fills
visible cells with an indigo/purple/orange low-to-high range under the grid and
boundary. Movement speed is unchanged.

- `go build ./...`, `go test ./...`, `go vet ./...`, and `node --check web/app.js`
  pass.
- Temporary Node harness confirmed camera follow, edge clamping, and the three
  colour endpoints.
- Live SSE smoke test: initial snapshot carried 1024 values spanning 0..1.

The speed response remains in `tasks/open/noise-based-player-speed.md`, awaiting
review of this grid.
