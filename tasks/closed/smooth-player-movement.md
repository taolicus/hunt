# Smooth player movement

Movement currently advances only when a joystick intent arrives (~20 Hz), so a
60 fps render loop shows stepped positions and uneven speed when request timing
varies. Decouple movement from intent delivery and reduce needless canvas work.

## Scope

- Keep server-authoritative positions and the existing HTTP/SSE protocol shape.
- Advance players on a fixed server tick using the most recent intent vector.
- Expire stale intents so a disconnected client stops moving.
- Stream authoritative snapshots whenever movement occurs.
- Cache the static canvas grid and skip redraws when state does not change.
- Update tests and durable feature documentation.

## Acceptance criteria

- Holding a joystick direction produces smooth movement independent of intent
  request arrival jitter; releasing or stopping intent transmission stops the
  player.
- Movement speed remains capped for long tick gaps and positions stay clamped
  to the canvas.
- SSE snapshots continue to include `you` only on the initial event.
- `go build ./...`, `go test ./...`, and `go vet ./...` pass.

## Verification

- Run Go build, tests, and vet.
- Smoke-check the server and SSE stream locally if practical.

## Outcome

Implemented a 60Hz authoritative tick in `main.go` with intent expiry, movement
broadcasts only on position changes, and an offscreen-cached canvas grid with
dirty-state redraws in `web/app.js`. Feature documentation was updated.

- `go build ./...`, `go test ./...`, and `go vet ./...` pass.
- Local smoke test: `POST /intent` returned 204, and the SSE stream delivered an
  initial state containing a player moved by the ticker.
