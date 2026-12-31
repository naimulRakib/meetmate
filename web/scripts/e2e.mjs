// Two real browsers against the real server. Run: npm run build && npm run e2e
import assert from "node:assert/strict";
import { launch, startServer } from "./harness.mjs";

const server = await startServer(8191);
const browser = await launch();
const errors = [];
let steps = 0;
const ok = (s) => console.log(`ok ${++steps} - ${s}`);

/** A phone-sized user whose WebSocket we can cut. */
async function user(name, options = {}) {
  const context = await browser.newContext({ viewport: { width: 360, height: 740 }, hasTouch: true, ...options });
  const page = await context.newPage();
  page.on("pageerror", (e) => errors.push(`${name}: ${e.message}`));
  const net = { down: false, cut: null };
  await page.routeWebSocket(/\/ws$/, (ws) => {
    if (net.down) return ws.close();
    const real = ws.connectToServer();
    net.cut = () => { net.down = true; real.close(); ws.close(); };
  });
  await page.goto(server.url);
  const see = (text) => page.getByText(text, { exact: false }).first().waitFor({ timeout: 15_000 });
  const press = (label) => page.getByRole("button", { name: label, exact: true }).click();
  const say = async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); };
  const bubbles = (text) => page.locator(".bubble", { hasText: text }).count();
  return { page, context, net, see, press, say, bubbles };
}

async function verify(u, email) {
  await u.press("Chat শুরু করো");
  await u.see("তোমার ভার্সিটির mail");
  await u.page.locator("#email").fill(email);
  await u.page.getByRole("checkbox").check();
  await u.press("Code পাঠাও");
  await u.see("৬ সংখ্যার code লেখো");
  await u.page.locator("#code").fill(await server.code()); // as a paste does
  await u.see("কার সাথে কথা বলতে চাও?");
}

