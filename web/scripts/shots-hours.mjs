// Screenshots of closed hours: Home before and after verifying, the warning in
// an open chat, and a chat ended by the clock. Waits for a real closing minute.
import { chromium } from "playwright";
import { check, startServer } from "./harness.mjs";

const zone = "Asia/Dhaka";
const hhmm = (ms) => new Date(ms).toLocaleTimeString("en-GB", { timeZone: zone, hour: "2-digit", minute: "2-digit" });
// Closes at a minute boundary between 45 and 105 seconds from now.
const closes = Math.ceil((Date.now() + 45_000) / 60_000) * 60_000;
const server = await startServer(8195, {
  OPEN_HOURS: `${hhmm(closes - 3 * 3600_000)}-${hhmm(closes)}`, OPEN_TIMEZONE: zone,
  OPERATOR_NAME: "Example Operator", CONTACT_EMAIL: "help@meetmate.example",
});
const browser = await chromium.launch({ channel: "chrome" });
const problems = [];
let count = 0;
let people = 0;

const shot = async (page, name) => {
  await page.waitForTimeout(400);
  await page.screenshot({ path: `../screenshots/hours/${name}.png` });
  problems.push(...await check(page, name));
  count++;
};

async function person(width, height, lang) {
  const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 2 });
  await context.addInitScript((l) => location.protocol.startsWith("http") && localStorage.setItem("lang", l), lang);
  const page = await context.newPage();
  // Passes messages through, and lets us play the server ending the chat
  // without waiting the ten minutes.
  let socket, room;
  await page.routeWebSocket(/\/ws$/, (ws) => {
    const real = ws.connectToServer();
    socket = ws;
    real.onMessage((m) => {
      const frame = JSON.parse(m);
      if (frame.room) room = frame.room;
      ws.send(m);
    });
  });
  page.on("pageerror", (e) => problems.push(`${width} ${lang}: page error ${e.message}`));
  await page.goto(server.url);
  await page.evaluate(() => document.fonts.ready);
  return { page, context, tag: `${width}-${lang}`, end: () => socket.send(JSON.stringify({ t: "ended", reason: "closed", room })) };
}

const words = { bn: ["Chat শুরু করো", "Code পাঠাও", "খোঁজা শুরু করো"], en: ["Start chatting", "Send code", "Start looking"] };

async function verify(u, lang) {
  const [start, send] = words[lang];
  await u.page.getByRole("button", { name: start, exact: true }).click();
  await u.page.locator("#email").fill(`h${++people}@du.ac.bd`);
  await u.page.getByRole("checkbox").check();
  await u.page.getByRole("button", { name: send, exact: true }).click();
  await u.page.locator("#code").fill(await server.code());
  await u.page.locator(".choices").waitFor();
}

try {
  const chats = [];
  for (const [width, height] of [[360, 640], [390, 844]])
    for (const lang of ["bn", "en"]) {
      const a = await person(width, height, lang), b = await person(width, height, lang);
      for (const u of [a, b]) await verify(u, lang);
      for (const u of [a, b]) await u.page.getByRole("button", { name: words[lang][2], exact: true }).click();
      await a.page.getByRole("textbox").waitFor();
      chats.push({ a, b, lang, width, height });
    }
  // Closing time.
  for (const c of chats) {
    await c.a.page.locator(".banner:not(:empty)").waitFor({ timeout: 120_000 });
    await shot(c.a.page, `${c.a.tag}-chat-closing`);
    c.a.end();
    await c.a.page.locator(".ended").waitFor();
    await shot(c.a.page, `${c.a.tag}-chat-closed`);
    await c.a.page.locator(".ended .btn-primary").click();
    await c.a.page.locator(".home .btn-primary:disabled").waitFor();
    await shot(c.a.page, `${c.a.tag}-home-closed`);
    const stranger = await person(c.width, c.height, c.lang);
    await stranger.page.locator(".lead strong").waitFor();
    await shot(stranger.page, `${c.a.tag}-home-closed-first-visit`);
    for (const u of [c.a, c.b, stranger]) await u.context.close();
  }
} finally {
  await browser.close();
  await server.stop();
}
console.log(`${count} screenshots`);
console.log(problems.length ? problems.join("\n") : "layout and contrast checks passed");
process.exitCode = problems.length ? 1 : 0;
