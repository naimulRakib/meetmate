/** Replaces the camera by a canvas with a drawn face. Runs in the page. */
export function drawnCamera({ mode }) {
  const blinking = mode === "blinks";
  const canvas = document.createElement("canvas");
  canvas.width = 640; canvas.height = 480;
  const c = canvas.getContext("2d");
  const oval = (x, y, rx, ry, fill) => { c.fillStyle = fill; c.beginPath(); c.ellipse(x, y, rx, ry, 0, 0, 7); c.fill(); };
  const face = (cx, open) => {
    oval(cx, 215, 118, 150, "#2a1c15");
    c.fillStyle = "#b98566"; c.fillRect(cx - 40, 340, 80, 90);
    oval(cx, 250, 98, 128, "#d9a583");
    oval(cx, 150, 92, 38, "#2a1c15");
    for (const s of [-1, 1]) {
      const x = cx + s * 40;
      c.strokeStyle = "#2a1c15"; c.lineWidth = 8;
      c.beginPath(); c.moveTo(x - 24, 208); c.quadraticCurveTo(x, 194, x + 24, 208); c.stroke();
      if (open) { oval(x, 230, 21, 11, "#fff"); oval(x, 230, 10, 10, "#23150f"); }
      c.lineWidth = 3;
      c.beginPath(); c.ellipse(x, 230, 21, open ? 11 : 1, 0, 0, 7); c.stroke();
    }
    c.strokeStyle = "#a87255"; c.lineWidth = 4;
    c.beginPath(); c.moveTo(cx - 6, 235); c.lineTo(cx - 14, 283); c.quadraticCurveTo(cx, 295, cx + 14, 283); c.stroke();
    oval(cx, 324, 34, 11, "#a5473f");
    c.lineWidth = 2; c.strokeStyle = "#5d211d"; c.beginPath(); c.moveTo(cx - 33, 323); c.lineTo(cx + 33, 323); c.stroke();
  };
  const start = performance.now();
  setInterval(() => {
    const ms = performance.now() - start;
    c.fillStyle = "#cfd8d4"; c.fillRect(0, 0, 640, 480);
    if (mode === "nobody") return;
    const open = !(blinking && ms % 2200 > 1700);
    if (mode === "two") { face(180, true); face(460, true); } else face(320, open);
  }, 40);
  window.tracks = [];
  const get = async () => {
    if (mode === "denied") throw new DOMException("no", "NotAllowedError");
    const stream = canvas.captureStream(25);
    window.tracks.push(...stream.getTracks());
    return stream;
  };
  Object.defineProperty(navigator, "mediaDevices", { value: mode === "http" ? undefined : { getUserMedia: get }, configurable: true });
}
