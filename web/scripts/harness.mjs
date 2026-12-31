// Starts a real server in dev mode on a throwaway database, for browser checks.
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import * as playwright from "playwright";

const root = resolve(fileURLToPath(import.meta.url), "../../..");

// BROWSER=firefox or webkit runs the same checks elsewhere, and SIZES=320x568,768x1024
// at other sizes. Other browsers write to their own folder.
const engine = process.env.BROWSER ?? "chrome";
// THEME=dark runs them on a phone set to dark.
const dark = process.env.THEME === "dark";
export async function launch() {
  const browser = await (engine === "chrome" ? playwright.chromium.launch({ channel: "chrome" }) : playwright[engine].launch());
  const open = browser.newContext.bind(browser);
  browser.newContext = (options) => open({ colorScheme: dark ? "dark" : "light", ...options });
  return browser;
}
export const sizes = (list) => process.env.SIZES?.split(",").map((s) => s.split("x").map(Number)) ?? list;
export const shotsDir = (name) => `../screenshots/${engine === "chrome" ? "" : engine + "-"}${dark ? "dark-" : ""}${name}`;

export const ADMIN_PASSWORD = "browser-test-password";

// PORT_OFFSET lets several checks run side by side.
export async function startServer(port, extra = {}) {
  port += Number(process.env.PORT_OFFSET ?? 0);
  const dir = mkdtempSync(join(tmpdir(), "meetmate-"));
  const bin = join(dir, process.platform === "win32" ? "server.exe" : "server");
  execFileSync("go", ["build", "-o", bin, "./cmd/meetmate"], { cwd: root, stdio: "inherit" });
  // Through the real setup command, so it is tested too.
  const hash = execFileSync("go", ["run", "./tools/admin-password", "-print"], { cwd: root, input: ADMIN_PASSWORD + "\n" })
    .toString().trim().split("=").slice(1).join("=");
  const child = spawn(bin, [], {
    cwd: root,
    env: {
      ...process.env, MEETMATE_DEV: "1", EMAIL_HMAC_KEY: "browser-test-key-".repeat(3),
      LISTEN_ADDR: `127.0.0.1:${port}`, DB_PATH: join(dir, "test.db"), APP_ORIGIN: "", SMTP_HOST: "", ADMIN_ADDR: `127.0.0.1:${port + 100}`, ADMIN_PASSWORD_HASH: hash,
      FILTER_DIR: join(root, "config", "filter"),
      // Set even when empty, so the owner's own .env cannot change a test.
      TEST_LOGIN: "", OPEN_HOURS: "", OPEN_TIMEZONE: "", OPERATOR_NAME: "", CONTACT_EMAIL: "", ...extra,
    },
  });
  const codes = [];
  let log = "";
  let ready;
  const started = new Promise((ok, no) => { ready = ok; child.on("exit", () => no(new Error("server exited:\n" + log))); });
  const read = (chunk) => {
    const text = chunk.toString();
    log += text;
    for (const m of text.matchAll(/DEV code for a \S+ mail: (\d{6})/g)) codes.push(m[1]);
    if (log.includes("DEV MODE")) ready();
  };
  child.stdout.on("data", read);
  child.stderr.on("data", read);
  await started;
  return {
    url: `http://localhost:${port}`,
    admin: `http://127.0.0.1:${port + 100}`,
    log: () => log,
    /** The oldest unread code printed in the "terminal". */
    async code() {
      for (let i = 0; i < 100 && !codes.length; i++) await new Promise((r) => setTimeout(r, 50));
      if (!codes.length) throw new Error("no code printed");
      return codes.shift();
    },
    async stop() {
      if (child.exitCode === null && child.signalCode === null) {
        await new Promise((done) => {
          child.removeAllListeners("exit");
          child.on("exit", done);
          child.kill("SIGINT");
          setTimeout(() => child.kill("SIGKILL"), 4000).unref();
        });
      }
      rmSync(dir, { recursive: true, force: true });
    },
  };
}

/** Signs in to the admin pages in their own browser context. */
export async function openAdmin(browser, server, options = {}) {
  const page = await (await browser.newContext({ viewport: { width: 1280, height: 800 }, ...options })).newPage();
  await page.goto(server.admin);
  await page.locator("#password").fill(ADMIN_PASSWORD);
  await page.keyboard.press("Enter");
  await page.getByRole("heading", { name: /Open reports/ }).waitFor();
  return page;
}

/** Layout and contrast problems on the page as it stands. */
export async function check(page, label) {
  const found = await page.evaluate(() => {
    const out = [];
    // Mixed colours come back as "color(srgb 0.2 0.5 0.4)", counted from 0 to 1.
    const rgb = (c) => c.match(/[\d.]+/g).map(Number).map((v, i) => c.startsWith("color(") && i < 3 ? v * 255 : v);
    const lum = ([r, g, b]) => [r, g, b].map((v) => (v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
      .reduce((s, v, i) => s + v * [0.2126, 0.7152, 0.0722][i], 0);
    const behind = (el) => {
      for (; el; el = el.parentElement) {
        const c = rgb(getComputedStyle(el).backgroundColor);
        if ((c[3] ?? 1) > 0.5) return c;
      }
      return [255, 255, 255];
    };
    const modal = document.querySelector("dialog[open]");
    for (const el of document.querySelectorAll("body *")) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || el.closest(".sr-only, svg, .skip:not(:focus)") || (modal && !modal.contains(el))) continue;
      const name = el.className || el.tagName;
      if (r.right > innerWidth + 1 || r.left < -1) out.push(`overflows sideways: ${name}`);
      if (el.matches("button, input:not([type=radio]):not([type=checkbox]), label.row, label.check") && (r.height < 48 || r.width < 48))
        out.push(`small target: ${name} ${Math.round(r.width)}x${Math.round(r.height)}`);
      if (el.matches(".card, .bubble") && el.scrollHeight > el.clientHeight + 1) out.push(`clipped: ${name}`);
      if (el.matches("button") && el.scrollWidth > el.clientWidth + 1) out.push(`text spills out: ${el.textContent}`);
      if (el.matches(".actions button, .dock button") && !el.closest(".picker-body") && // the panel scrolls
         r.bottom > innerHeight + 1) out.push(`below the fold: ${el.textContent}`);
      const text = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
      const picture = /^[\p{Extended_Pictographic}\p{Regional_Indicator}\ufe0f\u200d\s]+$/u.test(el.textContent); // emoji have their own colours
      if (text && !picture && !el.closest(":disabled")) {
        const style = getComputedStyle(el);
        const [hi, lo] = [lum(rgb(style.color)), lum(behind(el))].sort((a, b) => b - a);
        const large = parseFloat(style.fontSize) >= 24;
        const ratio = (hi + 0.05) / (lo + 0.05);
        if (ratio < (large ? 3 : 4.5)) out.push(`contrast ${ratio.toFixed(2)}: ${el.textContent.trim().slice(0, 30)}`);
      }
    }
    return [...new Set(out)];
  });
  return found.map((p) => `${label}: ${p}`);
}
