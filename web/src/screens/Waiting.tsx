import { useEffect, useState } from "preact/hooks";
import { pairName } from "../again";
import { Card } from "../Card";
import { num, type Lang, type T } from "../i18n";
import { Invite } from "../invite";
import type { Prefs } from "../prefs";

export function Waiting({ t, lang, prefs, target, matched, offline, onCancel, onWiden }: {
  t: T; lang: Lang; prefs: Prefs; target: number; matched: boolean; offline: boolean; onCancel: () => void; onWiden: (to: Partial<Prefs>) => void;
}) {
  const [seconds, setSeconds] = useState(0);
  const [wide, setWide] = useState({ scope: prefs.scope === "all", wants: !prefs.wants });
  const [since, setSince] = useState(0); // when the search was last widened

  useEffect(() => {
    const start = Date.now();
    const id = setInterval(() => setSeconds(Math.floor((Date.now() - start) / 1000)), 500);
    return () => clearInterval(id);
  }, []);

  // Only ask, one thing at a time; nothing widens by itself.
  const narrow = target ? "target" : !wide.scope ? "scope" : !wide.wants ? "wants" : null;
  const ask = !matched && !offline && narrow !== null && seconds - since >= 10;
  function widen() {
    setSince(seconds);
    if (narrow === "target") return onWiden({}); // anyone, as the preferences say
    setWide({ ...wide, [narrow!]: true });
    onWiden(narrow === "scope" ? { scope: "all" } : { wants: "" });
  }
  const clock = num(lang, `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`);

  return (
    <main class={`screen waiting ${matched ? "is-matched" : ""} ${ask ? "is-asking" : ""}`}>
      <div class="stage">
        <Card t={t} label={t("cardMine")} verified class="mine" />
        <Card t={t} label={t("cardTheirs")} verified class="theirs" />
      </div>

      <div class="waiting-text" role="status">
        <h1 tabIndex={-1}>{matched ? t("found") : target ? t("againFor", { name: pairName(lang, target) }) : t("searching")}</h1>
        {!matched && !ask && <p class="quiet">{offline ? t("reconnecting") : t(target ? "againForHint" : "searchingHint")}</p>}
      </div>
      {!matched && !ask && <p class="quiet elapsed">{t("elapsed", { t: clock })}</p>}

      {!matched && !ask && <Invite t={t} />}
      <div class="actions">
        {ask && (
          <div class="ask" role="alert">
            <p class="ask-q">{t(narrow === "target" ? "againNobody" : narrow === "scope" ? "nobody" : "nobodyLike")}</p>
            <p class="quiet">{t(narrow === "target" ? "againKeep" : narrow === "wants" ? "keepWish" : prefs.scope === "own" ? "keepOwn" : "keepOther")}</p>
            <button class="btn-primary" onClick={widen}>{t(narrow === "target" ? "findNew" : narrow === "scope" ? "widen" : "widenWish")}</button>
          </div>
        )}
        {!matched && <button class="btn-secondary" onClick={onCancel}>{t("cancel")}</button>}
      </div>
    </main>
  );
}
