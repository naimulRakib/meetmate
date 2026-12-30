import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { CheckIcon, ClockIcon, NextIcon, SendIcon, ShieldIcon } from "../icons";
import { icebreakers, num, type Lang, type T } from "../i18n";
import type { Result } from "../api";
import type { ChatState } from "../session";
import { SafetySheet } from "./Safety";

export function Chat({ t, lang, chat, onSend, onTyping, onNext, onHome, onBlock, onReport }: {
  t: T; lang: Lang; chat: ChatState; onSend: (text: string) => void;
  onTyping: () => void; onNext: () => void; onHome: () => void;
  onBlock: () => Promise<Result>; onReport: (reason: string, note: string) => Promise<Result>;
}) {
  const [sheet, setSheet] = useState<null | "menu" | "report">(null);
  const [shown, setShown] = useState<string[]>([]); // hidden messages tapped open
  const [draft, setDraft] = useState("");
  const [countdown, setCountdown] = useState(0);
  const [dismissed, setDismissed] = useState(0); // which refusal has been answered
  const [unseen, setUnseen] = useState(false); // something new below what is on screen
  const atEnd = useRef(true);
  const list = useRef<HTMLDivElement>(null);
  const { messages, typing, rejected } = chat;
  const left = chat.phase === "ended";

  function toEnd() {
    const el = list.current;
    if (el) el.scrollTop = el.scrollHeight;
    atEnd.current = true;
    setUnseen(false);
  }

  // Follow the chat, but leave someone reading older messages where they are.
  const last = messages.at(-1);
  useLayoutEffect(() => {
    if (atEnd.current || last?.mine) toEnd();
    else if (last) setUnseen(true);
  }, [last?.id]);
  useLayoutEffect(() => {
    if (atEnd.current) toEnd();
  }, [typing, left, unseen]);

  // Give a refused message back to edit, unless something new is being typed.
  useLayoutEffect(() => {
    // A severe message is not handed back.
    if (rejected && rejected.reason !== "severe") setDraft((d) => d || rejected.text);
  }, [rejected?.n]);

  // The other side left while "Next" was counting down: go on to the next chat.
  useEffect(() => {
    if (left && countdown > 0) onNext();
  }, [left]);

  useEffect(() => {
    if (countdown === 0) return;
    const id = setTimeout(() => (countdown === 1 ? onNext() : setCountdown(countdown - 1)), 1000);
    return () => clearTimeout(id);
  }, [countdown]);

  function submit(e: Event) {
    e.preventDefault();
    const text = draft.trim();
    if (!text || chat.restoring) return;
    setDraft("");
    onSend(text);
  }

  const lastMine = [...messages].reverse().find((m) => m.mine);
  const banner = left ? null
    : chat.restoring ? "restoring"
    : chat.offline ? "offline"
    : chat.peerAway ? "peerAway"
    : chat.closingAt ? "closing"
    : chat.stopping ? "stopping" : null;
  const reason = rejected && rejected.n !== dismissed ? rejected.reason : "";

  return (
    <main class="screen chat">
      <header class="chat-head">
        <span class="dot" data-off={left || chat.peerAway || chat.offline || chat.restoring} />
        <h1 tabIndex={-1}>{t("chatTitle")}</h1>
        {!left && !chat.restoring && (
          <button class="btn-safety" aria-haspopup="dialog" onClick={() => { setCountdown(0); setSheet("menu"); }}>
            <ShieldIcon />{t("safety")}
          </button>
        )}
      </header>
      <p class="banner" role="status">
        {banner === "closing"
          ? t("closingBanner", { time: num(lang, new Date(chat.closingAt * 1000).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })) })
          : banner && t(banner)}
      </p>

      <div class="messages" ref={list} role="log" aria-live="polite" aria-label={t("messages")} tabIndex={0}
        onScroll={(e) => {
          const el = e.currentTarget;
          atEnd.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60;
          if (atEnd.current) setUnseen(false);
        }}>
        <div class="messages-inner">
          {!chat.restoring && (
            <div class="icebreaker">
              <p class="quiet">{t("icebreakerLead")}</p>
              <p class="icebreaker-q">{icebreakers[lang][chat.icebreaker]}</p>
            </div>
          )}
          {messages.map((m) => (
            <div key={`${m.mine}${m.id}`} class={`msg ${m.mine ? "mine" : "theirs"}`}>
              <span class="sr-only">{m.mine ? t("you") : t("them")}: </span>
              {m.hidden && !shown.includes(m.id)
                ? <button class="bubble veiled" onClick={() => setShown([...shown, m.id])}>{t("hidden")}</button>
                : <p class="bubble" dir="auto">{m.text}</p>}
              {m === lastMine && (
                <span class="state">
                  {m.state === "sending" ? <ClockIcon /> : <CheckIcon />}
                  {t(m.state === "sending" ? "sending" : "sent")}
                </span>
              )}
            </div>
          ))}
          {typing && <p class="typing quiet">{t("typing")}</p>}
        </div>
      </div>

      <div class="dock">
        {unseen && <button class="btn-text start" onClick={toEnd}>{t("seeNew")}</button>}
        {left ? (
          <div class="ended" role="status">
            <h2>{t(chat.closedEnd ? "closedEnd" : "left")}</h2>
            <p class="quiet">{t(chat.closedEnd ? "closedEndHint" : "leftHint")}</p>
            <button class="btn-primary" onClick={chat.closedEnd ? onHome : onNext}>{t(chat.closedEnd ? "home" : "findNew")}</button>
            <div class="ended-links">
              {!chat.closedEnd && <button class="btn-text start" onClick={onHome}>{t("home")}</button>}
              {chat.reportable && <button class="btn-text" onClick={() => setSheet("report")}>{t("reportThis")}</button>}
            </div>
          </div>
        ) : countdown > 0 ? (
          <div class="undo">
            <p role="status">{t("ending", { n: countdown })}</p>
            <button class="btn-primary" onClick={() => setCountdown(0)}>{t("undo")}</button>
          </div>
        ) : (
          <>
            {(reason === "link" || reason === "phone" || reason === "long" || reason === "severe") && (
              <p class="error" role="alert">{t(`reject_${reason === "phone" ? "link" : reason}`)}</p>
            )}
            <form class="composer" onSubmit={submit}>
              <button type="button" class="btn-next" onClick={() => setCountdown(3)} aria-label={`${t("next")}: ${t("nextLabel")}`}>
                <NextIcon /><span>{t("next")}</span>
              </button>
              <input value={draft} maxLength={1000} placeholder={t("placeholder")} aria-label={t("inputLabel")}
                autocomplete="off" enterkeyhint="send" dir="auto"
                onInput={(e) => {
                  setDraft(e.currentTarget.value);
                  setDismissed(rejected?.n ?? 0);
                  if (e.currentTarget.value) onTyping();
                }} />
              {/* preventDefault on pointer down keeps the phone keyboard open. */}
              <button type="submit" class="btn-send" aria-label={t("send")} onPointerDown={(e) => e.preventDefault()}>
                <SendIcon />
              </button>
            </form>
          </>
        )}
      </div>

      {sheet && <SafetySheet t={t} lang={lang} start={sheet} onClose={() => setSheet(null)} onBlock={onBlock} onReport={onReport} />}
    </main>
  );
}
