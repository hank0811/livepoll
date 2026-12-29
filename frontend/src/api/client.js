import { readSession } from './storage';

export const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/+$/, '');

/** Every failed request becomes one of these, so pages handle a single shape. */
export class ApiError extends Error {
  constructor(status, code, message, fields = {}) {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

let onSessionExpired = () => {};
export function setSessionExpiredHandler(handler) {
  onSessionExpired = handler;
}

export async function request(path, { method = 'GET', body, headers = {}, signal } = {}) {
  const session = readSession();
  let response;
  try {
    response = await fetch(`${API_URL}/api/v1${path}`, {
      method,
      signal,
      headers: {
        ...(body !== undefined && { 'Content-Type': 'application/json' }),
        ...(session && { Authorization: `Bearer ${session.token}` }),
        ...headers,
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    if (error.name === 'AbortError') throw error;
    throw new ApiError(0, 'NETWORK', "We can't reach the server. Check your connection and try again.");
  }

  if (response.status === 204) return null;
  const data = await response.json().catch(() => null);
  if (response.ok && data) return data;

  const problem = data?.error ?? {};
  // These two mean there is no valid login, also when the token ran out in an
  // open tab. Other 401s, like a wrong password, carry a different code.
  if (problem.code === 'UNAUTHORIZED' || problem.code === 'LOGIN_REQUIRED') onSessionExpired();
  throw new ApiError(
    response.status,
    problem.code ?? 'UNKNOWN',
    problem.message ?? 'Something went wrong. Try again.',
    problem.fields,
  );
}
