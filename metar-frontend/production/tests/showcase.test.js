'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { progress, mount } = require('../src/showcase.js');
test('real achievements are reversible; progress/locked and missing values stay off public profiles', () => {
  const m = { posts: 1, columns: 1, accepted: 9, collections: 99 };
  assert.deepEqual(
    progress(m, false, false).map((b) => b.name),
    ['初次发帖', '乐于助人', '专栏作者']
  );
  assert.equal(progress(m, true, true).length, 5);
  assert.equal(progress({ ...m, accepted: 10, collections: 100, projects: 1 }, true, false).length, 6);
  assert.deepEqual(progress(null, false, false), []);
  assert.deepEqual(
    progress({ projects: '9', posts: -5, columns: 0, accepted: 0, collections: 0 }, false, false),
    []
  );
});
test('share uses only the mounted public identity, not current query or personal page', async () => {
  let notify,
    copied,
    removed = false;
  const button = { isConnected: true },
    status = { hidden: true };
  const slot = {
    dataset: { view: 'profile', username: 'alice' },
    querySelector: (s) => (s.includes('status') ? status : button),
  };
  const doc = {
    location: { origin: 'https://test.invalid' },
    defaultView: {
      navigator: {
        clipboard: {
          writeText: (s) => {
            copied = s;
          },
        },
      },
    },
  };
  const view = {
    ownerDocument: doc,
    querySelector: () => slot,
    addEventListener: (k, fn) => (notify = fn),
    removeEventListener: (k, fn) => (removed = fn === notify),
  };
  const done = mount(view);
  notify({ detail: { username: 'other', view: 'profile' } });
  assert.equal(slot.innerHTML, undefined);
  notify({ detail: { username: 'alice', view: 'profile', milestones: { posts: 1 } } });
  await button.onclick();
  assert.equal(copied, 'https://test.invalid/latest?creator=alice');
  assert.equal(status.hidden, false);
  done();
  assert.ok(removed);
});
