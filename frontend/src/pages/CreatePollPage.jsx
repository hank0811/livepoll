import { useNavigate } from 'react-router-dom';
import { createPoll } from '../api/polls';
import PollForm from '../components/PollForm';
import { useTitle } from '../hooks/useTitle';

export default function CreatePollPage() {
  const navigate = useNavigate();
  useTitle('New poll');
  return (
    <div className="wrap wrap-narrow page">
      <h1>New poll</h1>
      <PollForm
        submitLabel="Create poll"
        onSubmit={async (input) => {
          const { poll } = await createPoll(input);
          navigate(`/polls/${poll.id}`, { replace: true });
        }}
        onCancel={() => navigate('/dashboard')}
      />
    </div>
  );
}
