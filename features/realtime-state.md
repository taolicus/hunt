# Realtime player state

The server is authoritative for player positions. Each browser receives a
signed `perlin_id` cookie containing a random 16-byte ID. The signature uses a
secret generated at process start, so identities do not survive restarts.

The world is a 160x160 grid of 0.4-unit cells, 64 world units square. A player
has radius 0.4 world units, so its 0.8-unit diameter spans two cells, and spawns
at the world center. Positions and speed are in world units, independent of the
client canvas. The client sends a normalized joystick vector to `POST /intent`
about 20 times per second while dragging. The server caps the vector at unit
magnitude and stores it as the player's current intent; intents older than 500ms
are ignored. A 60Hz server tick integrates `speed * min(elapsed, 100ms)` for
each player with a live intent and clamps the result inside the world, so
movement does not depend on intent arrival timing.

Each cell has a perlin noise value normalized to `[0,1]` against the field's
current minimum and maximum, from a seed generated at process start. The field
has features about eight cells (3.2 world units) across and evolves
along a time axis: the server resamples it every 250ms with a small step, so the
pattern changes smoothly and pseudo-randomly over roughly 20 seconds. Each
snapshot of the field carries all 25,600 values in row-major order.

Movement speed is scaled by the noise value of the cell the player occupies:
full speed in `[0.3,0.7]`, a smooth ramp down to zero by `0.15` and `0.85`, and
no movement at either extreme. The tick reads the current field, so speed
changes as the field evolves.

`GET /events` is an SSE stream. The first `state` event includes `you` and the
current player list; later `state` events omit `you` and broadcast all
positions whenever a tick moves a player or refreshes the noise field. A
refresh snapshot also carries the noise array; ordinary movement snapshots omit
it to stay small. Every snapshot carries `worldSize`, `cellSize`, and `radius`
so the client interprets world coordinates. Slow
subscribers are dropped rather than blocking the hub. A keep-alive comment is
written every 15 seconds.

The embedded page renders a square canvas with a DOM joystick outside it. The
viewport spans 32 grid cells (12.8 world units) and follows the local player:
the camera centers on that player and is clamped so the viewport stays inside
the world. Other players are drawn at their world offsets. Each visible cell is
filled from the noise field using an indigo-to-purple-to-orange low/high range.
No grid lines or world outline are drawn; cells are rendered offscreen and, by
default, composited with a blur while players stay sharp. A client toggle
switches the blur on or off and remembers the preference in local storage. The
client replaces the field whenever a snapshot includes one, and redraws only when
state, canvas size, or blur setting changes.
The self circle uses the joystick knob colour and other players are blue;
player circles have no outline. Input uses Pointer Events; the joystick
recenters and sends a final zero vector on release.

## Limitations

- Player state is memory-only; a restart resets all identities and positions.
- Idle players are not evicted.
- There is no client-side interpolation; smoothness depends on frequent SSE
  snapshots arriving while players move.
