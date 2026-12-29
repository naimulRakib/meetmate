import { useEffect, useState } from "preact/hooks";
import { Chat, type ChatDemo } from "./screens/Chat";
import { Home } from "./screens/Home";
import { Waiting } from "./screens/Waiting";
import { translator, type Lang } from "./i18n";

type Screen = "home" | "waiting" | "chat";

// Design step: URL parameters pick a fake state for review and screenshots.
//   ?screen=home|waiting|chat  &lang=bn|en  &online=132
//   &elapsed=12 (waiting)  &matched=1 (cards touching)  &demo=new|typing|ending|left|blocked (chat)
const params = new URLSearchParams(location.search);

/** Keep the app inside the visible area, so the input stays above the phone keyboard. */
function useVisibleViewport() {
  useEffect(() => {
    const vv = window.visualViewport;
    if (!vv) return;
    const apply = () => {
      const root = document.documentElement.style;
      root.setProperty("--app-h", `${vv.height}px`);
      root.setProperty("--app-top", `${vv.offsetTop}px`);
    };
    apply();
    vv.addEventListener("resize", apply);
    vv.addEventListener("scroll", apply);
    return () => {
      vv.removeEventListener("resize", apply);
      vv.removeEventListener("scroll", apply);
    };
  }, []);
}

export function App() {
  const [lang, setLang] = useState<Lang>(
    () => ((params.get("lang") ?? localStorage.getItem("lang")) === "en" ? "en" : "bn"),
  );
  const [screen, setScreen] = useState<Screen>((params.get("screen") as Screen) || "home");
  const [matched, setMatched] = useState(params.has("matched"));
  const t = translator(lang);
  useVisibleViewport();

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  // Fake matching: found after 4 s, then the cards meet and open (timings in styles.css).
  const held = params.has("elapsed") || params.has("matched");
  useEffect(() => {
    if (screen !== "waiting" || held) return;
    const id = matched
      ? setTimeout(() => setScreen("chat"), 500)
      : setTimeout(() => setMatched(true), 4000);
    return () => clearTimeout(id);
  }, [screen, matched]);

  function go(next: Screen) {
    setMatched(false);
    setScreen(next);
  }

  function toggleLang() {
    const next: Lang = lang === "bn" ? "en" : "bn";
    localStorage.setItem("lang", next);
    setLang(next);
  }

  if (screen === "waiting") {
    return (
      <Waiting t={t} startAt={Number(params.get("elapsed") ?? 0)} matched={matched}
        onCancel={() => go("home")} onWiden={() => setMatched(true)} />
    );
  }
  if (screen === "chat") {
    return (
      <Chat t={t} lang={lang} demo={(params.get("demo") as ChatDemo) || "live"}
        onNext={() => go("waiting")} onHome={() => go("home")} />
    );
  }
  return <Home t={t} online={Number(params.get("online") ?? 0)} onStart={() => go("waiting")} onLang={toggleLang} />;
}
