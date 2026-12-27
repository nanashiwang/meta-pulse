// Answer owns the React field. The existing poll plugin owns validation,
// per-account drafts, attach/retry, choices, visibility, and vote history.
// Its <details> mounts asynchronously and may be replaced on language change.
export function bindIntentPoll(field, kind) {
  const form = field?.closest('form');
  if (!form) return undefined;
  const host = form.ownerDocument.defaultView;
  function sync() {
    const panel = form.querySelector('.metar-poll-composer');
    const toggle = panel?.querySelector('.metar-poll-enable input');
    if (!toggle) return;
    if (kind === 'poll') {
      if (panel.hasAttribute('data-intent-required')) return;
      panel.setAttribute('data-intent-required', '');
      panel.open = true;
      if (!toggle.checked) toggle.click();
    } else if (panel.hasAttribute('data-intent-required')) {
      // Explicitly leaving Poll must not publish a hidden ballot. Using the
      // native change handler keeps the options intact if the author returns.
      panel.removeAttribute('data-intent-required');
      if (toggle.checked) toggle.click();
      panel.open = false;
    }
  }
  sync();
  if (kind !== 'poll') return undefined;
  const observer = new host.MutationObserver(sync);
  observer.observe(form, { childList: true });
  return () => observer.disconnect();
}

if (typeof window !== 'undefined') window.MetarIntentPoll = bindIntentPoll;
