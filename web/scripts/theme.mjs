// Light and dark: follows the phone, can be chosen, survives a reload, never
// flashes the other one first. Run: npm run build && node scripts/theme.mjs
import assert from "node:assert/strict";
import { launch, startServer } from "./harness.mjs";

const server = await startServer(8793);
const browser = await launch();
try {
  const light = "rgb(247, 249, 248)", dark = "rgb(14, 22, 20)";
  const context = await browser.newContext({ colorScheme: "dark", serviceWorkers: "block" });
  const page = await context.newPage();
  const errors = [];
  page.on("console", (m) => { if (m.type() === "error" && !/favicon/.test(m.text())) errors.push(m.text()); });
  page.on("pageerror", (e) => errors.push(e.message));
  const now = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  const settings = async () => { await page.getByRole("button", { name: "Settings" }).click(); };

  await page.goto(server.url);
  assert.equal(await now(), dark);
  await page.emulateMedia({ colorScheme: "light" });
  await page.waitForFunction((c) => getComputedStyle(document.body).backgroundColor === c, light, { timeout: 5000 });
  console.log("ok - follows the phone, also while open");

  await settings();
  await page.getByRole("radio", { name: "অন্ধকার" }).check();
  assert.equal(await now(), dark);
  assert.equal(await page.locator('meta[name="theme-color"]').getAttribute("content"), "#0E1614");
  // Hold the app back: the page must already be dark without it.
  await page.route("**/assets/*.js", async (r) => { await new Promise((ok) => setTimeout(ok, 700)); await r.continue(); });
  await page.reload({ waitUntil: "commit" });
  await page.locator("#app").waitFor({ state: "attached" });
  await page.waitForFunction(() => document.styleSheets.length > 0);
  assert.equal(await page.locator("#app > *").count(), 0);
  assert.equal(await now(), dark);
  console.log("ok - dark can be chosen, stays after a reload, and nothing light flashes first");

  await settings();
  await page.getByRole("radio", { name: "Phone-এর মতো" }).check();
  assert.equal(await now(), light);
  assert.equal(await page.evaluate(() => localStorage.getItem("theme")), null);
  assert.deepEqual(errors, []);
  console.log("ok - back to the phone’s own setting, no errors");
} finally {
  await browser.close();
  await server.stop();
}
