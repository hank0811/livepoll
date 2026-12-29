import { useEffect, useRef } from 'react';
import { Alert } from './States';

/** Uses the native dialog, which traps focus and closes on Escape. */
export default function ConfirmDialog({ title, text, confirmLabel, busy, error, onConfirm, onCancel }) {
  const dialog = useRef(null);
  useEffect(() => {
    dialog.current.showModal();
  }, []);

  return (
    <dialog
      ref={dialog}
      className="dialog"
      aria-labelledby="dialog-title"
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) onCancel();
      }}
    >
      <h2 id="dialog-title">{title}</h2>
      <p>{text}</p>
      <Alert>{error}</Alert>
      <div className="actions actions-end">
        <button className="btn" onClick={onCancel} disabled={busy}>
          Cancel
        </button>
        <button className="btn btn-danger" onClick={onConfirm} disabled={busy}>
          {confirmLabel}
        </button>
      </div>
    </dialog>
  );
}
