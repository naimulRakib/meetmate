import { useEffect, useRef, useState } from "preact/hooks";
import type { Key, T } from "../i18n";
import type { Gender } from "../prefs";
import type { Outcome, Step } from "./check";

type View = { at: "intro" | "starting" } | { at: "watching"; step: Step } | { at: "done"; outcome: Outcome } | { at: "failed"; why: Key };

const reasons: Record<string, Key> = {
  NotAllowedError: "face_denied", NotFoundError: "face_none", OverconstrainedError: "face_none", NotReadableError: "face_busy",
};

/**
 * Optional: compares what someone said ("man" or "woman") with a guess from
 * their camera. The picture never leaves this page and is never kept. When both
 * agree, the person gets a tick that the other side of a chat can see.
 */
export function FaceCheck({ t, claimed, onMatch }: { t: T; claimed: Exclude<Gender, "">; onMatch: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const video = useRef<HTMLVideoElement>(null);
  const run = useRef<AbortController | null>(null);
  const [view, setView] = useState<View>({ at: "intro" });

  const stop = () => run.current?.abort();

  // The camera never stays on in a hidden tab or after leaving this screen.
  useEffect(() => {
    const hidden = () => { if (document.hidden && run.current) dialog.current?.close(); };
    document.addEventListener("visibilitychange", hidden);
    return () => { document.removeEventListener("visibilitychange", hidden); stop(); };
  }, []);

  async function start() {
    stop();
    const mine = run.current = new AbortController();
    const show = (v: View) => { if (!mine.signal.aborted) setView(v); };
    let camera: MediaStream | undefined;
    const off = () => {
      camera?.getTracks().forEach((track) => track.stop());
      if (video.current && video.current.srcObject === camera) video.current.srcObject = null;
    };
    // Browsers hide the camera on plain http, except on localhost.
    if (!navigator.mediaDevices?.getUserMedia) return show({ at: "failed", why: "face_http" });
    show({ at: "starting" });
    try {
      camera = await navigator.mediaDevices.getUserMedia({ audio: false, video: { facingMode: "user", width: { ideal: 640 }, height: { ideal: 480 } } });
    } catch (e) {
      return show({ at: "failed", why: reasons[(e as Error).name] ?? "face_failed" });
    }
    if (mine.signal.aborted) return off();
    mine.signal.addEventListener("abort", off);
    try {
      const el = video.current!;
      el.srcObject = camera;
      await el.play();
      const face = await import("./check");
      const outcome = await face.check(el, claimed, (step) => show({ at: "watching", step }), mine.signal);
      show({ at: "done", outcome });
    } catch {
      show({ at: "failed", why: "face_failed" });
    } finally {
      mine.abort(); // camera off, last frame wiped
    }
  }

  const close = () => dialog.current?.close();
  const live = view.at === "starting" || view.at === "watching";
  const said = t(`gender_${claimed}`);
  return (
    <>
      <button type="button" class="btn-text start" onClick={() => { setView({ at: "intro" }); dialog.current?.showModal(); }}>{t("faceOpen")}</button>
      <dialog ref={dialog} class="sheet face" aria-labelledby="face-title" onClose={() => {
        stop();
        run.current = null;
        // The tick replaces this button, so it is given once the result was read.
        if (view.at === "done" && view.outcome === "match") onMatch();
        setView({ at: "intro" });
      }}>
        <h2 id="face-title" tabIndex={-1} autofocus>{t("faceTitle")}</h2>
        {view.at === "intro" && (
          <>
            <p>{t("faceWhat")}</p>
            <p>{t("facePrivate")}</p>
            <p class="quiet">{t("faceLimits", { mb: 4, who: said })}</p>
          </>
        )}
        <video ref={video} class="face-view" hidden={!live} muted playsInline aria-label={t("faceVideo")} />
        <p class="face-say" role="status">
          {view.at === "starting" && t("faceStarting")}
          {view.at === "watching" && t(`face_step_${view.step}`)}
          {view.at === "done" && t(`face_${view.outcome}`, { said })}
          {view.at === "failed" && t(view.why)}
        </p>
        {view.at === "done" && view.outcome === "match" && <p>{t("faceTick")}</p>}
        {view.at === "done" && <p class="quiet">{t("faceAfter")}</p>}
        <div class="sheet-actions">
          {view.at === "intro" && <button type="button" class="btn-primary" onClick={start}>{t("faceStart")}</button>}
          {(view.at === "failed" || (view.at === "done" && view.outcome !== "match")) && (
            <button type="button" class="btn-primary" onClick={start}>{t("faceAgain")}</button>
          )}
          <button type="button" class="btn-secondary" onClick={close}>{live ? t("faceStop") : t("faceClose")}</button>
        </div>
      </dialog>
    </>
  );
}
