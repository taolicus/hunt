const canvas = document.getElementById("world");
const ctx = canvas.getContext("2d");
const background = document.createElement("canvas");
const bgCtx = background.getContext("2d");
const base = document.getElementById("joystick");
const knob = document.getElementById("knob");
const status = document.getElementById("status");

let state = { you: "", players: [], radius: 0.035 };
let vector = { x: 0, y: 0 };
let sendTimer = null;
let pointerId = null;
let dirty = true;
const knobRadius = 26;

function resize() {
  const size = canvas.clientWidth;
  const dpr = window.devicePixelRatio || 1;
  canvas.width = Math.round(size * dpr);
  canvas.height = Math.round(size * dpr);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  background.width = canvas.width;
  background.height = canvas.height;
  bgCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
  drawGrid(size);
  dirty = true;
}

function drawGrid(size) {
  bgCtx.fillStyle = "#111827";
  bgCtx.fillRect(0, 0, size, size);

  bgCtx.strokeStyle = "#1f2937";
  bgCtx.lineWidth = 1;
  for (let i = 1; i < 8; i++) {
    const at = (size * i) / 8;
    bgCtx.beginPath();
    bgCtx.moveTo(at, 0);
    bgCtx.lineTo(at, size);
    bgCtx.stroke();
    bgCtx.beginPath();
    bgCtx.moveTo(0, at);
    bgCtx.lineTo(size, at);
    bgCtx.stroke();
  }
}

function draw() {
  const size = canvas.clientWidth;
  ctx.drawImage(background, 0, 0, size, size);

  const radius = state.radius * size;
  for (const player of state.players) {
    ctx.beginPath();
    ctx.arc(player.x * size, player.y * size, radius, 0, Math.PI * 2);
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
