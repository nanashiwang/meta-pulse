import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installCreatorNative } from './creator-native.js';

const tick = () => new Promise((resolve) => setImmediate(resolve));
function fixture() {
  const events = {},
    writes = [],
    hooks = {};
  let en = true;
  const user = { username: 'reader', mail_status: 1, id: '2', status: 'normal' };
  const element = () => ({
    dataset: {},
    children: [],
    get childElementCount() {
      return this.children.length;
    },
    append(...nodes) {
      this.children.push(...nodes);
    },
    remove() {
      this.isConnected = false;
    },
    setAttribute(k, v) {
      this[k] = v;
    },
    addEventListener(k, v) {
      this[k] = v;
    },
  });
  const header = {
    after(n) {
      this.node = n;
      n.isConnected = true;
    },
  };
  const host = {
    document: {
      querySelector() {
        return { getAttribute: () => '/users/amy', closest: () => header };
      },
      createElement: element,
    },
    location: { pathname: '/users/amy/answers' },
    MutationObserver: class {
      constructor(fn) {
        hooks.update = fn;
      }
      observe() {}
      disconnect() {
        delete hooks.update;
      }
    },
    AbortController,
    queueMicrotask,
    setTimeout,
    clearTimeout,
    crypto: globalThis.crypto,
    addEventListener(k, fn) {
      events[k] = fn;
    },
    removeEventListener(k) {
      delete events[k];
    },
    async fetch(path, o) {
      assert.equal(o.credentials, 'same-origin');
      let data;
      if (path.includes('profile?')) data = { username: 'amy', level: 2, followers: writes.length, signature: '<img>' };
      else if (path.includes('state?')) data = { self: false, following: writes.length > 0 };
      else {
        writes.push(o);
        data = { ok: true };
      }
      return { ok: true, json: async () => ({ data }) };
    },
  };
  const dispose = installCreatorNative(
    {
      getLanguage: () => (en ? 'en_US' : 'zh_CN'),
      getUser: () => user,
      getToken: () => 'example',
      subscribeUser(fn) {
        hooks.user = fn;
        return () => delete hooks.user;
      },
      onLanguageChanged(fn) {
        hooks.lang = () => {
          en = !en;
          fn();
        };
        return () => delete hooks.lang;
      },
    },
    host
  );
  return { dispose, host, hooks, header, writes, user, events };
}
test('native creator controls mount once, render authored text literally, refresh author follows and clean up', async () => {
  const f = fixture();
  await tick();
  const node = f.header.node;
  assert.equal(node.hidden, false);
  assert.equal(node.children[1].textContent, '<img>');
  const tools = node.children.at(-1);
  assert.equal(tools.children[0].href, '/latest?creator=amy');
  assert.equal(tools.children[1].textContent, 'Follow author');
  f.hooks.update();
  await tick();
  assert.equal(f.header.node, node);
  await tools.children[1].click();
  assert.equal(f.writes.length, 1);
  assert.deepEqual(JSON.parse(f.writes[0].body), { op: 'follow', creator: 'amy' });
  assert.equal(tools.children[1].textContent, 'Unfollow');
  f.hooks.lang();
  await tick();
  assert.equal(f.header.node.children.at(-1).children[1].textContent, '取消关注');
  f.host.location.pathname = '/users/settings/profile';
  f.hooks.update();
  await tick();
  assert.equal(f.header.node.isConnected, false);
  f.dispose();
  assert.deepEqual(Object.keys(f.events), []);
  assert.deepEqual(Object.keys(f.hooks), []);
});
test('stale controls cannot write after account switch or route change', async () => {
  const f = fixture();
  await tick();
  const btn = f.header.node.children.at(-1).children[1];
  f.user.id = '9';
  await btn.click();
  assert.equal(f.writes.length, 0);
  f.hooks.user();
  await tick();
  f.host.location.pathname = '/users/bob';
  f.hooks.update();
  await tick();
  assert.equal(f.header.node.isConnected, false);
  f.dispose();
});
