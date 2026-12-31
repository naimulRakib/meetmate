// The live connection and the state of the current search or chat.
import { blockPeer, chatUrl, keepPair, me, reportChat, type Result } from "./api";
import type { Reaction } from "./emoji";
import type { Gender, Prefs } from "./prefs";

export type Message = {
  id: string; mine: boolean; text: string; state?: "sending" | "sent"; hidden?: boolean;
  gif?: number; ask?: number; re?: string; warn?: boolean; gone?: boolean; my?: Reaction; their?: Reaction;
};
export type Phase = "off" | "waiting" | "matched" | "chat" | "ended" | "reported" | "blocked" | "underage";
export type Problem = null | "replaced" | "banned" | "warning" | "stopped" | "signedOut" | "closed" | "nopair";

export type ChatState = {
  phase: Phase;
  search: number; // grows with each new search, to restart the waiting screen
  room: string;
  icebreaker: number;
  target: number; // searching only for this pair
  pair: number; // both agreed to talk again
  asked: boolean; // I did
  campus: string; // short name of their campus, from the mail they verified
  peer: Gender; // set only when their camera check agreed with it
  seen: string; // the last of my messages they have seen
  messages: Message[];
  peerAway: boolean;
  typing: boolean;
  offline: boolean;
  restoring: boolean;
  stopping: boolean;
  closingAt: number; // unix seconds; opening hours are over and this chat ends then
  closedEnd: boolean; // it ended for that reason
  problem: Problem;
  reportable: boolean; // an ended chat can be reported for a while
  danger: boolean; // the report was about a threat
  rejected: null | { reason: string; text: string; n: number };
};

const initial: ChatState = {
  phase: "off", search: 0, room: "", icebreaker: 0, target: 0, pair: 0, asked: false, campus: "", peer: "", seen: "", messages: [], peerAway: false, typing: false,
  offline: false, restoring: false, stopping: false, closingAt: 0, closedEnd: false, problem: null, reportable: false, danger: false, rejected: null,
};

const REPORTABLE_MS = 120_000; // as long as the server keeps an ended chat
// A little under what the server allows (8 at once, then 1 a second).
const BURST = 6;
const REFILL_MS = 1_100;
const MEET_MS = 500; // cards touch and open; the chat then fades in (styles.css)

export class Session {
  state: ChatState = initial;
  onChange: (s: ChatState) => void = () => {};

  private ws: WebSocket | null = null;
  private ready = false;
  private wanted = false; // should a socket be open?
  private prefs: Prefs = { scope: "all", interests: 0, gender: "", wants: "", checked: false, show: false };
  private leftRoom = "";
  private attempts = 0;
  private lastHeard = 0;
  private lastTyping = 0;
  private lastSeen = "";
  private refusals = 0;
  private flying = new Set<string>(); // sent on this connection, no answer yet
  private tokens = BURST;
  private filled = 0; // when tokens was last brought up to date
  private timers: Record<string, number> = {};

  constructor() {
    window.addEventListener("online", () => this.wake());
    window.addEventListener("offline", () => this.drop());
    document.addEventListener("visibilitychange", () => document.visibilityState === "visible" && this.wake());
    setInterval(() => {
      // The server speaks at least every 25 s.
      if (this.ready && Date.now() - this.lastHeard > 60_000) this.drop();
    }, 5_000);
  }

  private set(patch: Partial<ChatState>) {
    this.state = { ...this.state, ...patch };
    this.onChange(this.state);
  }

  private later(name: string, ms: number, fn: () => void) {
    clearTimeout(this.timers[name]);
    this.timers[name] = window.setTimeout(fn, ms);
  }

  /** Look for anyone, or with target only for someone from before. */
  search(prefs: Prefs, target = 0) {
    this.prefs = prefs;
    this.wanted = true;
    clearTimeout(this.timers.meet);
    this.set({
      phase: "waiting", search: this.state.search + 1, target, room: "", messages: [], peerAway: false,
      typing: false, problem: null, restoring: false, rejected: null, closingAt: 0, closedEnd: false,
    });
    if (this.ready) this.join();
    else this.open();
  }

  /** Change what the search in progress accepts. */
  widen(to: Partial<Prefs>) {
    this.prefs = { ...this.prefs, ...to };
    this.set({ target: 0 });
    if (this.ready) this.join();
  }

  /** Return to a chat the server is still holding, for example after a reload. */
  resume(prefs: Prefs) {
    this.prefs = prefs;
    this.wanted = true;
    this.set({ ...initial, phase: "chat", restoring: true });
    this.open();
  }

  send(text: string, extra: { gif?: number; ask?: number; re?: string } = {}) {
    const id = Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
    this.set({ messages: [...this.state.messages, { id, mine: true, text, ...extra, state: "sending" }], rejected: null });
    this.flush();
  }

