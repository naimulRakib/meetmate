export type Ban = {
  reason: string; kind: "ban" | "auto" | "hold"; until: number; forever: boolean;
  appeal: "" | "open" | "rejected" | "accepted"; canAppeal: boolean;
};
export type Operator = { name: string; email: string };
/** Someone who agreed to talk again; at is when they last did, waiting if they look for you now. */
export type Pair = { id: number; at: number; waiting: boolean };
export type Me = {
  verified: boolean; campus?: string; pairs?: Pair[]; inChat?: boolean; online?: number; restriction?: Ban; warning?: string;
  opensAt?: number; timeZone?: string; operator?: Operator; testLogin?: boolean; socket?: string; // opensAt is set only while closed
};
export type Result = { ok: true; body: any } | { ok: false; error: string; body: any };

async function call(method: string, path: string, data?: unknown): Promise<Result> {
  try {
    const res = await fetch(path, {
      method,
      headers: data ? { "Content-Type": "application/json" } : undefined,
      body: data ? JSON.stringify(data) : undefined,
      signal: AbortSignal.timeout(30_000),
    });
    const body = await res.json().catch(() => ({}));
    return res.ok ? { ok: true, body } : { ok: false, error: body.error ?? "server", body };
  } catch {
    return { ok: false, error: "network", body: {} };
  }
}

/** Where chat connections go when people are spread over several servers. */
let chatAddress = "";
export const chatUrl = () => `${chatAddress || `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}`}/ws`;

export async function me(): Promise<Me | null> {
  const r = await call("GET", "/api/me");
  if (!r.ok) return null;
  chatAddress = (r.body as Me).socket ?? "";
  return r.body as Me;
}

export const requestCode = (email: string, consent: boolean) => call("POST", "/api/otp/request", { email, consent });
export const verifyCode = (email: string, code: string) => call("POST", "/api/otp/verify", { email, code });
export const testLogin = () => call("POST", "/api/test-login");
export const deleteData = () => call("DELETE", "/api/me");
export const reportChat = (room: string, reason: string, note: string, marked: string) =>
  call("POST", "/api/report", { room, reason, note, marked });
export const blockPeer = (room: string) => call("POST", "/api/block", { room });
export const keepPair = (room: string) => call("POST", "/api/keep", { room });
export const dropPair = (pair: number) => call("POST", "/api/pair/drop", { pair });
export const sendAppeal = (text: string) => call("POST", "/api/appeal", { text });
export const warningSeen = () => call("POST", "/api/warning/seen", {});
