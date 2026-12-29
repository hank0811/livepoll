import { useEffect, useState } from 'react';

const MAX_TIMEOUT = 2 ** 31 - 1; // setTimeout overflows beyond this.

/** Reports whether a poll accepts votes, flipping by itself at closing time. */
export function usePollOpen(poll) {
  const [, refresh] = useState(0);
  const closesAt = poll?.closesAt ? new Date(poll.closesAt).getTime() : null;

  useEffect(() => {
    if (!closesAt || closesAt <= Date.now()) return undefined;
    const timer = setTimeout(() => refresh((n) => n + 1), Math.min(closesAt - Date.now() + 50, MAX_TIMEOUT));
    return () => clearTimeout(timer);
  }, [closesAt]);

  return poll?.status === 'open' && (!closesAt || closesAt > Date.now());
}
