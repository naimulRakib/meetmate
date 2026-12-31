import type { ComponentChildren } from "preact";
import { interests, type Key, type Lang, type T } from "./i18n";
import { BackIcon, CheckIcon } from "./icons";
import type { Operator } from "./api";
import { FaceCheck } from "./face/FaceCheck";
import type { Gender, Prefs, Scope } from "./prefs";

/** The line under Home, the info menu and Settings. */
export function Footer({ t, operator }: { t: T; operator?: Operator }) {
  return (
    <footer class="footer">
      <p>{t("notOfficial")}</p>
      {operator?.name && <p>{t("operatorBy", { name: operator.name })}</p>}
      {operator?.email && <p>{t("operatorContact")} <a href={`mailto:${operator.email}`}>{operator.email}</a></p>}
    </footer>
  );
}

export function TopBar({ t, onBack, children }: { t: T; onBack: () => void; children?: ComponentChildren }) {
  return (
    <header class="topbar topbar-back">
      <button class="btn-icon" onClick={onBack} aria-label={t("back")}><BackIcon /></button>
      {children}
    </header>
  );
}

/** Who someone is, as far as a chat shows it. The gender is there only after a camera check. */
export function Tag({ t, campus, gender }: { t: T; campus: string; gender: Gender }) {
  return (
    <span class="tag">
      <span class="tag-campus">{campus || t("student")}</span>{" "}
      {gender && <span class="tag-who">{t(`tag_${gender}`)}<CheckIcon /></span>}
    </span>
  );
}

/** camera: offer the camera check too. Only Settings does; it should never look like a step on the way in. */
export function PrefsFields({ t, lang, campus, camera, prefs, onChange }: {
  camera?: boolean; t: T; lang: Lang; campus?: string; prefs: Prefs; onChange: (p: Prefs) => void;
}) {
  const pick = (field: "gender" | "wants", none: Key) => (
    <div class="choices">
      {(["man", "woman", ""] as Gender[]).map((g) => (
        <button type="button" class="choice" key={g} aria-pressed={prefs[field] === g} onClick={() => onChange({ ...prefs, [field]: g, checked: prefs.checked && (field !== "gender" || g === prefs.gender) })}>
          {t(g ? `gender_${g}` : none)}
        </button>
      ))}
    </div>
  );
  return (
    <>
      {campus && (
        <section class="group" id="my-tag">
          <h2>{t("myTag")}</h2>
          <Tag t={t} campus={campus} gender={prefs.checked ? prefs.gender : ""} />
          <p class="quiet meta">{t(prefs.checked && prefs.gender ? "myTagFull" : "myTagHint")}</p>
          <label class="row">
            <input type="checkbox" id="show" checked={prefs.show} aria-describedby="show-hint" onChange={(e) => onChange({ ...prefs, show: e.currentTarget.checked })} />
            {t("showCampus")}
          </label>
          <p class="quiet meta" id="show-hint">{t("showHint")}</p>
        </section>
      )}
      <fieldset class="group" id="wants">
        <legend>{t("wants")}</legend>
        {pick("wants", "anyone")}
      </fieldset>
      <fieldset class="group" id="gender" aria-describedby="gender-hint">
        <legend>{t("gender")}</legend>
        {pick("gender", "unsaid")}
        <p class="quiet meta" id="gender-hint">{t("genderHint")}</p>
        {camera && prefs.gender && prefs.checked && (
          <div class="ticked">
            <p><CheckIcon />{t("tickOn", { who: t(`gender_${prefs.gender}`) })}</p>
            <button type="button" class="btn-text start" onClick={() => onChange({ ...prefs, checked: false })}>{t("tickOff")}</button>
          </div>
        )}
        {camera && prefs.gender && !prefs.checked && (
          <FaceCheck key={prefs.gender} t={t} claimed={prefs.gender} onMatch={() => onChange({ ...prefs, checked: true })} />
        )}
      </fieldset>
      <fieldset class="group">
        <legend>{t("scope")}</legend>
        {(["own", "all", "other"] as Scope[]).map((s) => (
          <label class="row" key={s}>
            <input type="radio" name="scope" checked={prefs.scope === s} onChange={() => onChange({ ...prefs, scope: s })} />
            {t(`scope_${s}`)}
          </label>
        ))}
      </fieldset>
      <fieldset class="group" id="interests">
        <legend>{t("interests")}</legend>
        <div class="choices">
          {interests[lang].map((name, bit) => {
            const on = (prefs.interests & (1 << bit)) !== 0;
            return (
              <button type="button" class="choice" key={bit} aria-pressed={on}
                onClick={() => onChange({ ...prefs, interests: prefs.interests ^ (1 << bit) })}>
                {name}
              </button>
            );
          })}
        </div>
      </fieldset>
    </>
  );
}

/** A full-screen state that says what happened and offers the one way on. */
export function Notice({ title, hint, action, onAction }: {
  title: string; hint: string; action: string; onAction: () => void;
}) {
  return (
    <main class="screen page notice">
      <div class="page-body" role="alert">
        <h1 tabIndex={-1}>{title}</h1>
        <p class="quiet">{hint}</p>
      </div>
      <div class="actions"><button class="btn-primary" onClick={onAction}>{action}</button></div>
    </main>
  );
}