  /** Send what is waiting, in order and no faster than the server takes it. */
  private flush() {
    if (!this.ready || this.state.phase !== "chat") return;
    const now = Date.now();
    this.tokens = Math.min(BURST, this.tokens + (now - this.filled) / REFILL_MS);
    this.filled = now;
    for (const m of this.state.messages) {
      if (m.state !== "sending" || this.flying.has(m.id)) continue;
      if (this.tokens < 1) return this.later("flush", REFILL_MS, () => this.flush());
      this.tokens--;
      this.flying.add(m.id);
      this.transmit({ t: "msg", room: this.state.room, id: m.id, text: m.text, gif: m.gif, ask: m.ask, re: m.re });
    }
  }

  private change(id: string, patch: Partial<Message>) {
    this.set({ messages: this.state.messages.map((m) => (m.id === id ? { ...m, ...patch } : m)) });
  }

  /** React, or take the same reaction back. Needs a connection. */
  react(id: string, on: Reaction) {
    const m = this.state.messages.find((m) => m.id === id);
    if (!m || !this.ready) return;
    const next = m.my === on ? undefined : on;
    this.change(id, { my: next });
    this.transmit({ t: "react", room: this.state.room, id, on: next ?? "" });
  }

  unsend(id: string) {
    if (!this.ready) return;
    this.change(id, { gone: true, text: "", gif: undefined, ask: undefined, my: undefined, their: undefined });
    this.transmit({ t: "unsend", room: this.state.room, id });
  }

  /** The newest message of the other side is on screen. */
  sawNow() {
    const last = this.state.messages.filter((m) => !m.mine).at(-1);
    if (!last || last.id === this.lastSeen || !this.ready || document.hidden) return;
    this.lastSeen = last.id;
    this.transmit({ t: "seen", room: this.state.room, id: last.id });
  }

  typingNow() {
    if (Date.now() - this.lastTyping < 3_000) return;
    this.lastTyping = Date.now();
    this.transmit({ t: "typing", room: this.state.room });
  }

  /** End this chat and look for someone new. */
  next(prefs: Prefs) {
    this.leaveRoom();
    this.search(prefs);
  }

  /** Ask to talk to them again. They learn of it only if they ask too. */
  async again(): Promise<boolean> {
    const { room } = this.state;
    const r = await keepPair(room);
    if (r.ok && room === this.state.room) this.set({ asked: true, pair: r.body.pair ?? this.state.pair });
    return r.ok;
  }

  /** Send a report. The server uses its own copy of the chat. */
  async report(reason: string, note: string, marked = ""): Promise<Result> {
    const r = await reportChat(this.state.room, reason, note, marked);
    if (r.ok) this.done("reported", reason === "threat");
    return r;
  }

  async block(): Promise<Result> {
    const r = await blockPeer(this.state.room);
    if (r.ok) this.done("blocked", false);
    return r;
  }

  private done(phase: Phase, danger: boolean) {
    this.leftRoom = this.state.room;
    this.set({ phase, danger, room: "", messages: [], typing: false, peerAway: false, reportable: false });
  }

  /** Cancel, or go Home: leave whatever we are in and close. */
  stop() {
    this.leaveRoom();
    this.transmit({ t: "cancel" });
    this.wanted = false;
    this.close();
    this.set({ ...initial, search: this.state.search });
  }

  private leaveRoom() {
    if (!this.state.room) return;
    // If we are offline now, this is sent after reconnecting.
    this.leftRoom = this.state.room;
    this.transmit({ t: "next", room: this.state.room });
  }

  private transmit(frame: object) {
    if (this.ready) this.ws!.send(JSON.stringify(frame));
  }

  private join() {
    const { scope, interests, gender, wants, checked, show } = this.prefs;
    this.transmit({ t: "join", scope, interests, gender, wants, checked, show, pair: this.state.target || undefined });
  }

  private open() {
    if (this.ws) return;
    const ws = new WebSocket(chatUrl());
    this.ws = ws;
    this.later("connect", 10_000, () => !this.ready && this.drop());
    ws.onmessage = (e) => {
      this.lastHeard = Date.now();
      this.receive(JSON.parse(e.data));
    };
    ws.onclose = () => this.lost();
  }

  private close() {
    clearTimeout(this.timers.retry);
    clearTimeout(this.timers.connect);
    if (this.ws) {
      this.ws.onclose = this.ws.onmessage = null;
      this.ws.close();
      this.ws = null;
    }
    this.ready = false;
  }

  /** Give up on this socket without waiting for the browser to notice. */
  private drop() {
    if (!this.ws) return;
    this.close();
    this.lost();
  }

  private wake() {
    if (this.wanted && !this.ws) {
      clearTimeout(this.timers.retry);
      this.open();
    }
  }

  private async lost() {
    const wasReady = this.ready;
    this.ws = null;
    this.ready = false;
    if (!this.wanted) return;
    this.set({ offline: true, typing: false });
    if (!wasReady) {
      // The handshake failed: maybe the session is gone.
      const who = await me();
      if (who && !who.verified) return this.fail("signedOut");
      if (!this.wanted || this.ws) return;
    }
    const delay = Math.min(8_000, 500 * 2 ** this.attempts++);
    this.later("retry", delay, () => this.open());
  }

