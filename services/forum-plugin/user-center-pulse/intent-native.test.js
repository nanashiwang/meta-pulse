import assert from 'node:assert/strict';
import test from 'node:test';
import { bindIntentPoll } from './intent-native.js';

function fixture() {
  let current;
  let notify;
  let changes = 0;
  const MutationObserver = class {
    constructor(handler) {
      notify = handler;
    }
    observe(target, options) {
      assert.equal(target, form);
      assert.deepEqual(options, { childList: true });
    }
    disconnect() {
      notify = undefined;
    }
  };
  const form = {
    ownerDocument: { defaultView: { MutationObserver } },
    querySelector: (selector) => (selector === '.metar-poll-composer' ? current : null),
  };
  const field = { closest: (selector) => (selector === 'form' ? form : null) };
  function mount(enabled = false) {
    const toggle = {
      checked: enabled,
      click() {
        this.checked = !this.checked;
        changes++;
      },
    };
    const attributes = new Set();
    current = {
      open: enabled,
      hasAttribute: (name) => attributes.has(name),
      setAttribute: (name) => attributes.add(name),
      removeAttribute: (name) => attributes.delete(name),
      querySelector: (selector) => (selector === '.metar-poll-enable input' ? toggle : null),
    };
    notify?.();
    return { panel: current, toggle };
  }
  return { field, mount, changes: () => changes, refresh: () => notify?.() };
}

test('poll type follows the real asynchronous composer and its language remount', () => {
  const f = fixture();
  const cleanup = bindIntentPoll(f.field, 'poll');
  const first = f.mount();
  assert.ok(first.panel.open && first.toggle.checked);
  f.refresh();
  assert.equal(f.changes(), 1);
  const second = f.mount(true);
  assert.ok(second.panel.hasAttribute('data-intent-required'));
  assert.equal(f.changes(), 1);
  cleanup();
  bindIntentPoll(f.field, 'resource');
  assert.equal(second.toggle.checked, false);
  assert.equal(second.panel.open, false);
  assert.equal(f.changes(), 2);
  assert.equal(f.mount().toggle.checked, false);
});

test('optional poll remains opt-in on ordinary posts; detached controls do nothing', () => {
  const f = fixture();
  const optional = f.mount(true);
  bindIntentPoll(f.field, 'discussion');
  bindIntentPoll(f.field, 'help');
  bindIntentPoll(null, 'poll');
  assert.equal(optional.toggle.checked, true);
  assert.equal(f.changes(), 0);
});
