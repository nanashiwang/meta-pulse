// Run separately with a local Playwright installation. Requests are intercepted;
// no forum service, test server, real content, credentials, or live writes.
'use strict';
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
const read = (name) => fs.readFileSync(path.resolve(__dirname, name), 'utf8');
let browser;
before(async () => {
  browser = await chromium.launch();
});
after(async () => browser?.close());
const css = ['../../src/styles.css', '../../shared/theme-tokens.css', '../src/styles.css', '../src/creators.css']
  .map(read)
  .join('\n');
async function open(t, width = 360, english = false, dark = true, overrides = {}) {
  const page = await browser.newPage({ viewport: { width, height: 800 } });
  const errors = [];
  page.setDefaultTimeout(4000);
  page.on('pageerror', (e) => errors.push(e.message));
  t.after(async () => {
    await page.close();
    assert.deepEqual(errors, []);
  });
  await page.route('**/*', (r) =>
    r.request().isNavigationRequest()
      ? r.fulfill({ contentType: 'text/html', body: '<!doctype html><meta charset="utf-8"><main id="view"></main>' })
      : r.abort()
  );
  await page.goto('https://forum.test/me?studio=profile');
  await page.addStyleTag({ content: css });
  for (const name of ['avatars', 'creators']) await page.addScriptTag({ content: read(`../src/${name}.js`) });
  await page.evaluate(
    ({ english, dark, overrides }) => {
      document.documentElement.dataset.theme = dark ? 'dark' : 'light';
      const user = { username: 'amy', display_name: 'Amy <test>', id: '2', mail_status: 1, status: 'normal' };
      const posts = ['First article', 'Second article', 'Third article'].map((title, i) => ({ id: String(11 + i), title }));
      const column = {
        id: '8',
        name: 'Series',
        version: 1,
        description: 'Try a sequence',
        author: user,
        posts: [posts[2]],
        count: 1,
        subscribers: 2,
      };
      const card = {
        ...user,
        signature: '<img onerror=alert(1)>',
        level: 3,
        followers: 3,
        version: 1,
        background: 'iris',
        avatar_frame: 'none',
        frame_allowed: true,
        options: ['Z1', 'Z2'],
        badges: ['Z1'],
        badge_mode: 'chosen',
        columns: [column],
        featured: [posts[0]],
        ...overrides,
      };
      const title = { key: 'post-week', name: '优秀作者', expires_at: Math.floor(Date.now() / 1000) + 3600 };
      const honors = { badges: [{ count: 1, kind: 'post' }], titles: [title], selection: '' };
      const folders = [
        { id: '1', name: 'default', default: true, count: 1 },
        { id: '3', name: 'Private notes', count: 0 },
      ];
      const bookmark = { ...posts[0], bookmark: '33', folder: '1' };
      let followed = false;
      window.writes = [];
      const answer = {
        token: () => 'fixture',
        async request(raw, options) {
          const u = new URL(raw, location.origin);
          const name = u.pathname.split('/').pop();
          if (options) {
            const c = JSON.parse(options.body);
            writes.push(c);
            if (c.op === 'profile') {
              Object.assign(card, c, { featured: c.posts.map((id) => posts.find((p) => p.id === id)) });
            }
            if (c.op === 'title') {
              honors.selected = title;
              honors.selection = title.key;
            }
            if (c.op === 'create_folder') folders.push({ name: c.name, id: '5', count: 0 });
            if (c.op === 'rename_folder') folders.find((f) => f.id === c.folder).name = c.name;
            if (c.op === 'move') bookmark.folder = c.folder;
            if (['follow', 'subscribe'].includes(c.op)) followed = true;
            if (['unfollow', 'unsubscribe'].includes(c.op)) followed = false;
            return { ok: true, id: '5' };
          }
          if (name === 'honors') return honors;
          if (name === 'awards')
            return {
              list: [
                { id: 'Z1', name: 'Writer', level: 2, earned_count: 2 },
                { id: 'Z2', name: 'Reader', level: 1, earned_count: 1 },
              ],
            };
          if (name === 'state') return { self: false, following: followed };
          if (name === 'column') return column;
          if (name === 'studio') return { ...card, milestones: { posts: 1, columns: 0, accepted: 2, collections: 21 } };
          if (name === 'profile') {
            if (raw.includes('/awards/')) return honors;
            return card.badge_mode === 'hidden' ? { ...card, milestones: undefined } : card;
          }
          if (name === 'items') return { items: [] };
          if (name === 'posts') return { items: posts };
          if (name === 'following') return { items: u.searchParams.get('kind') === 'columns' ? [column] : [user] };
          if (name === 'bookmarks')
            return {
              folders,
              items: [bookmark].filter((b) => !u.searchParams.get('folder') || u.searchParams.get('folder') === b.folder),
            };
          if (name === 'activity' || name === 'feed')
            return { items: [{ ...user, ...posts[0], created: 1700000000, answer_id: '123' }] };
          throw Error('unexpected view');
        },
      };
      window.mountTest = (search) => {
        const ctx = { answer, english, user, query: new URLSearchParams(search) };
        const el = document.querySelector('#view');
        window.dispose?.();
        el.innerHTML = MetarCreators.page(ctx);
        window.dispose = MetarCreators.mount(el, ctx);
      };
      mountTest('studio=profile');
    },
    { english, dark, overrides }
  );
  return page;
}
async function view(page, query) {
  await page.evaluate((q) => mountTest(q), query);
  await page.locator('[data-cr-body]:not([aria-busy])').waitFor();
}
async function fits(page) {
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  assert.equal(await page.locator('[data-cr-body]').evaluate((el) => el.scrollWidth <= el.clientWidth + 1), true);
}
async function writes(page) {
  return page.evaluate(() => window.writes);
}

