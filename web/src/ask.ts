// The rapid-fire questions, from the same file as the server. See internal/ask.
import list from "../../internal/ask/questions.json";
import type { Lang, T } from "./i18n";

export const SKIP = 1;
export const categories = list;
export const askCount = (c: number) => list[c].ask.length;
export const askNumber = (c: number, i: number) => (c + 1) * 100 + i + 1;

export function askText(t: T, lang: Lang, n: number) {
  if (n === SKIP) return t("skipped");
  return list[Math.floor(n / 100) - 1]?.ask[(n % 100) - 1]?.[lang === "bn" ? 0 : 1] ?? "";
}
export const askCategory = (lang: Lang, n: number) => list[Math.floor(n / 100) - 1]?.[lang] ?? "";
