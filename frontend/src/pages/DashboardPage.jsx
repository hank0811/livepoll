import { Plus } from 'lucide-react';
import { useEffect } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { listPolls } from '../api/polls';
import { Loading, LoadError } from '../components/States';
import { useLivePoll } from '../hooks/useLivePoll';
import { useLoad } from '../hooks/useLoad';
import { usePollOpen } from '../hooks/usePollOpen';
import { useTitle } from '../hooks/useTitle';
import { formatDate, percent, plural } from '../utils/format';

function PollRow({ item }) {
  const live = useLivePoll(item.poll.slug, { observer: true });
  const poll = live.poll ?? item.poll;
  const results = live.results ?? item.results;
  const open = usePollOpen(poll);
  if (live.deleted) return null;

  const counts = poll.options.map((option) => results.counts[option.id] ?? 0);
  const highest = Math.max(...counts);
  const leaders = poll.options.filter((_, i) => counts[i] === highest);
  const share = percent(highest, results.totalVotes);
  let summary = 'No votes yet';
  if (highest > 0) {
    summary = leaders.length > 1 ? `${leaders.length} options tied at ${share}%` : `${leaders[0].text} leads with ${share}%`;
  }

  return (
    <li>
      <Link className="poll-row" to={`/polls/${poll.id}`}>
        <span className="poll-row-main">
          <strong>{poll.question}</strong>
          <span>{summary}</span>
        </span>
        <span className="poll-row-votes">{plural(results.totalVotes, 'vote')}</span>
        <span className={`status status-${open ? 'live' : 'closed'}`}>
          <i aria-hidden="true" />
          {open ? 'Open' : 'Closed'}
        </span>
        <time dateTime={poll.createdAt}>{formatDate(poll.createdAt)}</time>
      </Link>
    </li>
  );
}

export default function DashboardPage() {
  const [params, setParams] = useSearchParams();
  const page = Math.max(1, Number.parseInt(params.get('page'), 10) || 1);
  const { data, error, loading, reload } = useLoad((signal) => listPolls(page, { signal }), [page]);
  useTitle('My polls');

  const pages = data ? Math.max(1, Math.ceil(data.total / data.pageSize)) : 1;
  useEffect(() => {
    // Deleting the last poll on a page would otherwise leave an empty page.
    if (data && data.page === page && page > pages) setParams({ page: pages }, { replace: true });
  }, [data, page, pages, setParams]);

  if (loading && !data) return <Loading label="Loading your polls" />;
  if (error) return <LoadError error={error} onRetry={reload} />;

  if (data.total === 0) {
    return (
      <div className="wrap page">
        <h1>My polls</h1>
        <div className="empty">
          <h2>Nothing asked yet</h2>
          <p>Create your first poll and you’ll get a link to share right away.</p>
          <Link className="btn btn-primary" to="/polls/new">
            <Plus size={16} aria-hidden="true" /> Create a poll
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="wrap page">
      <div className="page-head">
        <h1>My polls</h1>
        <p>{plural(data.total, 'poll')}</p>
      </div>
      <ul className="poll-list">
        {data.items.map((item) => (
          <PollRow key={item.poll.id} item={item} />
        ))}
      </ul>
      {pages > 1 && (
        <nav className="pager" aria-label="Pages">
          <button className="btn btn-small" disabled={page <= 1} onClick={() => setParams({ page: page - 1 })}>
            Newer
          </button>
          <span>
            Page {page} of {pages}
          </span>
          <button className="btn btn-small" disabled={page >= pages} onClick={() => setParams({ page: page + 1 })}>
            Older
          </button>
        </nav>
      )}
    </div>
  );
}
