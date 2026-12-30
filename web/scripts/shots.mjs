// Screenshots of every screen at 360, 390 and 1280 px in both languages, with
// layout and contrast checks. Run: npm run build && npm run shots
import { check, launch, shotsDir, sizes, startServer } from "./harness.mjs";

const server = await startServer(8192, { OPERATOR_NAME: "Example Operator", CONTACT_EMAIL: "help@meetmate.example" });
const browser = await launch();
const problems = [];
let count = 0;
let people = 0;

const words = {
  bn: { start: "Chat শুরু করো", send: "Code পাঠাও", find: "খোঁজা শুরু করো", del: "আমার data মুছে ফেলো", yes: "হ্যাঁ, মুছে ফেলো",
    back: "পেছনে যাও", here: "এই tab-এ চালু করো", cancel: "বাতিল করো", next: /^Next/,
    chat: ["আমি বলব লাইব্রেরির পেছনের সিঁড়িটা। দুপুরে একদম চুপচাপ থাকে।", "বাহ! আমার পছন্দ টং দোকান। চা আর আড্ডা, আর কী লাগে।", "ঠিক 😄 তুমি কি রাত জাগা মানুষ?", "পরীক্ষার আগে তো অবশ্যই।"] },
  en: { start: "Start chatting", send: "Send code", find: "Start looking", del: "Delete my data", yes: "Yes, delete",
    back: "Go back", here: "Use this tab", cancel: "Cancel", next: /^Next/,
    chat: ["The stairs behind the library. So quiet at noon.", "Nice! Mine is the tea stall. Cha and adda, what else do you need.", "True 😄 Are you a night owl?", "Before exams, definitely."] },
};

