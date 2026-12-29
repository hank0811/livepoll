export const plural = (n, word) => `${n.toLocaleString()} ${word}${n === 1 ? '' : 's'}`;

export const percent = (count, total) => (total > 0 ? Math.round((count / total) * 100) : 0);

export const formatDate = (iso) =>
  new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });

export const formatDateTime = (iso) =>
  new Date(iso).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });

/** Converts to the local "YYYY-MM-DDTHH:mm" that datetime-local inputs use. */
export function toLocalInput(iso) {
  if (!iso) return '';
  const date = new Date(iso);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

export const voteUrl = (slug) => `${window.location.origin}/p/${slug}`;

/** Allows only paths inside this site, so ?next= cannot redirect elsewhere. */
export function safeNext(next) {
  if (!next?.startsWith('/')) return '/dashboard';
  try {
    const url = new URL(next, window.location.origin);
    if (url.origin === window.location.origin) return url.pathname + url.search;
  } catch {
    // Not an address at all, such as "//".
  }
  return '/dashboard';
}
