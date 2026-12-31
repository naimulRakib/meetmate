import { useEffect, useRef, useState } from "preact/hooks";
import type { Result } from "../api";
import { EmergencyList } from "../emergency";
import type { Key, Lang, T } from "../i18n";

const reasons = ["harassment", "threat", "obscene", "under18", "spam", "other"] as const;

/** The bottom sheet with Block and Report. */
export function SafetySheet({ t, lang, start, marked, onClose, onBlock, onReport }: {
  t: T; lang: Lang; start: "menu" | "report"; marked?: string; onClose: () => void;
  onBlock: () => Promise<Result>; onReport: (reason: string, note: string) => Promise<Result>;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [step, setStep] = useState(start);
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Key | null>(null);

  useEffect(() => dialog.current!.showModal(), []);

  async function run(action: () => Promise<Result>) {
    setBusy(true);
    setError(null);
    const r = await action();
    // On success the chat screen goes away, and the sheet with it.
    if (r.ok) return;
    setBusy(false);
    const known = ["report_expired", "already_reported", "report_limit", "network"];
    setError(`err_${known.includes(r.error) ? r.error : "server"}` as Key);
  }

  function submit(e: Event) {
    e.preventDefault();
    if (!reason) return setError("pickReason");
    run(() => onReport(reason, note.trim()));
  }

  return (
    <dialog ref={dialog} class="sheet" aria-labelledby="sheet-title" onClose={onClose}>
      {step === "menu" ? (
        <>
          <h2 id="sheet-title">{t("safety")}</h2>
          <button class="choice-row" disabled={busy} onClick={() => run(onBlock)}>
            <strong>{t("block")}</strong><span class="quiet meta">{t("blockHint")}</span>
          </button>
          <button class="choice-row" onClick={() => { setStep("report"); setError(null); }}>
            <strong>{t("report")}</strong><span class="quiet meta">{t("reportHint")}</span>
          </button>
          {error && <p class="error" role="alert">{t(error)}</p>}
          <h3>{t("emergency")}</h3>
          <EmergencyList t={t} lang={lang} />
          <button class="btn-secondary" onClick={() => dialog.current!.close()}>{t("close")}</button>
        </>
      ) : (
        <form onSubmit={submit}>
          <fieldset class="group first">
            <legend id="sheet-title">{t("reportWhy")}</legend>
            {reasons.map((r) => (
              <label class="row" key={r}>
                <input type="radio" name="reason" checked={reason === r} onChange={() => { setReason(r); setError(null); }} />
                {t(`reason_${r}`)}
              </label>
            ))}
          </fieldset>
          <label for="note">{t("note")}</label>
          <textarea id="note" class="field area" maxLength={300} rows={3} value={note} dir="auto"
            onInput={(e) => setNote(e.currentTarget.value)} />
          <p class="quiet meta count">{t("noteCount", { n: [...note].length })}</p>
          <div class="sheet-actions">
            {marked && <p>{t("reportMarked")} <q class="quoted">{marked}</q></p>}
            <p>{t("reportSees")}</p>
            {error && <p class="error" role="alert">{t(error)}</p>}
            <button class="btn-primary" disabled={busy}>{busy ? t("sending_") : t("sendReport")}</button>
            <button type="button" class="btn-secondary" onClick={() => dialog.current!.close()}>{t("close")}</button>
          </div>
        </form>
      )}
    </dialog>
  );
}
