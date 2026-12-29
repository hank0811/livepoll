import { useState } from 'react';
import { Link } from 'react-router-dom';
import ResultBars from '../components/ResultBars';
import { useAuth } from '../context/AuthContext';
import { useTitle } from '../hooks/useTitle';
import { plural } from '../utils/format';

const SAMPLE = {
  options: [
    { id: 'chai', text: 'Chai' },
    { id: 'coffee', text: 'Filter coffee' },
    { id: 'neither', text: 'Just water' },
  ],
  counts: { chai: 11, coffee: 12, neither: 4 },
};

/** A sample that reacts only to the visitor's own click. */
function SamplePoll() {
  const [choice, setChoice] = useState(null);
  const counts = { ...SAMPLE.counts };
  if (choice) counts[choice] += 1;
  const totalVotes = Object.values(counts).reduce((a, b) => a + b, 0);

  return (
    <section className="sample" aria-label="Sample poll">
      <h2>What gets you through the afternoon?</h2>
      <ResultBars options={SAMPLE.options} results={{ counts, totalVotes }} myVote={choice && [choice]} />
      <div className="sample-choices" role="group" aria-label="Vote in the sample poll">
        {SAMPLE.options.map((option) => (
          <button
            key={option.id}
            className="btn btn-small"
            aria-pressed={choice === option.id}
            onClick={() => setChoice(option.id)}
          >
            {option.text}
          </button>
        ))}
      </div>
      <p className="sample-note">{plural(totalVotes, 'vote')}. This is a sample, so nothing is saved.</p>
    </section>
  );
}

export default function LandingPage() {
  const { user } = useAuth();
  useTitle('');
  const start = user ? '/polls/new' : '/signup';

  return (
    <>
      <section className="hero">
        <div className="wrap hero-grid">
          <div>
            <h1>Ask the room. Watch the answer arrive.</h1>
            <p className="lede">
              Write a question, share one link, and see every vote land on screen the moment it’s cast.
            </p>
            <div className="actions">
              <Link className="btn btn-primary btn-large" to={start}>
                Create a poll
              </Link>
              {!user && (
                <Link className="btn btn-large" to="/login">
                  Log in
                </Link>
              )}
            </div>
          </div>
          <SamplePoll />
        </div>
      </section>

      <section className="wrap how">
        <h2>From question to answer</h2>
        <ol className="steps">
          <li>
            <h3>Write it</h3>
            <p>One question and up to ten options. Set a closing time if you need one.</p>
          </li>
          <li>
            <h3>Share it</h3>
            <p>Send the link or put the QR code on a slide. Voters don’t need an account.</p>
          </li>
          <li>
            <h3>Watch it</h3>
            <p>Results move as votes come in, on every phone, laptop and projector at once.</p>
          </li>
        </ol>
      </section>

      <section className="trust">
        <div className="wrap trust-grid">
          <h2>Numbers you can stand behind</h2>
          <dl>
            <div>
              <dt>One vote each</dt>
              <dd>Per browser by default. For a stricter count, ask voters to sign in.</dd>
            </div>
            <div>
              <dt>Options lock when voting starts</dt>
              <dd>Nobody can change what an earlier vote meant.</dd>
            </div>
            <div>
              <dt>You decide when it ends</dt>
              <dd>Close, reopen or schedule the end. Everyone watching sees it happen.</dd>
            </div>
          </dl>
        </div>
      </section>
    </>
  );
}
