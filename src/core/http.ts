/** 极简 HTTP 封装：统一错误信息与 JSON 解析 */
export class HttpError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = 'HttpError';
    this.status = status;
  }
}

export async function getJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { credentials: 'same-origin', ...init });
  if (!res.ok) {
    throw new HttpError(res.status, `${res.status} ${res.statusText}：${url}`);
  }
  return (await res.json()) as T;
}

export async function postJSON<T>(url: string, body?: unknown): Promise<T> {
  return getJSON<T>(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}
