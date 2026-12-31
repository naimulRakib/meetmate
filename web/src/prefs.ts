export type Scope = "own" | "all" | "other";
export type Gender = "" | "man" | "woman"; // "" is not said, or as a wish, anyone
// checked: the camera check agreed with gender. Only that yes or no is kept, never a picture.
export type Prefs = { scope: Scope; interests: number; gender: Gender; wants: Gender; checked: boolean };

const usual: Prefs = { scope: "all", interests: 0, gender: "", wants: "", checked: false };
const gender = (v: unknown): Gender => (v === "man" || v === "woman" ? v : "");

// Remembered on this device only. Chat messages are never stored.
export function loadPrefs(): Prefs {
  try {
    const p = JSON.parse(localStorage.getItem("prefs") ?? "{}");
    return {
      scope: p.scope === "own" || p.scope === "other" ? p.scope : "all",
      interests: Number.isInteger(p.interests) ? p.interests : 0,
      gender: gender(p.gender), wants: gender(p.wants), checked: p.checked === true && gender(p.gender) !== "",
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
