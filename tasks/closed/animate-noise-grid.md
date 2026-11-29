# Animate the noise grid over time

Make the perlin field change slowly and randomly instead of staying fixed for
the life of the process, so the visible cell colours evolve continuously.

## Scope

- Extend the noise generator with a time axis while keeping spatial smoothness.
- Refresh the field at a modest rate and send updated values to clients only
  when they change; keep ordinary movement snapshots lean.
- Update tests and durable feature documentation.

## Constraints

- Do not apply noise values to player speed yet.
- Keep the 32x32 world, viewport, and existing SSE protocol shape.

## Acceptance criteria

- The field changes visibly over time but neighbouring cells and consecutive
  updates remain smooth.
- Clients receive updated noise values after a refresh and no longer treat the
  field as one-time data.
- `go build ./...`, `go test ./...`, `go vet ./...`, and `node --check web/app.js`
  pass.

## Verification

- Run Go build, tests, and vet plus the client syntax check.
- Smoke-check that successive SSE noise payloads differ.

## Outcome

Replaced 2D perlin sampling with 3D gradient noise whose z axis advances one
small step every 250ms (~20 seconds per feature cycle). The hub regenerates and
broadcasts the field on refresh; ordinary movement snapshots still omit it. The
client already replaces its field whenever noise is present. Player speed is
unchanged.

- `go build ./...`, `go test ./...`, `go vet ./...`, and `node --check web/app.js`
  pass.
- Live SSE check: two successive snapshots each carried 1024 cells and differed
  in 1022 of them.
