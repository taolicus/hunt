const canvas = document.getElementById("world");
const ctx = canvas.getContext("2d");
const background = document.createElement("canvas");
const bgCtx = background.getContext("2d");
const base = document.getElementById("joystick");
const knob = document.getElementById("knob");
const status = document.getElementById("status");
const blurControl = document.getElementById("blur");

const viewCells = 32; // grid cells visible across the canvas
const backgroundBlur = 16; // CSS pixels
const noiseColors = [[30, 58, 138], [134, 25, 143], [154, 52, 18]];

let blurEnabled = true;
try {
  blurEnabled = localStorage.getItem("blur") !== "off";
} catch {}
blurControl.checked = blurEnabled;
blurControl.addEventListener("change", () => {
  blurEnabled = blurControl.checked;
  try {
    localStorage.setItem("blur", blurEnabled ? "on" : "off");
  } catch {}
  dirty = true;
});

let state = { you: "", players: [], radius: 0.4, worldSize: 64, cellSize: 0.4, noise: [] };
let camera = { x: state.worldSize / 2, y: state.worldSize / 2 };
let viewSpan = viewCells * state.cellSize;
let vector = { x: 0, y: 0 };
let sendTimer = null;
let pointerId = null;
let dirty = true;
const knobRadius = 26;

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max);
}

function noiseColor(value) {
  const v = Number.isFinite(value) ? clamp(value, 0, 1) : 0.5;
  const lower = v < 0.5 ? noiseColors[0] : noiseColors[1];
  const upper = v < 0.5 ? noiseColors[1] : noiseColors[2];
  const t = v < 0.5 ? v * 2 : (v - 0.5) * 2;
  const channels = lower.map((from, i) => Math.round(from + (upper[i] - from) * t));
  return `rgb(${channels[0]}, ${channels[1]}, ${channels[2]})`;
}

function resize() {
  const size = canvas.clientWidth;
  const dpr = window.devicePixelRatio || 1;
  canvas.width = Math.round(size * dpr);
  canvas.height = Math.round(size * dpr);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  background.width = canvas.width;
  background.height = canvas.height;
  bgCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
  dirty = true;
}

function updateCamera() {
  const self = state.players.find((player) => player.id === state.you);
  if (!self) return;
  viewSpan = viewCells * state.cellSize;
  const half = viewSpan / 2;
  camera.x = clamp(self.x, half, Math.max(half, state.worldSize - half));
  camera.y = clamp(self.y, half, Math.max(half, state.worldSize - half));
}

function draw() {
  const size = canvas.clientWidth;
  const scale = size / viewSpan;
  const screenX = (worldX) => size / 2 + (worldX - camera.x) * scale;
  const screenY = (worldY) => size / 2 + (worldY - camera.y) * scale;

  bgCtx.fillStyle = "#111827";
  bgCtx.fillRect(0, 0, size, size);

  const cells = Math.round(state.worldSize / state.cellSize);
  const firstCol = Math.max(0, Math.floor((camera.x - viewSpan / 2) / state.cellSize));
  const lastCol = Math.min(cells, Math.ceil((camera.x + viewSpan / 2) / state.cellSize));
  const firstRow = Math.max(0, Math.floor((camera.y - viewSpan / 2) / state.cellSize));
  const lastRow = Math.min(cells, Math.ceil((camera.y + viewSpan / 2) / state.cellSize));
  const cellPixels = state.cellSize * scale;

  for (let row = firstRow; row < lastRow; row++) {
    for (let col = firstCol; col < lastCol; col++) {
      bgCtx.fillStyle = noiseColor(state.noise[row * cells + col]);
      const left = Math.floor(screenX(col * state.cellSize));
      const top = Math.floor(screenY(row * state.cellSize));
      bgCtx.fillRect(left, top, Math.ceil(cellPixels) + 1, Math.ceil(cellPixels) + 1);
    }
  }

  ctx.fillStyle = "#111827";
  ctx.fillRect(0, 0, size, size);
  if (blurEnabled) {
    ctx.filter = `blur(${backgroundBlur}px)`;
    ctx.drawImage(background, 0, 0, size, size);
    ctx.filter = "none";
  } else {
    ctx.drawImage(background, 0, 0, size, size);
  }

  const radius = state.radius * scale;
  for (const player of state.players) {
    ctx.beginPath();
    ctx.arc(screenX(player.x), screenY(player.y), radius, 0, Math.PI * 2);
    ctx.fillStyle = player.id === state.you ? "#4ade80" : "#60a5fa";
    ctx.fill();
    ctx.strokeStyle = "#0f172a";
    ctx.lineWidth = 2;
    ctx.stroke();
  }
}

function frame() {
  if (dirty) {
    draw();
    dirty = false;
  }
  requestAnimationFrame(frame);
}

new ResizeObserver(resize).observe(canvas);
resize();
requestAnimationFrame(frame);

const events = new EventSource("/events");
events.addEventListener("open", () => {
  status.textContent = "connected";
});
events.addEventListener("error", () => {
  status.textContent = "reconnecting…";
});
events.addEventListener("state", (event) => {
  const next = JSON.parse(event.data);
  if (next.you) state.you = next.you;
  if (next.players) state.players = next.players;
  if (next.radius) state.radius = next.radius;
  if (next.worldSize) state.worldSize = next.worldSize;
  if (next.cellSize) state.cellSize = next.cellSize;
  if (next.noise) state.noise = next.noise;
  updateCamera();
  dirty = true;
});

function updateVector(event) {
  const rect = base.getBoundingClientRect();
  const dx = event.clientX - (rect.left + rect.width / 2);
  const dy = event.clientY - (rect.top + rect.height / 2);
  const max = rect.width / 2 - knobRadius;
  const distance = Math.hypot(dx, dy);
  const scale = distance > max ? max / distance : 1;
  const px = dx * scale;
  const py = dy * scale;
  vector = { x: px / max, y: py / max };
  knob.style.transform = `translate(${px}px, ${py}px)`;
}

async function sendIntent() {
  try {
    await fetch("/intent", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(vector),
    });
  } catch {
    // The next tick will try again.
  }
}

base.addEventListener("pointerdown", (event) => {
  if (pointerId !== null) return;
  pointerId = event.pointerId;
  base.setPointerCapture(event.pointerId);
  updateVector(event);
  sendIntent();
  if (sendTimer === null) sendTimer = setInterval(sendIntent, 50);
});

base.addEventListener("pointermove", (event) => {
  if (event.pointerId === pointerId) updateVector(event);
});

function release(event) {
  if (event.pointerId !== pointerId) return;
  pointerId = null;
  clearInterval(sendTimer);
  sendTimer = null;
  vector = { x: 0, y: 0 };
  knob.style.transform = "translate(0, 0)";
  sendIntent();
}

base.addEventListener("pointerup", release);
base.addEventListener("pointercancel", release);
base.addEventListener("lostpointercapture", release);
