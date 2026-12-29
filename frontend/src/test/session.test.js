import { request, setSessionExpiredHandler } from '../api/client';
import { safeNext } from '../utils/format';

const refuse = (code) =>
  vi.stubGlobal('fetch', async () => ({ ok: false, status: 401, json: async () => ({ error: { code, message: code } }) }));

afterEach(() => {
  vi.unstubAllGlobals();
  setSessionExpiredHandler(() => {});
});

test.each(['UNAUTHORIZED', 'LOGIN_REQUIRED'])('%s logs out a tab whose session ran out', async (code) => {
  // The tab was left open for a day, so the saved session no longer counts.
  localStorage.setItem('livepoll.session', JSON.stringify({ token: 't', expiresAt: '2020-01-01T00:00:00Z' }));
  const expired = vi.fn();
  setSessionExpiredHandler(expired);
  refuse(code);
  await expect(request('/polls')).rejects.toThrow();
  expect(expired).toHaveBeenCalled();
});

test('a wrong password does not count as an expired session', async () => {
  const expired = vi.fn();
  setSessionExpiredHandler(expired);
  refuse('INVALID_CREDENTIALS');
  await expect(request('/auth/login')).rejects.toThrow();
  expect(expired).not.toHaveBeenCalled();
});

test('an unparsable next address falls back to the dashboard', () => {
  expect(safeNext('//')).toBe('/dashboard');
});
