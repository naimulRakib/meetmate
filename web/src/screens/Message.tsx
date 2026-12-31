import { askCategory, askText, SKIP } from "../ask";
import { isBigEmoji, reactions, type Reaction } from "../emoji";
import { gifName } from "../gifs";
import type { Lang, T } from "../i18n";
import { CheckIcon, ClockIcon, SeenIcon } from "../icons";
import type { Message } from "../session";
import { CARD_MAX } from "../sharecard";
import { Gif } from "./Picker";

/** One line that stands for a message, in a reply. */
export function summary(t: T, lang: Lang, m: Message | undefined) {
  if (!m) return t("quoteOld");
  if (m.gone) return t("gone");
  if (m.hidden) return t("quoteHidden");
  if (m.ask) return askText(t, lang, m.ask);
  return m.gif ? `GIF: ${gifName(lang, m.gif)}` : m.text;
}

export function Bubble({ t, lang, m, quoted, open, shown, state, canAct, answerable, onSkip, onCard, onOpen, onShow, onReact, onReply, onUnsend, onReport }: {
  t: T; lang: Lang; m: Message; quoted?: Message; open: boolean; shown: boolean; state: "" | "sending" | "sent" | "seen"; canAct: boolean;
  answerable: boolean; onSkip: () => void; onCard: () => void;
  onOpen: () => void; onShow: () => void; onReact: (r: Reaction) => void; onReply: () => void; onUnsend: () => void; onReport: () => void;
}) {
  const veiled = m.hidden && !shown;
  const act = canAct && !m.gone && m.state !== "sending";
  const given = [m.my, m.their].filter(Boolean) as Reaction[];
  return (
    <div class={`msg ${m.mine ? "mine" : "theirs"}`}>
      <span class="sr-only">{m.mine ? t("you") : t("them")}: </span>
      {m.gone ? <p class="bubble gone">{t("gone")}</p>
        : veiled ? <button class="bubble veiled" onClick={onShow}>{t("hidden")}</button>
        : (
          <button type="button" class={`bubble ${m.gif ? "is-gif" : m.ask && m.ask !== SKIP ? "is-ask" : isBigEmoji(m.text) && !m.re ? "is-emoji" : ""}`} dir="auto"
            disabled={!act} aria-expanded={open} onClick={onOpen}>
            {m.re && <span class="quote">{summary(t, lang, quoted)}</span>}
            {m.gif ? <Gif n={m.gif} lang={lang} size={112} /> : m.ask ? <>
              {m.ask !== SKIP && <span class="ask-from meta">{t("rapid")}: {askCategory(lang, m.ask)}</span>}
              {askText(t, lang, m.ask)}
            </> : m.text}
          </button>
        )}
      {answerable && canAct && !open && (
        <div class="tools">
          <button type="button" class="btn-text" onClick={onReply}>{t("answer")}</button>
          <button type="button" class="btn-text quiet" onClick={onSkip}>{t("skip")}</button>
        </div>
      )}
      {given.length > 0 && (
        <span class="given" aria-label={t("reactions")}>{[...new Set(given)].map((r) => reactions[r])}{given[0] === given[1] && " 2"}</span>
      )}
      {m.warn && !m.gone && !veiled && <p class="warn meta">{t("caution")}</p>}
      {open && act && (
        <div class="tools" role="group" aria-label={t("messageTools")}>
          <div class="tools-react">
            {(Object.keys(reactions) as Reaction[]).map((r) => (
              <button type="button" key={r} aria-label={t(`react_${r}`)} aria-pressed={m.my === r} onClick={() => onReact(r)}>{reactions[r]}</button>
            ))}
          </div>
          <button type="button" class="btn-text" onClick={onReply}>{t("reply")}</button>
          {m.mine && m.text && [...m.text].length <= CARD_MAX && <button type="button" class="btn-text" onClick={onCard}>{t("cardMake")}</button>}
          {m.mine ? <button type="button" class="btn-text" onClick={onUnsend}>{t("unsend")}</button>
            : <button type="button" class="btn-text danger" onClick={onReport}>{t("reportMessage")}</button>}
        </div>
      )}
      {state && (
        <span class="state">
          {state === "sending" ? <ClockIcon /> : state === "seen" ? <SeenIcon /> : <CheckIcon />}{t(state)}
        </span>
      )}
    </div>
  );
}
