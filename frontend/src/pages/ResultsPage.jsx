import { Maximize2, Minimize2 } from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';
import { useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { getBallot } from '../api/polls';
import LiveStatus from '../components/LiveStatus';
import ResultBars from '../components/ResultBars';
import { Loading, LoadError } from '../components/States';
import { useLivePoll } from '../hooks/useLivePoll';
import { useLoad } from '../hooks/useLoad';
import { usePollOpen } from '../hooks/usePollOpen';
import { useTitle } from '../hooks/useTitle';
import { formatDateTime, voteUrl } from '../utils/format';

export default function ResultsPage() {
  const { slug } = useParams();
  const { data, error, reload } = useLoad((signal) => getBallot(slug, { signal }), [slug]);
  const live = useLivePoll(slug);
  const poll = live.poll ?? data?.poll;
  const results = live.results ?? data?.results;
  const open = usePollOpen(poll);
  const stage = useRef(null);
  const [fullscreen, setFullscreen] = useState(false);
  useTitle(poll && `Results: ${poll.question}`);

  useEffect(() => {
    const onChange = () => setFullscreen(Boolean(document.fullscreenElement));
    document.addEventListener('fullscreenchange', onChange);
    return () => document.removeEventListener('fullscreenchange', onChange);
  }, []);

  if (live.deleted) return <LoadError error={{ status: 404 }} />;
  if (error) return <LoadError error={error} onRetry={reload} />;
  if (!data) return <Loading label="Loading results" />;

  const toggleFullscreen = () =>
    (document.fullscreenElement ? document.exitFullscreen() : stage.current.requestFullscreen()).catch(() => {});

  return (
    <div ref={stage} className="stage">
      <div className="wrap page">
        <div className="stage-top">
          <LiveStatus connection={live.connection} open={open} viewers={live.viewers} />
          {document.fullscreenEnabled && (
            <button className="btn btn-small" onClick={toggleFullscreen}>
              {fullscreen ? <Minimize2 size={16} aria-hidden="true" /> : <Maximize2 size={16} aria-hidden="true" />}
              {fullscreen ? 'Exit full screen' : 'Full screen'}
            </button>
          )}
        </div>
        <h1 className="question question-large">{poll.question}</h1>
        <div className={open ? 'stage-grid' : undefined}>
          <div>
            <ResultBars options={poll.options} results={results} myVote={data.myVote} large />
            <p className="stage-total" aria-live="polite">
              <strong>{results.totalVotes.toLocaleString()}</strong>{' '}
              {(poll.allowMultiple ? 'voter' : 'vote') + (results.totalVotes === 1 ? '' : 's')}
            </p>
          </div>
          {open && (
            <aside className="join">
              <QRCodeSVG value={voteUrl(slug)} size={200} title="QR code for the voting link" />
              <h2>Scan to vote</h2>
              <Link to={`/p/${slug}`}>{voteUrl(slug).replace(/^https?:\/\//, '')}</Link>
              {poll.closesAt && <p>Closes {formatDateTime(poll.closesAt)}</p>}
            </aside>
          )}
        </div>
      </div>
    </div>
  );
}
