import { Check } from 'lucide-react';
import { percent } from '../utils/format';

/** Options keep their order while votes arrive, so rows never jump around. */
export default function ResultBars({ options, results, myVote, large = false }) {
  const total = results?.totalVotes ?? 0;
  const counts = options.map((option) => results?.counts[option.id] ?? 0);
  const highest = Math.max(...counts);

  return (
    <ol className={`bars${large ? ' bars-large' : ''}`}>
      {options.map((option, i) => {
        const share = percent(counts[i], total);
        const leading = counts[i] > 0 && counts[i] === highest;
        return (
          <li key={option.id} className={`bar${leading ? ' bar-leading' : ''}`}>
            <div className="bar-head">
              <span className="bar-label">
                {option.text}
                {myVote?.includes(option.id) && (
                  <span className="tag">
                    <Check size={12} strokeWidth={3} aria-hidden="true" /> Your vote
                  </span>
                )}
              </span>
              <span className="bar-numbers">
                <span className="bar-count">{counts[i].toLocaleString()}</span>
                <strong>{share}%</strong>
              </span>
            </div>
            <div className="bar-track" aria-hidden="true">
              <div className="bar-fill" style={{ transform: `scaleX(${total ? counts[i] / total : 0})` }} />
            </div>
          </li>
        );
      })}
    </ol>
  );
}
