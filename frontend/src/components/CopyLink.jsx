import { Check, Copy } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

export default function CopyLink({ url }) {
  const [copied, setCopied] = useState(false);
  const input = useRef(null);

  useEffect(() => {
    if (!copied) return undefined;
    const timer = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(timer);
  }, [copied]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
    } catch {
      input.current.select(); // Clipboard blocked: leave it ready for Ctrl+C.
    }
  };

  return (
    <div className="copy-link">
      <input
        ref={input}
        className="input"
        readOnly
        value={url}
        aria-label="Voting link"
        onFocus={(e) => e.target.select()}
      />
      <button className="btn btn-primary" onClick={copy}>
        {copied ? <Check size={16} aria-hidden="true" /> : <Copy size={16} aria-hidden="true" />}
        <span aria-live="polite">{copied ? 'Copied' : 'Copy link'}</span>
      </button>
    </div>
  );
}
