import { useEffect, useState } from "preact/hooks";
import { Card } from "../Card";
import type { T } from "../i18n";

export function Waiting({ t, startAt, matched, onCancel, onWiden }: {
  t: T; startAt: number; matched: boolean; onCancel: () => void; onWiden: () => void;
}) {
  const [seconds, setSeconds] = useState(startAt);
  const [widened, setWidened] = useState(false);

  useEffect(() => {
    const id = setInterval(() => setSeconds((s) => s + 1), 1000);
    return () => clearInterval(id);
  }, []);

  const ask = !matched && !widened && seconds >= 10;
  const clock = `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;

  return (
    <main class={`screen waiting ${matched ? "is-matched" : ""} ${ask ? "is-asking" : ""}`}>
      <div class="stage">
        <Card t={t} label={t("cardMine")} class="mine" />
        <Card t={t} label={t("cardTheirs")} class="theirs" />
      </div>

      <div class="waiting-text" role="status">
        <h1>{matched ? t("found") : t("searching")}</h1>
        {!matched && !ask && <p class="quiet">{t("searchingHint")}</p>}
      </div>
      {!matched && !ask && <p class="quiet elapsed">{t("elapsed", { t: clock })}</p>}

      <div class="actions">
        {ask && (
          <div class="ask" role="alert">
            <p class="ask-q">{t("nobody")}</p>
            <p class="quiet">{t("keepWaiting")}</p>
            <button class="btn-primary" onClick={() => { setWidened(true); onWiden(); }}>{t("widen")}</button>
          </div>
        )}
        {!matched && <button class="btn-secondary" onClick={onCancel}>{t("cancel")}</button>}
      </div>
    </main>
  );
}
