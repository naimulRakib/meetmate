// People who agreed to talk again. They have no names, so each two get a made-up
// one from the number of their pair: the same for both, in either language.
import { useState } from "preact/hooks";
import type { Pair } from "./api";
import { num, type Lang, type T } from "./i18n";
import { ChevronIcon, CloseIcon } from "./icons";

const first = {
  bn: ["রাতের", "ভোরের", "বৃষ্টির", "নীল", "সবুজ", "হারানো", "চুপচাপ", "পুরোনো", "শেষ", "প্রথম", "শীতের", "দুপুরের", "ছোট", "অচেনা", "লাল", "ঝড়ের", "মেঘলা", "দূরের", "নতুন", "একলা"],
  en: ["Night", "Dawn", "Rainy", "Blue", "Green", "Lost", "Quiet", "Old", "Last", "First", "Winter", "Noon", "Little", "Unknown", "Red", "Stormy", "Cloudy", "Faraway", "New", "Lonely"],
};
const second = {
  bn: ["ট্রেন", "চা", "ছাদ", "রিকশা", "জানালা", "নদী", "সিঁড়ি", "চিঠি", "গান", "মাঠ", "বেঞ্চ", "ছাতা", "ঘুড়ি", "বারান্দা", "নৌকা", "জোনাকি", "বই", "রাস্তা", "ক্যান্টিন", "শিঙাড়া", "পাহাড়", "চাঁদ", "বাস"],
  en: ["train", "tea", "rooftop", "rickshaw", "window", "river", "stairs", "letter", "song", "field", "bench", "umbrella", "kite", "balcony", "boat", "firefly", "book", "road", "canteen", "singara", "hill", "moon", "bus"],
};
export const pairName = (lang: Lang, id: number) =>
  `${first[lang][id % first[lang].length]} ${second[lang][Math.floor(id / 20) % second[lang].length]}`;

const day = (lang: Lang, at: number) => new Date(at * 1000).toLocaleDateString(lang === "bn" ? "bn-BD" : "en-GB", { day: "numeric", month: "long" });

/** On Home: tap one to wait for them. Without a heading, for those who wait for you now. */
export function PairList({ t, lang, pairs, heading, onPick }: { t: T; lang: Lang; pairs: Pair[]; heading?: boolean; onPick: (p: Pair) => void }) {
  return (
    <section class={heading ? "again" : "again now"} aria-label={t("again")}>
      {heading && <h2>{t("again")}</h2>}
      {pairs.map((p) => (
        <button type="button" class="link-row" key={p.id} onClick={() => onPick(p)}>
          <span>
            <strong>{pairName(lang, p.id)}</strong>
            {p.waiting
              ? <span class="online"><span class="dot" />{t("againWaits")}</span>
              : <span class="quiet meta">{t("againLast", { day: day(lang, p.at) })}</span>}
          </span>
          <ChevronIcon />
        </button>
      ))}
    </section>
  );
}

/** In Settings: end one, for both sides. */
export function PairSettings({ t, lang, pairs, onDrop }: { t: T; lang: Lang; pairs: Pair[]; onDrop: (p: Pair) => void }) {
  return (
    <section class="group">
      <h2>{t("again")}</h2>
      <p class="quiet meta">{t("againHint")}</p>
      {pairs.map((p) => (
        <div class="again-row" key={p.id}>
          <span>{pairName(lang, p.id)}</span>
          <button type="button" class="btn-text danger" onClick={() => onDrop(p)} aria-label={`${t("againDrop")}: ${pairName(lang, p.id)}`}>{t("againDrop")}</button>
        </div>
      ))}
    </section>
  );
}

/** In a chat, once it has got going. The other side learns of it only if both ask. */
export function AskAgain({ t, lang, pair, asked, onAsk }: { t: T; lang: Lang; pair: number; asked: boolean; onAsk: () => Promise<boolean> }) {
  const [hidden, setHidden] = useState(0);
  const [failed, setFailed] = useState(false);
  const stage = pair ? 3 : asked ? 2 : 1;
  if (hidden === stage) return null;
  return (
    <div class="ask-again">
      <p role="status">
        {stage === 3 ? t("againYes", { name: pairName(lang, pair) }) : stage === 2 ? t("againAsked")
          : <button type="button" class="btn-text" onClick={async () => setFailed(!(await onAsk()))}>{t("againAsk")}</button>}
        {stage === 1 && <span class="quiet meta">{t(failed ? "err_server" : "againSecret")}</span>}
      </p>
      <button type="button" class="btn-icon" aria-label={t("close")} onClick={() => setHidden(stage)}><CloseIcon /></button>
    </div>
  );
}
