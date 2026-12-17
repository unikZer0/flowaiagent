import type { ApiErrorBody } from "../../types/api";

const TOKEN_KEY = "flow.session";
export const CHAT_STORAGE_KEY = "flow.chat.conversation";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, body: ApiErrorBody | null) {
    super(body?.message ?? "เกิดข้อผิดพลาด กรุณาลองอีกครั้ง");
    this.status = status;
    this.code = body?.code ?? "INTERNAL_SERVER_ERROR";
  }
}

type UnauthorizedHandler = () => void;
let onUnauthorized: UnauthorizedHandler = () => undefined;

export function setUnauthorizedHandler(handler: UnauthorizedHandler) {
  onUnauthorized = handler;
}

export function getToken(): string | null {
  const raw = sessionStorage.getItem(TOKEN_KEY);
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as { token: string; expiresAt: number };
    if (Date.now() >= parsed.expiresAt) {
      clearToken();
      return null;
    }
    return parsed.token;
  } catch {
    clearToken();
    return null;
  }
}

export function saveToken(token: string, expiresInSeconds: number) {
  clearToken();
  sessionStorage.setItem(
    TOKEN_KEY,
    JSON.stringify({ token, expiresAt: Date.now() + expiresInSeconds * 1000 }),
  );
}

export function clearToken() {
  sessionStorage.removeItem(TOKEN_KEY);
  sessionStorage.removeItem(CHAT_STORAGE_KEY);
  sessionStorage.removeItem("flow.chat.v1");
  sessionStorage.removeItem("flow.chat.scheduleIds");
}

export function sessionExpiresAt(): number {
  if (!getToken()) return 0;
  return (JSON.parse(sessionStorage.getItem(TOKEN_KEY) ?? "{}") as { expiresAt: number }).expiresAt;
}

interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  headers?: Record<string, string>;
  auth?: boolean;
}

/** Shared client for /api/v1. Returns `data` from the success envelope. */
export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  return (await apiEnvelope<T>(path, options)).data;
}

/** Like apiRequest, plus the envelope's optional `message` (the assistant's reply on executions). */
export async function apiEnvelope<T>(path: string, options: RequestOptions = {}): Promise<{ data: T; message?: string }> {
  const headers: Record<string, string> = { Accept: "application/json", ...options.headers };
  if (options.body !== undefined) headers["Content-Type"] = "application/json";
  if (options.auth !== false) {
    const token = getToken();
    if (token) headers.Authorization = `Bearer ${token}`;
  }

  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, {
      method: options.method ?? "GET",
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, {
      code: "NETWORK_ERROR",
      message: "ติดต่อระบบไม่ได้ในตอนนี้ ตรวจอินเทอร์เน็ตแล้วลองอีกครั้ง",
      details: null,
    });
  }

  if (response.status === 204) return { data: undefined as T };

  let payload: { success?: boolean; data?: T; message?: string; error?: ApiErrorBody } | null = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }

  if (!response.ok || !payload?.success) {
    if (response.status === 401 && options.auth !== false) {
      clearToken();
      onUnauthorized();
    }
    // A route the backend does not have yet (Echo answers 404/405 without our envelope).
    if ((response.status === 404 || response.status === 405) && !payload?.error) {
      throw new ApiError(response.status, {
        code: "NOT_AVAILABLE",
        message: "ส่วนนี้ยังไม่เปิดให้ใช้ในระบบ",
        details: null,
      });
    }
    throw new ApiError(response.status, payload?.error ?? null);
  }
  return { data: payload.data as T, message: payload.message };
}