  private fail(problem: Problem) {
    this.wanted = false;
    this.close();
    this.set({ problem, offline: false, restoring: false });
  }

  private receive(f: any) {
    const mine = f.room === this.state.room;
    switch (f.t) {
      case "ready":
        this.ready = true;
        this.attempts = 0;
        this.flying.clear();
        this.lastSeen = "";
        this.tokens = BURST; // the server counts afresh for each connection
        this.filled = Date.now();
        this.set({ offline: false, restoring: false, stopping: false, closingAt: 0 });
        this.onReady(f);
        break;
      case "matched":
        this.set({ phase: "matched", room: f.room, icebreaker: f.icebreaker, pair: f.pair ?? 0, asked: false, campus: f.campus ?? "", peer: f.peer ?? "", seen: "", messages: [], peerAway: false });
        this.later("meet", MEET_MS, () => this.state.phase === "matched" && this.set({ phase: "chat" }));
        break;
      case "msg":
        if (mine) this.set({ messages: [...this.state.messages, { id: f.id, mine: false, text: f.text ?? "", hidden: f.hidden, gif: f.gif, ask: f.ask, re: f.re, warn: f.warn }], typing: false });
        break;
      case "ack":
        this.flying.delete(f.id);
        this.set({ messages: this.state.messages.map((m) => (m.mine && m.id === f.id ? { ...m, state: "sent" } : m)) });
        break;
      case "reject": {
        this.flying.delete(f.id);
        if (f.reason === "rate") { // still ours to send, a little later
          this.tokens = 0;
          this.later("flush", REFILL_MS, () => this.flush());
          break;
        }
        const m = this.state.messages.find((m) => m.mine && m.id === f.id);
        if (!m || f.reason === "noroom") break;
        this.set({
          messages: this.state.messages.filter((x) => x !== m),
          rejected: { reason: f.reason, text: m.text, n: ++this.refusals },
        });
        break;
      }
      case "react":
        if (mine) this.change(f.id, { their: f.on || undefined });
        break;
      case "unsend":
        if (mine) this.change(f.id, { gone: true, text: "", gif: undefined, ask: undefined, warn: false, hidden: false, my: undefined, their: undefined });
        break;
      case "seen":
        if (mine) this.set({ seen: f.id });
        break;
      case "kept":
        if (mine) this.set({ pair: f.pair });
        break;
      case "typing":
        if (!mine) break;
        this.set({ typing: true });
        this.later("typing", 4_000, () => this.set({ typing: false }));
        break;
      case "peer":
        this.set({ peerAway: f.state === "away", typing: false });
        break;
      case "ended":
        if (!mine) break;
        this.set({ closedEnd: f.reason === "closed", closingAt: 0 });
        this.end();
        break;
      case "closing":
        this.set({ closingAt: f.until });
        break;
      case "open":
        this.set({ closingAt: 0 });
        break;
      case "underage":
        this.done("underage", false);
        break;
      case "shutdown":
        if (this.state.phase === "waiting") this.fail("stopped");
        else this.set({ stopping: true });
        break;
      case "replaced":
        this.fail("replaced");
        break;
      case "error":
        if (f.code === "banned") this.fail("banned");
        else if (f.code === "warning") this.fail("warning");
        else if (f.code === "shutting_down") this.fail("stopped");
        else if (f.code === "closed") this.fail("closed");
        else if (f.code === "nopair") this.fail("nopair");
        else if (f.code === "unauthorized") this.fail("signedOut");
        else this.later("join", 1_000, () => this.state.phase === "waiting" && this.join());
        break;
    }
  }

  private onReady(f: any) {
    const { phase } = this.state;
    if (f.state === "chat" && f.room !== this.leftRoom) {
      const history: Message[] = (f.history ?? []).map((m: any) => ({
        id: m.id, mine: m.mine, text: m.text, state: m.mine ? "sent" : undefined, hidden: m.hidden,
        gif: m.gif, ask: m.ask, re: m.re, warn: m.warn, gone: m.gone, my: m.my, their: m.their,
      }));
      const unsent = this.state.room === f.room
        ? this.state.messages.filter((m) => m.state === "sending" && !history.some((h) => h.mine && h.id === m.id))
        : [];
      this.set({
        phase: "chat", room: f.room, icebreaker: f.icebreaker, peerAway: !!f.peerAway, pair: f.pair ?? 0, campus: f.campus ?? "", peer: f.peer ?? "", seen: f.seen ?? "",
        messages: [...history, ...unsent],
      });
      // Same ids again, so the server never shows one twice.
      this.flush();
      return;
    }
    if (f.state === "chat") this.transmit({ t: "next", room: f.room });
    if (phase === "waiting") this.join();
    else if (phase === "chat" || phase === "matched") this.end();
  }

  private end() {
    this.later("report", REPORTABLE_MS, () => this.set({ reportable: false }));
    this.set({
      phase: "ended", typing: false, peerAway: false, restoring: false, reportable: !!this.state.room,
      messages: this.state.messages.filter((m) => m.state !== "sending"),
    });
  }
}
