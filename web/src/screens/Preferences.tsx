import type { Lang, T } from "../i18n";
import { PrefsFields, TopBar } from "../parts";
import type { Prefs } from "../prefs";

export function Preferences({ t, lang, prefs, onChange, onBack, onStart }: {
  t: T; lang: Lang; prefs: Prefs; onChange: (p: Prefs) => void; onBack: () => void; onStart: () => void;
}) {
  return (
    <main class="screen page scrolls">
      <TopBar t={t} onBack={onBack} />
      <div class="page-body">
        <h1 tabIndex={-1}>{t("prefsTitle")}</h1>
        <p class="quiet">{t("prefsHint")}</p>
        <PrefsFields t={t} lang={lang} prefs={prefs} onChange={onChange} />
      </div>
      <div class="actions"><button class="btn-primary" onClick={onStart}>{t("findNow")}</button></div>
    </main>
  );
}
