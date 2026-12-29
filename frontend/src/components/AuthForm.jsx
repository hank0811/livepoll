import { useState } from 'react';
import Field from './Field';
import { Alert } from './States';

export default function AuthForm({ title, intro, fields, submitLabel, onSubmit, footer }) {
  const [values, setValues] = useState(() => Object.fromEntries(fields.map((f) => [f.name, ''])));
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);

  const submit = async (event) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await onSubmit(values); // The route guard moves on once logged in.
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };

  return (
    <div className="wrap auth">
      <h1>{title}</h1>
      <p className="lede">{intro}</p>
      <form className="stack" onSubmit={submit} noValidate>
        <Alert>{error && !Object.keys(error.fields ?? {}).length ? error.message : null}</Alert>
        {fields.map((field) => (
          <Field
            key={field.name}
            {...field}
            value={values[field.name]}
            error={error?.fields?.[field.name]}
            onChange={(e) => setValues((v) => ({ ...v, [field.name]: e.target.value }))}
          />
        ))}
        <button className="btn btn-primary btn-block" disabled={busy}>
          {busy ? 'One moment…' : submitLabel}
        </button>
      </form>
      <p className="auth-footer">{footer}</p>
    </div>
  );
}
