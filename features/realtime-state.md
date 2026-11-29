# Realtime player state

The server is authoritative for player positions. Each browser receives a
signed `perlin_id` cookie containing a random 16-byte ID. The signature uses a
secret generated at process start, so identities do not survive restarts.

Positions and the circle radius are normalized to the canvas: `(0,0)` is the
top-left and `(1,1)` the bottom-right, with one radius reserved at each edge.
The client sends a normalized joystick vector to `POST /intent` about 20 times
per second while dragging. The server caps the vector at unit magnitude and
stores it as the player's current intent; intents older than 500ms are ignored.
A 60Hz server tick integrates `speed * min(elapsed, 100ms)` for each player
with a live intent and clamps the result to the canvas, so movement does not
depend on intent arrival timing.

`GET /events` is an SSE stream. The first `state` event includes `you` and the
current player list; later `state` events omit `you` and broadcast all
positions whenever a tick moves a player. Slow subscribers are dropped rather
than blocking the hub. A keep-alive comment is written every 15 seconds.

The embedded page renders a square canvas with a DOM joystick outside it. The
static grid is cached offscreen and the canvas redraws only when state changes.
The self circle is green and other players are blue. Input uses Pointer Events;
the joystick recenters and sends a final zero vector on release.

## Limitations

- Player state is memory-only; a restart resets all identities and positions.
- Idle players are not evicted.
- There is no client-side interpolation; smoothness depends on frequent SSE
  snapshots arriving while players move.
- Perlin noise is not used; the name is currently only the project name.
