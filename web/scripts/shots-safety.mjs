// Screenshots of the safety screens at 360 and 390 px in both languages, and of
// the admin pages at 1280 px. Takes several minutes.
import { chromium } from "playwright";
import { ADMIN_PASSWORD, check, openAdmin, startServer } from "./harness.mjs";

const server = await startServer(8194, { OPERATOR_NAME: "Example Operator", CONTACT_EMAIL: "help@meetmate.example" });
const browser = await chromium.launch({ channel: "chrome" });
const problems = [];
let count = 0;
let people = 0;

const words = {
  bn: { start: "Chat শুরু করো", send: "Code পাঠাও", find: "খোঁজা শুরু করো", again: "নতুন কাউকে খুঁজি", safety: "Safety", block: /^Block করো/, report: /^Report করো/,
    sendReport: "Report পাঠাও", reportThis: "এই chat report করো", close: "বন্ধ করো", info: "নিয়ম ও নিরাপত্তা", safetyHelp: "নিরাপত্তা সাহায্য", rules: "Community নিয়ম",
    privacy: "Privacy নীতি", terms: "ব্যবহারের শর্ত", back: "পেছনে যাও", appeal: "Appeal পাঠাও", understood: "বুঝেছি", home: "Home-এ ফিরে যাও", cancel: "বাতিল করো" },
  en: { start: "Start chatting", send: "Send code", find: "Start looking", again: "Find someone new", safety: "Safety", block: /^Block/, report: /^Report/,
    sendReport: "Send report", reportThis: "Report this chat", close: "Close", info: "Rules and safety", safetyHelp: "Safety help", rules: "Community rules",
    privacy: "Privacy policy", terms: "Terms of use", back: "Go back", appeal: "Send appeal", understood: "I understand", home: "Back to Home", cancel: "Cancel" },
};

const shot = async (page, name, wait = 350) => {
  await page.waitForTimeout(wait);
  await page.screenshot({ path: `../screenshots/safety/${name}.png` });
  problems.push(...await check(page, name));
  count++;
};

async function person(width, height, lang) {
  const w = words[lang];
  const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 2 });
  await context.addInitScript((l) => location.protocol.startsWith("http") && localStorage.setItem("lang", l), lang);
  const page = await context.newPage();
  page.on("pageerror", (e) => problems.push(`${width} ${lang}: page error ${e.message}`));
  await page.goto(server.url);
  await page.evaluate(() => document.fonts.ready);
  const press = (name) => page.getByRole("button", { name, exact: typeof name === "string" }).click();
  const say = async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); };
  await press(w.start);
  await page.locator("#email").fill(`s${++people}@du.ac.bd`);
  await page.getByRole("checkbox").check();
  await press(w.send);
  await page.locator("#code").fill(await server.code());
  await page.locator(".choices").waitFor();
  return { context, page, press, say, ready: false };
}

/** Put two people in a chat together. */
async function pair(a, b, lang) {
  const w = words[lang];
  for (const u of [a, b]) {
    const find = u.page.getByRole("button", { name: w.find, exact: true });
    const again = u.page.getByRole("button", { name: w.again, exact: true });
    // Coming from Home, a returning user is already waiting.
    const waiting = u.page.getByRole("button", { name: w.cancel, exact: true });
    await find.or(again).or(waiting).first().waitFor();
    if (!(await waiting.count())) await find.or(again).first().click();
  }
  await a.page.getByRole("textbox").waitFor({ timeout: 20_000 });
  await b.page.getByRole("textbox").waitFor({ timeout: 20_000 });
}

async function report(u, lang, reason, note) {
  const w = words[lang];
  await u.press(w.safety);
  await u.press(w.report);
  await u.page.locator(".sheet input[type=radio]").nth(reason).check();
  await u.page.locator("#note").fill(note);
  await u.press(w.sendReport);
}

async function adminAct(admin, note, button, picture = false) {
  await admin.goto(server.admin);
  const links = await admin.locator("a[data-row]").evaluateAll((a) => a.map((x) => x.href));
  for (const href of links) {
    await admin.goto(href);
    if (await admin.getByText(note, { exact: true }).count()) {
      if (picture) await shot(admin, "admin-report-transcript");
      await admin.getByRole("button", { name: button, exact: true }).click();
      await admin.getByText(`Done: ${button}.`).waitFor();
      return;
    }
  }
  throw new Error(`no report with the note ${note}`);
}