test('mobile dark profile: photo crop, award selection, ordered featured posts, real badges and public reading', async (t) => {
  const p = await open(t, 340);
  await fits(p);
  assert.equal(await p.locator('.cr-hero img').count(), 0);
  await p.fill('input[name=signature]', 'New <signature>');
  await p.selectOption('select[name=title]', 'post-week');
  await p.click('form[data-cr-form=title] button');
  await p.locator('.cr-honor').waitFor();
  assert.equal(await p.inputValue('input[name=signature]'), 'New <signature>');
  const png = await p.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 400;
    canvas.height = 100;
    return canvas.toDataURL('image/png').split(',')[1];
  });
  await p.setInputFiles('input[name=photo]', {
    name: 'fixture.png',
    mimeType: 'image/png',
    buffer: Buffer.from(png, 'base64'),
  });
  await p.locator('.cr-cover img').waitFor();
  await p.click('summary');
  await p.click('[data-cr=add][data-index="1"]');
  await p.click('[data-cr=up]:enabled');
  await p.check('input[value=Z2]');
  await fits(p);
  await p.click('form[data-cr-form=profile] button[type=submit]');
  await p.locator('.cr-cover img').waitFor();
  const [h, save] = await writes(p);
  assert.deepEqual(h, { op: 'title', title_key: 'post-week' });
  assert.deepEqual(save.posts, ['12', '11']);
  assert.equal(save.signature, 'New <signature>');
  assert.equal(save.background, 'photo');
  assert.ok(save.cover.startsWith('/9j/'));
  assert.deepEqual(save.badges, ['Z1', 'Z2']);
  await view(p, 'creator=amy');
  assert.equal(await p.locator('.cr-signature').innerText(), 'New <signature>');
  assert.equal(await p.locator('.cr-reading li').count(), 2);
  await fits(p);
  await p.click('[data-cr=follow]');
  await p.click('[data-cr=unfollow]');
  await p.locator('[data-cr=follow]').waitFor();
  assert.deepEqual((await writes(p)).slice(-2), [
    { op: 'follow', creator: 'amy' },
    { op: 'unfollow', creator: 'amy' },
  ]);
  await view(p, 'order=following');
  assert.equal(await p.locator('.cr-event .cr-post').getAttribute('href'), '/questions/11/123');
  await fits(p);
});
test('desktop English: maintain and read a column; mobile private folders', async (t) => {
  const p = await open(t, 1080, true, false);
  await fits(p);
  await view(p, 'studio=columns');
  await p.click('[data-cr=new]');
  await p.fill('input[name=name]', 'Collection');
  await p.click('summary');
  await p.click('[data-cr=add][data-index="0"]');
  await p.click('form[data-cr-form=column] button[type=submit]');
  await p.click('[data-cr=edit]');
  await p.fill('input[name=name]', 'A better name');
  await p.click('[data-cr=remove]');
  await p.click('form[data-cr-form=column] button[type=submit]');
  await p.click('[data-cr=edit]');
  p.once('dialog', (d) => d.accept());
  await p.click('[data-cr=delete_column]');
  await p.locator('[data-cr=new]').waitFor();
  const [created, edit, remove] = await writes(p);
  assert.deepEqual(created.posts, ['11']);
  assert.equal(created.op, 'create_column');
  assert.equal(edit.name, 'A better name');
  assert.deepEqual(edit.posts, []);
  assert.deepEqual(remove, { op: 'delete_column', column: '8', version: 1 });
  await view(p, 'column=8');
  assert.equal(await p.locator('.cr-reading a').getAttribute('href'), '/questions/13');
  await p.click('[data-cr=subscribe]');
  await p.click('[data-cr=unsubscribe]');
  await p.setViewportSize({ width: 320, height: 740 });
  await view(p, 'studio=bookmarks');
  await fits(p);
  assert.equal(await p.locator('.cr-private').innerText(), 'Private');
  await p.fill('form[data-cr-form=create_folder] input', 'My private list');
  await p.click('form[data-cr-form=create_folder] button');
  await p.fill('form[data-cr-form=rename_folder] input', 'Read later');
  await p.click('form[data-cr-form=rename_folder] button');
  await p.click('[data-cr=folder][data-id=""]');
  await p.selectOption('form[data-cr-form=move] select', '5');
  await p.click('form[data-cr-form=move] button');
  await p.click('[data-cr=folder][data-id="5"]');
  await fits(p);
  p.once('dialog', (d) => d.accept());
  await p.click('[data-cr=delete_folder]');
  await p.locator('[data-cr=unbookmark]').waitFor();
  const changes = (await writes(p)).slice(-4);
  assert.deepEqual(
    changes.map((c) => c.op),
    ['create_folder', 'rename_folder', 'move', 'delete_folder']
  );
  assert.deepEqual(changes[2], { op: 'move', bookmark: '33', from: '1', folder: '5' });
  await view(p, 'studio=following');
  await p.click('[data-cr=columns]');
  await p.locator('.cr-series a').first().waitFor();
  await fits(p);
});

