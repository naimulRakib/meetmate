import { useState } from "preact/hooks";
import type { T } from "./i18n";
import { ShareIcon } from "./icons";

/** Copy without the clipboard API, which browsers offer only over https. */
function copyOldWay(text: string) {
  const box = document.createElement("textarea");
  box.value = text;
  box.style.cssText = "position:fixed;opacity:0;font-size:16px";
  document.body.append(box);
  box.select();
  const ok = document.execCommand("copy");
  box.remove();
  return ok;
}

/** Shares the plain address. It carries nothing about who sent it. */
export function Invite({ t }: { t: T }) {
  const [state, setState] = useState<"" | "inviteCopied" | "inviteFailed">("");
  const url = location.origin;

  async function invite() {
    setState("");
    const text = t("inviteText");
    if (navigator.share) {
      try {
        return await navigator.share({ text, url });
      } catch (e) {
        if ((e as Error).name === "AbortError") return; // closed the menu
      }
    }
    const all = `${text}\n${url}`;
    const copied = await (navigator.clipboard?.writeText(all).then(() => true, () => false) ?? false);
    setState(copied || copyOldWay(all) ? "inviteCopied" : "inviteFailed");
  }

  return (
    <div class="invite">
      <button type="button" class="btn-text start" onClick={invite}><ShareIcon />{t("invite")}</button>
      <p class="quiet meta" role="status">{state && t(state)} {state === "inviteFailed" && <span class="link">{url}</span>}</p>
    </div>
  );
}