try {
  const a = await user("A");
  await a.press("Chat শুরু করো");
  assert.equal(await a.page.getByRole("checkbox").isChecked(), false);
  await a.page.locator("#email").fill("someone@gmail.com");
  await a.page.getByRole("checkbox").check();
  await a.press("Code পাঠাও");
  await a.see("এটা ভার্সিটির mail না।");
  await a.press("পেছনে যাও");
  ok("consent starts unticked; a personal mail is refused in plain Bangla");

  await verify(a, "alice@ugrad.cse.buet.ac.bd");
  const b = await user("B");
  await verify(b, "bob@du.ac.bd");
  ok("two users verify with codes from the terminal");

  const cookie = (await a.context.cookies())[0];
  assert.ok(cookie.httpOnly && cookie.sameSite === "Lax" && cookie.expires - Date.now() / 1000 > 179 * 86400);
  ok("session cookie is HttpOnly, SameSite=Lax, 180 days");

  await a.press("খোঁজা শুরু করো");
  await a.see("একজনকে খুঁজছি");
  await b.press("খোঁজা শুরু করো");
  await a.page.getByRole("textbox").waitFor();
  await b.page.getByRole("textbox").waitFor();
  const q = (u) => u.page.locator(".icebreaker-q").textContent();
  assert.equal(await q(a), await q(b));
  assert.equal((await b.page.locator(".chat-head h1").innerText()).trim(), "Student"); // two campuses, and nobody chose to show theirs
  assert.equal(await a.page.locator(".tag-who").count() + await b.page.locator(".tag-who").count(), 0);
  assert.doesNotMatch(await b.page.locator("body").innerText(), /@/);
  ok("matched; same icebreaker; the header says Student and hides the campus, no gender without a camera check, no mail");

  await a.say("হ্যালো! <img src=x onerror=alert(1)>");
  await b.see("হ্যালো! <img src=x onerror=alert(1)>");
  assert.equal(await b.page.locator(".bubble img").count(), 0);
  await a.see(/পাঠানো হয়েছে|দেখেছে/);
  await b.say("কেমন আছ?");
  await a.see("কেমন আছ?");
  ok("messages go both ways, are acked, and render as text");

  await a.page.waitForTimeout(3100); // a typing signal goes out at most every 3 s
  await a.page.getByRole("textbox").pressSequentially("ল");
  await b.see("অপরজন লিখছে…");
  await a.say("আমার number ০১৭১২৩৪৫৬৭৮");
  await a.see("Link আর phone number পাঠানো যায় না।");
  assert.equal(await a.page.getByRole("textbox").inputValue(), "আমার number ০১৭১২৩৪৫৬৭৮");
  assert.equal(await b.bubbles("number"), 0);
  await a.page.getByRole("textbox").fill("");
  await a.say("www.example.com");
  await a.see("Link আর phone number পাঠানো যায় না।");
  await a.page.getByRole("textbox").fill("");
  ok("typing shows; a Bangla-digit phone number and then a link are refused and handed back");

  b.net.cut();
  await a.see("অপরজনের সংযোগ কেটে গেছে।");
  await b.see("সংযোগ কেটে গেছে");
  await b.say("সংযোগ ছাড়া লেখা");
  await b.see("পাঠানো হচ্ছে");
  ok("dropped connection: both sides are told; the message shows at once as sending");

  b.net.down = false;
  await a.see("সংযোগ ছাড়া লেখা");
  await b.see(/পাঠানো হয়েছে|দেখেছে/);
  await b.page.locator(".banner", { hasText: /^$/ }).waitFor({ state: "attached" });
  assert.equal(await a.bubbles("সংযোগ ছাড়া লেখা"), 1);
  assert.equal(await b.bubbles("সংযোগ ছাড়া লেখা"), 1);
  assert.equal(await b.bubbles("কেমন আছ?"), 1);
  ok("reconnects by itself; the unsent message arrives exactly once; history intact");

  b.net.cut();
  await b.see("সংযোগ কেটে গেছে");
  const written = Array.from({ length: 12 }, (_, i) => `অফলাইন ${i + 1}।`);
  for (const text of written) await b.say(text);
  b.net.down = false;
  await a.see(written.at(-1));
  const arrived = (await a.page.locator(".msg.theirs .bubble").allTextContents()).filter((s) => s.startsWith("অফলাইন"));
  assert.deepEqual(arrived, written);
  ok("12 messages written offline all arrive, once and in order");

  const log = a.page.locator(".messages");
  await log.evaluate((el) => (el.scrollTop = 0));
  await a.page.waitForTimeout(1200);
  await b.say("নিচে নতুন কথা");
  await a.press("নতুন message দেখো");
  await a.page.waitForTimeout(100);
  assert.ok(await log.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight < 5));
  ok("reading older messages is not interrupted; a button leads to the new one");

  await b.page.reload();
  await b.page.getByRole("textbox").waitFor();
  await b.see("কেমন আছ?");
  ok("a reload returns to the same chat from server memory");

  const stored = await a.page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }));
  assert.ok(!stored.includes("হ্যালো") && !stored.includes("কেমন"));
  ok("no chat text in localStorage or sessionStorage");

  await a.page.getByRole("button", { name: /^Next/ }).click();
  await a.press("ফিরে যাও");
  await a.page.getByRole("textbox").waitFor();
  assert.equal(await b.page.getByText("অপরজন চলে গেছে").count(), 0);
  ok("Next can be undone and the other person sees nothing");

  await a.page.getByRole("button", { name: /^Next/ }).click();
  await a.see("একজনকে খুঁজছি");
  await b.see("অপরজন চলে গেছে");
  await b.press("নতুন কাউকে খুঁজি");
  await b.see("একজনকে খুঁজছি");
  await a.page.waitForTimeout(2500);
  assert.equal(await a.page.getByRole("textbox").count(), 0);
  ok("after Next both are searching, and are not matched with each other again");

  const [c, d] = [await user("C", { serviceWorkers: "block" }), await user("D")];
  await a.press("বাতিল করো");
  await b.press("বাতিল করো");
  await verify(c, "carol@du.ac.bd");
  await verify(d, "dave@du.ac.bd");
  for (const u of [c, d]) await u.press("খোঁজা শুরু করো");
  for (const u of [c, d]) await u.page.getByRole("textbox").waitFor();
  await Promise.all([c, d].map((u) => u.page.getByRole("button", { name: /^Next/ }).click()));
  for (const u of [c, d]) await u.see("একজনকে খুঁজছি");
  ok("both pressing Next: both are searching, neither is told the other left");

  for (const u of [c, d]) await u.press("বাতিল করো");

  // Two men, one of whom wants to talk to a woman: they meet only after he agrees.
  const e = await user("E");
  await verify(e, "erin@buet.ac.bd");
  const pick = (u, group, name) => u.page.locator(group).getByRole("button", { name, exact: true }).click();
  await pick(e, "#wants", "মেয়ে");
  await pick(e, "#gender", "ছেলে");
  const sent = [];
  e.page.on("request", (r) => sent.push(r.url() + (r.postData() ?? "")));
  await e.press("খোঁজা শুরু করো");
  await e.see("একজনকে খুঁজছি");
  await d.press("Chat শুরু করো");
  await e.see("এখন এমন কেউ নেই। যে কারো সাথে কথা বলবে?");
  assert.equal(await d.page.getByRole("textbox").count(), 0);
  await e.press("যে কাউকে খোঁজো");
  for (const u of [d, e]) await u.page.getByRole("textbox").waitFor();
  for (const u of [d, e]) assert.doesNotMatch(await u.page.locator("main").innerText(), /ছেলে|মেয়ে/);
  assert.ok(!sent.some((s) => /woman|man"/.test(s)), "gender left the socket");
  ok("a wish is kept until its owner widens it; the chat shows nobody's gender");

  await d.page.getByRole("button", { name: /^Next/ }).click();
  await e.see("অপরজন চলে গেছে");
  await d.press("বাতিল করো");
  await d.page.evaluate(() => Object.defineProperty(navigator, "share", { configurable: true, value: async (data) => { window.shared = data; } }));
  await d.press("বন্ধুকে ডাকো");
  const shared = await d.page.evaluate(() => window.shared);
  assert.equal(shared.url, server.url);
  assert.match(shared.text, /নাম নেই, ক্যাম্পাস আছে/);
  await d.page.evaluate(() => {
    Object.defineProperty(navigator, "share", { configurable: true, value: undefined });
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: undefined });
    document.execCommand = () => { window.copied = document.activeElement.value; return true; };
  });
  await d.press("বন্ধুকে ডাকো");
  await d.see("Link copy হয়েছে।");
  assert.equal(await d.page.evaluate(() => window.copied), `${shared.text}\n${server.url}`);
  ok("invite opens the share menu, or copies the link on plain http");

  await c.context.clearCookies();
  // In WebKit a service worker would hide this request from the test.
  await c.page.route("**/api/otp/request", (r) => r.fulfill({ status: 400, json: { error: "something_new" } }));
  await c.page.reload();
  await c.press("Chat শুরু করো");
  await c.page.locator("#email").fill("carol@du.ac.bd");
  await c.page.getByRole("checkbox").check();
  await c.press("Code পাঠাও");
  await c.see("আমাদের দিকে সমস্যা হয়েছে।");
  ok("an error the page does not know still gets a plain answer");

  await a.press("Chat শুরু করো");
  await a.see("একজনকে খুঁজছি");
  ok("a returning user reaches matching in one tap");

  await a.press("বাতিল করো");
  await a.press("Settings");
  await a.press("আমার data মুছে ফেলো");
  await a.press("হ্যাঁ, মুছে ফেলো");
  await a.see("তোমার data মুছে ফেলা হয়েছে।");
  assert.equal((await a.context.cookies()).length, 0);
  await a.press("Chat শুরু করো");
  await a.see("তোমার ভার্সিটির mail");
  ok("deleting my data signs out and asks for verification again");

  assert.ok(!/alice|bob|হ্যালো/.test(server.log()), "server printed an address or a message");
  ok("server output has no address and no message text");
  assert.deepEqual(errors, []);
  ok("no page errors");
} finally {
  await browser.close();
  await server.stop();
}
