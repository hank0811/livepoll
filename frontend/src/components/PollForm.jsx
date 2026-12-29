import { Plus, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { toLocalInput } from '../utils/format';
import Field from './Field';
import { Alert } from './States';

const MAX_OPTIONS = 10;
const MIN_OPTIONS = 2;
let nextKey = 0;
const newOption = (option = {}) => ({ key: nextKey++, id: option.id ?? '', text: option.text ?? '' });

export default function PollForm({ poll, submitLabel, onSubmit, onCancel }) {
  const [question, setQuestion] = useState(poll?.question ?? '');
  const [description, setDescription] = useState(poll?.description ?? '');
  const [options, setOptions] = useState(() => (poll?.options ?? [{}, {}]).map(newOption));
  const [allowMultiple, setAllowMultiple] = useState(poll?.allowMultiple ?? false);
  const [requireLogin, setRequireLogin] = useState(poll?.requireLogin ?? false);
  const initialClose = toLocalInput(poll?.closesAt);
  const [closesAt, setClosesAt] = useState(initialClose);
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);
  const form = useRef(null);
  const focusKey = useRef(null);
  const locked = poll?.votingStarted ?? false;
  const fields = error?.fields ?? {};

  useEffect(() => {
    if (error) form.current.querySelector('[aria-invalid="true"]')?.focus();
  }, [error]);

  useEffect(() => {
    if (focusKey.current === null) return;
    form.current.querySelector(`[data-key="${focusKey.current}"]`)?.focus();
    focusKey.current = null;
  }, [options]);

  const addOption = () => {
    if (options.length >= MAX_OPTIONS) return;
    const option = newOption();
    focusKey.current = option.key;
    setOptions([...options, option]);
  };

  const submit = async (event) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await onSubmit({
        question,
        description,
        options: options.map(({ id, text }) => ({ id, text })),
        allowMultiple,
        requireLogin,
        // The input drops seconds, so an untouched time is sent back as it was.
        closesAt: closesAt === initialClose ? (poll?.closesAt ?? null) : closesAt ? new Date(closesAt).toISOString() : null,
      });
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };

  return (
    <form ref={form} className="stack poll-form" onSubmit={submit} noValidate>
      <Alert>{error?.message}</Alert>
      <Field
        as="textarea"
        rows={2}
        label="Question"
        placeholder="What should we build next?"
        maxLength={200}
        value={question}
        error={fields.question}
        onChange={(e) => setQuestion(e.target.value)}
      />
      <Field
        label="Details (optional)"
        placeholder="Anything voters should know before choosing"
        maxLength={500}
        value={description}
        error={fields.description}
        onChange={(e) => setDescription(e.target.value)}
      />

      <fieldset className="field" disabled={locked}>
        <legend>Options</legend>
        <ol className="option-inputs">
          {options.map((option, i) => {
            const problem = fields[`options.${i}`];
            return (
              <li key={option.key}>
                <div className="option-input">
                  <input
                    className="input"
                    data-key={option.key}
                    aria-label={`Option ${i + 1}`}
                    aria-invalid={Boolean(problem)}
                    aria-describedby={problem ? `option-${option.key}` : undefined}
                    placeholder={`Option ${i + 1}`}
                    maxLength={100}
                    value={option.text}
                    onChange={(e) =>
                      setOptions(options.map((o) => (o === option ? { ...o, text: e.target.value } : o)))
                    }
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.nativeEvent.isComposing && i === options.length - 1) {
                        e.preventDefault();
                        if (option.text.trim()) addOption();
                      }
                    }}
                  />
                  {options.length > MIN_OPTIONS && !locked && (
                    <button
                      type="button"
                      className="btn btn-quiet btn-icon"
                      aria-label={`Remove option ${i + 1}`}
                      onClick={() => setOptions(options.filter((o) => o !== option))}
                    >
                      <X size={18} aria-hidden="true" />
                    </button>
                  )}
                </div>
                {problem && (
                  <p id={`option-${option.key}`} className="field-error">
                    {problem}
                  </p>
                )}
              </li>
            );
          })}
        </ol>
        {fields.options && <p className="field-error">{fields.options}</p>}
        {locked ? (
          <p className="field-hint">Voting has started, so options and voting rules are fixed.</p>
        ) : (
          options.length < MAX_OPTIONS && (
            <button type="button" className="btn btn-small add-option" onClick={addOption}>
              <Plus size={16} aria-hidden="true" /> Add option
            </button>
          )
        )}
      </fieldset>

      <fieldset className="field rules" disabled={locked}>
        <legend>Voting rules</legend>
        <Toggle
          label="Let people choose more than one option"
          checked={allowMultiple}
          onChange={setAllowMultiple}
        />
        <Toggle
          label="Only signed-in people can vote"
          hint="One vote per account. Without this, it's one vote per browser and nobody needs an account."
          checked={requireLogin}
          onChange={setRequireLogin}
        />
      </fieldset>

      <Field
        type="datetime-local"
        label="Close automatically (optional)"
        hint="Leave empty to close the poll yourself."
        value={closesAt}
        error={fields.closesAt}
        onChange={(e) => setClosesAt(e.target.value)}
      />

      <div className="actions">
        <button className="btn btn-primary" disabled={busy}>
          {busy ? 'Saving…' : submitLabel}
        </button>
        <button type="button" className="btn btn-quiet" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function Toggle({ label, hint, checked, onChange }) {
  return (
    <label className="toggle">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>
        {label}
        {hint && <small>{hint}</small>}
      </span>
    </label>
  );
}
