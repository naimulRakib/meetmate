// Starts a real server in dev mode on a throwaway database, for browser checks.
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(fileURLToPath(import.meta.url), "../../..");

export const ADMIN_PASSWORD = "browser-test-password";

export async function startServer(port) {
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
      await new Promise((done) => { child.removeAllListeners("exit"); child.on("exit", done); child.kill("SIGINT"); setTimeout(() => child.kill("SIGKILL"), 4000); });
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
