# Decouple world size from canvas viewport

Server positions are currently normalized to the canvas, so the world is exactly
what the client displays and the player is clamped to the visible square. Make
the server authoritative world a 32x32-cell grid with cells slightly larger than
the player, and give the client a smaller viewport that follows the player.

## Scope

- Represent positions, speed, radius, and bounds in world units on the server.
- Expose world extent and cell size in SSE state so the client can draw the grid.
- Render a fixed-size world viewport centered on the local player, clamped to
  world edges; keep the joystick outside the canvas.
- Update tests and durable feature documentation.

## Acceptance criteria

- The server world is a 32x32 cell grid; a cell is slightly larger than the
  player diameter, and players spawn at the world center and stay within bounds.
- The canvas shows only part of the world, with its viewport centered on the
  local player and clamped at world edges; other players appear at their world
  offsets.
- SSE snapshots retain `you` only on the initial event and include the world
  metadata the client needs.
- `go build ./...`, `go test ./...`, `go vet ./...`, and a client JavaScript
  syntax check pass.

## Verification

- Run Go build, tests, and vet plus `node --check web/app.js`.
- Smoke-check the served page and initial SSE state locally if practical.

## Outcome

Server positions, speed, bounds, and radius are now in world units: a 32x32
grid of 1-unit cells with 0.4-unit-radius players (0.8-unit diameter) spawned at
the world center. SSE snapshots carry `worldSize` and `cellSize`. The client
renders a 10-cell viewport centered on the local player with edge clamping,
drawing only visible grid lines and the world boundary.

- `go build ./...`, `go test ./...`, `go vet ./...`, and `node --check web/app.js`
  pass.
- Live smoke test: `/` issued the cookie and `/events` sent an initial state with
  `x:16, y:16`, `radius:0.4`, `worldSize:32`, `cellSize:1`.
- A temporary Node harness checked that the camera centers on the local player,
  offsets other players, and clamps at world edges.
