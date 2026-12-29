'use strict';
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const read = name => fs.readFileSync(path.resolve(__dirname, name), 'utf8');
const script = read('../src/connect-market.js');
const origin = 'https://community.test';
const endpoint = '/connect/api/market/';
const id = '10010000000000108';
const member = { id: '10020000000000007', username: 'alex', status: 'normal', mail_status: 1, role_id: 1 };
const stats = { ratings: 2, stars: 9, followers: 1, favorites: 2 };
const entry = {
  name: 'Paper search', kind: 'mcp', version: '1.0', tags: ['Library', '研究'], summary: 'A collection of articles',
  changes: 'New filters', config: 'Set APP_KEY locally', permissions: ['network', 'read_files'], safety: 'Titles only',
};
const publicRow = { id, username: 'alex', entry, stats, published_at: 1700000000000 };
const row = { ...publicRow, status: 'pending', revision: 3, updated_at: 1700000000000, source_page: 1, owner: true };
const detail = { ...publicRow, history: [{ version: '1.0', changes: entry.changes, published_at: publicRow.published_at }], mine: { rating: 0, favorite: false, follow: false } };
const flush = () => new Promise(resolve => setImmediate(resolve));

// No DOM dependency for the ordinary production node --test suite.
function fixture(query = '', user = member, reply = () => ({ items: [publicRow] }), language = 'zh_CN') {
  const window = { location: { origin, search: query }, MetarI18n: { getLanguage: () => language } };
  const calls = [], routes = [], handlers = {};
  const body = {}, grid = { innerHTML: '', insertAdjacentHTML(_, s) { this.innerHTML += s; } }, more = {}, feedback = {}, posts = {};
  const page = {
    querySelector: sel => ({ '[data-body]': body, '[data-grid]': grid, '[data-more]': more, '[data-feedback]': feedback, '[data-sources]': posts })[sel],
    addEventListener: (name, fn) => { handlers[name] = fn; },
    removeEventListener: name => { delete handlers[name]; },
    remove() { this.parentNode = null; },
  };
  const root = { ownerDocument: { createElement: () => page }, replaceChildren(element) { element.parentNode = this; } };
  vm.runInNewContext(script, { window, URL, URLSearchParams });
  const cleanup = window.MetarConnectMarket.mount(root, { user, api: async (url, options) => {
    calls.push([url, options]); return reply(url, options);
  }, navigate: href => routes.push(href) });
  return { calls, routes, handlers, body, grid, more, feedback, page, posts, cleanup };
}

test('catalog search encodes only filters, renders four kinds and escapes hostile post metadata', async () => {
  const rows = ['mcp', 'skill', 'agent', 'workflow'].map((kind, i) => ({ ...publicRow, id: String(i + 1), username: '<img>',
    entry: { version: entry.version, kind, name: '<b>untrusted</b>', summary: '<script>bad()</script>', tags: ['<svg onload>'] } }));
  const v = fixture('?q=docs+%26+AI&user_id=6', null, () => ({ items: rows, next: '4' }));
  await flush();
  assert.equal(v.calls[0][0], endpoint + 'items?q=docs+%26+AI');
  assert.equal(v.calls[0][1].method, 'GET');
  assert.match(v.page.innerHTML, /开发者中心/);
  assert.doesNotMatch(v.page.innerHTML, /市场审阅/);
  for (const name of ['MCP', 'Skill', 'Agent', 'Workflow']) assert.ok(v.grid.innerHTML.includes(name));
  assert.match(v.grid.innerHTML, /&lt;b&gt;untrusted/);
  assert.doesNotMatch(v.grid.innerHTML, /<script>|<img>|<svg onload/);
  assert.match(v.more.innerHTML, /加载更多/);
  const search = value => v.handlers.submit({ preventDefault() {}, target: { dataset: { form: 'search' }, elements: { q: { value } } } });
  search('api_key: fake'); assert.equal(v.routes.length, 0); assert.match(v.feedback.textContent, /凭据/);
  search('a & b'); assert.equal(v.routes[0], '/connect/market?q=a+%26+b');
  v.cleanup(); assert.deepEqual(v.handlers, {});
});

