// A reports B, the admin bans B, B stays banned after verifying again, and
// appeals. Takes about 75 s: a new code can only be asked for once a minute.
import assert from "node:assert/strict";
import { chromium } from "playwright";
import { openAdmin, startServer } from "./harness.mjs";

const server = await startServer(8193);
const browser = await chromium.launch({ channel: "chrome" });
const errors = [];
let steps = 0;
const ok = (s) => console.log(`ok ${++steps} - ${s}`);

async function user(name) {
  const context = await browser.newContext({ viewport: { width: 360, height: 740 }, hasTouch: true });
  const page = await context.newPage();
  page.on("pageerror", (e) => errors.push(`${name}: ${e.message}`));
  await page.goto(server.url);
  const see = (text, p = page) => p.getByText(text, { exact: false }).first().waitFor({ timeout: 15_000 });
  const press = (label) => page.getByRole("button", { name: label, exact: true }).click();
  const say = async (text) => { await page.getByRole("textbox").fill(text); await page.getByRole("textbox").press("Enter"); };
  return { page, context, see, press, say };
}

async function verify(u, email) {
  await u.press("Chat শুরু করো");
  await u.page.locator("#email").fill(email);
  await u.page.getByRole("checkbox").check();
  await u.press("Code পাঠাও");
  await u.page.locator("#code").fill(await server.code());
}

try {
  const a = await user("A");
  const b = await user("B");
  const bMail = "badperson@du.ac.bd";
  await verify(a, "reporter@buet.ac.bd");
  const bCodeAt = Date.now();
  await verify(b, bMail);
  await a.press("খোঁজা শুরু করো");
  await b.press("খোঁজা শুরু করো");
  await a.page.getByRole("textbox").waitFor();
  await b.page.getByRole("textbox").waitFor();
  await b.say("তুই একটা হারামজাদা");
  await a.see("লুকানো message");
  assert.equal(await a.page.getByText("হারামজাদা").count(), 0);
  await a.page.getByRole("button", { name: /লুকানো message/ }).click();
  await a.see("হারামজাদা");
  ok("mild language arrives hidden and opens on tap");

  const admin = await openAdmin(browser, server);
  await admin.context().grantPermissions(["notifications"], { origin: server.admin });
  await admin.getByRole("button", { name: "Turn on sound and notifications" }).click();
  await a.press("Safety");
  await a.page.getByRole("button", { name: /^Report করো/ }).click();
  await a.see("শেষ ৫০টা message আমাদের team দেখবে।");
  await a.page.getByRole("radio", { name: "হুমকি বা বিপদ" }).check();
  await a.page.locator("#note").fill("বারবার গালি দিচ্ছিল");
  await a.press("Report পাঠাও");
  const reportedAt = Date.now();
  await a.see("ধন্যবাদ, জানানোর জন্য");
  await b.see("অপরজন চলে গেছে");
  ok("A reports B: A is thanked, B only sees that they left");

  await admin.getByRole("link", { name: "Report 1" }).waitFor({ timeout: 10_000 });
  const seconds = (Date.now() - reportedAt) / 1000;
  assert.equal(await admin.title(), "(1) Queue · MeetMate admin");
  assert.equal(await admin.evaluate(() => document.body.dataset.alerted), "1");
  ok(`the open admin page shows the threat ${seconds.toFixed(1)} s after it is sent, with title count and alert`);
  await admin.getByRole("link", { name: "Report 1" }).click();
  await admin.getByRole("heading", { name: /Report 1: Threat or danger/ }).waitFor();
  const line = admin.locator(".transcript li.reported");
  assert.match(await line.innerText(), /Reported\s+তুই একটা হারামজাদা/);
  ok("report page shows the server's transcript, labelled Reported");

  // B is waiting, with a second tab open on Home.
  await b.press("নতুন কাউকে খুঁজি");
  await b.see("একজনকে খুঁজছি");
  const tab = await b.context.newPage();
  await tab.goto(server.url);
  await tab.getByRole("button", { name: "Chat শুরু করো" }).waitFor();
  await admin.getByRole("button", { name: "Ban 7 days" }).click();
  await admin.getByText("Done: Ban 7 days.").waitFor();
  await b.see("তোমার chat এখন বন্ধ");
  await b.see("তোমার chat এখন বন্ধ", tab);
  await b.see("কারণ: হুমকি বা বিপদ");
  ok("ban reaches B at once: the waiting tab and the other tab both show the ban page");

  await b.context.clearCookies();
  await tab.close();
  await b.page.goto(server.url);
  await b.page.waitForTimeout(Math.max(0, 61_000 - (Date.now() - bCodeAt)));
  await verify(b, bMail);
  await b.see("তোমার chat এখন বন্ধ");
  assert.equal(await b.page.getByRole("button", { name: "Chat শুরু করো" }).count(), 0);
  ok("B verifies the same mail again and is still banned");

  const shown = await b.page.locator("main").innerText();
  assert.ok(!shown.includes("reporter") && !shown.includes("buet") && !shown.includes("বারবার"));
  await b.page.locator("#appeal").fill("আমি মজা করছিলাম, আর হবে না।");
  await b.press("Appeal পাঠাও");
  await b.see("তোমার appeal পেয়েছি।");
  assert.equal(await b.page.locator("#appeal").count(), 0);
  ok("B appeals once; the page reveals nothing about who reported");

  await admin.getByRole("link", { name: "Appeals" }).click();
  await admin.getByText("আমি মজা করছিলাম").waitFor();
  await admin.getByLabel("Reason for the audit log").fill("first time");
  await admin.getByRole("button", { name: "Accept and lift the ban" }).click();
  await admin.getByText("No appeals are waiting.").waitFor();
  await b.press("আবার দেখো");
  await b.page.getByRole("button", { name: "Chat শুরু করো" }).waitFor();
  ok("accepting the appeal lifts the ban");

  await admin.getByRole("link", { name: "Audit log" }).click();
  await admin.getByRole("cell", { name: "first time" }).waitFor();
  await admin.getByRole("cell", { name: "Ban 7 days" }).waitFor();
  assert.ok(!/হারামজাদা|badperson|reporter@|মজা/.test(server.log()), "server printed private text");
  assert.deepEqual(errors, []);
  ok("actions are in the audit log; no text or address in the server output");

  await server.stop();
  await admin.getByRole("alert").filter({ hasText: "Not connected to the server" }).waitFor({ timeout: 15_000 });
  ok("the admin page says when it has lost the server");
} finally {
  await browser.close();
  await server.stop();
}