test('Answer Personal header: inject once, follow with live state, remove after SPA navigation', async (t) => {
  const p = await open(t, 375, false);
  await p.evaluate(() => {
    window.dispose();
    history.pushState({}, '', '/users/amy');
    document.querySelector('#view').innerHTML =
      '<div class="d-md-flex d-block flex-wrap justify-content-between"><div><a href="/users/amy" class="link-dark h3 mb-0">Amy</a></div></div>';
    window.fetch = async (path, o) => {
      const data = path.includes('/profile?')
        ? { username: 'amy', signature: '<b>hi</b>', level: 2, followers: writes.length }
        : path.includes('/state?')
          ? { self: false, following: writes.length > 0 }
          : { ok: true };
      if (o.method === 'POST') writes.push(JSON.parse(o.body));
      return { ok: true, json: async () => ({ data }) };
    };
  });
  await p.addScriptTag({
    type: 'module',
    content:
      read('../../../services/forum-plugin/user-center-pulse/creator-native.js') +
      `\nwindow.detach=installCreatorNative({getLanguage:()=> 'en_US',getToken:()=> 'fixture',getUser:()=>({username:'bob',id:'2',mail_status:1})});`,
  });
  await p.locator('[data-creator-native] button').click();
  await p.getByText('Unfollow').waitFor();
  assert.equal(await p.locator('[data-creator-native]').count(), 1);
  assert.equal(await p.locator('[data-creator-native] b').count(), 0);
  await p.evaluate(() => {
    history.pushState({}, '', '/users/bob');
    document.querySelector('a').href = '/users/bob';
  });
  await p.locator('[data-creator-native] button').waitFor({ state: 'detached' });
  await p.evaluate(() => window.detach());
  assert.equal(await p.locator('[data-creator-native]').count(), 0);
});

