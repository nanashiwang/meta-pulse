'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const { webcrypto } = require('node:crypto');
const js = fs.readFileSync(require.resolve('../src/creators.js'), 'utf8');
const next = () => new Promise((resolve) => setImmediate(resolve));
const viewer = { id: '2', username: 'reader', status: 'normal', mail_status: 1 };
const publicCard = {
  username: 'amy',
  display_name: 'Ada <img>',
  signature: '<script>1</script>',
  background: 'lake',
  level: 2,
  followers: 3,
  columns: [],
  featured: [{ id: '12', title: 'Tea & <cookies>' }],
  badges: [],
};
function fixture(search, respond, user = viewer, english = true) {
  const handlers = {},
    events = {},
    calls = [],
    window = {
      crypto: webcrypto,
      setTimeout,
      clearTimeout,
      addEventListener(key, fn) {
        events[key] = fn;
      },
      removeEventListener(key) {
        delete events[key];
      },
    };
  vm.runInNewContext(js, { window, URLSearchParams });
  const status = {},
    body = {
      querySelector() {
        return null;
      },
      setAttribute() {},
      removeAttribute() {},
    };
  const el = {
    isConnected: true,
    addEventListener(k, f) {
      handlers[k] = f;
    },
    removeEventListener(k) {
      delete handlers[k];
    },
    querySelector(q) {
      return q === '[data-cr-status]' ? status : body;
    },
  };
  const answer = {
    session: 'initial',
    token() {
      return this.session;
    },
    async request(url, opts) {
      calls.push([url, opts]);
      return respond(url, opts);
    },
  };
  const ctx = { english, query: new URLSearchParams(search), user, answer };
  const html = window.MetarCreators.page(ctx);
  assert.equal(typeof html, 'string');
  assert.equal(calls.length, 0);
  const dispose = window.MetarCreators.mount({ querySelector: () => el }, ctx);
  assert.equal(typeof dispose, 'function');
  return {
    html,
    body,
    status,
    dispose,
    calls,
    events,
    handlers,
    answer,
    click: (cr, data = {}) => handlers.click({ target: { closest: () => ({ dataset: { cr, ...data } }) } }),
  };
}
test('guests see public posts only, native author and reviewed own projects; awards and badges degrade independently', async () => {
  const f = fixture(
    'creator=amy',
    async (url) => {
      if (url.includes('creators/profile?')) return publicCard;
      if (url.includes('/activity?'))
        return { items: [{ ...publicCard, id: '12', title: 'Hello', created: 123, answer_id: '23' }] };
      if (url.includes('marketplace/items?creator=amy'))
        return {
          items: [
            {
              id: '3',
              title: 'Showcase',
              status: 'published',
              author: { username: 'amy' },
              entry: { kind: 'project', relation: 'self' },
            },
            {
              id: '4',
              title: 'NO',
              status: 'published',
              author: { username: 'amy' },
              entry: { kind: 'project', relation: 'recommendation' },
            },
          ],
        };
      throw Error('unavailable');
    },
    null
  );
  await next();
  assert.match(f.html, /Creator profile/);
  assert.match(f.body.innerHTML, /Tea &amp; &lt;cookies&gt;/);
  assert.match(f.body.innerHTML, /\/questions\/12\/23/);
  assert.match(f.body.innerHTML, /Showcase/);
  assert.doesNotMatch(f.body.innerHTML, /<script>|<img>|NO|Private/);
  assert.ok(!f.calls.some(([p]) => /state|bookmarks|honors|studio/.test(p)));
  f.dispose();
});
test('unauthenticated or inactive users cannot load any personal data', async () => {
  for (const q of ['order=following', 'studio=profile', 'studio=bookmarks', 'studio=following', 'studio=columns']) {
    for (const user of [null, { ...viewer, mail_status: 2 }, { ...viewer, status: 'suspended' }]) {
      const f = fixture(q, () => assert.fail('read'), user, false);
      await next();
      assert.match(f.body.innerHTML, /登录/);
      assert.equal(f.calls.length, 0);
      f.dispose();
    }
  }
});
test('ambiguous writes retry the original request, restore read state and never use a browser actor', async () => {
  let attempts = 0;
  const f = fixture('column=12', (url, opts) => {
    if (opts) {
      if (++attempts === 1) throw Error('response lost');
      return { ok: true };
    }
    if (url.includes('state')) return { self: false, following: attempts === 2 };
    return {
      id: '12',
      author: { username: 'amy' },
      name: 'Archived articles',
      subscribers: 1,
      posts: [{ id: '10', title: 'One' }],
    };
  });
  await next();
  assert.match(f.body.innerHTML, /Follow column/);
  f.click('subscribe', { target: '12' });
  await next();
  assert.match(f.status.innerHTML, /Retry original/);
  f.click('retry');
  await next();
  const writes = f.calls.filter(([, o]) => o);
  assert.equal(writes.length, 2);
  const a = writes[0][1],
    b = writes[1][1];
  assert.equal(a.body, b.body);
  assert.deepEqual(JSON.parse(a.body), { op: 'subscribe', column: '12' });
  assert.equal(a.headers['Idempotency-Key'], b.headers['Idempotency-Key']);
  assert.equal(a.headers['X-Metar-Request'], '1');
  assert.match(f.body.innerHTML, /Unfollow/);
  assert.equal(f.body.inert, false);
  f.dispose();
});
test('cleanup and session replacement discard late private results and prevent writes', async () => {
  for (const change of [true, false]) {
    let finish;
    const p = new Promise((r) => (finish = r));
    const f = fixture('studio=bookmarks', () => p);
    if (change) {
      f.answer.session = 'another';
      f.events.storage();
    } else f.dispose();
    finish({ folders: [{ id: '3', name: 'SECRET' }], items: [] });
    await next();
    assert.doesNotMatch(f.body.innerHTML, /SECRET/);
    assert.deepEqual(Object.keys(f.handlers), []);
    assert.equal(f.calls.length, 1);
  }
});
test('management and public destinations use the existing shell queries in both languages', async () => {
  const f = fixture('studio=following', () => ({ items: [{ username: 'amy', display_name: 'A' }] }), viewer, false);
  await next();
  for (const key of ['bookmarks', 'profile', 'columns', 'following']) assert.ok(f.html.includes('/me?studio=' + key));
  assert.match(f.body.innerHTML, /\/latest\?creator=amy/);
  assert.match(f.body.innerHTML, /\/latest\?order=following/);
  assert.match(f.body.innerHTML, /取消关注/);
  f.dispose();
});

test('missing or unknown profile frames render unmodified avatars; no raw style is interpolated', async () => {
  for (const frame of [undefined, 'url(https://other.invalid)', 'constructor', 'wrong" onclick="bad()']) {
    const f = fixture(
      'creator=amy',
      async (url) => (url.includes('creators/profile?') ? { ...publicCard, avatar_frame: frame } : { items: [] }),
      null
    );
    await next();
    assert.match(f.body.innerHTML, /cr-portrait" data-frame="none"/);
    assert.doesNotMatch(f.body.innerHTML, /other.invalid|onclick=|constructor/);
    f.dispose();
  }
});