async function run(width, height, lang, admin) {
  const w = words[lang];
  const tag = `${width}-${lang}`;
  const user = () => person(width, height, lang);
  const people = [];
  const make = async () => { const u = await user(); people.push(u); return u; };

  // Report for harassment, then a warning-free ban with an appeal.
  const a = await make(), b = await make();
  await pair(a, b, lang);
  await b.say(lang === "bn" ? "তুই একটা হারামজাদা" : "you are a bastard");
  await a.page.locator(".veiled").waitFor();
  await shot(a.page, `${tag}-chat-hidden`);
  await a.say(lang === "bn" ? "এভাবে কথা বলো না" : "Please do not talk like that");
  await b.page.getByText(lang === "bn" ? "এভাবে কথা বলো না" : "Please do not talk like that").waitFor();
  await a.press(w.safety);
  await shot(a.page, `${tag}-safety-sheet`);
  await a.press(w.report);
  await shot(a.page, `${tag}-report-form`);
  await a.page.locator(".sheet .btn-primary").scrollIntoViewIfNeeded();
  await a.page.locator(".sheet .btn-primary").click(); // no reason picked
  await a.page.locator(".sheet .error").scrollIntoViewIfNeeded();
  await shot(a.page, `${tag}-report-pick`);
  await a.page.locator(".sheet input[type=radio]").nth(0).check();
  await a.page.locator("#note").fill(`harassment ${tag}`);
  await a.press(w.sendReport);
  await a.page.getByRole("button", { name: w.again, exact: true }).waitFor();
  await shot(a.page, `${tag}-thanks`);
  await b.page.locator(".ended").waitFor();
  await shot(b.page, `${tag}-ended-with-report`);
  await b.press(w.reportThis);
  await shot(b.page, `${tag}-report-after`);
  await b.press(w.close);
  await adminAct(admin, `harassment ${tag}`, "Ban 7 days", lang === "bn" && width === 360);
  await b.page.locator("#appeal").waitFor();
  await shot(b.page, `${tag}-banned`);
  await b.page.locator("#appeal").fill(lang === "bn" ? "আমি মজা করছিলাম, আর হবে না।" : "I was joking. It will not happen again.");
  await b.page.locator(".actions .btn-primary").scrollIntoViewIfNeeded();
  await shot(b.page, `${tag}-appeal-filled`);
  await b.press(w.appeal);
  await b.page.locator("#appeal").waitFor({ state: "detached" });
  await shot(b.page, `${tag}-appeal-sent`);

  // A threat: the 999 button. Then a warning for the other side.
  const c = await make(), d = await make();
  await pair(c, d, lang);
  await report(c, lang, 1, `threat ${tag}`);
  await c.page.locator('a[href="tel:999"]').waitFor();
  await shot(c.page, `${tag}-thanks-threat`);
  await adminAct(admin, `threat ${tag}`, "Warn");
  await d.page.reload();
  await d.page.getByRole("button", { name: w.understood, exact: true }).waitFor();
  await shot(d.page, `${tag}-warning`);

  // Block.
  const e = await make(), f = await make();
  await pair(e, f, lang);
  await e.press(w.safety);
  await e.press(w.block);
  await e.page.getByRole("button", { name: w.again, exact: true }).waitFor();
  await shot(e.page, `${tag}-blocked`);

  // A severe message, then saying you are under 18, twice.
  const g = await make(), h = await make(), i = await make();
  await pair(g, h, lang);
  await g.say("send nudes");
  await g.page.locator(".dock .error").waitFor();
  await shot(g.page, `${tag}-chat-severe`);
  await g.say("amar boyos 16");
  await g.page.getByRole("button", { name: w.home, exact: true }).waitFor();
  await shot(g.page, `${tag}-underage`);
  await g.press(w.home);
  await g.press(w.start);
  await pair(g, i, lang);
  await g.say("amar boyos 16");
  await g.page.locator(".banned, .topbar .wordmark").first().waitFor();
  await g.page.locator("main.scrolls h1").waitFor();
  await shot(g.page, `${tag}-banned-hold`);

  // Three reporters: the automatic suspension.
  const target = await make();
  for (let n = 1; n <= 3; n++) {
    const r = await make();
    if (n > 1) await target.page.goto(server.url);
    if (n > 1) await target.press(w.start);
    await pair(r, target, lang);
    await report(r, lang, 4, `spam ${n} ${tag}`);
    await r.page.getByRole("button", { name: w.again, exact: true }).waitFor();
  }
  await target.page.locator("#appeal").waitFor();
  await shot(target.page, `${tag}-banned-auto`);

  // The safety and legal pages, from Home.
  const j = await make();
  await j.page.goto(server.url);
  await j.press(w.info);
  await shot(j.page, `${tag}-info-menu`);
  for (const [name, label] of [["safety-help", w.safetyHelp], ["rules", w.rules], ["privacy", w.privacy], ["terms", w.terms]]) {
    await j.press(label);
    await shot(j.page, `${tag}-${name}`);
    await j.page.locator(".page-body").evaluate((el) => (el.scrollTop = el.scrollHeight));
    await shot(j.page, `${tag}-${name}-end`);
    await j.press(w.back);
  }

  for (const u of people) await u.context.close();
}

async function adminShots(admin) {
  const page = async (name, path) => {
    await admin.goto(server.admin + path);
    await shot(admin, `admin-${name}`);
  };
  const stranger = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
  await stranger.goto(server.admin);
  await shot(stranger, "admin-login");
  await stranger.locator("#password").fill(`not ${ADMIN_PASSWORD}`);
  await stranger.keyboard.press("Enter");
  await stranger.locator(".error").waitFor();
  await shot(stranger, "admin-login-wrong");
  await page("queue", "/");
  await admin.keyboard.press("j");
  await shot(admin, "admin-queue-keyboard");
  await admin.keyboard.press("Enter");
  await admin.locator(".transcript, h2").first().waitFor();
  await admin.screenshot({ path: "../screenshots/safety/admin-report-full.png", fullPage: true });
  await shot(admin, "admin-report");
  await page("appeals", "/appeals");
  await page("campuses", "/campuses");
  await page("stats", "/stats");
  await page("audit", "/audit");
}

try {
  const admin = await openAdmin(browser, server);
  for (const [width, height] of [[360, 640], [390, 844]])
    for (const lang of ["bn", "en"]) {
      await run(width, height, lang, admin);
      console.log(`done ${width} ${lang}`);
    }
  await adminShots(admin);
} finally {
  await browser.close();
  await server.stop();
}
console.log(`${count} screenshots`);
console.log(problems.length ? problems.join("\n") : "layout and contrast checks passed");
process.exitCode = problems.length ? 1 : 0;
