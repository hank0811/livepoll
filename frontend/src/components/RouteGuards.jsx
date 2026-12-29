import { Navigate, Outlet, useLocation, useSearchParams } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { safeNext } from '../utils/format';

// These only decide what to show. The API checks every request itself.
export function RequireAuth() {
  const { user } = useAuth();
  const { pathname } = useLocation();
  return user ? <Outlet /> : <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
}

export function GuestOnly() {
  const { user } = useAuth();
  const [params] = useSearchParams();
  return user ? <Navigate to={safeNext(params.get('next'))} replace /> : <Outlet />;
}
