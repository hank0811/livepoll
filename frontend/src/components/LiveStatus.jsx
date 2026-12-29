import { Eye } from 'lucide-react';

const LABELS = { connecting: 'Connecting', live: 'Live', reconnecting: 'Reconnecting' };

export default function LiveStatus({ connection, open, viewers }) {
  const state = open ? connection : 'closed';
  return (
    <div className="live-status">
      <span className={`status status-${state}`} role="status">
        <i aria-hidden="true" />
        {open ? LABELS[connection] : 'Closed'}
      </span>
      {viewers !== null && (
        <span className="viewers">
          <Eye size={15} aria-hidden="true" /> {viewers.toLocaleString()} watching
        </span>
      )}
    </div>
  );
}
