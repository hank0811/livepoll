import { Link, useLocation } from 'react-router-dom';
import AuthForm from '../components/AuthForm';
import { useAuth } from '../context/AuthContext';
import { useTitle } from '../hooks/useTitle';

const FIELDS = [
  { name: 'name', label: 'Name', autoComplete: 'name', autoFocus: true, maxLength: 60 },
  { name: 'email', label: 'Email', type: 'email', autoComplete: 'email' },
  {
    name: 'password',
    label: 'Password',
    type: 'password',
    autoComplete: 'new-password',
    hint: 'At least 8 characters.',
  },
];

export default function SignupPage() {
  const { signup } = useAuth();
  const { search } = useLocation();
  useTitle('Sign up');
  return (
    <AuthForm
      title="Create your account"
      intro="You need one to create polls. Your voters don’t."
      fields={FIELDS}
      submitLabel="Create account"
      onSubmit={signup}
      footer={
        <>
          Already have an account? <Link to={`/login${search}`}>Log in</Link>
        </>
      }
    />
  );
}
