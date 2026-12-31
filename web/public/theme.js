// Sets light or dark before the page is drawn, so nothing flashes. The choice is
// "light", "dark" or nothing, which follows the phone.
(() => {
  const system = matchMedia("(prefers-color-scheme: dark)");
  const apply = () => {
    let choice = null;
    try { choice = localStorage.getItem("theme"); } catch { /* storage is off */ }
    const dark = choice ? choice === "dark" : system.matches;
    document.documentElement.dataset.theme = dark ? "dark" : "light";
    document.querySelector('meta[name="theme-color"]').content = dark ? "#0E1614" : "#F7F9F8";
  };
  apply();
  system.addEventListener?.("change", apply);
  addEventListener("theme", apply); // from Settings
  addEventListener("storage", apply); // from another tab
})();
