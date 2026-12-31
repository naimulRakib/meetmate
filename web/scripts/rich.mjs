// Two people use everything in the chat: tick, emoji, GIF, reply, reaction, take
// back, seen, scam filter, screenshot cover, and a report about one message.
import assert from "node:assert/strict";
import { check, launch, openAdmin, shotsDir, sizes, startServer } from "./harness.mjs";

const server = await startServer(8593);
const browser = await launch();
const problems = [];
const ok = (s) => console.log(`ok - ${s}`);
let n = 0;

const words = {
  bn: { start: "Chat শুরু করো", find: "খোঁজা শুরু করো", smile: "Emoji, GIF আর game", reply: "উত্তর দাও", back: "তুলে নাও", report: "Report করো", love: "ভালোবাসা",
    badge: ["DU", "মেয়ে", "Mail আর camera check করা"], seen: "দেখেছে", gone: "Message তুলে নেওয়া হয়েছে", caution: "সাবধান:", scam: "OTP বা PIN চাওয়া যায় না", spam: "একই message বারবার", covered: "Chat ঢাকা আছে" },
  en: { start: "Start chatting", find: "Start looking", smile: "Emoji, GIFs and game", reply: "Reply", back: "Take back", report: "Report", love: "Love",
    badge: ["DU", "Female", "Mail verified, camera checked"], seen: "Seen", gone: "Message taken back", caution: "Careful:", scam: "You can’t ask for money", spam: "You can’t keep sending", covered: "The chat is covered" },
};

async function person(lang, width, height, prefs) {
  const context = await browser.newContext({ viewport: { width, height } });
  const page = await context.newPage();
  page.on("pageerror", (e) => problems.push(`page error ${e.message}`));
  page.on("console", (m) => { if (/Content Security/i.test(m.text())) problems.push(m.text()); });
  page.on("request", (r) => { if (!r.url().startsWith(server.url) && !r.url().startsWith("data:")) problems.push(`outside request ${r.url()}`); });
  await page.addInitScript(([l, p]) => { localStorage.setItem("lang", l); if (p) localStorage.setItem("prefs", JSON.stringify(p)); }, [lang, prefs]);
  await page.goto(server.url);
  const press = (name) => page.getByRole("button", { name, exact: true }).click();
  await press(words[lang].start);
  await page.locator("#email").fill(`rich${++n}@du.ac.bd`);
  await page.getByRole("checkbox").check();
  await page.locator("form button[type=submit], .actions .btn-primary").first().click();
  await page.locator("#code").fill(await server.code());
  await page.locator("#interests").waitFor();
  const see = (text) => page.getByText(text, { exact: false }).first().waitFor({ timeout: 15_000 });
  const say = async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); };
  const bubble = (text) => page.locator(".bubble", { hasText: text }).last();
  const shot = async (name) => {
    await page.waitForTimeout(350);
    await page.screenshot({ path: `${shotsDir("app")}/${width}-${lang}-rich-${name}.png` });
    problems.push(...await check(page, `${width} ${lang} ${name}`));
  };
  return { page, context, press, see, say, bubble, shot };
}

