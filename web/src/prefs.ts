export type Scope = "own" | "all" | "other";
export type Gender = "" | "man" | "woman"; // "" is not said, or as a wish, anyone
// show: people of other campuses may see mine, if they show theirs.
// checked: the camera check agreed with gender. Only that yes or no is kept, never a picture.
export type Prefs = { scope: Scope; interests: number; gender: Gender; wants: Gender; checked: boolean; show: boolean };

const usual: Prefs = { scope: "all", interests: 0, gender: "", wants: "", checked: false, show: false };
const gender = (v: unknown): Gender => (v === "man" || v === "woman" ? v : "");

// How the page looks. "" follows the phone. public/theme.js applies it.
export type Theme = "" | "light" | "dark";
export function loadTheme(): Theme {
  const v = localStorage.getItem("theme");
  return v === "light" || v === "dark" ? v : "";
}
export function saveTheme(v: Theme) {
  if (v) localStorage.setItem("theme", v);
  else localStorage.removeItem("theme");
  dispatchEvent(new Event("theme"));
}

// Remembered on this device only. Chat messages are never stored.
export function loadPrefs(): Prefs {
  try {
    const p = JSON.parse(localStorage.getItem("prefs") ?? "{}");
    return {
      scope: p.scope === "own" || p.scope === "other" ? p.scope : "all",
      interests: Number.isInteger(p.interests) ? p.interests : 0,
      gender: gender(p.gender), wants: gender(p.wants), checked: p.checked === true && gender(p.gender) !== "", show: p.show === true,
    };
  } catch {
    return usual;
  }
}

export function savePrefs(p: Prefs) {
  localStorage.setItem("prefs", JSON.stringify(p));
}

export function forgetPrefs(): Prefs {
  localStorage.removeItem("prefs");
  return usual;
}