test('private routes fail closed for guests and inactive members; admin is gated separately', async () => {
  for (const user of [null, { ...member, status: 'suspended' }, { ...member, mail_status: 2 }]) {
    for (const view of ['submit', 'mine', 'admin', 'follow', 'favorite']) {
      const v = fixture('?view=' + view, user); await flush();
      assert.equal(v.calls.length, 0); assert.match(v.body.innerHTML, /社区登录/);
    }
  }
  const v = fixture('?view=admin', member); await flush();
  assert.equal(v.calls.length, 0); assert.match(v.body.innerHTML, /无此权限/);
  const admin = fixture('?view=admin', { ...member, role_id: 2 }, () => ({ items: [row] })); await flush();
  assert.equal(admin.calls[0][0], endpoint + 'admin?status=pending');
  assert.match(admin.grid.innerHTML, /其他管理员/); assert.doesNotMatch(admin.grid.innerHTML, /批准上线/);
});

test('English detail keeps native discussion, version, security and interaction states distinct', async () => {
  const v = fixture('?view=follow&id=' + id, member, () => ({ ...detail, entry: { ...entry, config: '<img onerror>' } }), 'en_US');
  await flush();
  assert.equal(v.calls[0][0], endpoint + 'detail?id=' + id);
  assert.match(v.body.innerHTML, /Version history/); assert.match(v.body.innerHTML, /Before you use it/);
  assert.ok(v.body.innerHTML.includes('/questions/' + id)); assert.match(v.body.innerHTML, /4\.5 \(2\)/);
  assert.match(v.body.innerHTML, /&lt;img onerror&gt;/); assert.doesNotMatch(v.body.innerHTML, /<iframe|<img|<script/);
  assert.match(v.body.innerHTML, /data-action="rating"/);
  const own = fixture('?id=' + id, member, () => ({ ...detail, owner: true })); await flush();
  assert.doesNotMatch(own.body.innerHTML, /data-action="rating"/);
  const invalid = fixture('?id=..%2F1'); await flush(); assert.equal(invalid.calls.length, 0);
});

test('my submissions and personal lists use independent scopes and private notes stay escaped', async () => {
  for (const scope of ['follow', 'favorite']) {
    const v = fixture('?view=' + scope); await flush();
    assert.equal(v.calls[0][0], endpoint + 'items?scope=' + scope);
  }
  const mine = fixture('?view=mine&status=returned', member, () => ({ items: [{ ...row, status: 'returned', note: '<script>return</script>', live: entry }] }));
  await flush();
  assert.equal(mine.calls[0][0], endpoint + 'mine?status=returned');
  assert.match(mine.grid.innerHTML, /提交新版/); assert.match(mine.grid.innerHTML, /下架/);
  assert.match(mine.grid.innerHTML, /&lt;script&gt;return/);
  const pending = fixture('?view=submit&id=' + id, member, () => ({ items: [row] })); await flush();
  assert.match(pending.body.innerHTML, /状态已变化/); assert.equal(pending.calls.length, 1);
});

test('cleanup and changed users suppress late responses; errors never echo transport details', async () => {
  for (const stop of [true, false]) {
    let release;
    const user = { ...member };
    const v = fixture('?view=mine', user, () => new Promise(resolve => { release = resolve; }));
    if (stop) v.cleanup(); else user.id = 'other';
    release({ items: [row] }); await flush(); assert.equal(v.grid.innerHTML, '');
  }
  const failure = fixture('', member, () => { throw Error('private message'); }); await flush();
  assert.match(failure.body.innerHTML, /重试/); assert.doesNotMatch(failure.body.innerHTML, /private message/);
});

