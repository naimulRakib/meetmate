// Real browsers against three cells and the front door, with chat connections
// going straight to the cells. Run: npm run build && node scripts/cells.mjs
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { launch } from "./harness.mjs";

const root = resolve(fileURLToPath(import.meta.url), "../../..");
const port = 8693 + Number(process.env.PORT_OFFSET ?? 0);
const dir = mkdtempSync(join(tmpdir(), "meetmate-cells-"));
const cells = spawn("go", ["run", "./tools/cells", "-n", "3", "-direct", "-port", `${port}`, "-dir", dir], {
  cwd: root, detached: true,
  env: { ...process.env, MEETMATE_DEV: "1", TEST_LOGIN: "1", EMAIL_HMAC_KEY: "browser-test-key-".repeat(3), APP_ORIGIN: "", SMTP_HOST: "",
    ADMIN_PASSWORD_HASH: "", OPEN_HOURS: "", OPEN_TIMEZONE: "", OPERATOR_NAME: "", CONTACT_EMAIL: "", COOKIE_DOMAIN: "", PPROF_ADDR: "" },
});
let log = "";
await new Promise((ok, no) => {
  const read = (d) => { log += d; if (log.includes("Front door on")) ok(); };
  cells.stdout.on("data", read);
  cells.stderr.on("data", read);
  cells.on("exit", () => no(new Error(log)));
  setTimeout(() => no(new Error("did not start:\n" + log)), 40_000).unref();
});
const url = `http://localhost:${port}`;
const browser = await launch();
const errors = [];

async function person() {
  const context = await browser.newContext({ viewport: { width: 360, height: 740 }, serviceWorkers: "block" });
  const page = await context.newPage();
  const sockets = [];
  page.on("websocket", (ws) => sockets.push(ws.url()));
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => { if (/Content Security/i.test(m.text())) errors.push(m.text()); });
  await page.goto(url);
  await page.getByRole("button", { name: "Chat শুরু করো" }).click();
  await page.getByRole("button", { name: /Mail ছাড়া ঢোকো/ }).click();
  await page.locator("#interests").waitFor();
  const token = (await context.cookies()).find((c) => c.name === "mm_session").value;
  return { page, context, sockets, cell: parseInt(token.split(".")[0], 16) % 3 };
}

try {
  // Test logins land in random cells: take people until two share one.
  const seen = {};
  let a, b, other;
  while (!a || !other) {
    const p = await person();
    if (seen[p.cell] && !a) [a, b] = [seen[p.cell], p];
    else if (seen[p.cell]) { await p.context.close(); continue; }
    else seen[p.cell] = p;
    if (a) other = Object.values(seen).find((q) => q.cell !== a.cell);
  }
  const find = (p) => p.page.getByRole("button", { name: "খোঁজা শুরু করো" }).click();
  await find(other);
  await find(a);
  await a.page.waitForTimeout(2500);
  assert.equal(await a.page.getByRole("textbox").count(), 0);
  await find(b);
  for (const p of [a, b]) await p.page.getByRole("textbox").waitFor();
  await a.page.getByRole("textbox").fill("একই cell থেকে হ্যালো");
  await a.page.getByRole("textbox").press("Enter");
  await b.page.getByText("একই cell থেকে হ্যালো").waitFor();
  console.log("ok - two people of one cell chat; one in another cell keeps waiting");
  assert.equal(a.sockets[0], `ws://localhost:${port + 1 + a.cell}/ws`);
  assert.equal(other.sockets[0], `ws://localhost:${port + 1 + other.cell}/ws`);
  console.log("ok - chat connections go straight to the right cell");
  await b.page.reload();
  await b.page.getByText("একই cell থেকে হ্যালো").waitFor();
  console.log("ok - a reload finds the same cell and chat");
  assert.deepEqual(errors, []);
  assert.ok(!log.includes("হ্যালো"));
  console.log("ok - no page errors, no text in any log");
} finally {
  await browser.close();
  process.kill(-cells.pid, "SIGINT");
  setTimeout(() => process.kill(-cells.pid, "SIGINT"), 500); // do not wait for open chats
  await new Promise((r) => cells.on("exit", r));
  rmSync(dir, { recursive: true, force: true });
}