test('showcase receives only verified usernames for public and studio views, survives follow refresh', async (t) => {
  const p = await open(t, 390, true);
  await p.evaluate(() => {
    window.events = [];
    document.addEventListener('metar:creator-ready', (event) => {
      const slot = event.target.querySelector('[data-creator-showcase]');
      events.push({ ...event.detail, slot: slot.dataset.username, viewOnRoot: event.target.dataset.view });
      if (!slot.firstChild) slot.append(document.createElement('span'));
    });
  });
  await view(p, 'creator=AMY');
  await p.evaluate(() => (window.initialSlot = document.querySelector('[data-creator-showcase]').firstChild));
  await p.click('[data-cr=follow]');
  await p.locator('[data-cr=unfollow]').waitFor();
  assert.ok(await p.evaluate(() => window.initialSlot === document.querySelector('[data-creator-showcase]').firstChild));
  await view(p, 'studio=profile');
  await view(p, 'studio=bookmarks');
  assert.equal(await p.locator('[data-creator-showcase]').count(), 0);
  const ev = await p.evaluate(() => events);
  assert.ok(ev.length >= 2);
  assert.equal(ev[0].view, 'creator');
  assert.equal(ev.at(-1).view, 'profile');
  assert.ok(ev.every((e) => e.username === 'amy' && e.slot === 'amy' && e.viewOnRoot === e.view));
  assert.equal(ev[0].milestones, undefined);
  assert.deepEqual(ev.at(-1).milestones, { posts: 1, columns: 0, accepted: 2, collections: 21 });
});

test('showcase UI consumes the mounted projection and never signs a share link with studio state', async (t) => {
  const p = await open(t, 320, true);
  await p.addStyleTag({ content: read('../src/showcase.css') });
  await p.addScriptTag({ content: read('../src/showcase.js') });
  await p.evaluate(() => {
    Object.defineProperty(navigator, 'share', { value: async ({ url }) => (window.shared = url) });
    window.clearWall = MetarShowcase.mount(document.querySelector('#view'), { english: true });
  });
  await view(p, 'studio=profile');
  assert.equal(await p.locator('[data-creator-showcase] li.earned').count(), 2);
  assert.equal(await p.locator('[data-creator-showcase] li.locked').count(), 3);
  await fits(p);
  await p.click('[data-share-creator]');
  assert.equal(await p.evaluate(() => window.shared), 'https://forum.test/latest?creator=amy');
  await view(p, 'creator=amy');
  assert.equal(await p.locator('[data-creator-showcase] li').count(), 0);
  assert.equal(await p.locator('[data-share-creator]').count(), 1);
  await p.evaluate(() => window.clearWall());
});

