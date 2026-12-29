import { LogOut, Plus } from 'lucide-react';
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';

export function Logo() {
  return (
    <span className="logo">
      <span className="logo-mark" aria-hidden="true">
        <i />
        <i />
        <i />
      </span>
      LivePoll
    </span>
  );
}

export default function Layout() {
  const { user, logout } = useAuth();
  const audience = useLocation().pathname.startsWith('/p/');

  return (
    <div className="shell">
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="topbar">
        <div className="wrap topbar-inner">
          <Link to="/" aria-label="LivePoll home">
            <Logo />
          </Link>
          <nav className="topbar-nav" aria-label="Main">
            {user ? (
              <>
                <NavLink className="nav-link" to="/dashboard">
                  My polls
                </NavLink>
                {!audience && (
                  <Link className="btn btn-primary btn-small new-poll" to="/polls/new" aria-label="New poll">
                    <Plus size={16} aria-hidden="true" /> <span>New poll</span>
                  </Link>
                )}
                <button className="btn btn-quiet btn-small" onClick={logout} aria-label="Log out">
                  <LogOut size={16} aria-hidden="true" />
                </button>
              </>
            ) : (
              !audience && (
                <>
                  <NavLink className="nav-link" to="/login">
                    Log in
                  </NavLink>
                  <Link className="btn btn-primary btn-small" to="/signup">
                    Sign up
                  </Link>
                </>
              )
            )}
          </nav>
        </div>
      </header>
      <main id="main" tabIndex={-1}>
        <Outlet />
      </main>
    </div>
  );
}
