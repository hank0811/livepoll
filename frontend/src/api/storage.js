// localStorage can throw (blocked cookies, some private modes). Values then
// live in memory, so the app still works until the tab is closed.
const memory = new Map();

function read(key) {
  try {
    return window.localStorage.getItem(key) ?? memory.get(key) ?? null;
  } catch {
    return memory.get(key) ?? null;
  }
}

function write(key, value) {
  if (value === null) memory.delete(key);
  else memory.set(key, value);
  try {
    if (value === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, value);
  } catch {
    // The in-memory copy above is enough.
  }
}

export const SESSION_KEY = 'livepoll.session';
const VOTER_KEY = 'livepoll.voter';

export function readSession() {
  try {
    const session = JSON.parse(read(SESSION_KEY));
    return session?.token && new Date(session.expiresAt) > new Date() ? session : null;
  } catch {
    return null;
  }
}

export const saveSession = (session) => write(SESSION_KEY, session && JSON.stringify(session));
export const readVoterToken = () => read(VOTER_KEY);
export const saveVoterToken = (token) => write(VOTER_KEY, token);
