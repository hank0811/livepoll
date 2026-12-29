import { useNavigate, useParams } from 'react-router-dom';
import { getPoll, updatePoll } from '../api/polls';
import PollForm from '../components/PollForm';
import { Loading, LoadError } from '../components/States';
import { useLoad } from '../hooks/useLoad';
import { useTitle } from '../hooks/useTitle';

export default function EditPollPage() {
  const { id } = useParams();
  const navigate = useNavigate();
  const { data, error, loading, reload } = useLoad((signal) => getPoll(id, { signal }), [id]);
  useTitle('Edit poll');

  if (error) return <LoadError error={error} onRetry={reload} home="/dashboard" homeLabel="Back to my polls" />;
  if (loading) return <Loading label="Loading poll" />;
  return (
    <div className="wrap wrap-narrow page">
      <h1>Edit poll</h1>
      <PollForm
        poll={data.poll}
        submitLabel="Save changes"
        onSubmit={async (input) => {
          await updatePoll(id, input);
          navigate(`/polls/${id}`, { replace: true });
        }}
        onCancel={() => navigate(`/polls/${id}`)}
      />
    </div>
  );
}
