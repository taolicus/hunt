# Apply noise grid values to player speed

Scale movement speed by the perlin value of the cell the player occupies: high
and low extremes drop speed to zero, while the middle range allows normal
movement. Start only after the noise grid is reviewed.

## Scope

- Define the speed response curve around the normalized `[0,1]` cell values.
- Apply it in the authoritative server tick using the hub's current animated
  field, with tests for extremes and middle values.
- Update durable feature documentation.

## Dependencies

- perlin-noise-grid.md

## Acceptance criteria

- Players stop in cells whose noise value is near either extreme.
- Players move at normal speed in the middle range, with a smooth transition
  between the two behaviours.
- `go build ./...`, `go test ./...`, and `go vet ./...` pass.

## Verification

- Run Go build, tests, and vet; smoke-check movement across cells if practical.

## Outcome

The authoritative tick now scales `playerSpeed` by the noise value of the cell
the player occupies. Full speed applies in `[0.3,0.7]`, a smoothstep ramps to
zero by `0.15` and `0.85`, and either extreme stops movement. The current
animated field is read each tick. Existing movement tests pin noise to `0.5` to
stay deterministic.

- `go build ./...`, `go test ./...`, and `go vet ./...` pass.
- Unit tests cover the response curve, symmetry, and tick movement at extremes,
  transition, and middle values.
