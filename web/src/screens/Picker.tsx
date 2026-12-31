import { useState } from "preact/hooks";
import { emoji } from "../emoji";
import { gifCount, gifName, gifUrl, stillUrl } from "../gifs";
import type { Lang, T } from "../i18n";

export function Gif({ n, lang, size }: { n: number; lang: Lang; size: number }) {
  return (
    <picture>
      <source media="(prefers-reduced-motion: reduce)" srcset={stillUrl(n)} />
      <img src={gifUrl(n)} alt={`GIF: ${gifName(lang, n)}`} width={size} height={size} loading="lazy" draggable={false} />
    </picture>
  );
}

/** The panel under the message box. */
export function Picker({ t, lang, onEmoji, onGif }: { t: T; lang: Lang; onEmoji: (e: string) => void; onGif: (n: number) => void }) {
  const [tab, setTab] = useState<"emoji" | "gif">("emoji");
  return (
    <div class="picker" id="picker">
      <div class="picker-tabs">
        {(["emoji", "gif"] as const).map((x) => (
          <button type="button" key={x} aria-pressed={tab === x} onClick={() => setTab(x)}>{x === "emoji" ? "Emoji" : "GIF"}</button>
        ))}
      </div>
      <div class="picker-body" tabIndex={-1}>
        {tab === "gif" ? (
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
