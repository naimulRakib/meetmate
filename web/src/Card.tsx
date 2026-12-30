import { CheckIcon } from "./icons";
import type { T } from "./i18n";

/** A student ID card with the name line left blank. On Home the visitor may not
 *  be verified yet, so the stamp there only says who the app is for. */
export function Card({ t, label, verified, class: cls = "" }: {
  t: T; label: string; verified?: boolean; class?: string;
}) {
  return (
    <div class={`card ${cls}`} role="img" aria-label={label}>
      <span class="card-slot" />
      <span class="card-brand">MeetMate</span>
      <span class="card-photo">
        <span class="card-stamp">
          {verified ? <><CheckIcon />{t("stamp")}</> : <span class="card-stamp-big">{t("stampAdults")}</span>}
        </span>
      </span>
      <span class="card-field">
        <span class="card-key">{t("cardName")}</span>
        <span class="card-value" />
      </span>
      <span class="card-field">
        <span class="card-key">{t("cardCampus")}</span>
        <span class="card-value">{t("cardCampusValue")}</span>
      </span>
    </div>
  );
}
