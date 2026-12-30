import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { CheckIcon, ClockIcon, NextIcon, SendIcon } from "../icons";
import { icebreakers, type Lang, type T } from "../i18n";
import type { ChatState } from "../session";

export function Chat({ t, lang, chat, onSend, onTyping, onNext, onHome }: {
  t: T; lang: Lang; chat: ChatState; onSend: (text: string) => void;
  onTyping: () => void; onNext: () => void; onHome: () => void;
}) {
  const [draft, setDraft] = useState("");
  const [countdown, setCountdown] = useState(0);
  const [dismissed, setDismissed] = useState(0); // which refusal has been answered
  const list = useRef<HTMLDivElement>(null);
  const { messages, typing, rejected } = chat;
  const left = chat.phase === "ended";

  useLayoutEffect(() => {
    const el = list.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages.length, typing, left]);

  // Give a refused message back to edit, unless something new is being typed.
  useEffect(() => {
    if (rejected) setDraft((d) => d || rejected.text);
  }, [rejected?.n]);

  useEffect(() => {
    if (left) setCountdown(0);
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
    : chat.stopping ? "stopping" : null;
  const reason = rejected && rejected.n !== dismissed ? rejected.reason : "";

  return (
    <main class="screen chat">
      <header class="chat-head">
        <span class="dot" data-off={left || chat.peerAway || chat.offline || chat.restoring} />
        <h1 tabIndex={-1}>{t("chatTitle")}</h1>
      </header>
      <p class="banner" role="status">{banner && t(banner)}</p>

      <div class="messages" ref={list} role="log" aria-live="polite" aria-label={t("messages")} tabIndex={0}>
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
              <p class="bubble" dir="auto">{m.text}</p>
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
        {left ? (
          <div class="ended" role="status">
            <h2>{t("left")}</h2>
            <p class="quiet">{t("leftHint")}</p>
            <button class="btn-primary" onClick={onNext}>{t("findNew")}</button>
            <button class="btn-text start" onClick={onHome}>{t("home")}</button>
          </div>
        ) : countdown > 0 ? (
          <div class="undo">
            <p role="status">{t("ending", { n: countdown })}</p>
            <button class="btn-primary" onClick={() => setCountdown(0)}>{t("undo")}</button>
          </div>
        ) : (
          <>
            {(reason === "link" || reason === "phone" || reason === "rate" || reason === "long") && (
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
    </main>
  );
}
