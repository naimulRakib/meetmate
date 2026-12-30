import { Card } from "../Card";
import { SettingsIcon, ShieldIcon } from "../icons";
import type { T } from "../i18n";

export function Home({ t, online, busy, message, error, onStart, onLang, onSettings, onInfo }: {
  t: T; online: number; busy: boolean; message: string; error: string;
  onStart: () => void; onLang: () => void; onSettings: () => void; onInfo: () => void;
}) {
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
          <p class="lead">{t("homeLine")}</p>
          <button class="btn-primary" onClick={onStart} disabled={busy}>{busy ? t("wait") : t("start")}</button>
          {online >= 100 && (
            <p class="online"><span class="dot" />{t("online", { n: online })}</p>
          )}
        </div>
      </div>

      <footer class="footer">{t("notOfficial")}</footer>
    </main>
  );
}
