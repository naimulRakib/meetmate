import { useEffect, useState } from "preact/hooks";
import { requestCode, testLogin, verifyCode, type Result } from "../api";
import { errorKey, type Key, type T } from "../i18n";
import { TopBar } from "../parts";

/** Keep ASCII digits only, accepting Bangla ones. */
const digits = (s: string) =>
  s.replace(/[০-৯]/g, (d) => String(d.charCodeAt(0) - 0x9e6)).replace(/\D/g, "").slice(0, 6);

export function Verify({ t, test, onBack, onDone, onRules }: {
  t: T; test: boolean; onBack: () => void; onDone: () => void; onRules: () => void;
}) {
  const [step, setStep] = useState<"mail" | "code">("mail");
  const [email, setEmail] = useState("");
  const [consent, setConsent] = useState(false);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ key: Key; n?: number } | null>(null);
  const [resendIn, setResendIn] = useState(0);

  useEffect(() => {
    if (resendIn <= 0) return;
    const id = setTimeout(() => setResendIn(resendIn - 1), 1000);
    return () => clearTimeout(id);
  }, [resendIn]);

  useEffect(() => {
    document.querySelector<HTMLInputElement>(step === "code" ? "#code" : "#email")?.focus();
  }, [step]);

  const failed = (r: Result & { ok: false }) =>
    setError({ key: errorKey(r.error), n: r.body.left });

  async function ask(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!email.trim()) return setError({ key: "err_personal_mail" });
    if (!consent) return setError({ key: "err_consent" });
    setBusy(true);
    setError(null);
    const r = await requestCode(email, consent);
    setBusy(false);
    // "wait" means a code went out less than a minute ago: go and type it.
    if (r.ok || r.error === "wait") {
      setStep("code");
      setCode("");
      setResendIn(r.body.retry ?? 60);
    } else failed(r);
  }

  async function type(value: string) {
    const c = digits(value);
    setCode(c);
    if (c.length < 6 || busy) return;
    setBusy(true);
    setError(null);
    const r = await verifyCode(email, c);
    setBusy(false);
    if (r.ok) return onDone();
    setCode("");
    failed(r);
    document.querySelector<HTMLInputElement>("#code")?.focus();
  }

  /** Only on the owner's computer, when TEST_LOGIN is on. */
  async function skip() {
    setBusy(true);
    setError(null);
    const r = await testLogin();
    setBusy(false);
    if (r.ok) onDone();
    else failed(r);
  }

  const problem = error && <p class="error" role="alert" id="problem">{t(error.key, { n: error.n ?? 0 })}</p>;

  if (step === "mail") {
    return (
      <main class="screen page">
        <TopBar t={t} onBack={onBack} />
        <form class="page-form" onSubmit={ask} noValidate>
          <div class="page-body">
            <h1><label for="email">{t("mailTitle")}</label></h1>
            <input id="email" class="field" type="email" inputMode="email" autocomplete="email" autocapitalize="none"
              spellcheck={false} value={email} aria-describedby="mail-hint problem" aria-invalid={!!error}
              onInput={(e) => setEmail(e.currentTarget.value)} />
            <p class="quiet meta" id="mail-hint">{t("mailHint")}</p>
            {problem}
            <button type="button" class="btn-text start" onClick={onRules}>{t("info")}</button>
          </div>
          <div class="actions">
            <label class="check">
              <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.currentTarget.checked)} />
              <span>{t("consent")}</span>
            </label>
            <button class="btn-primary" disabled={busy}>{busy ? t("sending_") : t("sendCode")}</button>
            {test && <button type="button" class="btn-secondary" disabled={busy} onClick={skip}>{t("testLogin")}</button>}
          </div>
        </form>
      </main>
    );
  }

  return (
    <main class="screen page">
      <TopBar t={t} onBack={() => { setStep("mail"); setError(null); }} />
      <div class="page-body">
        <h1><label for="code">{t("codeTitle")}</label></h1>
        {/* The server drops a "+alias", so show where the code really went. */}
        <p class="quiet">{t("codeSentTo", { email: email.trim().toLowerCase().replace(/\+[^@]*@/, "@") })}</p>
        <input id="code" class="field code" type="text" inputMode="numeric" autocomplete="one-time-code"
          aria-label={t("codeLabel")} aria-describedby="problem" aria-invalid={!!error} value={code} readOnly={busy}
          onInput={(e) => {
            type(e.currentTarget.value);
            e.currentTarget.value = digits(e.currentTarget.value);
          }} />
        {busy && <p role="status">{t("checking")}</p>}
        {problem}
        <p class="quiet">{t("spam")}</p>
      </div>
      <div class="actions">
        <button class="btn-secondary" onClick={() => ask()} disabled={busy || resendIn > 0}>{t("resend")}</button>
        {resendIn > 0 && <p class="quiet meta">{t("resendIn", { n: resendIn })}</p>}
        <button class="btn-text start" onClick={() => { setStep("mail"); setError(null); }}>{t("changeMail")}</button>
      </div>
    </main>
  );
}