async function run(width, height, lang, full) {
  const w = words[lang];
  const a = await person(lang, width, height, { scope: "own", gender: "woman", checked: true });
  await a.page.locator("#my-tag .tag-who").waitFor();
  assert.equal(await a.page.locator(".ticked, .face").count(), 0); // the camera check is only in Settings
  await a.shot("tick");
  const b = await person(lang, width, height, { scope: "own", gender: "man" });
  await a.press(w.find);
  await b.press(w.find);
  for (const u of [a, b]) await u.page.getByRole("textbox").waitFor();
  assert.deepEqual((await b.page.locator(".who").innerText()).trim().split(/\s*\n\s*|\s(?=মেয়ে|Female)/), w.badge);
  assert.equal(await a.page.locator(".tag-campus").innerText(), "DU");
  assert.equal(await a.page.locator(".tag-who").count(), 0); // b made no camera check

  await a.say("Hello there, ki obostha?");
  await b.see("Hello there");
  await a.see(w.seen);
  await b.bubble("Hello there").click();
  await b.shot("tools");
  await b.press(w.love);
  await a.page.locator(".given", { hasText: "❤️" }).waitFor();
  await b.bubble("Hello there").click();
  await b.press(w.reply);
  await b.page.getByRole("textbox").fill("Valo! ar tumi?");
  await b.shot("replying");
  await b.page.getByRole("textbox").press("Enter");
  await a.page.locator(".bubble .quote", { hasText: "Hello there" }).waitFor();

  await b.press(w.smile);
  await b.shot("emoji");
  await b.page.locator(".emoji-grid button").nth(4).click();
  await b.page.getByRole("textbox").press("Enter");
  await a.page.locator(".is-emoji", { hasText: "😂" }).waitFor();
  await b.press("GIF");
  await b.page.locator(".gif-grid img").first().evaluate((i) => i.complete || new Promise((r) => (i.onload = r)));
  await b.shot("gif");
  await b.page.locator(".gif-grid button").nth(2).click();
  await a.page.locator(".is-gif img").waitFor();
  assert.ok(await a.page.locator(".is-gif img").evaluate(async (i) => { await i.decode(); return i.naturalWidth === 128; }));

  await a.say("ami bkash e chakri kori");
  await b.see(w.caution);
  await b.say("bkash e 500 taka pathao");
  await b.see(w.scam);
  assert.equal(await a.page.getByText("500 taka").count(), 0);
  await b.shot("scam");
  await b.page.getByRole("textbox").fill("");

  await b.say("oops eta bhul");
  await a.see("oops eta bhul");
  await b.bubble("oops").click();
  await b.press(w.back);
  await a.see(w.gone);
  assert.equal(await a.page.getByText("oops").count(), 0);
  await a.shot("chat");
  await a.page.reload();
  await a.page.locator(".given").waitFor();
  assert.equal(await a.page.locator(".bubble.gone").count(), 1);
  assert.equal(await a.page.locator(".is-gif").count(), 1);
  assert.equal(await a.page.getByText("oops").count(), 0);

  if (full) {
    ok("tick shows only for the one who did the check; seen, reaction, reply, emoji, GIF, take back, scam and caution work; a reload keeps them");
    await b.page.keyboard.down("Meta");
    await b.page.keyboard.down("Shift");
    await b.see(w.covered);
    await b.shot("covered");
    await b.page.keyboard.up("Shift");
    await b.page.keyboard.up("Meta");
    await b.page.locator(".cover").waitFor({ state: "detached", timeout: 8_000 });
    ok("screenshot keys cover the chat, and it comes back");

    for (let i = 0; i < 4; i++) await b.say("eki kotha bar bar");
    await b.see(w.spam);
    await b.page.getByRole("textbox").fill("line one");
    await b.page.getByRole("textbox").press("Shift+Enter");
    await b.page.getByRole("textbox").pressSequentially("line two");
    assert.ok((await b.page.getByRole("textbox").boundingBox()).height > 70);
    await b.page.getByRole("textbox").press("Enter");
    await a.see("line two");
    ok("repeats are stopped; the box grows and Shift+Enter makes a line");

    await a.bubble("line two").click();
    await a.press(w.report);
    await a.page.locator(".quoted", { hasText: "line two" }).waitFor();
    await a.shot("report-message");
    await a.page.getByRole("radio").nth(4).check();
    await a.page.locator("dialog .btn-primary").click();
    await a.page.locator(".chat").waitFor({ state: "detached" });
    const admin = await openAdmin(browser, server);
    await admin.locator("a[href*='report']").first().click();
    const text = await admin.locator(".transcript").innerText();
    assert.match(text, /line two\s*\[the report is about this message\]/);
    assert.match(text, /oops eta bhul \[taken back by the writer\]/);
    assert.match(text, /\[GIF 3\]/);
    assert.doesNotMatch(await admin.locator("body").innerText(), /camera|woman/i);
    ok("a report about one message reaches the admin with what was taken back, and without anyone's gender");
  }
  await a.context.close();
  await b.context.close();
}

try {
  let first = true;
  for (const [width, height] of sizes([[360, 740], [320, 568], [1280, 800]]))
    for (const lang of ["bn", "en"]) { await run(width, height, lang, first); first = false; }
  assert.ok(!/Hello there|oops|rich1@/.test(server.log()));
  assert.deepEqual([...new Set(problems)], []);
  ok("layout and contrast, no outside requests, no page errors, nothing in the log");
} finally {
  await browser.close();
  await server.stop();
}
