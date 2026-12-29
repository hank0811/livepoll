import { Link } from 'react-router-dom';

export function Loading({ label = 'Loading' }) {
  return (
    <div className="wrap wrap-narrow page" role="status">
      <span className="visually-hidden">{label}</span>
      <div className="skeleton skeleton-title" />
      <div className="skeleton skeleton-row" />
      <div className="skeleton skeleton-row" />
      <div className="skeleton skeleton-row" />
    </div>
  );
}

export function Message({ title, text, children }) {
  return (
    <div className="wrap message">
      <h1>{title}</h1>
      <p>{text}</p>
      {children && <div className="actions">{children}</div>}
    </div>
  );
}

export function LoadError({ error, onRetry, home = '/', homeLabel = 'Go to homepage' }) {
  if (error.status === 404) {
    return (
      <Message title="Poll not found" text="The link may be mistyped, or the poll may have been deleted.">
        <Link className="btn" to={home}>
          {homeLabel}
        </Link>
      </Message>
    );
  }
  return (
    <Message title="This didn't load" text={error.message}>
      <button className="btn btn-primary" onClick={onRetry}>
        Try again
      </button>
    </Message>
  );
}

export function Alert({ children }) {
  return children ? (
    <p className="alert" role="alert">
      {children}
    </p>
  ) : null;
}
