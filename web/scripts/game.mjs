// Rapid fire: questions by category, an answer, a skip, and a picture of one's own answer.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { check, launch, shotsDir, sizes, startServer } from "./harness.mjs";

const list = JSON.parse(readFileSync(new URL("../../internal/ask/questions.json", import.meta.url)));
const server = await startServer(8599);
const browser = await launch();
const problems = [];
let n = 0;
const words = {
  bn: { start: "Chat শুরু করো", find: "খোঁজা শুরু করো", smile: "Emoji, GIF আর game", any: "যেকোনো একটা", all: "সব বিষয়", answer: "উত্তর দাও", skip: "Skip", skipped: "এটা skip করলাম", make: "ছবি বানাও", save: /ছবিটা রাখো|Share করো/, close: "বন্ধ করো" },
  en: { start: "Start chatting", find: "Start looking", smile: "Emoji, GIFs and game", any: "Any one", all: "All topics", answer: "Answer", skip: "Skip", skipped: "I’ll skip this one", make: "Make a picture", save: /Save the picture|^Share$/, close: "Close" },
};

async function person(lang, width, height, campus) {
  const context = await browser.newContext({ viewport: { width, height } });
  const page = await context.newPage();
  page.on("pageerror", (e) => problems.push(`page error ${e.message}`));
  page.on("console", (m) => { if (/Content Security/i.test(m.text())) problems.push(m.text()); });
  page.on("request", (r) => { if (!/^(data|blob):/.test(r.url()) && !r.url().startsWith(server.url)) problems.push(`outside request ${r.url()}`); });
  // Each size has its own campus, so they run side by side without mixing.
  await page.addInitScript((l) => { localStorage.setItem("lang", l); localStorage.setItem("prefs", JSON.stringify({ scope: "own" })); }, lang);
  await page.goto(server.url);
  const press = (name) => page.getByRole("button", { name, exact: true }).click();
  await press(words[lang].start);
  await page.locator("#email").fill(`game${++n}@${campus}`);
  await page.getByRole("checkbox").check();
  await page.locator(".actions .btn-primary").first().click();
  await page.locator("#code").fill(await server.code());
  await page.locator("#interests").waitFor();
  const see = (text) => page.getByText(text).first().waitFor({ timeout: 15_000 });
  const say = async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); };
  const shot = async (name) => {
    await page.waitForTimeout(350);
    await page.screenshot({ path: `${shotsDir("app")}/${width}-${lang}-game-${name}.png` });
    problems.push(...await check(page, `${width} ${lang} ${name}`));
  };
  return { page, context, press, see, say, shot };
}

async function run(a, b, lang, full) {
  const w = words[lang], pos = lang === "bn" ? 0 : 1;
  for (const u of [a, b]) await u.press(w.find);
  for (const u of [a, b]) await u.page.getByRole("textbox").waitFor();

  await a.press(w.smile);
  await a.press("Game");
  assert.deepEqual(await a.page.locator(".game-categories button").allInnerTexts(), list.map((c) => c[lang]));
  await a.shot("categories");
  await a.press(list[2][lang]);
  await a.shot("questions");
  const first = list[2].ask[0][pos];
  await a.press(first);
  await b.page.locator(".is-ask", { hasText: first }).waitFor();
  await b.shot("question");
  assert.ok(await a.page.locator(".game-ask").first().isDisabled()); // not twice
  await b.press(w.answer);
  await b.say("Arranged, ammu khushi thakbe");
  await a.page.locator(".theirs .bubble", { hasText: "ammu khushi" }).locator(".quote", { hasText: first }).waitFor();
  assert.equal(await b.page.getByRole("button", { name: w.skip, exact: true }).count(), 0); // answered

  await a.press(w.all);
  await a.press(list[7][lang]);
  await a.press(w.any);
  await b.press(w.skip);
  await a.see(w.skipped);
  await b.page.getByRole("button", { name: w.skip, exact: true }).waitFor({ state: "detached" });
  await a.shot("skipped");

  // The picture holds the question and one's own answer; theirs can't be made into one.
  await a.page.locator(".theirs .bubble", { hasText: "ammu khushi" }).click();
  assert.equal(await a.page.getByRole("button", { name: w.make, exact: true }).count(), 0);
  await b.page.locator(".mine .bubble", { hasText: "ammu khushi" }).click();
  await b.press(w.make);
  const save = b.page.locator(".share-card .btn-primary");
  await b.page.waitForFunction(() => !document.querySelector(".share-card .btn-primary").disabled);
  assert.match(await save.innerText(), w.save);
  await b.shot("picture");
  assert.equal(await b.page.locator("canvas").getAttribute("aria-label"), `${first} Arranged, ammu khushi thakbe`);
  if (full) {
    // Computers may offer a share menu, which a test cannot press: use the download.
    await b.page.evaluate(() => { navigator.share = async () => { throw new Error("none"); }; });
    const [file] = await Promise.all([b.page.waitForEvent("download"), save.click()]);
    await file.saveAs(`${shotsDir("app")}/picture-${lang}.png`);
  }
  await b.page.locator(".share-card").getByRole("button", { name: w.close, exact: true }).click();
  await b.page.reload();
  await b.page.locator(".is-ask", { hasText: first }).waitFor(); // still there after a reload
  if (full) console.log("ok - category, question, answer, skip, picture; a reload keeps them");
  await a.context.close();
  await b.context.close();
}

try {
  const runs = [];
  for (const [i, [width, height]] of sizes([[360, 740], [320, 568], [1280, 800], [390, 844]]).entries()) {
    const lang = i % 2 ? "en" : "bn", campus = ["du.ac.bd", "buet.ac.bd", "ru.ac.bd", "cu.ac.bd"][i % 4];
    runs.push([await person(lang, width, height, campus), await person(lang, width, height, campus), lang, i === 0]);
  }
  await Promise.all(runs.map((r) => run(...r)));
  assert.deepEqual(problems, []);
  console.log("ok - layout, contrast, no outside requests, no page errors");
} catch (e) {
  console.error(problems);
  throw e;
} finally {
  await browser.close();
  await server.stop();
}
