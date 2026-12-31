// Two people agree to talk again, find each other from Home, and one ends it.
import assert from "node:assert/strict";
import { check, launch, shotsDir, sizes, startServer } from "./harness.mjs";

const server = await startServer(8596);
const browser = await launch();
const problems = [];
let n = 0;
const words = {
  bn: { start: "Chat শুরু করো", find: "খোঁজা শুরু করো", ask: "আবার কথা বলব", noted: "সেও চাইলে এখানে জানাব", yes: "দুজনেই রাজি", again: "আবার কথা বলো", waits: "তোমার জন্য অপেক্ষা করছে",
    nobody: "সে এখনো আসেনি", next: "নতুন কাউকে খুঁজি", drop: "সরাও", gone: "তাকে আর পাওয়া যাবে না", settings: "Settings" },
  en: { start: "Start chatting", find: "Start looking", ask: "Talk again another day", noted: "If they want it too", yes: "You both agreed", again: "Talk again", waits: "Waiting for you",
    nobody: "They haven’t come yet", next: "Find someone new", drop: "Remove", gone: "You can’t reach them", settings: "Settings" },
};

async function person(lang, width, height, campus) {
  const w = words[lang];
  const context = await browser.newContext({ viewport: { width, height } });
  const page = await context.newPage();
  page.on("pageerror", (e) => problems.push(`page error ${e.message}`));
  // Each size has its own campus, so they run side by side without mixing.
  await page.addInitScript((l) => { localStorage.setItem("lang", l); localStorage.setItem("prefs", JSON.stringify({ scope: "own" })); }, lang);
  await page.goto(server.url);
  const press = (name) => page.getByRole("button", { name, exact: true }).click();
  await press(w.start);
  await page.locator("#email").fill(`again${++n}@${campus}`);
  await page.getByRole("checkbox").check();
  await page.locator(".actions .btn-primary").first().click();
  await page.locator("#code").fill(await server.code());
  await page.locator("#interests").waitFor();
  const see = (text, timeout = 15_000) => page.getByText(text).first().waitFor({ timeout });
  const say = async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); };
  const shot = async (name) => {
    await page.waitForTimeout(700); // cards slide in
    await page.screenshot({ path: `${shotsDir("app")}/${width}-${lang}-again-${name}.png` });
    problems.push(...await check(page, `${width} ${lang} ${name}`));
  };
  return { page, context, press, see, say, shot };
}

async function run(a, b, lang, full) {
  const w = words[lang];
  for (const u of [a, b]) await u.press(w.find);
  for (const u of [a, b]) await u.page.getByRole("textbox").waitFor();
  assert.equal(await a.page.locator(".ask-again").count(), 0); // not before they have talked
  for (const i of [1, 2, 3]) {
    await a.say(`hello ${i}`);
    await b.see(`hello ${i}`);
    await b.say(`hi ${i}`);
    await a.see(`hi ${i}`);
  }
  await a.shot("offer");
  await a.press(w.ask);
  await a.see(w.noted);
  await a.shot("asked");
  await b.page.waitForTimeout(400);
  assert.equal(await b.page.getByText(w.yes).count(), 0); // b isn't told that a asked
  await b.press(w.ask);
  for (const u of [a, b]) await u.see(w.yes);
  const line = await a.page.locator(".ask-again p").innerText();
  assert.equal(line, await b.page.locator(".ask-again p").innerText());
  const name = line.match(/“(.+)”/)[1];
  await a.shot("agreed");

  for (const u of [a, b]) await u.page.goto(server.url); // a reload keeps the chat
  for (const u of [a, b]) await u.see(name);
  await a.page.locator(".btn-next").click();
  await b.page.locator(".ended, .undo, .actions").first().waitFor({ timeout: 10_000 });
  await a.page.waitForTimeout(3500); // the undo time
  for (const u of [a, b]) { await u.page.goto(server.url); await u.see(w.again); }
  await a.shot("home");
  await a.page.locator(".again .link-row").click();
  await a.see(name);
  await a.shot("waiting");
  await b.see(w.waits, 14_000);
  await b.page.evaluate(() => scrollTo(0, 0));
  await b.shot("home-waits");
  await a.see(w.nobody, 25_000);
  await a.shot("nobody");
  // The name differs each time; the longest one must fit too.
  await a.page.locator("h1").evaluate((h, long) => { h.firstChild.data = h.textContent.replace(/“.+”/, `“${long}”`); }, lang === "bn" ? "চুপচাপ ক্যান্টিন" : "Unknown umbrella");
  await a.shot("nobody-long");
  await b.page.locator(".again .link-row").click();
  for (const u of [a, b]) await u.page.getByRole("textbox").waitFor();
  assert.equal(await a.page.locator(".bubble", { hasText: "hello" }).count(), 0); // nothing was kept
  if (full) console.log("ok - both agree, get the same made-up name, and meet again from Home");

  await b.page.locator(".btn-next").click();
  await b.page.waitForTimeout(3500);
  for (const u of [a, b]) { await u.page.goto(server.url); await u.see(w.again); }
  await b.page.getByRole("button", { name: w.settings }).click();
  await b.page.locator(".again-row").scrollIntoViewIfNeeded();
  await b.shot("settings");
  await b.page.locator(".again-row button").click();
  await b.page.locator(".again-row").waitFor({ state: "detached" });
  await a.page.locator(".again .link-row").click();
  await a.see(w.gone);
  await a.shot("gone");
  if (full) console.log("ok - one removes it and it is gone for both");
  await a.context.close();
  await b.context.close();
}

try {
  const runs = [];
  for (const [i, [width, height]] of sizes([[360, 740], [320, 568], [1280, 800]]).entries()) {
    const lang = i % 2 ? "en" : "bn", campus = ["du.ac.bd", "buet.ac.bd", "ru.ac.bd"][i % 3];
    runs.push([await person(lang, width, height, campus), await person(lang, width, height, campus), lang, i === 0]);
  }
  await Promise.all(runs.map((r) => run(...r)));
  assert.deepEqual(problems, []);
  console.log("ok - layout, contrast and page errors");
} catch (e) {
  console.error(problems);
  console.error(server.log().split("\n").slice(-5).join("\n"));
  throw e;
} finally {
  await browser.close();
  await server.stop();
}
