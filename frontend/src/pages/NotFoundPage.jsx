import { Link } from 'react-router-dom';
import { Message } from '../components/States';
import { useTitle } from '../hooks/useTitle';

export default function NotFoundPage() {
  useTitle('Page not found');
  return (
    <Message title="Page not found" text="Check the address, or start again from the homepage.">
      <Link className="btn btn-primary" to="/">
        Go to homepage
      </Link>
    </Message>
  );
}
