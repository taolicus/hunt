# Implement SSE player canvas client

Implement the initial Perlin app described in `spec.md` using the confirmed
defaults: single Go binary, standard library only, server-authoritative player
position, one circle per cookie identity, joystick intents over HTTP POST, and
SSE state broadcasts. No persistence, Perlin noise generation, or visibility
rules beyond broadcasting every player's position.

## Scope

- Go server with embedded web assets.
- Server-issued, signed cookie identity for each player.
- `POST /intent` accepts a normalized joystick vector and moves that player.
- `GET /events` streams authoritative state snapshots over SSE.
- Embedded HTML page with a square canvas and a DOM joystick outside it.
- Tests and durable architecture documentation.

## Acceptance criteria

- A fresh browser receives a stable identity cookie and sees one green circle at the canvas center.
- Dragging the joystick moves that player's circle continuously; the circle stays within the canvas.
- Intents are clamped to unit magnitude and limited by elapsed time.
- SSE delivers an initial snapshot including the client's own ID, then state snapshots.
- Handlers reject malformed intents and unsupported methods.
- `go build ./...`, `go test ./...`, and `go vet ./...` pass.

## Verification

- Run Go build, tests, and vet.
- Manually run the server locally and confirm canvas/joystick/SSE behaviour if a browser is available.

## Outcome

Implemented in `main.go`, `web/`, and `main_test.go`; architecture recorded in
`features/realtime-state.md`.

- `go build ./...`, `go test ./...`, and `go vet ./...` pass.
- Local smoke test: `GET /` returned 200 and issued the cookie, `POST /intent`
  returned 204, and `GET /events` streamed the initial state with the moved
  player position.
- Not committed: the workspace is not a Git repository.

Known limitations are documented in `features/realtime-state.md` (memory-only
state, no idle-player eviction, Perlin noise not yet used).
