import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { castVote, getBallot } from '../api/polls';
import LiveStatus from '../components/LiveStatus';
import ResultBars from '../components/ResultBars';
import { Alert, Loading, LoadError } from '../components/States';
import { useAuth } from '../context/AuthContext';
import { useLivePoll } from '../hooks/useLivePoll';
import { useLoad } from '../hooks/useLoad';
import { usePollOpen } from '../hooks/usePollOpen';
import { useTitle } from '../hooks/useTitle';
import { formatDateTime, plural } from '../utils/format';

export default function VotePage() {
  const { slug } = useParams();
  const { user } = useAuth();
  const { data, error, reload, setData } = useLoad((signal) => getBallot(slug, { signal }), [slug, user?.id]);
  const live = useLivePoll(slug);
  const poll = live.poll ?? data?.poll;
  const open = usePollOpen(poll);
  const [selected, setSelected] = useState([]);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState(null);
  useTitle(poll?.question);

  if (live.deleted) return <LoadError error={{ status: 404 }} />;
  if (error) return <LoadError error={error} onRetry={reload} />;
  if (!data) return <Loading label="Loading poll" />;

  // The vote response can arrive before the WebSocket event or after it.
  const results =
    live.results && live.results.totalVotes >= data.results.totalVotes ? live.results : data.results;
  // The owner may have changed the options since this voter picked one.
  const choice = selected.filter((id) => poll.options.some((option) => option.id === id));
  const voted = Boolean(data.myVote);
  const mustLogin = poll.requireLogin && !user;

  const pick = (id) => {
    setProblem(null);
    if (!poll.allowMultiple) setSelected([id]);
    else setSelected(choice.includes(id) ? choice.filter((other) => other !== id) : [...choice, id]);
  };

  const submit = async (event) => {
    event.preventDefault();
    if (choice.length === 0) {
      setProblem('Choose an option first.');
      return;
    }
    setBusy(true);
    setProblem(null);
    try {
      setData(await castVote(slug, choice));
    } catch (e) {
      // Reload so the page shows the state that caused the refusal.
      if (['ALREADY_VOTED', 'POLL_CLOSED', 'NOT_FOUND'].includes(e.code)) reload();
      setProblem(e.fields?.optionIds ?? e.message);
    }
    setBusy(false);
  };

  return (
    <div className="wrap wrap-narrow page">
      <LiveStatus connection={live.connection} open={open} viewers={live.viewers} />
      <h1 className="question">{poll.question}</h1>
      {poll.description && <p className="lede">{poll.description}</p>}
      <Alert>{problem}</Alert>

      {voted || !open ? (
        <section aria-label="Results">
          <p className="outcome">{voted ? 'Your vote is in. Results update as others vote.' : 'Voting has ended.'}</p>
          <ResultBars options={poll.options} results={results} myVote={data.myVote} />
          <p className="total">
            <strong>{plural(results.totalVotes, poll.allowMultiple ? 'voter' : 'vote')}</strong>
          </p>
        </section>
      ) : mustLogin ? (
        <div className="empty">
          <h2>Sign in to vote</h2>
          <p>The person who made this poll allows one vote per account.</p>
          <Link className="btn btn-primary" to={`/login?next=${encodeURIComponent(`/p/${slug}`)}`}>
            Log in or sign up
          </Link>
        </div>
      ) : (
        <form onSubmit={submit}>
          <fieldset className="choices">
            <legend>{poll.allowMultiple ? 'Choose all that apply' : 'Choose one'}</legend>
            {poll.options.map((option) => (
              <label key={option.id} className="choice">
                <input
                  type={poll.allowMultiple ? 'checkbox' : 'radio'}
                  name="option"
                  checked={choice.includes(option.id)}
                  onChange={() => pick(option.id)}
                />
                <span>{option.text}</span>
              </label>
            ))}
          </fieldset>
          <button className="btn btn-primary btn-large btn-block" disabled={busy}>
            {busy ? 'Sending…' : 'Vote'}
          </button>
          <p className="vote-foot">
            <Link to={`/p/${slug}/results`}>See results without voting</Link>
            {poll.closesAt && <span>Closes {formatDateTime(poll.closesAt)}</span>}
          </p>
        </form>
      )}
    </div>
  );
}
