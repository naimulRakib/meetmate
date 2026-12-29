import { Card } from "../Card";
import { SettingsIcon } from "../icons";
import type { T } from "../i18n";

export function Home({ t, online, onStart, onLang }: {
  t: T; online: number; onStart: () => void; onLang: () => void;
}) {
  return (
    <main class="screen home">
      <header class="topbar">
        <span class="wordmark">MeetMate</span>
        <button class="btn-text" onClick={onLang} aria-label={t("switchLangLabel")}>{t("switchLang")}</button>
        {/* Settings screen arrives with the backend step. */}
        <button class="btn-icon" aria-label={t("settings")}><SettingsIcon /></button>
      </header>

      <div class="home-body">
        <h1 class="motto">{t("motto")}</h1>
        <div class="home-card"><Card t={t} label={t("cardMine")} /></div>
        <div class="actions">
          <p class="lead">{t("homeLine")}</p>
          <button class="btn-primary" onClick={onStart}>{t("start")}</button>
          {online >= 100 && (
            <p class="online"><span class="dot" />{t("online", { n: online })}</p>
          )}
        </div>
      </div>

      <footer class="footer">{t("notOfficial")}</footer>
    </main>
  );
}
