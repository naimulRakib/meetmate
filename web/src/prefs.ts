export type Scope = "own" | "all" | "other";
export type Prefs = { scope: Scope; interests: number };

// Remembered on this device only. Chat messages are never stored.
export function loadPrefs(): Prefs {
  try {
    const p = JSON.parse(localStorage.getItem("prefs") ?? "{}");
    return {
      scope: p.scope === "own" || p.scope === "other" ? p.scope : "all",
      interests: Number.isInteger(p.interests) ? p.interests : 0,
    };
  } catch {
    return { scope: "all", interests: 0 };
  }
}

export function savePrefs(p: Prefs) {
  localStorage.setItem("prefs", JSON.stringify(p));
}
