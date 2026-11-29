import "server-only";

const API_URL = process.env.API_URL ?? "http://127.0.0.1:8080";

export type ApiResult<T> =
  | { ok: true; status: number; data: T }
  | { ok: false; status: number; error: string; problems: string[] };

type Options = {
  method?: string;
  token?: string;
  body?: unknown;
  form?: FormData;
  // The visitor's X-Forwarded-For chain. The API limits reports, sign-ins and
  // sign-ups per client, and without this every visitor would look like this server.
  forwardedFor?: string | null;
};

// Every call goes to the Go API uncached: it alone decides what is public.
export async function api<T = unknown>(path: string, opts: Options = {}): Promise<ApiResult<T>> {
  const headers: Record<string, string> = {};
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`;
  if (opts.forwardedFor) headers["X-Forwarded-For"] = opts.forwardedFor;
  let body: BodyInit | undefined;
  if (opts.form) {
    body = opts.form;
  } else if (opts.body !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(opts.body);
  }
  let res: Response;
  try {
    res = await fetch(`${API_URL}/api/v1${path}`, {
      method: opts.method ?? (body ? "POST" : "GET"),
      headers,
      body,
      cache: "no-store",
    });
  } catch {
    return { ok: false, status: 503, error: "The service is temporarily unavailable.", problems: [] };
  }
  const payload = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) {
    return {
      ok: false,
      status: res.status,
      error: payload?.error ?? "Something went wrong.",
      problems: payload?.problems ?? [],
    };
  }
  return { ok: true, status: res.status, data: payload as T };
}

export function apiUrl(path: string) {
  return `${API_URL}/api/v1${path}`;
}
