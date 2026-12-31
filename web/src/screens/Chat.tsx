import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { AskAgain } from "../again";
import { askText, SKIP } from "../ask";
import { ShareCard } from "../sharecard";
import type { Reaction } from "../emoji";
import { CloseIcon, NextIcon, SendIcon, ShieldIcon, SmileIcon } from "../icons";
import { Tag } from "../parts";
import { icebreakers, num, type Key, type Lang, type T } from "../i18n";
import type { Result } from "../api";
import type { ChatState, Message } from "../session";
import { useShield } from "../shield";
import { Bubble, summary } from "./Message";
import { Picker } from "./Picker";
import { SafetySheet } from "./Safety";

const refusals: Record<string, Key> = {
  link: "reject_link", phone: "reject_link", long: "reject_long", severe: "reject_severe",
  scam: "reject_scam", spam: "reject_spam", paused: "reject_paused",
};

export function Chat({ t, lang, chat, onSend, onReact, onUnsend, onSeen, onTyping, onAgain, onNext, onHome, onBlock, onReport }: {
  t: T; lang: Lang; chat: ChatState; onSend: (text: string, extra?: { gif?: number; ask?: number; re?: string }) => void;
  onReact: (id: string, on: Reaction) => void; onUnsend: (id: string) => void; onSeen: () => void;
  onTyping: () => void; onAgain: () => Promise<boolean>; onNext: () => void; onHome: () => void;
  onBlock: () => Promise<Result>; onReport: (reason: string, note: string, marked?: string) => Promise<Result>;
}) {
  const [card, setCard] = useState("");
  const [sheet, setSheet] = useState<null | "menu" | "report">(null);
  const [shown, setShown] = useState<string[]>([]); // hidden messages tapped open
  const [draft, setDraft] = useState("");
  const [countdown, setCountdown] = useState(0);
  const [dismissed, setDismissed] = useState(0); // which refusal has been answered
  const [unseen, setUnseen] = useState(false); // something new below what is on screen
  const [tools, setTools] = useState(""); // the message whose actions are open
  const [replyTo, setReplyTo] = useState("");
  const [marked, setMarked] = useState(""); // the message a report is about
  const [picker, setPicker] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  const covered = useShield();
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
  }, [typing, left, unseen, tools, picker, replyTo]);

  // "Seen" only when the newest message really is on an open screen.
  useEffect(() => {
    const saw = () => atEnd.current && onSeen();
    saw();
    document.addEventListener("visibilitychange", saw);
    return () => document.removeEventListener("visibilitychange", saw);
  }, [last?.id, unseen, chat.offline]);

  // New messages in a background tab are counted in its title.
  const heard = messages.filter((m) => !m.mine).length;
  const known = useRef(heard);
  useEffect(() => {
    const show = () => {
      if (!document.hidden) known.current = heard;
      const n = heard - known.current;
      document.title = n > 0 ? `(${num(lang, n)}) MeetMate` : "MeetMate";
    };
    show();
    document.addEventListener("visibilitychange", show);
    return () => { document.removeEventListener("visibilitychange", show); document.title = "MeetMate"; };
  }, [heard]);

  // The box grows with what is written.
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    el.style.height = "";
    el.style.height = `${Math.min(el.scrollHeight + 2, 140)}px`;
  }, [draft, picker]);

  // Give a refused message back to edit, unless something new is being typed.
  useLayoutEffect(() => {
    // A severe message is not handed back.
    if (rejected && rejected.reason !== "severe" && rejected.reason !== "scam") setDraft((d) => d || rejected.text);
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
    onSend(text, { re: replyTo || undefined });
    setReplyTo("");
  }

  function sendGif(gif: number) {
    if (chat.restoring) return;
    onSend("", { gif, re: replyTo || undefined });
    setReplyTo("");
    setPicker(false);
  }

  // The panel stays open: the next question is one tap away.
  function ask(n: number) {
    if (chat.restoring) return;
    onSend("", { ask: n });
  }

  function addEmoji(e: string) {
    const el = box.current;
    const [from, to] = el ? [el.selectionStart, el.selectionEnd] : [draft.length, draft.length];
    if ((draft.length - (to - from)) + e.length > 1000) return;
    setDraft(draft.slice(0, from) + e + draft.slice(to));
    requestAnimationFrame(() => el?.setSelectionRange(from + e.length, from + e.length));
  }


  const asked = new Set(messages.flatMap((m) => (m.ask ? [m.ask] : [])));
  // The newest question from them waits for an answer or a skip.
  const lastAsk = messages.filter((m) => !m.mine && !m.gone && !!m.ask && m.ask !== SKIP).at(-1);
  const open = lastAsk && !messages.some((m) => m.mine && m.re === lastAsk.id) ? lastAsk.id : "";
  const byId = new Map(messages.map((m) => [m.id, m]));
  const mine = messages.filter((m) => m.mine);
  const lastMine = mine.at(-1);
  const theAsk = (m?: Message) => (m?.ask && m.ask !== SKIP && !m.gone ? askText(t, lang, m.ask) : "");
  // The server says which of mine they saw last.
  const seen = !!lastMine && chat.seen === lastMine.id;

  const banner = left ? null
    : chat.restoring ? "restoring"
    : chat.offline ? "offline"
    : chat.peerAway ? "peerAway"
    : chat.closingAt ? "closing"
    : chat.stopping ? "stopping" : null;
  // Offered once both have said a few things, and for a while after the end.
  const talked = Math.min(heard, mine.length) >= 3 && (!left || chat.reportable);
  const reason = rejected && rejected.n !== dismissed ? rejected.reason : "";

  return (
    <main class="screen chat">
      <header class="chat-head">
        <span class="dot" data-off={left || chat.peerAway || chat.offline || chat.restoring} />
        <div class="who">
          <h1 tabIndex={-1}>{!chat.restoring ? <Tag t={t} campus={chat.campus} gender={chat.peer} /> : t("chatTitle")}</h1>
          {/* What the tag rests on: a mail that was verified, a camera check that is only a guess. */}
          {!chat.restoring && <p class="basis meta">{t(chat.peer ? "basisBoth" : "basisMail")}</p>}
        </div>
        {!left && !chat.restoring && (
          <button class="btn-safety" aria-haspopup="dialog" onClick={() => { setCountdown(0); setMarked(""); setSheet("menu"); }}>
            <ShieldIcon />{t("safety")}
          </button>
        )}
      </header>
      <p class="banner" role="status">
        {banner === "closing"
          ? t("closingBanner", { time: num(lang, new Date(chat.closingAt * 1000).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })) })
          : banner && t(banner)}
      </p>

      {(talked || chat.pair > 0) && !chat.restoring && (
        <AskAgain t={t} lang={lang} pair={chat.pair} asked={chat.asked} onAsk={onAgain} />
      )}

      {covered && <div class="cover" role="status"><p>{t("covered")}</p></div>}
      <div class="messages" onContextMenu={(e) => e.preventDefault()} onCopy={(e) => e.preventDefault()} ref={list} role="log" aria-live="polite" aria-label={t("messages")} tabIndex={0}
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
            <Bubble key={`${m.mine}${m.id}`} t={t} lang={lang} m={m} quoted={m.re ? byId.get(m.re) : undefined}
              open={tools === m.id} shown={shown.includes(m.id)} canAct={!left && !chat.offline && !chat.restoring}
              state={m === lastMine && !m.gone ? (m.state === "sending" ? "sending" : seen ? "seen" : "sent") : ""}
              answerable={m.id === open && replyTo !== m.id}
              onSkip={() => onSend("", { ask: SKIP, re: m.id })} onCard={() => { setTools(""); setCard(m.id); }}
              onOpen={() => setTools(tools === m.id ? "" : m.id)} onShow={() => setShown([...shown, m.id])}
              onReact={(r) => { onReact(m.id, r); setTools(""); }}
              onReply={() => { setReplyTo(m.id); setTools(""); box.current?.focus(); }}
              onUnsend={() => { onUnsend(m.id); setTools(""); if (replyTo === m.id) setReplyTo(""); }}
              onReport={() => { setTools(""); setCountdown(0); setMarked(m.id); setSheet("report"); }} />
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
              {chat.reportable && <button class="btn-text" onClick={() => { setMarked(""); setSheet("report"); }}>{t("reportThis")}</button>}
            </div>
          </div>
        ) : countdown > 0 ? (
          <div class="undo">
            <p role="status">{t("ending", { n: countdown })}</p>
            <button class="btn-primary" onClick={() => setCountdown(0)}>{t("undo")}</button>
          </div>
        ) : (
          <>
            {reason in refusals && (
              <p class="error" role="alert">{t(refusals[reason])}</p>
            )}
            {replyTo && (
              <div class="replying">
                <p><span class="quiet meta">{t("replyingTo")}</span><span class="replying-text">{summary(t, lang, byId.get(replyTo))}</span></p>
                <button type="button" class="btn-icon" aria-label={t("replyCancel")} onClick={() => setReplyTo("")}><CloseIcon /></button>
              </div>
            )}
            <form class="composer" onSubmit={submit}>
              <button type="button" class="btn-next" onClick={() => setCountdown(3)} aria-label={`${t("next")}: ${t("nextLabel")}`}>
                <NextIcon /><span>{t("next")}</span>
              </button>
              <textarea ref={box} rows={1} value={draft} maxLength={1000} placeholder={t("placeholder")} aria-label={t("inputLabel")}
                autocomplete="off" enterkeyhint="send" dir="auto"
                onFocus={() => matchMedia("(pointer: coarse)").matches && setPicker(false)}
                onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) submit(e); }}
                onInput={(e) => {
                  setDraft(e.currentTarget.value);
                  setDismissed(rejected?.n ?? 0);
                  if (e.currentTarget.value) onTyping();
                }} />
              <button type="button" class="btn-icon btn-smile" aria-label={t("emojiAndGif")} aria-expanded={picker} aria-controls="picker"
                onClick={() => { if (!picker) box.current?.blur(); setPicker(!picker); }}><SmileIcon /></button>
              {/* preventDefault on pointer down keeps the phone keyboard open. */}
              <button type="submit" class="btn-send" aria-label={t("send")} onPointerDown={(e) => e.preventDefault()}>
                <SendIcon />
              </button>
            </form>
            {picker && <Picker t={t} lang={lang} onEmoji={addEmoji} onGif={sendGif} asked={asked} onAsk={ask} />}
          </>
        )}
      </div>

      {card && byId.get(card)?.text && (
        <ShareCard t={t} line={byId.get(card)!.text} question={theAsk(byId.get(byId.get(card)!.re ?? ""))} onClose={() => setCard("")} />
      )}
      {sheet && <SafetySheet t={t} lang={lang} start={sheet} marked={marked && summary(t, lang, byId.get(marked))} onClose={() => setSheet(null)} onBlock={onBlock} onReport={(reason, note) => onReport(reason, note, marked)} />}
    </main>
  );
}