test('creator frames: both previews, CSS-only decoration, saved public card and explicit removal', async (t) => {
  for (const [width, english, dark] of [
    [320, false, true],
    [1050, true, false],
  ]) {
    const p = await open(t, width, english, dark);
    const selected = () => p.locator('.cr-portrait').evaluateAll((elements) => elements.map((el) => el.dataset.frame));
    const options = p.locator('[name=avatar_frame]');
    assert.equal(await options.count(), 5);
    assert.deepEqual(await selected(), ['none', 'none']);
    const picker = p.locator('.cr-frame-picker');
    assert.match(await picker.innerText(), english ? /Avatar frame/ : /头像框/);
    const effects = new Set();
    for (const key of ['bamboo', 'tide', 'amber', 'orbit']) {
      await p.check(`[name=avatar_frame][value=${key}]`);
      assert.deepEqual(await selected(), [key, key]);
      const rim = await p
        .locator('.cr-hero .cr-portrait')
        .evaluate((el) => getComputedStyle(el, '::before').backgroundImage);
      assert.match(rim, /conic-gradient/);
      assert.doesNotMatch(rim, /url\(/);
      effects.add(rim);
    }
    assert.equal(effects.size, 4);
    assert.deepEqual(await writes(p), []);
    await fits(p);
    await p.click('[data-cr-form=profile] button[type=submit]');
    await p.locator('[name=avatar_frame][value=orbit]:checked').waitFor();
    const command = (await writes(p))[0];
    assert.equal(command.avatar_frame, 'orbit');
    assert.ok(!('avatar' in command));
    await view(p, 'creator=amy');
    assert.deepEqual(await selected(), ['orbit']);
    assert.equal(await p.locator('.cr-event .cr-portrait').count(), 0);
    await view(p, 'studio=profile');
    await p.check('[name=avatar_frame][value=none]');
    await p.click('[data-cr-form=profile] button[type=submit]');
    await p.locator('[name=avatar_frame][value=none]:checked').waitFor();
    await view(p, 'creator=amy');
    assert.deepEqual(await selected(), ['none']);
    assert.equal((await writes(p))[1].avatar_frame, 'none');
    assert.equal(
      await p.locator('.cr-hero .cr-portrait').evaluate((el) => getComputedStyle(el, '::before').content),
      'none'
    );
  }
});

test('a locked frame is a local preview only; other profile edits still save', async (t) => {
  const p = await open(t, 375, true, false, { level: 2, frame_allowed: false });
  await p.check('input[name=avatar_frame][value=amber]');
  assert.match(await p.locator('.cr-frame-picker').innerText(), /Lv.3/);
  assert.equal(await p.locator('.cr-hero .cr-portrait').getAttribute('data-frame'), 'amber');
  await p.fill('input[name=signature]', 'Still editable');
  await p.click('[data-cr-form=profile] button[type=submit]');
  await p.locator('[name=avatar_frame][value=none]:checked').waitFor();
  const c = (await writes(p))[0];
  assert.equal(c.signature, 'Still editable');
  assert.equal(c.avatar_frame, undefined);
  await p.check('input[name=avatar_frame][value=bamboo]');
  await p.check('input[name=avatar_frame][value=none]');
  await p.click('[data-cr-form=profile] button[type=submit]');
  assert.equal((await writes(p))[1].avatar_frame, 'none');
  await view(p, 'creator=amy');
  assert.equal(await p.locator('.cr-hero .cr-portrait').getAttribute('data-frame'), 'none');
});

test('revoked badge selections never silently switch public milestones off on a signature edit', async (t) => {
  for (const english of [false, true]) {
    const p = await open(t, 360, english, true, {
      badges: [], options: english ? ['Z2'] : [], milestones: { posts: 1 },
    });
    await p.addScriptTag({ content: read('../src/showcase.js') });
    await p.evaluate(() => {
      MetarShowcase.mount(document.querySelector('#view'), {});
    });
    await view(p, 'creator=amy');
    assert.equal(await p.locator('.ms-panel .earned').count(), 1);
    await view(p, 'studio=profile');
    assert.equal(await p.inputValue('[name=badge_mode]'), 'chosen');
    assert.match(await p.locator('[data-cr-form=profile]').innerText(), english ? /still public/ : /仍公开/);
    await p.fill('[name=signature]', 'New signature');
    const save = p.locator('[data-cr-form=profile] button[type=submit]');
    await save.click();
    assert.deepEqual(await writes(p), []);
    assert.equal(await p.inputValue('[name=signature]'), 'New signature');
    if (english) await p.check('[name=badge][value=Z2]');
    else await p.selectOption('[name=badge_mode]', 'hidden');
    await save.click();
    const [saved] = await writes(p);
    assert.equal(saved.badge_mode, english ? 'chosen' : 'hidden');
    assert.deepEqual(saved.badges, english ? ['Z2'] : []);
    assert.equal(saved.signature, 'New signature');
    await view(p, 'creator=amy');
    assert.equal(await p.locator('.ms-panel .earned').count(), english ? 1 : 0);
    assert.equal(await p.locator('.ms-panel .locked').count(), 0);
    await view(p, 'studio=profile');
    assert.ok(await p.locator('.ms-panel .locked').count());
  }
});

test('an incomplete badge catalog does not replace a valid saved selection with automatic display', async (t) => {
  const p = await open(t, 375, true, false, { options: ['Z3'], badges: ['Z3'] });
  assert.equal(await p.locator('[name=badge_mode]').count(), 0);
  await p.fill('[name=signature]', 'Only the signature');
  await p.click('[data-cr-form=profile] button[type=submit]');
  const [saved] = await writes(p);
  assert.equal(saved.badge_mode, 'chosen');
  assert.deepEqual(saved.badges, ['Z3']);
});

test('copy public library address from the confirmed creator or column, never the page query', async t => {
  const p = await open(t, 340);
  await p.evaluate(() => {
    Object.defineProperty(navigator, 'clipboard', {value: {writeText: async text => { window.copied = text; }}});
  });
  for (const [search, target] of [['creator=amy', 'creator/amy'], ['column=8', 'column/8']]) {
    await view(p, search);
    await p.locator('[data-cr="library"]').click();
    assert.equal(await p.evaluate(() => window.copied), 'https://forum.test/mcp/library/' + target);
    await fits(p);
  }
  assert.deepEqual(await writes(p), []);
});
