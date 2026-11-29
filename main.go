package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	mathrand "math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	cookieName         = "perlin_id"
	worldCells         = 160
	cellSize           = 0.4                   // world units per grid cell; half the player diameter
	worldSize          = worldCells * cellSize // 64 world units square
	playerRadius       = 0.4                   // world units; the 0.8-unit diameter spans two cells
	playerSpeed        = 6                     // world units per second
	noiseFeatureCells  = 16                    // grid cells per perlin feature
	noiseInterval      = 250 * time.Millisecond
	noiseTimeStep      = 0.0125 // time-axis units per refresh (~20s per cycle)
	noiseFullSpeedBand = 0.2    // |value-0.5| at or below this is full speed
	noiseStopBand      = 0.35   // |value-0.5| at or above this stops movement
	tickInterval       = time.Second / 60
	maxTickStep        = 100 * time.Millisecond
	intentTimeout      = 500 * time.Millisecond
	channelSize        = 32
	maxIntentBody      = 1024
)

//go:embed web
var webFS embed.FS

type Player struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`

	intentX    float64
	intentY    float64
	lastIntent time.Time
}

type State struct {
	You       string    `json:"you,omitempty"`
	Players   []Player  `json:"players"`
	Radius    float64   `json:"radius"`
	WorldSize float64   `json:"worldSize"`
	CellSize  float64   `json:"cellSize"`
	Noise     []float64 `json:"noise,omitempty"`
}

type Hub struct {
	mu           sync.Mutex
	players      map[string]*Player
	subscribers  map[chan []byte]struct{}
	cookieSecret []byte
	noise        []float64
	noiseSeed    int64
	noiseZ       float64
	lastNoise    time.Time
	lastTick     time.Time
}

func newHub() (*Hub, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate cookie secret: %w", err)
	}
	seedBytes := make([]byte, 8)
	if _, err := rand.Read(seedBytes); err != nil {
		return nil, fmt.Errorf("generate world seed: %w", err)
	}
	seed := int64(binary.LittleEndian.Uint64(seedBytes))
	now := time.Now()
	return &Hub{
		players:      make(map[string]*Player),
		subscribers:  make(map[chan []byte]struct{}),
		cookieSecret: secret,
		noise:        generateNoiseGrid(seed, 0),
		noiseSeed:    seed,
		lastNoise:    now,
		lastTick:     now,
	}, nil
}

func (h *Hub) signPlayerID(id string) string {
	mac := hmac.New(sha256.New, h.cookieSecret)
	_, _ = mac.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (h *Hub) validPlayerID(value string) (string, bool) {
	idPart, sigPart, ok := strings.Cut(value, ".")
	if !ok {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(idPart)
	if err != nil || len(raw) != 16 {
		return "", false
	}
	id := base64.RawURLEncoding.EncodeToString(raw)
	if idPart != id {
		return "", false
	}
	expected := h.signPlayerID(id)
	return id, hmac.Equal([]byte(sigPart), []byte(expected))
}

func (h *Hub) newPlayerID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate player id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// ensurePlayer returns the player ID for the request, issuing a signed cookie
// and creating the player at the world center when needed.
func (h *Hub) ensurePlayer(w http.ResponseWriter, r *http.Request) (string, error) {
	id := ""
	if cookie, err := r.Cookie(cookieName); err == nil {
		if candidate, ok := h.validPlayerID(cookie.Value); ok {
			id = candidate
		}
	}
	issued := false
	if id == "" {
		var err error
		id, err = h.newPlayerID()
		if err != nil {
			return "", err
		}
		issued = true
	}

	h.mu.Lock()
	created := false
	if _, ok := h.players[id]; !ok {
		h.players[id] = &Player{ID: id, X: worldSize / 2, Y: worldSize / 2, lastIntent: time.Now()}
		created = true
	}
	h.mu.Unlock()
	if created {
		h.broadcast(false)
	}

	if issued {
		http.SetCookie(w, &http.Cookie{
			Name:     cookieName,
			Value:    id + "." + h.signPlayerID(id),
			Path:     "/",
			MaxAge:   60 * 60 * 24 * 30,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   r.TLS != nil,
		})
	}
	return id, nil
}

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// perlin is a seeded 3D gradient-noise generator; z is used as a time axis.
type perlin struct {
	perm [512]int
}

func newPerlin(seed int64) *perlin {
	r := mathrand.New(mathrand.NewSource(seed))
	values := make([]int, 256)
	for i := range values {
		values[i] = i
	}
	r.Shuffle(len(values), func(i, j int) {
		values[i], values[j] = values[j], values[i]
	})
	var p perlin
	for i := range p.perm {
		p.perm[i] = values[i&255]
	}
	return &p
}

func perlinFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func perlinLerp(a, b, t float64) float64 {
	return a + t*(b-a)
}

func perlinGrad(hash int, x, y, z float64) float64 {
	h := hash & 15
	u := x
	if h >= 8 {
		u = y
	}
	v := z
	if h < 4 {
		v = y
	} else if h == 12 || h == 14 {
		v = x
	}
	if h&1 != 0 {
		u = -u
	}
	if h&2 != 0 {
		v = -v
	}
	return u + v
}

func (p *perlin) noise3D(x, y, z float64) float64 {
	x0 := math.Floor(x)
	y0 := math.Floor(y)
	z0 := math.Floor(z)
	xi := int(x0) & 255
	yi := int(y0) & 255
	zi := int(z0) & 255
	xf := x - x0
	yf := y - y0
	zf := z - z0
	u := perlinFade(xf)
	v := perlinFade(yf)
	w := perlinFade(zf)

	aa := p.perm[xi] + yi
	ab := p.perm[xi] + yi + 1
	ba := p.perm[xi+1] + yi
	bb := p.perm[xi+1] + yi + 1
	aaa := p.perm[p.perm[aa]+zi]
	aba := p.perm[p.perm[ab]+zi]
	baa := p.perm[p.perm[ba]+zi]
	bba := p.perm[p.perm[bb]+zi]
	aab := p.perm[p.perm[aa]+zi+1]
	abb := p.perm[p.perm[ab]+zi+1]
	bab := p.perm[p.perm[ba]+zi+1]
	bbb := p.perm[p.perm[bb]+zi+1]

	x1 := perlinLerp(perlinGrad(aaa, xf, yf, zf), perlinGrad(baa, xf-1, yf, zf), u)
	x2 := perlinLerp(perlinGrad(aba, xf, yf-1, zf), perlinGrad(bba, xf-1, yf-1, zf), u)
	y1 := perlinLerp(x1, x2, v)
	x1 = perlinLerp(perlinGrad(aab, xf, yf, zf-1), perlinGrad(bab, xf-1, yf, zf-1), u)
	x2 = perlinLerp(perlinGrad(abb, xf, yf-1, zf-1), perlinGrad(bbb, xf-1, yf-1, zf-1), u)
	y2 := perlinLerp(x1, x2, v)
	return perlinLerp(y1, y2, w)
}

// generateNoiseGrid returns one normalized [0,1] perlin value per world cell at
// the given time axis position, row-major from the world's top-left corner.
func generateNoiseGrid(seed int64, z float64) []float64 {
	p := newPerlin(seed)
	raw := make([]float64, worldCells*worldCells)
	min, max := math.Inf(1), math.Inf(-1)
	for y := 0; y < worldCells; y++ {
		for x := 0; x < worldCells; x++ {
			value := p.noise3D(float64(x)/noiseFeatureCells, float64(y)/noiseFeatureCells, z)
			raw[y*worldCells+x] = value
			if value < min {
				min = value
			}
			if value > max {
				max = value
			}
		}
	}
	span := max - min
	for i, value := range raw {
		if span == 0 {
			raw[i] = 0.5
			continue
		}
		raw[i] = clamp((value-min)/span, 0, 1)
	}
	return raw
}

// noiseSpeedFactor maps a cell's noise value to a movement multiplier: full
// speed near the middle of the range, falling smoothly to zero at both ends.
func noiseSpeedFactor(value float64) float64 {
	if math.IsNaN(value) {
		return 0
	}
	distance := math.Abs(value - 0.5)
	if distance <= noiseFullSpeedBand {
		return 1
	}
	if distance >= noiseStopBand {
		return 0
	}
	t := (distance - noiseFullSpeedBand) / (noiseStopBand - noiseFullSpeedBand)
	return 1 - t*t*(3-2*t)
}

// noiseAt returns the current noise value of the cell containing a world point.
func (h *Hub) noiseAt(x, y float64) float64 {
	col := int(clamp(math.Floor(x/cellSize), 0, worldCells-1))
	row := int(clamp(math.Floor(y/cellSize), 0, worldCells-1))
	return h.noise[row*worldCells+col]
}

func (h *Hub) applyIntent(id string, vx, vy float64) {
	if math.IsNaN(vx) || math.IsNaN(vy) || math.IsInf(vx, 0) || math.IsInf(vy, 0) {
		return
	}
	if magnitude := math.Hypot(vx, vy); magnitude > 1 {
		vx /= magnitude
		vy /= magnitude
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	player, ok := h.players[id]
	if !ok {
		return
	}
	player.intentX = vx
	player.intentY = vy
	player.lastIntent = time.Now()
}

// tick advances every player using its latest intent and refreshes the slowly
// evolving noise field, broadcasting only when either changes.
func (h *Hub) tick(now time.Time) {
	h.mu.Lock()
	step := now.Sub(h.lastTick)
	if step < 0 {
		step = 0
	}
	if step > maxTickStep {
		step = maxTickStep
	}
	h.lastTick = now
	moved := false
	for _, player := range h.players {
		vx, vy := player.intentX, player.intentY
		if age := now.Sub(player.lastIntent); age < 0 || age > intentTimeout {
			vx, vy = 0, 0
		}
		if vx == 0 && vy == 0 {
			continue
		}

		oldX, oldY := player.X, player.Y
		speed := playerSpeed * noiseSpeedFactor(h.noiseAt(player.X, player.Y))
		player.X = clamp(player.X+vx*speed*step.Seconds(), playerRadius, worldSize-playerRadius)
		player.Y = clamp(player.Y+vy*speed*step.Seconds(), playerRadius, worldSize-playerRadius)
		moved = moved || player.X != oldX || player.Y != oldY
	}

	noiseChanged := false
	if now.Sub(h.lastNoise) >= noiseInterval {
		h.lastNoise = now
		h.noiseZ += noiseTimeStep
		h.noise = generateNoiseGrid(h.noiseSeed, h.noiseZ)
		noiseChanged = true
	}
	h.mu.Unlock()

	if moved || noiseChanged {
		h.broadcast(noiseChanged)
	}
}

func (h *Hub) runTicker() {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		h.tick(now)
	}
}

func (h *Hub) snapshotLocked(you string, includeNoise bool) State {
	players := make([]Player, 0, len(h.players))
	for _, player := range h.players {
		players = append(players, Player{ID: player.ID, X: player.X, Y: player.Y})
	}
	sort.Slice(players, func(i, j int) bool { return players[i].ID < players[j].ID })
	state := State{
		You:       you,
		Players:   players,
		Radius:    playerRadius,
		WorldSize: worldSize,
		CellSize:  cellSize,
	}
	if includeNoise {
		state.Noise = h.noise
	}
	return state
}

func (h *Hub) subscribe(you string) (chan []byte, []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan []byte, channelSize)
	h.subscribers[ch] = struct{}{}
	payload, err := json.Marshal(h.snapshotLocked(you, true))
	if err != nil {
		payload, _ = json.Marshal(State{
			Players:   []Player{},
			Radius:    playerRadius,
			WorldSize: worldSize,
			CellSize:  cellSize,
			Noise:     h.noise,
		})
	}
	return ch, payload
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subscribers[ch]; ok {
		delete(h.subscribers, ch)
		close(ch)
	}
}

func (h *Hub) broadcast(includeNoise bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	payload, err := json.Marshal(h.snapshotLocked("", includeNoise))
	if err != nil {
		return
	}
	for ch := range h.subscribers {
		select {
		case ch <- payload:
		default:
			delete(h.subscribers, ch)
			close(ch)
		}
	}
}

func writeEvent(w io.Writer, event string, data []byte) {
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
}

func (h *Hub) events(w http.ResponseWriter, r *http.Request) {
	id, err := h.ensurePlayer(w, r)
	if err != nil {
		http.Error(w, "identity unavailable", http.StatusInternalServerError)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, initial := h.subscribe(id)
	defer h.unsubscribe(ch)

	writeEvent(w, "state", initial)
	flusher.Flush()

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case payload, ok := <-ch:
			if !ok {
				return
			}
			writeEvent(w, "state", payload)
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = io.WriteString(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}

func (h *Hub) intent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, err := h.ensurePlayer(w, r)
	if err != nil {
		http.Error(w, "identity unavailable", http.StatusInternalServerError)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxIntentBody)
	var input struct {
		X *float64 `json:"x"`
		Y *float64 `json:"y"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		http.Error(w, "invalid intent", http.StatusBadRequest)
		return
	}
	if input.X == nil || input.Y == nil {
		http.Error(w, "x and y are required", http.StatusBadRequest)
		return
	}

	h.applyIntent(id, *input.X, *input.Y)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Hub) withPlayer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.ensurePlayer(w, r); err != nil {
			http.Error(w, "identity unavailable", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	h, err := newHub()
	if err != nil {
		log.Fatal(err)
	}
	go h.runTicker()
	webRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/events", h.events)
	mux.HandleFunc("/intent", h.intent)
	mux.Handle("/", h.withPlayer(http.FileServer(http.FS(webRoot))))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("perlin listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
