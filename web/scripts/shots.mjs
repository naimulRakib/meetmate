// Screenshots of each screen and state, plus layout checks. Run: npm run build && npm run shots
import { preview } from "vite";
import { chromium } from "playwright";

const server = await preview({ preview: { port: 4173, strictPort: true }, logLevel: "warn" });
const browser = await chromium.launch({ channel: "chrome" });

const states = {
  home: "screen=home",
  "home-online": "screen=home&online=132",
  waiting: "screen=waiting&elapsed=3",
  "waiting-ask": "screen=waiting&elapsed=12",
  "waiting-matched": "screen=waiting&matched=1",
  chat: "screen=chat",
  "chat-new": "screen=chat&demo=new",
  "chat-typing": "screen=chat&demo=typing",
  "chat-ending": "screen=chat&demo=ending",
  "chat-left": "screen=chat&demo=left",
  "chat-blocked": "screen=chat&demo=blocked",
};
const sizes = [[360, 640], [390, 844], [1280, 800]];
const problems = [];

for (const [width, height] of sizes) {
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 });
  page.on("pageerror", (e) => problems.push(`${width} page error: ${e.message}`));
  for (const lang of ["bn", "en"]) {
    for (const [name, query] of Object.entries(states)) {
      await page.goto(`http://localhost:4173/?${query}&lang=${lang}`);
      await page.evaluate(() => document.fonts.ready);
      // "matched" is caught when the edges touch, before the pair opens.
      await page.waitForTimeout(name === "waiting-matched" ? 280 : 800);
      await page.screenshot({ path: `../screenshots/design/${width}-${lang}-${name}.png` });
      const found = await page.evaluate(() => {
        const out = [];
        for (const el of document.querySelectorAll("body *")) {
          const r = el.getBoundingClientRect();
          if (!r.width || el.closest(".sr-only, svg")) continue;
          if (r.right > innerWidth + 1 || r.left < -1) out.push(`overflows sideways: ${el.className || el.tagName}`);
          if (el.matches("button, input") && (r.height < 48 || r.width < 48))
            out.push(`small target: ${el.className || el.tagName} ${r.width}x${r.height}`);
          if (el.matches(".card, .bubble") && el.scrollHeight > el.clientHeight + 1)
            out.push(`clipped: ${el.className}`);
          if (el.matches("button") && r.bottom > innerHeight + 1) out.push(`below the fold: ${el.textContent || el.className}`);
        }
        return [...new Set(out)];
      });
      problems.push(...found.map((p) => `${width} ${lang} ${name}: ${p}`));
    }
  }
  await page.close();
}

await browser.close();
await new Promise((done) => server.httpServer.close(done));
console.log(problems.length ? problems.join("\n") : "layout checks passed");
