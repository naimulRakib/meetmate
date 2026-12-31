// The optional camera check, with a drawn face instead of a camera, so no real
// person is needed. Shows that a still face never passes, that nothing leaves
// the browser or is stored, and that the camera always turns off.
import assert from "node:assert/strict";
import { drawnCamera } from "./drawn-camera.mjs";
import { check, launch, shotsDir, sizes, startServer } from "./harness.mjs";

const server = await startServer(8393);
const browser = await launch();
let steps = 0;
const ok = (s) => console.log(`ok ${++steps} - ${s}`);


async function open(mode, label = "ছেলে") {
  const context = await browser.newContext({ viewport: { width: 360, height: 740 }, serviceWorkers: "block" });
  const page = await context.newPage();
  const requests = [];
  const errors = [];
  page.on("request", (r) => requests.push(r));
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => { if (/Content Security/i.test(m.text())) errors.push(m.text()); });
  await page.addInitScript(drawnCamera, { mode });
  await page.goto(server.url);
  await page.getByRole("button", { name: "Settings" }).click();
  assert.equal(await page.getByRole("button", { name: /Camera দিয়ে/ }).count(), 0, "not offered before a choice");
  await page.locator("#gender").getByRole("button", { name: label, exact: true }).click();
  assert.ok(!requests.some((r) => /face|check-/.test(r.url())), "nothing is loaded before a tap");
  await page.getByRole("button", { name: /Camera দিয়ে/ }).click();
  requests.length = 0;
  await page.getByRole("button", { name: "Camera চালু করো" }).click();
  return { page, context, requests, errors, say: page.locator(".face-say") };
}
const off = (page) => page.evaluate(() => window.tracks.length > 0 && window.tracks.every((t) => t.readyState === "ended"));
const stored = (page) => page.evaluate(async () => {
  const dbs = indexedDB.databases ? (await indexedDB.databases()).length : 0;
  return { local: { ...localStorage }, session: sessionStorage.length, dbs, cookie: document.cookie };
});

try {
  const results = await Promise.all(["ছেলে", "মেয়ে"].map(async (label) => {
    const u = await open("blinks", label);
    await u.say.filter({ hasText: "দুবার চোখ" }).waitFor({ timeout: 45_000 });
    await u.say.filter({ hasText: /মিলেছে|নিশ্চিত হতে পারেনি/ }).waitFor({ timeout: 45_000 });
    assert.ok(await off(u.page), "camera off");
    for (const r of u.requests) {
      assert.equal(new URL(r.url()).origin, new URL(server.url).origin);
      assert.equal(r.method(), "GET");
      assert.match(new URL(r.url()).pathname, /^\/(assets|face)\//);
    }
    assert.ok(u.requests.length > 0);
    const s = await stored(u.page);
    assert.deepEqual(Object.keys(s.local).sort().filter((k) => k !== "lang"), ["prefs"]);
    assert.deepEqual(Object.keys(JSON.parse(s.local.prefs)).sort(), ["checked", "gender", "interests", "scope", "show", "wants"]);
    assert.deepEqual([s.session, s.dbs, s.cookie], [0, 0, ""]);
    assert.deepEqual(u.errors, []);
    const text = await u.say.textContent();
    // Only a match gives the tick, and it can be taken off again.
    await u.page.keyboard.press("Escape");
    const tick = u.page.locator(".ticked");
    const kept = () => u.page.evaluate(() => JSON.parse(localStorage.prefs).checked);
    if (text.includes("মিলেছে")) {
      await tick.waitFor();
      assert.equal(await kept(), true);
      await u.page.getByRole("button", { name: "টিক সরাও" }).click();
    }
    await tick.waitFor({ state: "detached" });
    assert.equal(await kept(), false);
    await u.context.close();
    return text;
  }));
  ok("a blinking face gets a guess");
  assert.match(results[0], /নিশ্চিত হতে পারেনি/);
  assert.match(results[1], /মিলেছে: মেয়ে/);
  ok("the drawn face matches one choice and not the other");
  ok("only our own files are fetched, nothing is sent, nothing is stored, the camera is off");

  await Promise.all(["still", "two", "nobody"].map(async (mode) => {
    const u = await open(mode);
    await u.say.filter({ hasText: "সময় শেষ" }).waitFor({ timeout: 60_000 });
    assert.ok(await off(u.page));
    await u.context.close();
  }));
  ok("a still picture, two faces or nobody never pass");

  const c = await open("still");
  await c.say.filter({ hasText: /মুখটা|দুবার/ }).waitFor({ timeout: 30_000 });
  await c.page.keyboard.press("Escape");
  await c.page.waitForFunction(() => window.tracks.every((t) => t.readyState === "ended"));
  ok("closing the sheet turns the camera off");

  const d = await open("denied");
  await d.say.filter({ hasText: "অনুমতি পাওয়া যায়নি" }).waitFor();
  const h = await open("http");
  await h.say.filter({ hasText: "camera দেয় না" }).waitFor();
  ok("no permission and plain http are explained");

  const problems = [];
  for (const [width, height] of sizes([[320, 568], [360, 640], [1280, 800]])) {
    await Promise.all(["bn", "en"].map(async (lang) => {
      const context = await browser.newContext({ viewport: { width, height }, serviceWorkers: "block" });
      const page = await context.newPage();
      await page.addInitScript((l) => localStorage.setItem("lang", l), lang);
      await page.addInitScript(drawnCamera, { mode: "blinks" });
      const shot = async (name) => {
        await page.waitForTimeout(350);
        await page.screenshot({ path: `${shotsDir("app")}/${width}-${lang}-face-${name}.png` });
        problems.push(...await check(page, `${width} ${lang} face-${name}`));
      };
      await page.goto(server.url);
      await page.getByRole("button", { name: "Settings" }).click();
      await page.locator("#gender .choice").first().click();
      await page.locator("#gender > .btn-text").scrollIntoViewIfNeeded();
      await shot("button");
      await page.locator("#gender > .btn-text").click();
      await shot("intro");
      await page.locator("dialog.face .btn-primary").click();
      await page.locator(".face-view:not([hidden])").waitFor();
      await shot("camera");
      await page.locator("dialog.face .btn-primary").waitFor({ timeout: 45_000 });
      await shot("result");
      await context.close();
    }));
  }
  assert.deepEqual(problems, []);
  ok("layout and contrast at every size, Bangla and English");
} finally {
  await browser.close();
  await server.stop();
}
