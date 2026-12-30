// The numbers come from one file: config/emergency.json. Edit it, then restart.
import list from "../../config/emergency.json";
import type { Lang, T } from "./i18n";
import { num } from "./i18n";
import { PhoneIcon } from "./icons";

export const emergency = list;

/** Rows that start a call. */
export function EmergencyList({ t, lang }: { t: T; lang: Lang }) {
  return (
    <ul class="calls">
      {list.map((e) => (
        <li key={e.number}>
          <a href={`tel:${e.number}`} aria-label={`${t("callNumber", { number: num(lang, e.number) })}: ${e[lang]}`}>
            <PhoneIcon />
            <span class="call-number">{num(lang, e.number)}</span>
            <span>{e[lang]}</span>
          </a>
        </li>
      ))}
    </ul>
  );
}
