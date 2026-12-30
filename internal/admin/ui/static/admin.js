// J and K move between the rows of a list. Everything else is plain links and forms.
document.addEventListener("keydown", (e) => {
  if (e.ctrlKey || e.metaKey || e.altKey || /^(INPUT|TEXTAREA)$/.test(document.activeElement.tagName)) return;
  const step = e.key === "j" ? 1 : e.key === "k" ? -1 : 0;
  if (!step) return;
  const rows = [...document.querySelectorAll("[data-row]")];
  const at = rows.indexOf(document.activeElement);
  rows[Math.min(rows.length - 1, Math.max(0, at + step))]?.focus();
});

// The page keeps itself current and says so when it cannot.
const connection = document.getElementById("connection");
if (connection) live();

function live() {
  const title = document.title;
  const button = document.getElementById("alerts");
  const blocked = document.getElementById("sound-blocked");
  let audio = null;
  let shown = null; // what the queue on screen was drawn from
  let drawn = Date.now();
  let watchdog = 0;
  let stream;

  function lost(text) {
    connection.textContent = text;
    connection.hidden = false;
  }

  function connect() {
    stream = new EventSource("/events");
    stream.onmessage = (e) => {
      connection.hidden = true;
      clearTimeout(watchdog);
      watchdog = setTimeout(silent, 9000);
      update(JSON.parse(e.data));
    };
    stream.onerror = silent;
  }

  async function silent() {
    clearTimeout(watchdog);
    stream.close();
    let signedOut = false;
    try {
      const r = await fetch("/", { redirect: "manual", signal: AbortSignal.timeout(3000) });
      signedOut = r.type === "opaqueredirect";
    } catch {}
    if (signedOut) return lost("You are signed out, so this page no longer updates or alerts. Reload to sign in.");
    lost("Not connected to the server. What you see may be out of date, and no alerts will arrive. Trying again…");
    setTimeout(connect, 3000);
  }

  async function update({ open, urgent }) {
    document.title = open ? `(${open}) ${title}` : title;

    const seen = JSON.parse(sessionStorage.getItem("urgent") ?? "[]");
    sessionStorage.setItem("urgent", JSON.stringify(urgent));
    if (urgent.some((id) => !seen.includes(id))) alertUrgent();

    const list = document.getElementById("live");
    const now = `${open}:${urgent}`;
    if (!list || (now === shown && Date.now() - drawn < 30_000)) return;
    const page = await fetch("/", { redirect: "manual" }).then((r) => (r.ok ? r.text() : "")).catch(() => "");
    const fresh = page && new DOMParser().parseFromString(page, "text/html").getElementById("live");
    if (!fresh) return;
    const focused = document.activeElement?.getAttribute("href");
    list.replaceWith(fresh);
    if (focused) fresh.querySelector(`a[href="${CSS.escape(focused)}"]`)?.focus();
    shown = now;
    drawn = Date.now();
  }

  function beep() {
    if (!audio || audio.state !== "running") return;
    for (const [at, pitch] of [[0, 880], [0.25, 660], [0.5, 880]]) {
      const tone = audio.createOscillator();
      const loud = audio.createGain();
      tone.frequency.value = pitch;
      loud.gain.value = 0.2;
      tone.connect(loud).connect(audio.destination);
      tone.start(audio.currentTime + at);
      tone.stop(audio.currentTime + at + 0.2);
    }
  }

  function alertUrgent() {
    document.body.dataset.alerted = String(Number(document.body.dataset.alerted ?? 0) + 1);
    if (localStorage.getItem("alerts") !== "on") return;
    beep();
    if (window.Notification?.permission === "granted") {
      // Nothing about the report: a lock screen may show this.
      const n = new Notification("MeetMate", { body: "An urgent report is waiting.", tag: "urgent" });
      n.onclick = () => window.focus();
    }
  }

  function show() {
    const on = localStorage.getItem("alerts") === "on";
    button.hidden = on;
    blocked.hidden = !on || audio?.state === "running";
  }

  function startAudio() {
    audio ??= new AudioContext();
    audio.onstatechange = show;
    return audio.resume().then(show);
  }

  button.hidden = false;
  button.addEventListener("click", async () => {
    localStorage.setItem("alerts", "on");
    await startAudio();
    await window.Notification?.requestPermission();
    beep(); // so you know what it sounds like
    show();
  });
  if (localStorage.getItem("alerts") === "on") {
    startAudio();
    // A browser may keep a new page silent until it is used.
    for (const type of ["pointerdown", "keydown"]) addEventListener(type, startAudio, { once: true });
  }
  show();
  connect();
}
