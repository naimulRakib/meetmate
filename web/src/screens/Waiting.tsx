import { useEffect, useState } from "preact/hooks";
import { Card } from "../Card";
import { num, type Lang, type T } from "../i18n";
import type { Scope } from "../prefs";

export function Waiting({ t, lang, scope, matched, offline, onCancel, onWiden }: {
  t: T; lang: Lang; scope: Scope; matched: boolean; offline: boolean; onCancel: () => void; onWiden: () => void;
}) {
  const [seconds, setSeconds] = useState(0);
  const [widened, setWidened] = useState(false);

  useEffect(() => {
    const start = Date.now();
    const id = setInterval(() => setSeconds(Math.floor((Date.now() - start) / 1000)), 500);
    return () => clearInterval(id);
  }, []);

  // Only ask; the scope never widens by itself.
  const ask = !matched && !offline && !widened && scope !== "all" && seconds >= 10;
  const clock = num(lang, `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`);

  return (
    <main class={`screen waiting ${matched ? "is-matched" : ""} ${ask ? "is-asking" : ""}`}>
      <div class="stage">
        <Card t={t} label={t("cardMine")} verified class="mine" />
        <Card t={t} label={t("cardTheirs")} verified class="theirs" />
      </div>

      <div class="waiting-text" role="status">
        <h1 tabIndex={-1}>{matched ? t("found") : t("searching")}</h1>
        {!matched && !ask && <p class="quiet">{offline ? t("reconnecting") : t("searchingHint")}</p>}
      </div>
      {!matched && !ask && <p class="quiet elapsed">{t("elapsed", { t: clock })}</p>}

      <div class="actions">
        {ask && (
          <div class="ask" role="alert">
            <p class="ask-q">{t("nobody")}</p>
            <p class="quiet">{t(scope === "own" ? "keepOwn" : "keepOther")}</p>
            <button class="btn-primary" onClick={() => { setWidened(true); onWiden(); }}>{t("widen")}</button>
          </div>
        )}
        {!matched && <button class="btn-secondary" onClick={onCancel}>{t("cancel")}</button>}
      </div>
    </main>
  );
}
