import { useEffect, useState } from "preact/hooks";

const HIDE_MS = 5_000;

/**
 * Covers the chat when a computer's screenshot keys are pressed, when it is
 * printed, or when the page goes to the background (so the app switcher shows
 * no chat). A web page cannot stop a phone's screenshot, or a photo of the
 * screen: this only makes the easy ways harder.
 */
export function useShield() {
  const [covered, setCovered] = useState(false);
  useEffect(() => {
    let timer = 0;
    const cover = () => {
      setCovered(true);
      clearTimeout(timer);
      timer = window.setTimeout(() => !document.hidden && setCovered(false), HIDE_MS);
    };
    const key = (e: KeyboardEvent) => {
      const s = e.key.toLowerCase();
      // PrintScreen; Cmd+Shift+3, 4, 5 on a Mac; Win+Shift+S. The system may keep
      // the last key to itself, so Cmd or Win with Shift is already enough.
      if (s === "printscreen" || (e.metaKey && e.shiftKey)) cover();
      if ((e.metaKey || e.ctrlKey) && s === "p") e.preventDefault();
    };
    const visible = () => {
      clearTimeout(timer);
      setCovered(document.hidden);
    };
    addEventListener("keydown", key, true);
    addEventListener("keyup", key, true);
    document.addEventListener("visibilitychange", visible);
    return () => {
      clearTimeout(timer);
      removeEventListener("keydown", key, true);
      removeEventListener("keyup", key, true);
      document.removeEventListener("visibilitychange", visible);
    };
  }, []);
  return covered;
}
