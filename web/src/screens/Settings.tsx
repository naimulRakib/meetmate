import { useRef, useState } from "preact/hooks";
import { PairSettings } from "../again";
import { deleteData, type Operator, type Pair } from "../api";
import type { Key, Lang, T } from "../i18n";
import { Footer, PrefsFields, TopBar } from "../parts";
import { loadTheme, saveTheme, type Prefs, type Theme } from "../prefs";
import { InfoLinks, type InfoPage } from "./Info";

export function Settings({ t, lang, operator, verified, campus, pairs, prefs, onPrefs, onLang, onBack, onDeleted, onInfo, onDrop }: {
  t: T; lang: Lang; operator?: Operator; verified: boolean; campus?: string; pairs: Pair[]; prefs: Prefs; onPrefs: (p: Prefs) => void;
  onLang: (l: Lang) => void; onBack: () => void; onDeleted: (banned: boolean) => void; onInfo: (p: InfoPage) => void; onDrop: (id: number) => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [theme, setTheme] = useState(loadTheme);
  const [error, setError] = useState<Key | null>(null);

  async function remove() {
    setBusy(true);
    setError(null);
    const r = await deleteData();
    setBusy(false);
    dialog.current?.close();
    // "unauthorized" means there is already nothing of ours behind this cookie.
    if (r.ok || r.error === "unauthorized") onDeleted(!!r.body.bannedUntil);
    else setError(r.error === "network" ? "err_network" : "err_server");
  }

  return (
    <main class="screen page scrolls">
      <TopBar t={t} onBack={onBack} />
      <div class="page-body">
        <h1 tabIndex={-1}>{t("settings")}</h1>
        <fieldset class="group">
          <legend>{t("language")}</legend>
          {([["bn", "বাংলা"], ["en", "English"]] as [Lang, string][]).map(([l, name]) => (
            <label class="row" key={l} lang={l}>
              <input type="radio" name="lang" checked={lang === l} onChange={() => onLang(l)} />
              {name}
            </label>
          ))}
        </fieldset>
        <fieldset class="group">
          <legend>{t("theme")}</legend>
          {([["", "themeAuto"], ["light", "themeLight"], ["dark", "themeDark"]] as [Theme, Key][]).map(([v, name]) => (
            <label class="row" key={v}>
              <input type="radio" name="theme" checked={theme === v} onChange={() => { saveTheme(v); setTheme(v); }} />
              {t(name)}
            </label>
          ))}
        </fieldset>
        <PrefsFields camera t={t} lang={lang} campus={campus} prefs={prefs} onChange={onPrefs} />
        {pairs.length > 0 && <PairSettings t={t} lang={lang} pairs={pairs} onDrop={(p) => onDrop(p.id)} />}
        <section class="group">
          <h2>{t("dataTitle")}</h2>
          <p class="quiet">{verified ? t("dataStored") : t("dataNone")}</p>
          {verified && <button class="btn-text danger start" onClick={() => dialog.current?.showModal()}>{t("deleteData")}</button>}
          {error && <p class="error" role="alert">{t(error)}</p>}
        </section>
        <section class="group">
          <h2>{t("info")}</h2>
          <InfoLinks t={t} onOpen={onInfo} />
        </section>
        <Footer t={t} operator={operator} />
      </div>
      <div class="actions"><button class="btn-primary" onClick={onBack}>{t("done")}</button></div>

      <dialog ref={dialog} class="confirm" aria-labelledby="del-title">
        {/* Focus starts at the top, so a small screen shows the text from its beginning. */}
        <h2 id="del-title" tabIndex={-1} autofocus>{t("deleteAsk")}</h2>
        <p>{t("deleteWarn")}</p>
        <p>{t("deleteKept")}</p>
        <button class="btn-secondary" onClick={() => dialog.current?.close()}>{t("deleteNo")}</button>
        <button class="btn-primary destroy" onClick={remove} disabled={busy}>{busy ? t("wait") : t("deleteYes")}</button>
      </dialog>
    </main>
  );
}