async function run(width, height, lang) {
  const w = words[lang];
  async function open(options = {}) {
    const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 2, ...options });
    await context.addInitScript((l) => location.protocol.startsWith("http") && localStorage.setItem("lang", l), lang);
    const page = await context.newPage();
    page.on("pageerror", (e) => problems.push(`${width} ${lang}: page error ${e.message}`));
    await page.goto(server.url);
    await page.evaluate(() => document.fonts.ready);
    return { context, page, press: (name) => page.getByRole("button", { name, exact: true }).click(),
      say: async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); } };
  }
  const shot = async (page, name, wait = 450) => {
    await page.waitForTimeout(wait);
    await page.screenshot({ path: `${shotsDir("app")}/${width}-${lang}-${name}.png` });
    problems.push(...await check(page, `${width} ${lang} ${name}`));
    count++;
  };
  const mail = () => `student${++people}@du.ac.bd`;
  async function verify(u, email, shots = false) {
    const { page } = u;
    await u.press(w.start);
    await page.locator("#email").waitFor();
    if (shots) {
      await shot(page, "verify-mail");
      await page.locator("#email").fill("someone@gmail.com");
      await page.getByRole("checkbox").check();
      await u.press(w.send);
      await page.locator(".error").waitFor();
      await shot(page, "verify-personal-mail");
    }
    await page.locator("#email").fill(email);
    await page.getByRole("checkbox").check();
    await u.press(w.send);
    await page.locator("#code").waitFor();
    const code = await server.code();
    if (shots) {
      await shot(page, "verify-code");
      await page.locator("#code").fill(code === "000000" ? "111111" : "000000");
      await page.locator(".error").waitFor();
      await shot(page, "verify-wrong-code");
    }
    await page.locator("#code").fill(code);
    await page.locator("#interests").waitFor();
  }

  const a = await open();
  await shot(a.page, "home");
  await a.page.getByRole("button", { name: "Settings" }).click();
  await shot(a.page, "settings-before-verify");
  await a.press(w.back);
  await verify(a, mail(), true);
  await a.page.locator("#interests .choice").nth(2).click();
  await a.page.locator("#interests .choice").nth(10).click();
  const top = () => a.page.locator(".page-body").evaluate((el) => (el.scrollTop = 0));
  await top();
  await shot(a.page, "preferences");
  await a.press(w.find);
  await shot(a.page, "waiting", 900);

  const b = await open();
  await verify(b, mail());
  await b.press(w.find);
  await a.page.locator(".is-matched").waitFor({ timeout: 15_000 }); // interests differ: 3 s
  await shot(a.page, "waiting-matched", 170);
  await a.page.getByRole("textbox").waitFor();
  await shot(a.page, "chat-new");
  for (const [i, text] of w.chat.entries()) {
    const [from, to] = i % 2 ? [a, b] : [b, a];
    await from.say(text);
    await to.page.getByText(text).waitFor();
  }
  await shot(a.page, "chat");
  await b.page.waitForTimeout(3100);
  await b.page.getByRole("textbox").pressSequentially("a");
  await a.page.locator(".typing").waitFor();
  await shot(a.page, "chat-typing", 100);
  await a.say("facebook.com/me");
  await a.page.locator(".error").waitFor();
  await shot(a.page, "chat-blocked");
  await a.page.getByRole("textbox").fill("");
  await a.page.getByRole("button", { name: w.next }).click();
  await shot(a.page, "chat-ending", 200);
  await a.page.locator(".undo button").click();
  await b.page.goto("about:blank"); // b drops
  await a.page.locator(".banner:not(:empty)").waitFor();
  await shot(a.page, "chat-peer-away");
  await a.context.setOffline(true);
  await a.page.evaluate(() => dispatchEvent(new Event("offline")));
  await shot(a.page, "chat-offline", 200);
  await a.context.setOffline(false);
  await a.page.evaluate(() => dispatchEvent(new Event("online")));
  await b.page.goto(server.url); // back within 30 s, straight into the chat
  await b.page.getByRole("textbox").waitFor();
  await b.page.getByRole("button", { name: w.next }).click();
  await a.page.locator(".ended").waitFor({ timeout: 15_000 });
  await shot(a.page, "chat-left");

  // A second tab takes over.
  await a.page.locator(".ended .btn-primary").click();
  const tab = await a.context.newPage();
  await tab.goto(server.url);
  await tab.getByRole("button", { name: w.start, exact: true }).click();
  await a.page.locator(".notice").waitFor();
  await shot(a.page, "other-tab");
  await tab.getByRole("button", { name: w.cancel, exact: true }).click();
  await tab.close();

  await a.press(w.here);
  await a.press(w.cancel);
  await a.page.getByRole("button", { name: "Settings" }).click();
  await shot(a.page, "settings");
  await a.press(w.del);
  await shot(a.page, "settings-delete");
  await a.press(w.yes);
  await a.page.locator(".home").waitFor();
  await shot(a.page, "home-deleted");

  // Alone, with "my campus" picked: after 10 s we ask before widening.
  const c = await open();
  await verify(c, `alone${++people}@ju.ac.bd`);
  await c.page.getByRole("radio").nth(0).check();
  await c.press(w.find);
  await shot(c.page, "waiting-ask", 10_800);
  await c.press(w.cancel);
  await c.page.evaluate(() => localStorage.setItem("prefs", '{"scope":"all","wants":"woman"}'));
  await c.page.reload();
  await c.press(w.start);
  await shot(c.page, "waiting-ask-anyone", 10_800);
  await c.press(w.cancel);
  // Without a share menu the link is copied.
  await c.page.evaluate(() => Object.defineProperty(navigator, "share", { value: undefined, configurable: true }));
  await c.page.locator(".invite button").click();
  await c.page.locator(".invite p").filter({ hasText: /\S/ }).waitFor();
  await shot(c.page, "home-invited");

  // The online line needs 100 people, so only this one answer is faked.
  // In WebKit a service worker would hide the request from the test.
  const d = await open({ serviceWorkers: "block" });
  await d.page.route("**/api/me", (r) => r.fulfill({ json: { verified: false, online: 132 } }));
  await d.page.reload();
  await d.page.locator(".online").waitFor();
  await shot(d.page, "home-online");

  for (const u of [a, b, c, d]) await u.context.close();
}

try {
  for (const [width, height] of sizes([[360, 640], [390, 844], [1280, 800]]))
    for (const lang of ["bn", "en"]) await run(width, height, lang);
} finally {
  await browser.close();
  await server.stop();
}
console.log(`${count} screenshots`);
console.log(problems.length ? problems.join("\n") : "layout and contrast checks passed");
process.exitCode = problems.length ? 1 : 0;
