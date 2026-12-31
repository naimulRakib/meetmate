// A picture to share outside: someone's own line, and the game's question if it
// answers one. Never the other person's words, a campus or a tag. Drawn here in the
// browser and sent nowhere until its owner shares it.
import { useEffect, useRef, useState } from "preact/hooks";
import type { T } from "./i18n";

const W = 1080, H = 1350, FONT = '"Anek Bangla", sans-serif';
export const CARD_MAX = 220; // longer lines don't fit

function wrap(c: CanvasRenderingContext2D, text: string, width: number) {
  const lines: string[] = [];
  for (const part of text.split("\n")) {
    let line = "";
    for (let word of part.split(/\s+/)) {
      if (line && c.measureText(`${line} ${word}`).width > width) { lines.push(line); line = ""; }
      while (c.measureText(word).width > width) { // one endless word
        const cut = "Segmenter" in Intl ? [...new Intl.Segmenter("bn").segment(word)].map((s) => s.segment) : [...word];
        let n = cut.length;
        while (n > 1 && c.measureText(cut.slice(0, n).join("")).width > width) n--;
        lines.push(cut.slice(0, n).join(""));
        word = cut.slice(n).join("");
      }
      line = line ? `${line} ${word}` : word;
    }
    lines.push(line);
  }
  return lines;
}

async function draw(canvas: HTMLCanvasElement, t: T, question: string, line: string) {
  await Promise.all(["400", "700"].map((w) => document.fonts.load(`${w} 40px ${FONT}`, `কA${question}${line}`)));
  const c = canvas.getContext("2d")!;
  // Always the light card, whatever the page looks like: it is a printed thing.
  c.fillStyle = "#0E7C5A";
  c.fillRect(0, 0, W, H);
  c.fillStyle = "#FFFFFF";
  c.beginPath();
  c.roundRect(80, 80, W - 160, H - 270, 48);
  c.fill();
  c.fillStyle = "#DFE6E3";
  c.beginPath();
  c.roundRect(W / 2 - 80, 124, 160, 28, 14);
  c.fill();
  c.textBaseline = "alphabetic";
  c.fillStyle = "#0E7C5A";
  c.font = `700 56px ${FONT}`;
  c.fillText("MeetMate", 150, 250);

  // The largest size at which everything fits above the blank name line.
  const width = W - 300, room = 640;
  let size = 84, small = 44, q: string[] = [], a: string[] = [];
  for (; size > 34; size -= 4) {
    small = question ? Math.min(46, size * 0.8) : 0;
    c.font = `400 ${small}px ${FONT}`;
    q = question ? wrap(c, question, width) : [];
    c.font = `700 ${size}px ${FONT}`;
    a = wrap(c, line, width);
    if (q.length * small * 1.45 + a.length * size * 1.4 + 30 <= room) break;
  }
  let y = 310;
  c.fillStyle = "#55645F";
  c.font = `400 ${small}px ${FONT}`;
  for (const l of q) c.fillText(l, 150, (y += small * 1.45));
  if (q.length) y += 30;
  c.fillStyle = "#14231F";
  c.font = `700 ${size}px ${FONT}`;
  for (const l of a) c.fillText(l, 150, (y += size * 1.4));

  c.fillStyle = "#55645F";
  c.font = `400 36px ${FONT}`;
  c.fillText(t("cardName"), 150, 1050);
  c.fillStyle = "#14231F";
  c.fillRect(150, 1092, W - 300, 3);
  c.fillStyle = "#FFFFFF";
  c.font = `700 46px ${FONT}`;
  c.fillText(t("motto"), 80, 1262);
  c.font = `400 34px ${FONT}`;
  c.textAlign = "right";
  c.fillText(location.host, W - 80, 1262);
}

export function ShareCard({ t, question, line, onClose }: { t: T; question: string; line: string; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [saved, setSaved] = useState(false);
  const share = !!file && !!navigator.canShare?.({ files: [file] });

  useEffect(() => {
    dialog.current?.showModal();
    draw(canvas.current!, t, question, line).then(() =>
      canvas.current?.toBlob((b) => b && setFile(new File([b], "meetmate.png", { type: "image/png" })), "image/png"));
  }, []);

  async function go() {
    if (!file) return;
    if (share) {
      try {
        return await navigator.share({ files: [file] });
      } catch (e) {
        if ((e as Error).name === "AbortError") return; // closed the menu
      }
    }
    const a = document.createElement("a");
    a.href = URL.createObjectURL(file);
    a.download = file.name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
    setSaved(true);
  }

  return (
    <dialog ref={dialog} class="sheet share-card" aria-labelledby="card-title" onClose={onClose}>
      <h2 id="card-title" tabIndex={-1} autofocus>{t("cardTitle")}</h2>
      <canvas ref={canvas} width={W} height={H} role="img" aria-label={[question, line].filter(Boolean).join(" ")} />
      <p class="quiet meta">{t("cardHint")}</p>
      <p role="status">{saved && t("cardSaved")}</p>
      <button type="button" class="btn-primary" disabled={!file} onClick={go}>{t(share ? "cardShare" : "cardSave")}</button>
      <button type="button" class="btn-secondary" onClick={() => dialog.current?.close()}>{t("close")}</button>
    </dialog>
  );
}
