import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { fakeChat, fakeReply, type Message } from "../fake";
import { CheckIcon, ClockIcon, NextIcon, SendIcon } from "../icons";
import type { Lang, T } from "../i18n";

export type ChatDemo = "live" | "typing" | "ending" | "left" | "blocked" | "new";

export function Chat({ t, lang, demo, onNext, onHome }: {
  t: T; lang: Lang; demo: ChatDemo; onNext: () => void; onHome: () => void;
}) {
  const [sent, setSent] = useState<Message[]>([]);
  const [draft, setDraft] = useState("");
  const [typing, setTyping] = useState(demo === "typing");
  const [countdown, setCountdown] = useState(demo === "ending" ? 3 : 0);
  const [error, setError] = useState(demo === "blocked");
  const list = useRef<HTMLDivElement>(null);
  const timers = useRef<number[]>([]);
  const later = (ms: number, fn: () => void) => timers.current.push(window.setTimeout(fn, ms));
  useEffect(() => () => timers.current.forEach(clearTimeout), []);

  const base = demo === "new" ? [] : fakeChat[lang];
  const messages = [...base, ...sent];
  const left = demo === "left";

  useLayoutEffect(() => {
    const el = list.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages.length, typing, left]);

  useEffect(() => {
    if (countdown === 0) return;
    const id = setTimeout(() => (countdown === 1 ? onNext() : setCountdown(countdown - 1)), 1000);
    return () => clearTimeout(id);
  }, [countdown]);

  function submit(e: Event) {
    e.preventDefault();
    const text = draft.trim();
    if (!text) return;
    const id = Date.now();
    setDraft("");
    setError(false);
    setSent((s) => [...s, { id, mine: true, text, state: "sending" }]);
    later(500, () => setSent((s) => s.map((m) => (m.id === id ? { ...m, state: "sent" } : m))));
    later(1100, () => setTyping(true));
    later(2600, () => {
      setTyping(false);
      setSent((s) => [...s, { id: id + 1, mine: false, text: fakeReply[lang] }]);
    });
  }

  const lastMine = [...messages].reverse().find((m) => m.mine);

  return (
    <main class="screen chat">
      <header class="chat-head">
        <span class="dot" data-off={left} />
        <h1>{t("chatTitle")}</h1>
      </header>

      <div class="messages" ref={list} role="log" aria-live="polite" aria-label={t("messages")} tabIndex={0}>
        <div class="messages-inner">
          <div class="icebreaker">
            <p class="quiet">{t("icebreakerLead")}</p>
            <p class="icebreaker-q">{t("icebreaker")}</p>
          </div>
          {messages.map((m) => (
            <div key={m.id} class={`msg ${m.mine ? "mine" : "theirs"}`}>
              <span class="sr-only">{m.mine ? t("you") : t("them")}: </span>
              <p class="bubble">{m.text}</p>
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
            <button class="btn-text" onClick={onHome}>{t("home")}</button>
          </div>
        ) : countdown > 0 ? (
          <div class="undo">
            <p role="status">{t("ending", { n: countdown })}</p>
            <button class="btn-primary" onClick={() => setCountdown(0)}>{t("undo")}</button>
          </div>
        ) : (
          <>
            {error && <p class="error" role="alert">{t("blocked")}</p>}
            <form class="composer" onSubmit={submit}>
              <button type="button" class="btn-next" onClick={() => setCountdown(3)} aria-label={`${t("next")}: ${t("nextLabel")}`}>
                <NextIcon /><span>{t("next")}</span>
              </button>
              <input value={draft} maxLength={1000} placeholder={t("placeholder")} aria-label={t("inputLabel")}
                autocomplete="off" enterkeyhint="send"
                onInput={(e) => setDraft(e.currentTarget.value)} />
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
