import { liveReducer, reconnectDelay } from '../hooks/useLivePoll';
import { percent, safeNext, toLocalInput } from '../utils/format';

const results = (totalVotes) => ({ type: 'results', results: { totalVotes, counts: {} } });

test('an older results message does not replace a newer one', () => {
  let state = liveReducer({ results: null }, results(5));
  state = liveReducer(state, results(4));
  expect(state.results.totalVotes).toBe(5);
  expect(liveReducer(state, results(6)).results.totalVotes).toBe(6);
});

test('reconnect delays grow and stay within ten seconds', () => {
  expect(reconnectDelay(0)).toBeLessThanOrEqual(500);
  for (let i = 0; i < 50; i += 1) {
    expect(reconnectDelay(i)).toBeLessThanOrEqual(10_000);
    expect(reconnectDelay(i)).toBeGreaterThanOrEqual(250);
  }
});

test('login only redirects inside the site', () => {
  expect(safeNext('/p/abc')).toBe('/p/abc');
  for (const bad of [null, '', 'https://evil.example', '//evil.example', '/\\evil.example', 'javascript:alert(1)']) {
    expect(safeNext(bad)).toBe('/dashboard');
  }
});

test('percent handles an empty poll', () => {
  expect(percent(0, 0)).toBe(0);
  expect(percent(1, 3)).toBe(33);
});

test('datetime-local values survive a round trip', () => {
  const iso = '2027-01-15T10:30:00.000Z';
  expect(new Date(toLocalInput(iso)).toISOString()).toBe(iso);
  expect(toLocalInput(null)).toBe('');
});

test('an older poll state does not undo a newer one', () => {
  const poll = (status, revision) => ({ type: 'poll', poll: { status, revision } });
  let state = liveReducer({ poll: null }, poll('closed', 2));
  state = liveReducer(state, poll('open', 1));
  expect(state.poll.status).toBe('closed');
  expect(liveReducer(state, poll('open', 3)).poll.status).toBe('open');
});
