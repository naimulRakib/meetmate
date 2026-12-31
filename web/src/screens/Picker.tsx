import { useEffect, useRef, useState } from "preact/hooks";
import { askCount, askNumber, askText, categories } from "../ask";
import { emoji } from "../emoji";
import { gifCount, gifName, gifUrl, stillUrl } from "../gifs";
import type { Lang, T } from "../i18n";
import { BackIcon, CheckIcon } from "../icons";

export function Gif({ n, lang, size }: { n: number; lang: Lang; size: number }) {
  return (
    <picture>
      <source media="(prefers-reduced-motion: reduce)" srcset={stillUrl(n)} />
      <img src={gifUrl(n)} alt={`GIF: ${gifName(lang, n)}`} width={size} height={size} loading="lazy" draggable={false} />
    </picture>
  );
}

// Where the game was left, so opening the panel again goes on from there.
let left = { tab: "emoji" as "emoji" | "gif" | "game", category: -1 };

/** Rapid fire: a category, then questions, each sent with one tap. */
function Game({ t, lang, asked, onAsk }: { t: T; lang: Lang; asked: Set<number>; onAsk: (n: number) => void }) {
  const [category, setCategory] = useState(left.category);
  const top = useRef<HTMLHeadingElement>(null);
  const pick = (c: number) => { left.category = c; setCategory(c); };
  useEffect(() => { if (document.activeElement === document.body) top.current?.focus(); }, [category]);
  if (category < 0) {
    return (
      <section>
        <h2 ref={top} tabIndex={-1}>{t("rapid")}</h2>
        <p class="quiet meta">{t("rapidHint")}</p>
        <div class="game-categories">
          {categories.map((c, i) => <button type="button" class="choice" key={c.key} onClick={() => pick(i)}>{c[lang]}</button>)}
        </div>
      </section>
    );
  }
  const all = Array.from({ length: askCount(category) }, (_, i) => askNumber(category, i));
  const fresh = all.filter((n) => !asked.has(n));
  return (
    <section>
      <div class="game-head">
        <button type="button" class="btn-icon" aria-label={t("categories")} onClick={() => pick(-1)}><BackIcon /></button>
        <h2 ref={top} tabIndex={-1}>{categories[category][lang]}</h2>
        <button type="button" class="btn-text" disabled={!fresh.length} onClick={() => onAsk(fresh[Math.floor(Math.random() * fresh.length)])}>{t("anyQuestion")}</button>
      </div>
      {all.map((n) => (
        <button type="button" class="game-ask" key={n} disabled={asked.has(n)} onClick={() => onAsk(n)}>
          <span>{askText(t, lang, n)}</span>{asked.has(n) && <CheckIcon />}
        </button>
      ))}
    </section>
  );
}

/** The panel under the message box. */
export function Picker({ t, lang, asked, onEmoji, onGif, onAsk }: { t: T; lang: Lang; asked: Set<number>; onAsk: (n: number) => void; onEmoji: (e: string) => void; onGif: (n: number) => void }) {
  const [tab, setTab] = useState(left.tab);
  return (
    <div class="picker" id="picker">
      <div class="picker-tabs">
        {(["emoji", "gif", "game"] as const).map((x) => (
          <button type="button" key={x} aria-pressed={tab === x} onClick={() => { left = { tab: x, category: -1 }; setTab(x); }}>{{ emoji: "Emoji", gif: "GIF", game: "Game" }[x]}</button>
        ))}
      </div>
      <div class="picker-body" tabIndex={-1}>
        {tab === "game" ? <Game t={t} lang={lang} asked={asked} onAsk={onAsk} /> : tab === "gif" ? (
          <div class="gif-grid">
            {Array.from({ length: gifCount }, (_, i) => i + 1).map((n) => (
              <button type="button" key={n} onClick={() => onGif(n)}><Gif n={n} lang={lang} size={72} /></button>
            ))}
          </div>
        ) : emoji.map(([name, list]) => (
          <section key={name}>
            <h2>{t(name)}</h2>
            <div class="emoji-grid">
              {list.map((e) => <button type="button" key={e} onClick={() => onEmoji(e)}>{e}</button>)}
            </div>
          </section>
        ))}
      </div>
    </div>
  );
}
