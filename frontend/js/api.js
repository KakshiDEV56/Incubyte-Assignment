function currentPage() {
  const path = window.location.pathname;
  if (path === "/" || path.endsWith("/")) {
    return "index.html";
  }
  return path.split("/").pop();
}

function isAuthPage() {
  const page = currentPage();
  return page === "login.html" || page === "register.html";
}

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export async function request(path, options = {}) {
  const { redirectOn401 = true, headers: extraHeaders, body, ...rest } = options;
  const headers = { ...(extraHeaders || {}) };
  if (body !== undefined && !headers["Content-Type"]) {
    headers["Content-Type"] = "application/json";
  }

  const response = await fetch(path, {
    ...rest,
    credentials: "include",
    headers,
    body,
  });

  if (response.status === 401 && redirectOn401 && !isAuthPage()) {
    window.location.href = "/login.html";
    throw new ApiError("Unauthorized", 401);
  }

  if (response.status === 204) {
    return null;
  }

  const text = await response.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }

  if (!response.ok) {
    const message = data && data.error ? data.error : "Request failed";
    throw new ApiError(message, response.status);
  }

  return data;
}

export async function getMe() {
  try {
    return await request("/api/auth/me", { method: "GET", redirectOn401: false });
  } catch (err) {
    if (err && err.status === 401) {
      return null;
    }
    throw err;
  }
}

export function toRfc3339Utc(localValue) {
  return new Date(localValue).toISOString();
}

export function toDatetimeLocal(iso) {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const pad = (n) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function formatLocal(iso) {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return date.toLocaleString();
}

export function formatPrice(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) {
    return String(value ?? "");
  }
  return `$${n.toFixed(2)}`;
}

export function showMessage(el, text, kind = "error") {
  if (!el) {
    return;
  }
  el.textContent = text || "";
  el.hidden = !text;
  el.className = kind === "error" ? "message message-error" : "message";
}
