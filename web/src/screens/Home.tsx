import { Card } from "../Card";
import { PairList } from "../again";
import type { Operator, Pair } from "../api";
import { SettingsIcon, ShieldIcon } from "../icons";
import { Invite } from "../invite";
import { Footer } from "../parts";
import type { Lang, T } from "../i18n";

export function Home({ t, lang, pairs, online, closed, verified, operator, busy, message, error, onStart, onLang, onSettings, onInfo }: {
  t: T; lang: Lang; pairs: Pair[]; online: number; closed: string; verified: boolean; operator?: Operator; busy: boolean; message: string; error: string;
  onStart: (pair?: number) => void; onLang: () => void; onSettings: () => void; onInfo: () => void;
}) {
  const now = closed ? [] : pairs.filter((p) => p.waiting);
  const later = closed ? [] : pairs.filter((p) => !p.waiting);
  return (
    <main class="screen home">
      <header class="topbar">
        <span class="wordmark">MeetMate</span>
        <button class="btn-text" onClick={onLang} aria-label={t("switchLangLabel")}>{t("switchLang")}</button>
        <button class="btn-icon" onClick={onInfo} aria-label={t("info")}><ShieldIcon /></button>
        <button class="btn-icon" onClick={onSettings} aria-label={t("settings")}><SettingsIcon /></button>
      </header>

      <div class="home-body">
        <h1 class="motto" tabIndex={-1}>{t("motto")}</h1>
        <div class="home-card"><Card t={t} label={t("cardMine")} /></div>
        <div class="actions">
          {message && <p role="status">{message}</p>}
          {error && <p class="error" role="alert">{error}</p>}
          {closed
            ? <p class="lead" role="status"><strong>{t("closedTitle")}</strong><br /> {t("closedUntil", { time: closed })}</p>
            : now.length > 0
              ? <PairList t={t} lang={lang} pairs={now} onPick={(p) => onStart(p.id)} />
              : <p class="lead">{t(verified ? "homeLineBack" : "homeLine")}</p>}
          {/* A first visit can still verify while closed. */}
          <button class="btn-primary" onClick={() => onStart()} disabled={busy || (!!closed && verified)}>
            {busy ? t("wait") : closed && verified ? t("closedTitle") : t("start")}
          </button>
          {!closed && online >= 100 && (
            <p class="online"><span class="dot" />{t("online", { n: online })}</p>
          )}
        </div>
        <Invite t={t} />
      </div>

      {later.length > 0 && <PairList heading t={t} lang={lang} pairs={later} onPick={(p) => onStart(p.id)} />}

      <Footer t={t} operator={operator} />
    </main>
  );
}