// Optional offline Chromium contract. No external requests or production data.
const playwright = process.env.METAR_PLAYWRIGHT || process.env.PLAYWRIGHT_PACKAGE;
if (playwright) {
  const { chromium } = require(playwright);
  const css = ['../../src/styles.css', '../../shared/theme-tokens.css', '../src/styles.css', '../src/connect-market.css'].map(read).join('\n');
  let browser;
  before(async () => { browser = await chromium.launch({ headless: true, args: ['--disable-background-networking'] }); });
  after(async () => { await browser?.close(); });
  async function open(t, query = '', width = 390, user = member, en = false) {
    const page = await browser.newPage({ viewport: { width, height: 840 }, serviceWorkers: 'block' });
    page.setDefaultTimeout(3500);
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    t.after(async () => { await page.close(); assert.deepEqual(errors, []); });
    await page.route('**/*', route => {
      if (route.request().url() === origin + '/connect/market' + query && route.request().isNavigationRequest()) {
        return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html lang="zh" data-theme="${en ? 'light' : 'dark'}"><meta charset="utf-8"><style>${css}</style><main class="page"><section class="page-inner" id="root"></section></main></html>` });
      }
      errors.push('unexpected request'); return route.abort();
    });
    await page.goto(origin + '/connect/market' + query);
    await page.addScriptTag({ content: script });
    await page.evaluate(({ member, user, en, row, detail, publicRow }) => {
      window.MetarI18n = { getLanguage: () => en ? 'en_US' : 'zh_CN' };
      window.calls = []; window.navigation = []; window.saved = { ...detail.mine };
      window.currentRow = { ...row, owner: user?.id === member.id };
      window.api = async (path, options) => {
        calls.push([path, options]);
        if (window.fail) throw { status: window.fail };
        const u = new URL(path, location.origin);
        const name = u.pathname.split('/').pop();
        const body = options.body;
        switch (name) {
          case 'items': return u.searchParams.has('after') ? { items: [{ ...publicRow, id: '9', entry: { ...publicRow.entry, name: 'Book index', kind: 'skill' } }] } : { items: [publicRow], next: publicRow.id };
          case 'posts': return { items: [{ id: row.id, title: '<svg onload=bad()> My post' }], more: u.searchParams.get('page') === '1' };
          case 'submit': return { id: body.id, revision: body.revision + 1 };
          case 'mine': case 'admin': return { items: currentRow ? [currentRow] : [] };
          case 'decide': window.currentRow = null; return { id: row.id, revision: body.revision + 1 };
          case 'detail': return detail;
          case 'react': saved[body.action] = body.action === 'rating' ? body.value : !!body.value; return { mine: saved, stats: detail.stats };
          default: throw Error('invalid path');
        }
      };
      window.start = target => {
        if (window.stopMarket) stopMarket();
        history.replaceState({}, '', target);
        window.stopMarket = window.MetarConnectMarket.mount(document.querySelector('#root'), { api, user, navigate: href => navigation.push(href) });
      };
      start(location.href);
    }, { user, member, row, detail, publicRow, en });
    return page;
  }
  async function fits(page) {
    const bad = await page.evaluate(() => [...document.querySelectorAll('.cmk,.cmk-panel,.cmk-search,.cmk-editor,.cmk-grid,.cmk-split')]
      .filter(n => n.scrollWidth > n.clientWidth + 2 || n.getBoundingClientRect().right > innerWidth + 1).map(n => n.className));
    assert.deepEqual(bad, []);
  }
  const writes = page => page.evaluate(() => calls.filter(([, options]) => options.method === 'POST').map(([, options]) => options.body));
  test('browser: 320px dark editor, post picker, credential rejection, permission rules and plain JSON', async t => {
    const page = await open(t, '?view=submit', 320);
    await page.locator('[data-post]').selectOption(id);
    assert.equal(await page.inputValue('[name=id]'), id);
    await page.locator('[data-cmk=posts]').click();
    await page.locator('[data-post]').selectOption(id);
    await page.locator('[name=kind]').selectOption('workflow');
    for (const [field, value] of Object.entries({ name: 'Research', summary: 'Read abstracts', version: '2.0', tags: 'notes， 文献', changes: 'First version', config: 'api_key: fake', safety: 'No data leaves the device' })) {
      await page.fill(`[name=${field}]`, value);
    }
    await page.check('[value=none]'); await page.check('[value=read_files]');
    assert.equal(await page.isChecked('[value=none]'), false);
    await page.check('input[type=checkbox][required]');
    const submit = page.locator('form button.cmk-primary');
    await submit.click(); assert.match(await page.textContent('[data-feedback]'), /凭据/);
    await page.fill('[name=config]', 'Set APP_KEY locally');
    await page.fill('[name=id]', 'https://not-this-site.test/questions/42');
    await submit.click(); assert.equal((await writes(page)).length, 0);
    await page.fill('[name=id]', origin + '/questions/' + id + '/title');
    await page.uncheck('[value=read_files]');
    await submit.click(); assert.match(await page.textContent('[data-feedback]'), /请选择所需权限/);
    assert.equal((await writes(page)).length, 0);
    await page.check('[value=read_files]');
    await submit.click();
    assert.deepEqual((await writes(page))[0], { id, revision: 0, username: 'alex', source_page: 2, entry: {
      kind: 'workflow', name: 'Research', summary: 'Read abstracts', tags: ['notes', '文献'], version: '2.0',
      changes: 'First version', config: 'Set APP_KEY locally', permissions: ['read_files'], safety: 'No data leaves the device',
    } });
    assert.equal(await page.evaluate(() => navigation.at(-1)), '/connect/market?view=mine');
    await fits(page);
  });
  test('browser: light English discovery, pagination, routing, interactions and cleanup', async t => {
    const page = await open(t, '', 1200, member, true);
    await page.click('[data-cmk=more]');
    assert.equal(await page.locator('.cmk-card').count(), 2);
    await fits(page);
    await page.fill('[name=q]', 'Books & notes'); await page.click('form button');
    assert.equal(await page.evaluate(() => navigation.at(-1)), '/connect/market?q=Books+%26+notes');
    await page.locator('.cmk-card').first().click();
    await page.evaluate(() => start(navigation.at(-1)));
    await page.waitForSelector('[data-reader]');
    for (const width of [320, 390, 768, 1200]) { await page.setViewportSize({ width, height: 840 }); await fits(page); }
    for (const [action, value] of [['favorite', 1], ['follow', 1], ['rating', 4], ['rating', 0], ['follow', 0]]) {
      await page.click(`button[data-action=${action}][data-value="${value}"]`);
    }
    assert.deepEqual((await writes(page)).map(x => x.value), [1, 1, 4, 0, 0]);
    await page.evaluate(() => { stopMarket(); stopMarket(); });
    assert.equal(await page.locator('.cmk').count(), 0);
  });
  test('browser: admin review, return, conflict recovery, live takedown and owner resubmission', async t => {
    const page = await open(t, '?view=admin', 390, { ...member, id: '17', role_id: 2 });
    for (const action of ['approve', 'return', 'unlist']) {
      if (action !== 'approve') await page.evaluate(({ row, entry }) => {
        window.currentRow = { ...row, owner: false, live: entry }; start('?view=admin&status=all');
      }, { row, entry });
      const form = page.locator(`[data-action=${action}]`);
      await form.locator('..').locator('summary').click();
      if (action === 'approve') {
        await form.locator('input').check();
        await page.evaluate(() => { window.fail = 409; });
        await form.locator('button').click();
        assert.match(await page.locator('article [data-feedback]').textContent(), /刷新/);
        await page.evaluate(() => { window.fail = 0; });
      } else await form.locator('textarea').fill('说明用途');
      await fits(page);
      await form.locator('button').click();
      assert.deepEqual((await writes(page)).at(-1), { id, revision: 3, action, note: action === 'approve' ? '' : '说明用途' });
    }
    const mine = await open(t, '?view=mine', 768);
    await mine.evaluate(({ row, entry }) => { window.currentRow = { ...row, status: 'published', live: entry }; start('?view=mine'); }, { row, entry });
    await mine.locator('article a[href*="submit"]').click();
    await mine.evaluate(() => start(navigation.at(-1)));
    assert.equal(await mine.inputValue('[name=version]'), '');
    assert.equal(await mine.isDisabled('[name=kind]'), true);
    await mine.fill('[name=version]', '1.1'); await mine.fill('[name=changes]', 'More filters');
    await mine.check('input[type=checkbox][required]'); await mine.click('form button.cmk-primary');
    assert.equal((await writes(mine))[0].revision, 3);
  });
}
