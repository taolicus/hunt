package main

import (
	"bufio"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newTestHub(t *testing.T) *Hub {
	t.Helper()
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func setLastTick(t *testing.T, h *Hub, now time.Time, elapsed time.Duration) {
	t.Helper()
	h.mu.Lock()
	h.lastTick = now.Add(-elapsed)
	h.mu.Unlock()
}

func setLastNoise(t *testing.T, h *Hub, now time.Time, elapsed time.Duration) {
	t.Helper()
	h.mu.Lock()
	h.lastNoise = now.Add(-elapsed)
	h.mu.Unlock()
}

func setNoise(t *testing.T, h *Hub, value float64) {
	t.Helper()
	h.mu.Lock()
	for i := range h.noise {
		h.noise[i] = value
	}
	h.mu.Unlock()
}

func TestEnsurePlayerIssuesSignedCookie(t *testing.T) {
	h := newTestHub(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	id, err := h.ensurePlayer(rec, req)
	if err != nil {
		t.Fatal(err)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != cookieName || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", cookie)
	}
	decoded, ok := h.validPlayerID(cookie.Value)
	if !ok || decoded != id {
		t.Fatalf("cookie did not round-trip: got %q, %v", decoded, ok)
	}

	reuseReq := httptest.NewRequest(http.MethodGet, "/", nil)
	reuseReq.AddCookie(cookie)
	reuseRec := httptest.NewRecorder()
	reuseID, err := h.ensurePlayer(reuseRec, reuseReq)
	if err != nil {
		t.Fatal(err)
	}
	if reuseID != id {
		t.Fatalf("identity changed: got %q, want %q", reuseID, id)
	}
	if got := reuseRec.Result().Cookies(); len(got) != 0 {
		t.Fatalf("issued %d cookies for an existing identity", len(got))
	}
}

func TestWorldGridHasHalfPlayerSizedCells(t *testing.T) {
	if worldCells != 160 || cellSize != 0.4 || worldSize != 64 {
		t.Fatalf("world grid = %v cells of %v units (%v units square), want 160 cells of 0.4 units (64 units square)",
			worldCells, cellSize, worldSize)
	}
	if worldSize != worldCells*cellSize {
		t.Fatalf("worldSize = %v, want %v", worldSize, worldCells*cellSize)
	}
	if diameter := playerRadius * 2; math.Abs(diameter-cellSize*2) > 1e-9 {
		t.Fatalf("player diameter %v is not twice the cell size %v", diameter, cellSize)
	}
}

func TestGenerateNoiseGrid(t *testing.T) {
	grid := generateNoiseGrid(42, 0)
	if len(grid) != worldCells*worldCells {
		t.Fatalf("got %d noise cells, want %d", len(grid), worldCells*worldCells)
	}

	min, max := math.Inf(1), math.Inf(-1)
	for i, value := range grid {
		if math.IsNaN(value) || value < 0 || value > 1 {
			t.Fatalf("cell %d has out-of-range noise %v", i, value)
		}
		if value < min {
			min = value
		}
		if value > max {
			max = value
		}
	}
	if min > 0.001 || max < 0.999 {
		t.Fatalf("grid spans %v..%v, want the full [0,1] range", min, max)
	}
	if !reflect.DeepEqual(grid, generateNoiseGrid(42, 0)) {
		t.Fatal("same seed produced different grids")
	}
	if reflect.DeepEqual(grid, generateNoiseGrid(43, 0)) {
		t.Fatal("different seeds produced identical grids")
	}
}

func TestNoiseGridVariesSmoothly(t *testing.T) {
	for seed := int64(0); seed < 10; seed++ {
		grid := generateNoiseGrid(seed, 0)
		for y := 0; y < worldCells; y++ {
			for x := 1; x < worldCells; x++ {
				before := grid[y*worldCells+x-1]
				after := grid[y*worldCells+x]
				if math.Abs(after-before) > 0.35 {
					t.Fatalf("seed %d: horizontal jump at (%d,%d): %v to %v", seed, x, y, before, after)
				}
			}
		}
		for x := 0; x < worldCells; x++ {
			for y := 1; y < worldCells; y++ {
				before := grid[(y-1)*worldCells+x]
				after := grid[y*worldCells+x]
				if math.Abs(after-before) > 0.35 {
					t.Fatalf("seed %d: vertical jump at (%d,%d): %v to %v", seed, x, y, before, after)
				}
			}
		}
	}
}

func TestNoiseGridEvolvesSmoothly(t *testing.T) {
	before := generateNoiseGrid(42, 0)
	after := generateNoiseGrid(42, noiseTimeStep)
	maxDelta := 0.0
	for i := range before {
		if delta := math.Abs(after[i] - before[i]); delta > maxDelta {
			maxDelta = delta
		}
	}
	if maxDelta == 0 {
		t.Fatal("grid did not change after a time step")
	}
	if maxDelta > 0.1 {
		t.Fatalf("one time step changed a cell by %v", maxDelta)
	}

	later := generateNoiseGrid(42, 5)
	maxDelta = 0
	for i := range before {
		if delta := math.Abs(later[i] - before[i]); delta > maxDelta {
			maxDelta = delta
		}
	}
	if maxDelta < 0.2 {
		t.Fatalf("grid barely changed after a long time: max delta %v", maxDelta)
	}
}

func TestNoiseSpeedFactor(t *testing.T) {
	for _, value := range []float64{0, 0.1, 0.15, 0.85, 0.9, 1} {
		if got := noiseSpeedFactor(value); got != 0 {
			t.Fatalf("factor at %v = %v, want 0", value, got)
		}
	}
	for _, value := range []float64{0.3, 0.4, 0.5, 0.6, 0.7} {
		if got := noiseSpeedFactor(value); got != 1 {
			t.Fatalf("factor at %v = %v, want 1", value, got)
		}
	}

	previous := noiseSpeedFactor(0.15)
	for value := 0.15; value <= 0.3001; value += 0.01 {
		got := noiseSpeedFactor(value)
		if got < 0 || got > 1 || got < previous-1e-9 {
			t.Fatalf("factor at %v = %v, out of range or decreasing", value, got)
		}
		previous = got
	}
	for value := 0.0; value <= 1.0001; value += 0.05 {
		if got, mirrored := noiseSpeedFactor(value), noiseSpeedFactor(1-value); math.Abs(got-mirrored) > 1e-9 {
			t.Fatalf("factor is asymmetric at %v: %v vs %v", value, got, mirrored)
		}
	}
}

func TestTickMovesAndClamps(t *testing.T) {
	h := newTestHub(t)
	setNoise(t, h, 0.5)
	id, err := h.ensurePlayer(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}

	h.applyIntent(id, 1, 0)
	now := time.Now()
	setLastTick(t, h, now, time.Second)
	h.tick(now)
	h.mu.Lock()
	x := h.players[id].X
	h.mu.Unlock()
	if x <= worldSize/2 {
		t.Fatalf("player did not move right: x=%v", x)
	}

	h.applyIntent(id, 1, 1)
	h.mu.Lock()
	h.players[id].X, h.players[id].Y = worldSize-0.01, worldSize-0.01
	h.mu.Unlock()
	now = time.Now()
	setLastTick(t, h, now, time.Second)
	h.tick(now)
	h.mu.Lock()
	gotX, gotY := h.players[id].X, h.players[id].Y
	h.mu.Unlock()
	limit := worldSize - playerRadius
	if gotX != limit || gotY != limit {
		t.Fatalf("expected clamp at %v, got x=%v y=%v", limit, gotX, gotY)
	}
}

func TestTickIgnoresStaleIntent(t *testing.T) {
	h := newTestHub(t)
	id, err := h.ensurePlayer(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}

	h.applyIntent(id, 1, 0)
	h.mu.Lock()
	h.players[id].lastIntent = time.Now().Add(-intentTimeout - time.Second)
	h.mu.Unlock()
	now := time.Now()
	setLastTick(t, h, now, time.Second)
	h.tick(now)

	h.mu.Lock()
	x := h.players[id].X
	h.mu.Unlock()
	if x != worldSize/2 {
		t.Fatalf("stale intent moved player: x=%v", x)
	}
}

func TestIntentEndpointMovesPlayer(t *testing.T) {
	h := newTestHub(t)
	setNoise(t, h, 0.5)
	req := httptest.NewRequest(http.MethodPost, "/intent", strings.NewReader(`{"x":1,"y":0}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.intent(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("intent response did not set an identity cookie")
	}
	id, ok := h.validPlayerID(cookies[0].Value)
	if !ok {
		t.Fatal("intent response set an invalid identity cookie")
	}
	now := time.Now()
	setLastTick(t, h, now, time.Second)
	h.tick(now)
	h.mu.Lock()
	x := h.players[id].X
	h.mu.Unlock()
	if x < worldSize/2 {
		t.Fatalf("player moved left for a rightward intent: x=%v", x)
	}
}

func TestIntentRejectsBadInput(t *testing.T) {
	h := newTestHub(t)
	tests := []struct {
		name string
		body string
	}{
		{"missing y", `{"x":1}`},
		{"unknown field", `{"x":1,"y":0,"z":1}`},
		{"malformed", `{`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/intent", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			h.intent(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/intent", nil)
	rec := httptest.NewRecorder()
	h.intent(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestEventsSendsInitialState(t *testing.T) {
	h := newTestHub(t)
	server := httptest.NewServer(http.HandlerFunc(h.events))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}

	reader := bufio.NewReader(resp.Body)
	eventLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(eventLine) != "event: state" {
		t.Fatalf("first line = %q, want event: state", eventLine)
	}
	dataLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	payload := strings.TrimSpace(strings.TrimPrefix(dataLine, "data: "))
	var state State
	if err := json.Unmarshal([]byte(payload), &state); err != nil {
		t.Fatalf("invalid state payload %q: %v", payload, err)
	}
	if state.You == "" {
		t.Fatal("initial state omitted the client identity")
	}
	if len(state.Players) != 1 || state.Players[0].ID != state.You {
		t.Fatalf("unexpected players in initial state: %+v", state.Players)
	}
	if state.Radius != playerRadius {
		t.Fatalf("radius = %v, want %v", state.Radius, playerRadius)
	}
	if state.WorldSize != worldSize || state.CellSize != cellSize {
		t.Fatalf("world metadata = (%v, %v), want (%v, %v)",
			state.WorldSize, state.CellSize, worldSize, cellSize)
	}
	if state.Players[0].X != worldSize/2 || state.Players[0].Y != worldSize/2 {
		t.Fatalf("spawn position = (%v, %v), want world center", state.Players[0].X, state.Players[0].Y)
	}
	if len(state.Noise) != worldCells*worldCells {
		t.Fatalf("initial state carried %d noise cells, want %d", len(state.Noise), worldCells*worldCells)
	}
}

func TestBroadcastReachesSubscribers(t *testing.T) {
	h := newTestHub(t)
	id, err := h.ensurePlayer(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	ch, initial := h.subscribe(id)
	defer h.unsubscribe(ch)
	var first State
	if err := json.Unmarshal(initial, &first); err != nil {
		t.Fatal(err)
	}
	if first.You != id {
		t.Fatalf("initial identity = %q, want %q", first.You, id)
	}

	h.broadcast(false)
	select {
	case payload := <-ch:
		var next State
		if err := json.Unmarshal(payload, &next); err != nil {
			t.Fatal(err)
		}
		if next.You != "" {
			t.Fatal("broadcast payload must not carry a per-client identity")
		}
		if len(next.Players) != 1 {
			t.Fatalf("got %d players in broadcast, want 1", len(next.Players))
		}
		if next.Noise != nil {
			t.Fatal("broadcast must omit an unchanged noise grid")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for broadcast")
	}
}

func TestTickBroadcastsMovement(t *testing.T) {
	h := newTestHub(t)
	setNoise(t, h, 0.5)
	id, err := h.ensurePlayer(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := h.subscribe(id)
	defer h.unsubscribe(ch)

	h.applyIntent(id, 1, 0)
	now := time.Now()
	setLastTick(t, h, now, time.Second)
	setLastNoise(t, h, now, 0)
	h.tick(now)

	select {
	case payload := <-ch:
		var next State
		if err := json.Unmarshal(payload, &next); err != nil {
			t.Fatal(err)
		}
		if next.You != "" {
			t.Fatal("tick broadcast must not carry a per-client identity")
		}
		if len(next.Players) != 1 || next.Players[0].X <= worldSize/2 {
			t.Fatalf("tick broadcast missed movement: %+v", next.Players)
		}
		if next.Noise != nil {
			t.Fatal("movement broadcast must omit unchanged noise")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for movement broadcast")
	}
}

func TestTickWithoutMovementDoesNotBroadcast(t *testing.T) {
	h := newTestHub(t)
	id, err := h.ensurePlayer(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := h.subscribe(id)
	defer h.unsubscribe(ch)

	now := time.Now()
	setLastNoise(t, h, now, 0)
	h.tick(now)
	select {
	case <-ch:
		t.Fatal("idle tick broadcast an unchanged state")
	default:
	}
}

func TestTickBroadcastsNoiseRefresh(t *testing.T) {
	h := newTestHub(t)
	ch, _ := h.subscribe("")
	defer h.unsubscribe(ch)

	now := time.Now()
	setLastTick(t, h, now, 0)
	setLastNoise(t, h, now, noiseInterval)
	h.tick(now)

	select {
	case payload := <-ch:
		var next State
		if err := json.Unmarshal(payload, &next); err != nil {
			t.Fatal(err)
		}
		if len(next.Noise) != worldCells*worldCells {
			t.Fatalf("noise refresh carried %d cells, want %d", len(next.Noise), worldCells*worldCells)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for noise refresh broadcast")
	}
}

func TestTickScalesSpeedByNoise(t *testing.T) {
	h := newTestHub(t)
	id, err := h.ensurePlayer(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	setLastNoise(t, h, now, 0)

	tests := []struct {
		name       string
		noise      float64
		wantMoved  bool
		wantFactor bool
	}{
		{"low extreme", 0, false, false},
		{"high extreme", 1, false, false},
		{"low stop edge", 0.15, false, false},
		{"high stop edge", 0.85, false, false},
		{"transition", 0.25, true, false},
		{"middle", 0.5, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setNoise(t, h, tt.noise)
			h.mu.Lock()
			player := h.players[id]
			player.X, player.Y = worldSize/2, worldSize/2
			player.intentX, player.intentY = 1, 0
			player.lastIntent = now
			h.mu.Unlock()

			setLastTick(t, h, now, 100*time.Millisecond)
			h.tick(now)

			h.mu.Lock()
			delta := h.players[id].X - worldSize/2
			h.mu.Unlock()
			if !tt.wantMoved {
				if delta != 0 {
					t.Fatalf("noise %v moved player by %v, want a stop", tt.noise, delta)
				}
				return
			}
			if delta <= 0 {
				t.Fatalf("noise %v did not move player", tt.noise)
			}
			want := playerSpeed * noiseSpeedFactor(tt.noise) * 0.1
			if math.Abs(delta-want) > 1e-9 {
				t.Fatalf("noise %v moved player by %v, want %v", tt.noise, delta, want)
			}
			full := math.Abs(delta-playerSpeed*0.1) < 1e-9
			if full != tt.wantFactor {
				t.Fatalf("noise %v full-speed result = %v, want %v", tt.noise, full, tt.wantFactor)
			}
		})
	}
}
