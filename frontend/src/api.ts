// One JSON API client for the whole app, with bearer auth and typed errors.
//
// The access token lives in MEMORY only: localStorage would hand it to any
// XSS payload. A page refresh costs a re-login in this starter; stricter
// deployments move sessions into httpOnly cookies.

const BASE_URL = import.meta.env.VITE_API_URL ?? "http://localhost:8080";

let accessToken = "";
let refreshToken = "";

export function setTokens(access: string, refresh: string) {
  accessToken = access;
  refreshToken = refresh;
}

export function clearTokens() {
  accessToken = "";
  refreshToken = "";
}

export function currentRefreshToken(): string {
  return refreshToken;
}

// The jti claim identifies the access token for server-side revocation on
// logout. Decoding here is display-level only; the server never trusts it.
export function accessTokenID(): string {
  const parts = accessToken.split(".");
  if (parts.length !== 3) return "";
  try {
    const claims = JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
    return typeof claims.jti === "string" ? claims.jti : "";
  } catch {
    return "";
  }
}

// ApiError carries the server's error envelope; ValidationError adds the
// 422 field map for form handling.
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

export class ValidationError extends ApiError {
  constructor(public fields: Record<string, string[]>) {
    super(422, "validation_failed", "validation failed");
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (accessToken) headers["Authorization"] = `Bearer ${accessToken}`;

  const response = await fetch(BASE_URL + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  if (response.status === 204) return undefined as T;

  const payload = await response.json().catch(() => ({}));

  if (!response.ok) {
    if (response.status === 422 && payload.errors) {
      throw new ValidationError(payload.errors);
    }
    const err = payload.error ?? {};
    throw new ApiError(response.status, err.code ?? "error", err.message ?? response.statusText);
  }
  return payload as T;
}

export type User = {
  id: number;
  email: string;
  full_name: string;
  role: string;
};

export type Note = {
  id: number;
  title: string;
  body: string;
  version: number;
  created_at: string;
  updated_at: string;
};

type LoginResponse = {
  access_token: string;
  access_token_expires_at: number;
  refresh_token: string;
  user: User;
};

export const api = {
  register: (email: string, password: string, fullName: string) =>
    request<{ user: User }>("POST", "/api/v1/auth/register", {
      email,
      password,
      full_name: fullName,
    }),

  login: async (email: string, password: string): Promise<User> => {
    const res = await request<LoginResponse>("POST", "/api/v1/auth/login", { email, password });
    setTokens(res.access_token, res.refresh_token);
    return res.user;
  },

  logout: () =>
    request<void>("POST", "/api/v1/auth/logout", {
      refresh_token: currentRefreshToken(),
      access_token_id: accessTokenID(),
    }),

  me: () => request<{ user: User }>("GET", "/api/v1/me"),

  listNotes: () => request<{ notes: Note[] }>("GET", "/api/v1/notes?limit=50"),

  createNote: (title: string, body: string) =>
    request<Note>("POST", "/api/v1/notes", { title, body }),

  updateNote: (id: number, title: string, body: string, version: number) =>
    request<Note>("PUT", `/api/v1/notes/${id}`, { title, body, version }),
};
