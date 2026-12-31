import { useEffect, useRef, useState } from "preact/hooks";
import { dropPair, me, warningSeen, type Me } from "./api";
import { num, translator, type Lang } from "./i18n";
import { Notice } from "./parts";
import { forgetPrefs, loadPrefs, savePrefs, type Prefs } from "./prefs";
import { Chat } from "./screens/Chat";
import { Home } from "./screens/Home";
import { Info, type InfoPage } from "./screens/Info";
import { Preferences } from "./screens/Preferences";
import { Settings } from "./screens/Settings";
import { Banned, Done, Underage, Warning } from "./screens/Standing";
import { Verify } from "./screens/Verify";
import { Waiting } from "./screens/Waiting";
import { Session } from "./session";

type Screen = "home" | "verify" | "prefs" | "settings" | "talk";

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
  const [lang, setLang] = useState<Lang>(() => (localStorage.getItem("lang") === "en" ? "en" : "bn"));
  const [screen, setScreen] = useState<Screen>("home");
  const [who, setWho] = useState<Me | null>(null);
  const [prefs, setPrefs] = useState<Prefs>(loadPrefs);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<"" | "deleted" | "deletedBanned">("");
  const [offline, setOffline] = useState(false);
  const [info, setInfo] = useState<InfoPage | null>(null); // shown over whatever is open
  const tabs = useRef<BroadcastChannel | null>(null);
  const session = useRef<Session>(null as unknown as Session);
  session.current ??= new Session();
  const [chat, setChat] = useState(session.current.state);
  const t = translator(lang);
  useVisibleViewport();

  useEffect(() => {
    session.current.onChange = setChat;
    me().then((m) => {
      setWho(m);
      if (m?.inChat) {
        setScreen("talk");
        session.current.resume(loadPrefs());
      }
    });
  }, []);

  // On Home, keep asking: while closed, so it opens by itself, and with people
  // from before, to show when one of them is waiting.
  const watch = screen === "home" && (who?.opensAt ? 30_000 : who?.pairs ? 10_000 : 0);
  useEffect(() => {
    if (!watch) return;
    const id = setInterval(() => !document.hidden && me().then((m) => m && setWho(m)), watch);
    return () => clearInterval(id);
  }, [watch]);

  // Matching was refused because of the hour: say so on Home.
  useEffect(() => {
    if (chat.problem !== "closed") return;
    session.current.stop();
    setScreen("home");
    me().then(setWho);
  }, [chat.problem]);

  // A ban or warning closes the chat; show why, in every tab of this browser.
  useEffect(() => {
    if (chat.problem !== "banned" && chat.problem !== "warning") return;
    session.current.stop();
    setScreen("home");
    me().then((m) => {
      setWho(m);
      tabs.current?.postMessage("standing");
    });
  }, [chat.problem]);

  useEffect(() => {
    const channel = (tabs.current = new BroadcastChannel("meetmate"));
    const check = () => me().then((m) => {
      if (!m) return;
      setWho(m);
      if (m.restriction) {
        session.current.stop();
        setScreen((s) => (s === "settings" ? s : "home"));
      }
    });
    channel.onmessage = check;
    const visible = () => document.visibilityState === "visible" && check();
    document.addEventListener("visibilitychange", visible);
    return () => {
      channel.close();
      document.removeEventListener("visibilitychange", visible);
    };
  }, []);

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  // Tell screen reader and keyboard users where they are now.
  const view = info ?? (who?.restriction ? "banned" : who?.warning ? "warning"
    : screen === "talk" ? (chat.problem ?? (chat.phase === "matched" ? "waiting" : chat.phase)) : screen);
  useEffect(() => {
    document.querySelector<HTMLElement>("h1[tabindex]")?.focus({ preventScroll: true });
  }, [view]);

  function changeLang(next: Lang) {
    localStorage.setItem("lang", next);
    setLang(next);
  }
  function changePrefs(p: Prefs) {
    savePrefs(p);
    setPrefs(p);
  }
  function search(target = 0) {
    setScreen("talk");
    session.current.search(loadPrefs(), target);
  }
  function goHome() {
    session.current.stop();
    setScreen("home");
    me().then(setWho);
  }
  async function start(target = 0) {
    setNotice("");
    setOffline(false);
    setBusy(true);
    const m = await me();
    setBusy(false);
    setWho(m);
    if (!m) setOffline(true);
    else if (m.restriction || m.warning) return; // their page takes over
    else if (m.verified && m.opensAt) return; // Home says when
    else if (m.verified) search(target); // one tap for returning users
    else setScreen("verify");
  }

  if (info) {
    return <Info t={t} lang={lang} operator={who?.operator} page={info} onOpen={setInfo}
      onBack={() => setInfo(info === "menu" || screen !== "home" ? null : "menu")} />;
  }
  if (screen === "verify") {
    return <Verify t={t} test={!!who?.testLogin} onBack={goHome} onRules={() => setInfo("menu")}
      onDone={async () => {
        const m = await me(); // the same mail is the same pass, ban and all
        setWho(m ?? { verified: true });
        setScreen(m?.restriction || m?.warning || m?.opensAt ? "home" : "prefs");
      }} />;
  }
  if (screen === "prefs") {
    return <Preferences t={t} lang={lang} campus={who?.campus} prefs={prefs} onChange={changePrefs} onBack={goHome} onStart={() => search()} />;
  }
  if (screen === "settings") {
    return (
      <Settings t={t} lang={lang} operator={who?.operator} verified={!!who?.verified} campus={who?.campus} pairs={who?.pairs ?? []} prefs={prefs} onPrefs={changePrefs}
        onLang={changeLang} onBack={goHome} onInfo={setInfo}
        onDrop={async (id) => { await dropPair(id); setWho((await me()) ?? who); }}
        onDeleted={(banned) => {
          setPrefs(forgetPrefs());
          setNotice(banned ? "deletedBanned" : "deleted");
          setWho({ ...who, verified: false, campus: undefined, pairs: undefined, restriction: undefined, warning: undefined });
          setScreen("home");
        }} />
    );
  }
  if (who?.restriction) {
    return <Banned t={t} lang={lang} ban={who.restriction} onRefresh={() => me().then((m) => m && setWho(m))}
      onSettings={() => setScreen("settings")} onInfo={() => setInfo("menu")}
      onLang={() => changeLang(lang === "bn" ? "en" : "bn")} />;
  }
  if (who?.warning) {
    return <Warning t={t} reason={who.warning} busy={busy} onRules={() => setInfo("rules")}
      onSeen={async () => {
        setBusy(true);
        await warningSeen();
        setWho((await me()) ?? who);
        setBusy(false);
      }} />;
  }
  if (screen === "talk" && (chat.phase === "reported" || chat.phase === "blocked")) {
    return <Done t={t} lang={lang} kind={chat.phase} danger={chat.danger} onNext={() => session.current.next(loadPrefs())} onHome={goHome} />;
  }
  if (screen === "talk" && chat.phase === "underage") {
    return <Underage t={t} onHome={goHome} onRules={() => setInfo("rules")} />;
  }
  if (screen === "talk" && chat.problem === "replaced") {
    return <Notice title={t("replacedTitle")} hint={t("replacedHint")} action={t("useHere")}
      onAction={async () => ((await me())?.inChat ? session.current.resume(loadPrefs()) : search())} />;
  }
  if (screen === "talk" && chat.problem === "stopped") {
    return <Notice title={t("stoppedTitle")} hint={t("stoppedHint")} action={t("home")} onAction={goHome} />;
  }
  if (screen === "talk" && chat.problem === "nopair") {
    return <Notice title={t("nopairTitle")} hint={t("nopairHint")} action={t("findNew")} onAction={() => search()} />;
  }
  if (screen === "talk" && chat.problem === "signedOut") {
    return <Notice title={t("signedOutTitle")} hint={t("signedOutHint")} action={t("verifyAgain")}
      onAction={() => { session.current.stop(); setScreen("verify"); }} />;
  }
  if (screen === "talk" && (chat.phase === "waiting" || chat.phase === "matched")) {
    return (
      <Waiting key={chat.search} t={t} lang={lang} prefs={prefs} target={chat.target} matched={chat.phase === "matched"}
        offline={chat.offline} onCancel={goHome} onWiden={(to) => session.current.widen(to)} />
    );
  }
  if (screen === "talk" && chat.phase !== "off") {
    return (
      <Chat key={chat.search} t={t} lang={lang} chat={chat}
        onSend={(text, extra) => session.current.send(text, extra)} onReact={(id, on) => session.current.react(id, on)}
        onUnsend={(id) => session.current.unsend(id)} onSeen={() => session.current.sawNow()} onTyping={() => session.current.typingNow()}
        onAgain={() => session.current.again()}
        onNext={() => session.current.next(loadPrefs())} onHome={goHome}
        onBlock={() => session.current.block()} onReport={(reason, note, marked) => session.current.report(reason, note, marked)} />
    );
  }
  return (
    <Home t={t} lang={lang} pairs={who?.pairs ?? []} online={who?.online ?? 0} busy={busy} verified={!!who?.verified} operator={who?.operator}
      closed={who?.opensAt ? num(lang, new Date(who.opensAt * 1000).toLocaleString(lang === "bn" ? "bn-BD" : "en-GB",
        { timeZone: who.timeZone, day: "numeric", month: "long", hour: "numeric", minute: "2-digit", hourCycle: "h23" })) : ""} message={notice && t(notice)}
      error={offline ? t("err_network") : ""} onStart={start}
      onLang={() => changeLang(lang === "bn" ? "en" : "bn")} onSettings={() => setScreen("settings")}
      onInfo={() => setInfo("menu")} />
  );
}
