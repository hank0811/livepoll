import { useEffect, useReducer } from 'react';
import { API_URL } from '../api/client';

const WS_URL = API_URL.replace(/^http/, 'ws');
const MAX_DELAY = 10_000;

const initial = { connection: 'connecting', poll: null, results: null, viewers: null, deleted: false };

export function liveReducer(state, event) {
  switch (event.type) {
    case 'reset':
      return initial;
    case 'connection':
      return { ...state, connection: event.value };
    case 'poll':
      // A reconnect may bring a state that was loaded before the last change.
      if (state.poll && event.poll.revision < state.poll.revision) return state;
      return { ...state, poll: event.poll };
    case 'results':
      // Votes are never removed, so a lower total is an older message.
      if (state.results && event.results.totalVotes < state.results.totalVotes) return state;
      return { ...state, results: event.results };
    case 'presence':
      return { ...state, viewers: event.viewers };
    case 'deleted':
      return { ...state, deleted: true };
    default:
      return state;
  }
}

/** Waits longer after each failure, with randomness so that a whole audience
 *  does not reconnect in the same instant after a server restart. */
export function reconnectDelay(attempt) {
  const ceiling = Math.min(MAX_DELAY, 500 * 2 ** attempt);
  return ceiling / 2 + Math.random() * (ceiling / 2);
}

/**
 * Keeps a poll in sync over a WebSocket. The server sends the full state on
 * every connect, so a reconnect also catches up on anything missed.
 */
export function useLivePoll(slug, { observer = false } = {}) {
  const [state, dispatch] = useReducer(liveReducer, initial);

  useEffect(() => {
    if (!slug) return undefined;
    let socket;
    let timer;
    let attempt = 0;
    let finished = false;
    dispatch({ type: 'reset' });

    const connect = () => {
      clearTimeout(timer);
      socket = new WebSocket(`${WS_URL}/ws/polls/${encodeURIComponent(slug)}${observer ? '?observer=1' : ''}`);
      socket.onopen = () => {
        attempt = 0;
        dispatch({ type: 'connection', value: 'live' });
      };
      socket.onmessage = ({ data }) => {
        const event = JSON.parse(data);
        dispatch(event);
        if (event.type === 'deleted') stop();
      };
      socket.onclose = () => {
        if (finished) return;
        dispatch({ type: 'connection', value: 'reconnecting' });
        timer = setTimeout(connect, reconnectDelay(attempt));
        attempt += 1;
      };
    };
    const stop = () => {
      finished = true;
      clearTimeout(timer);
      socket?.close();
    };
    // Reconnect right away when the network returns or a phone wakes up.
    const wake = () => {
      if (!finished && document.visibilityState === 'visible' && socket?.readyState === WebSocket.CLOSED) {
        attempt = 0;
        connect();
      }
    };

    // Starting on the next tick avoids opening a socket that React's
    // development double-mount would throw away at once.
    timer = setTimeout(connect, 0);
    window.addEventListener('online', wake);
    document.addEventListener('visibilitychange', wake);
    return () => {
      window.removeEventListener('online', wake);
      document.removeEventListener('visibilitychange', wake);
      stop();
    };
  }, [slug, observer]);

  return state;
}
