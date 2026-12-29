import { Link, useLocation } from 'react-router-dom';
import AuthForm from '../components/AuthForm';
import { useAuth } from '../context/AuthContext';
import { useTitle } from '../hooks/useTitle';

const FIELDS = [
  { name: 'email', label: 'Email', type: 'email', autoComplete: 'email', autoFocus: true },
  { name: 'password', label: 'Password', type: 'password', autoComplete: 'current-password' },
];

export default function LoginPage() {
  const { login } = useAuth();
  const { search } = useLocation(); // Keeps ?next= when switching pages.
  useTitle('Log in');
  return (
    <AuthForm
      title="Log in"
      intro="Pick up where your polls left off."
      fields={FIELDS}
      submitLabel="Log in"
      onSubmit={login}
      footer={
        <>
          New here? <Link to={`/signup${search}`}>Create an account</Link>
        </>
      }
    />
  );
}
