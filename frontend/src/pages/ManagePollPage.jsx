import { ArrowLeft, ExternalLink, MonitorPlay, Pencil, Trash2 } from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';
import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { closePoll, deletePoll, getPoll, reopenPoll } from '../api/polls';
import ConfirmDialog from '../components/ConfirmDialog';
import CopyLink from '../components/CopyLink';
import LiveStatus from '../components/LiveStatus';
import ResultBars from '../components/ResultBars';
import { Alert, Loading, LoadError } from '../components/States';
import { useLivePoll } from '../hooks/useLivePoll';
import { useLoad } from '../hooks/useLoad';
import { usePollOpen } from '../hooks/usePollOpen';
import { useTitle } from '../hooks/useTitle';
import { formatDateTime, plural, voteUrl } from '../utils/format';

export default function ManagePollPage() {
  const { id } = useParams();
  const navigate = useNavigate();
  const { data, error, reload } = useLoad((signal) => getPoll(id, { signal }), [id]);
  const live = useLivePoll(data?.poll.slug, { observer: true });
  const poll = live.poll ?? data?.poll;
  const results = live.results ?? data?.results;
  const open = usePollOpen(poll);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState(null);
  const [confirming, setConfirming] = useState(false);
  useTitle(poll?.question);

  if (live.deleted && !busy) {
    return <LoadError error={{ status: 404 }} home="/dashboard" homeLabel="Back to my polls" />;
  }
  if (error) return <LoadError error={error} onRetry={reload} home="/dashboard" homeLabel="Back to my polls" />;
  if (!data || data.poll.id !== id) return <Loading label="Loading poll" />;

  const run = async (action, after) => {
    setBusy(true);
    setProblem(null);
    try {
      await action();
      after?.();
    } catch (e) {
      setProblem(e.message);
    }
    setBusy(false);
  };
  // The new status comes back over the WebSocket. If that is down, reload.
  const toggle = () =>
    run(
      () => (open ? closePoll(id) : reopenPoll(id)),
      () => live.connection !== 'live' && reload(),
    );

  return (
    <div className="wrap page">
      <Link className="back" to="/dashboard">
        <ArrowLeft size={16} aria-hidden="true" /> My polls
      </Link>
      <div className="manage-grid">
        <section aria-label="Live results">
          <LiveStatus connection={live.connection} open={open} viewers={live.viewers} />
          <h1 className="question">{poll.question}</h1>
          {poll.description && <p className="lede">{poll.description}</p>}
          <ResultBars options={poll.options} results={results} />
          <p className="total">
            <strong>{plural(results.totalVotes, poll.allowMultiple ? 'voter' : 'vote')}</strong>
            {poll.allowMultiple && ' · several choices allowed'}
            {poll.requireLogin && ' · sign-in required'}
            {open && poll.closesAt && ` · closes ${formatDateTime(poll.closesAt)}`}
          </p>
        </section>

        <aside className="manage-side">
          <section className="share">
            <h2>Share</h2>
            <CopyLink url={voteUrl(poll.slug)} />
            <div className="share-qr">
              <QRCodeSVG value={voteUrl(poll.slug)} size={132} title="QR code for the voting link" />
              <p>Scan to open the voting page. The results screen shows this code large enough for a room.</p>
            </div>
            <div className="actions">
              <Link className="btn btn-small" to={`/p/${poll.slug}/results`}>
                <MonitorPlay size={16} aria-hidden="true" /> Results screen
              </Link>
              <a className="btn btn-small" href={`/p/${poll.slug}`} target="_blank" rel="noreferrer">
                <ExternalLink size={16} aria-hidden="true" /> Voting page
              </a>
            </div>
          </section>
          <section>
            <h2>Manage</h2>
            <Alert>{!confirming && problem}</Alert>
            <div className="actions">
              <button className="btn btn-small" disabled={busy} onClick={toggle}>
                {open ? 'Close poll' : 'Reopen poll'}
              </button>
              <Link className="btn btn-small" to={`/polls/${id}/edit`}>
                <Pencil size={15} aria-hidden="true" /> Edit
              </Link>
              <button
                className="btn btn-small btn-danger-quiet"
                onClick={() => {
                  setProblem(null);
                  setConfirming(true);
                }}
              >
                <Trash2 size={15} aria-hidden="true" /> Delete
              </button>
            </div>
          </section>
        </aside>
      </div>
      {confirming && (
        <ConfirmDialog
          title="Delete this poll?"
          text={`The poll and its ${plural(results.totalVotes, 'vote')} will be gone for good, and the link will stop working.`}
          confirmLabel="Delete poll"
          busy={busy}
          error={problem}
          onCancel={() => setConfirming(false)}
          onConfirm={() => run(() => deletePoll(id), () => navigate('/dashboard', { replace: true }))}
        />
      )}
    </div>
  );
}
