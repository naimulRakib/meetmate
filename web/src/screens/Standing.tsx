// Full screens about what happened: after a report or block, the under-18 stop,
// a warning, and a ban.
import { useState } from "preact/hooks";
import { sendAppeal, type Ban } from "../api";
import { emergency } from "../emergency";
import { num, type Key, type Lang, type T } from "../i18n";
import { ShieldIcon, SettingsIcon } from "../icons";

export function Done({ t, lang, kind, danger, onNext, onHome }: {
  t: T; lang: Lang; kind: "reported" | "blocked"; danger: boolean; onNext: () => void; onHome: () => void;
}) {
  const police = emergency[0].number;
  return (
    <main class="screen page">
      <div class="page-body middle" role="status">
        <h1 tabIndex={-1}>{t(kind === "reported" ? "thanksTitle" : "blockedTitle")}</h1>
        <p class="quiet">{t(kind === "reported" ? "thanksHint" : "blockedHint")}</p>
        {danger && <p>{t("thanksDanger")}</p>}
      </div>
      <div class="actions">
        {danger && <a class="btn-primary" href={`tel:${police}`}>{t("callNumber", { number: num(lang, police) })}</a>}
        <button class={danger ? "btn-secondary" : "btn-primary"} onClick={onNext}>{t("findNew")}</button>
        <button class="btn-text start" onClick={onHome}>{t("home")}</button>
      </div>
    </main>
  );
}

export function Underage({ t, onHome, onRules }: { t: T; onHome: () => void; onRules: () => void }) {
  return (
    <main class="screen page">
      <div class="page-body middle" role="alert">
        <h1 tabIndex={-1}>{t("underageTitle")}</h1>
        <p class="quiet">{t("underageHint")}</p>
        <button class="btn-text start" onClick={onRules}>{t("rules")}</button>
      </div>
      <div class="actions"><button class="btn-primary" onClick={onHome}>{t("home")}</button></div>
    </main>
  );
}

export function Warning({ t, reason, busy, onSeen, onRules }: {
  t: T; reason: string; busy: boolean; onSeen: () => void; onRules: () => void;
}) {
  return (
    <main class="screen page">
      <div class="page-body middle">
        <h1 tabIndex={-1}>{t("warnTitle")}</h1>
        <p>{t("warnHint", { reason: t(`reason_${reason}` as Key) })}</p>
        <button class="btn-text start" onClick={onRules}>{t("rules")}</button>
      </div>
      <div class="actions"><button class="btn-primary" disabled={busy} onClick={onSeen}>{t("understood")}</button></div>
    </main>
  );
}

export function Banned({ t, lang, ban, onRefresh, onSettings, onInfo, onLang }: {
  t: T; lang: Lang; ban: Ban; onRefresh: () => void; onSettings: () => void; onInfo: () => void; onLang: () => void;
}) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Key | null>(null);
  const date = num(lang, new Date(ban.until * 1000).toLocaleString(lang === "bn" ? "bn-BD" : "en-GB",
    { day: "numeric", month: "long", year: "numeric", hour: "numeric", minute: "2-digit", hourCycle: "h23" }));

  async function submit(e: Event) {
    e.preventDefault();
    if (!text.trim()) return setError("appealEmpty");
    setBusy(true);
    setError(null);
    const r = await sendAppeal(text.trim());
    setBusy(false);
    if (r.ok || r.error === "no_appeal") onRefresh();
    if (!r.ok) setError(r.error === "network" ? "err_network" : r.error === "no_appeal" ? "err_no_appeal" : "err_server");
  }

  return (
    <main class="screen page scrolls">
      <header class="topbar">
        <span class="wordmark">MeetMate</span>
        <button class="btn-text" onClick={onLang} aria-label={t("switchLangLabel")}>{t("switchLang")}</button>
        <button class="btn-icon" onClick={onInfo} aria-label={t("info")}><ShieldIcon /></button>
        <button class="btn-icon" onClick={onSettings} aria-label={t("settings")}><SettingsIcon /></button>
      </header>
      <form class="page-form" onSubmit={submit}>
        <div class="page-body">
          <h1 tabIndex={-1}>{t("banTitle")}</h1>
          <p><strong>{t("banReason", { reason: t(`reason_${ban.reason}` as Key) })}</strong></p>
          <p>{ban.kind === "hold" ? t("banHold") : ban.forever ? t("banForever") : t("banUntil", { date })}</p>
          {ban.kind === "auto" && <p class="quiet">{t("banAuto")}</p>}
          {ban.appeal && <p class="group" role="status">{t(`appeal_${ban.appeal}`)}</p>}
          {ban.canAppeal && (
            <>
              <label for="appeal" class="group">{t("appealLabel")}</label>
              <textarea id="appeal" class="field area" rows={4} maxLength={500} value={text} dir="auto"
                onInput={(e) => setText(e.currentTarget.value)} />
              <p class="quiet meta count">{t("appealCount", { n: [...text].length })}</p>
            </>
          )}
          {error && <p class="error" role="alert">{t(error)}</p>}
        </div>
        <div class="actions">
          {ban.canAppeal
            ? <button class="btn-primary" disabled={busy}>{busy ? t("sending_") : t("appealSend")}</button>
            : <button type="button" class="btn-secondary" onClick={onRefresh}>{t("checkAgain")}</button>}
        </div>
      </form>
    </main>
  );
}
