export type Me = { verified: boolean; inChat?: boolean; online?: number };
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

export async function me(): Promise<Me | null> {
  const r = await call("GET", "/api/me");
  return r.ok ? (r.body as Me) : null;
}

export const requestCode = (email: string, consent: boolean) => call("POST", "/api/otp/request", { email, consent });
export const verifyCode = (email: string, code: string) => call("POST", "/api/otp/verify", { email, code });
export const deleteData = () => call("DELETE", "/api/me");
