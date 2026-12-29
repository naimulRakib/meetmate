import { CheckIcon } from "./icons";
import type { T } from "./i18n";

/** A student ID card with the name line left blank. */
export function Card({ t, label, class: cls = "" }: { t: T; label: string; class?: string }) {
  return (
    <div class={`card ${cls}`} role="img" aria-label={label}>
      <span class="card-slot" />
      <span class="card-brand">MeetMate</span>
      <span class="card-photo">
        <span class="card-stamp"><CheckIcon />{t("stamp")}</span>
      </span>
      <span class="card-field">
        <span class="card-key">{t("cardName")}</span>
        <span class="card-value" />
      </span>
      <span class="card-field">
        <span class="card-key">{t("cardCampus")}</span>
        <span class="card-value">{t("cardVerified")}</span>
      </span>
    </div>
  );
}
