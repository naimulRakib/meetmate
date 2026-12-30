import { EmergencyList } from "../emergency";
import type { Lang, T } from "../i18n";
import { ChevronIcon } from "../icons";
import { privacy, rules, terms } from "../legal";
import { TopBar } from "../parts";

export type InfoPage = "menu" | "safety" | "rules" | "privacy" | "terms";

const titles = { safety: "safetyHelp", rules: "rules", privacy: "privacy", terms: "terms" } as const;

export function InfoLinks({ t, onOpen }: { t: T; onOpen: (p: InfoPage) => void }) {
  return (
    <nav class="links" aria-label={t("info")}>
      {(["safety", "rules", "privacy", "terms"] as const).map((p) => (
        <button type="button" class="link-row" key={p} onClick={() => onOpen(p)}>{t(titles[p])}<ChevronIcon /></button>
      ))}
    </nav>
  );
}

export function Info({ t, lang, page, onOpen, onBack }: {
  t: T; lang: Lang; page: InfoPage; onOpen: (p: InfoPage) => void; onBack: () => void;
}) {
  const doc = page === "rules" ? rules[lang] : page === "privacy" ? privacy[lang] : page === "terms" ? terms[lang] : null;
  return (
    <main class="screen page" key={page}>
      <TopBar t={t} onBack={onBack} />
      <div class="page-body prose" tabIndex={0}>
        {page === "menu" && (
          <>
            <h1 tabIndex={-1}>{t("info")}</h1>
            <InfoLinks t={t} onOpen={onOpen} />
            <p class="footer">{t("notOfficial")}</p>
          </>
        )}
        {page === "safety" && (
          <>
            <h1 tabIndex={-1}>{t("safetyHelp")}</h1>
            <p>{t("safetyDanger")}</p>
            <EmergencyList t={t} lang={lang} />
            <h2>{t("safetyInChat")}</h2>
            <p>{t("safetyInChatText")}</p>
            <h2>{t("safetyTipTitle")}</h2>
            <p>{t("safetyTipText")}</p>
          </>
        )}
        {doc && (
          <>
            <h1 tabIndex={-1}>{doc.title}</h1>
            {doc.sections.map((s) => (
              <section key={s.h}>
                <h2>{s.h}</h2>
                {s.p.map((p) => <p key={p}>{p}</p>)}
              </section>
            ))}
          </>
        )}
      </div>
    </main>
  );
}
