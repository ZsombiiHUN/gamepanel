import { track } from '../data/analytics';

// A button that copies `text`. It renders as plain HTML; the click handler is
// the small script in layouts/Base.astro, so no React reaches the browser.
// `event` names the click for analytics (see data/analytics.ts).

export function CopyButton({ text, label, event }: { text: string; label: string; event?: string }) {
  return (
    <button type="button" className="copy" data-copy={text} aria-label={label} title={label} {...track(event)}>
      <svg className="copy-icon" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
        strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
        <path d="M10.5 5.5v-2a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2" />
      </svg>
      <svg className="copy-done" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
        strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="m3.5 8.5 3 3 6-7" />
      </svg>
    </button>
  );
}
