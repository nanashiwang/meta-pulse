// Set KNOWLEDGE_BUILD_DIR to a production build, then run:
// node --test metar-frontend/production/tests/navigation-v2.browser.cjs
// All requests are intercepted. No HTTP server, live data or credentials.
'use strict';
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const { createHash } = require('node:crypto');

const dist = process.env.KNOWLEDGE_BUILD_DIR;
const options = { skip: !dist && 'Set KNOWLEDGE_BUILD_DIR to a production build' };
const origin = 'https://example.invalid';
let browser;
before(async () => {
  if (!dist) return;
  const { chromium } = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
  browser = await chromium.launch({ args: ['--disable-background-networking'] });
});
after(async () => browser?.close());

function posts(first, count, kind = 'tutorial') {
  return Array.from({ length: count }, (_, index) => ({
    id: String(first + index), title: `练习文档 ${first + index}：日常工具与使用方法`,
    description: '按顺序检查列表加载与后续导航、滚动和历史记录。',
    user_info: { username: 'Lin' }, metar_kind: kind, tags: [{ slug_name: 'wiki', display_name: '教程' }],
    show: 1, status: 1, answer_count: 0, view_count: 12,
    created_at: Math.floor(Date.now() / 1000) - index - 10,
  }));
}

async function open(t, initial, { failHelp = false } = {}) {
  const page = await browser.newPage({ viewport: { width: 1240, height: 680 }, serviceWorkers: 'block' });
  const errors = [], batches = [], externalHosts = [];
  let failNextHelp = failHelp;
  page.setDefaultTimeout(5000);
  page.on('pageerror', e => errors.push(e.message));
  t.after(async () => { await page.close(); assert.deepEqual(errors, []); });
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) { externalHosts.push(url.hostname); return route.abort(); }
    const { pathname, searchParams: q } = url;
    if (route.request().isNavigationRequest()) {
      const entry = pathname === '/download' ? 'shell.html' : pathname === '/knowledge' ? 'seo/knowledge.html' : 'seo/latest.html';
      if (pathname !== new URL(initial, origin).pathname) return route.abort();
      return route.fulfill({ path: path.join(dist, entry) });
    }
    if (pathname === '/metar-runtime-config.js') return route.fulfill({ path: path.join(dist, 'runtime-config.js') });
    if (pathname.startsWith('/metar-assets/')) {
      const file = path.join(dist, 'assets', path.basename(pathname));
      return fs.existsSync(file) ? route.fulfill({ path: file }) : route.abort();
    }
    const ok = data => route.fulfill({ json: { code: 200, data } });
    if (pathname.endsWith('/creators/column')) {
      return ok({ id: '13', name: '周记', author: { username: 'lin' }, subscribers: 7, posts: posts(1, 30) });
    }
    if (pathname.endsWith('/marketplace/items')) return ok({ items: [], count: 0, page: 1, page_size: 12 });
    if (pathname.endsWith('/tags/page')) return ok({ list: [], count: 0 });
    if (!pathname.endsWith('/question/page')) return ok(null);
    const order = q.get('order'), size = Number(q.get('page_size')), number = Number(q.get('page'));
    // Sidebar help cards and search suggestions must not consume the injected failure.
    const help = size === 50 && number === 1 && q.get('metar_kind') === 'help' && q.get('unsolved') === '1';
    if (help && failNextHelp) {
      failNextHelp = false;
      return route.fulfill({ status: 503, json: { code: 503, data: null } });
    }
    if (help) return ok({ count: 2, list: posts(901, 2, 'help') });
    if (order === 'active') batches.push({ number, size, kind: q.get('metar_kind'), unsolved: q.get('unsolved') });
    return ok({ count: 110, list: posts(1 + (number - 1) * size, size) });
  });
  await page.goto(origin + initial);
  await page.waitForSelector('#app[aria-busy="false"]');
  return { page, batches, externalHosts };
}

test('saved latest and its history entries keep the same content-versioned bookmark icon', options, async t => {
  const { page } = await open(t, '/latest');
  const ico = fs.readFileSync(path.join(dist, 'assets/favicon.ico'));
  const revision = createHash('sha256').update(ico).digest('hex').slice(0, 12);
  const href = `/metar-assets/metar-m-${revision}.ico`;
  const icons = page.locator('head link[rel~="icon" i]');
  const check = async () => {
    assert.equal(await icons.count(), 1);
    assert.equal(await icons.getAttribute('href'), href);
    assert.equal(await icons.getAttribute('media'), null);
    assert.equal(await icons.getAttribute('sizes'), null);
    assert.equal(await page.locator('head link[rel="mask-icon"]').count(), 0);
    assert.equal(await icons.getAttribute('type'), 'image/x-icon');
  };
  await check();
  const bytes = await icons.evaluate(async link => {
    const image = new Image();
    image.src = link.href;
    await image.decode();
    return Array.from(new Uint8Array(await (await fetch(link.href)).arrayBuffer()));
  });
  assert.deepEqual(Buffer.from(bytes), ico);
  // Reproduce a late theme/Helmet update on the saved URL, not a fresh shell.
  await icons.evaluate(link => {
    link.href = '/metar-assets/favicon.ico?v=92ba9f9d8e35';
    link.media = 'print';
    link.sizes = '192x192';
    document.head.insertAdjacentHTML('beforeend', '<link rel="shortcut ICON" href="/triangle.ico">' +
      '<link rel="mask-icon" href="/triangle.svg"><link rel="apple-touch-icon" href="/old.png">');
  });
  await check();
  const touch = page.locator('head link[rel="apple-touch-icon"]');
  assert.equal(await touch.getAttribute('href'), href.replace('.ico', '.png'));
  assert.equal(await touch.evaluate(async link => {
    const image = new Image();
    image.src = link.href;
    await image.decode();
    return image.naturalWidth;
  }), 256);
  await page.locator('.client-entry').click();
  await page.locator('.client-android').waitFor();
  await check();
  await page.goBack();
  await page.waitForURL(origin + '/latest');
  await check();
});

// Wait for layout and ResizeObserver delivery, without calling app internals.
async function layout(page) {
  await page.evaluate(async () => {
    await document.fonts.ready;
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
  });
}

for (const [name, initial, ready, target] of [
  ['creator column', '/latest?column=13', '.cr-reading li:nth-child(30)', 740],
  ['knowledge', '/knowledge', '[data-kv-results] .kv2-post', 690],
]) {
  test(`${name} → marketplace → browser Back restores the reader after content loads`, options, async t => {
    const { page } = await open(t, initial);
    await page.waitForSelector(ready);
    await layout(page);
    const departure = await page.evaluate(y => {
      window.scrollTo({ top: y, behavior: 'instant' });
      return window.scrollY;
    }, target);
    assert.ok(departure > 400, `Fixture must allow a meaningful scroll, got ${departure}px`);
    await page.click('.topnav a[href="/marketplace"]');
    await page.waitForSelector('[data-market-filter]');
    assert.equal(new URL(page.url()).pathname, '/marketplace');
    await page.goBack();
    await page.waitForURL(origin + initial);
    await page.waitForSelector(ready);
    await layout(page);
    const { y, saved, max } = await page.evaluate(() => ({
      y: window.scrollY, saved: history.state?.metarScroll?.y,
      max: document.documentElement.scrollHeight - innerHeight,
    }));
    t.diagnostic(`${name}: departure ${departure}px, saved ${saved}px, restored ${y}px`);
    assert.equal(saved, departure, 'The source history entry should contain the departure position');
    assert.ok(max >= departure, `Expected room to restore ${departure}px; document only allows ${max}px`);
    assert.ok(Math.abs(y - departure) <= 2, `${name}: saved ${departure}px, restored ${y}px after content loaded`);
  });
}

test('failed Help switch retains a working stream, preserves filters and supports retry', options, async t => {
  const { page, batches } = await open(t, '/latest', { failHelp: true });
  const rows = page.locator('[data-discussion-stream] article.discussion-row');
  const retry = page.locator('#view-refresh-message button[data-action="retry"]');
  await rows.nth(49).waitFor();
  await page.click('.discussion-tabs a[href="/latest?order=help"]');
  await retry.waitFor();
  await page.waitForURL(origin + '/latest?order=help');
  assert.equal(await rows.count(), 50);
  assert.equal(await page.locator('.discussion-tabs a.active').getAttribute('href'), '/latest?order=active');
  const originalHistory = await page.evaluate(() => history.state?.metarDiscussion);
  await page.locator('[data-stream-tail]').scrollIntoViewIfNeeded();
  try {
    await rows.nth(59).waitFor({ state: 'attached', timeout: 3000 });
  } catch (error) {
    if (error.name !== 'TimeoutError') throw error;
    assert.fail(`After the failed Help switch, scrolling to the tail left ${await rows.count()} rows; expected 60`);
  }
  assert.deepEqual(batches, [
    { number: 1, size: 50, kind: null, unsolved: null },
    { number: 6, size: 10, kind: null, unsolved: null },
  ]);
  assert.deepEqual(await rows.evaluateAll(items => items.map(row => row.dataset.questionId)),
    Array.from({ length: 60 }, (_, i) => String(i + 1)));
  assert.deepEqual(await page.evaluate(() => history.state?.metarDiscussion), originalHistory,
    'Appending to the retained source must not overwrite the requested filter’s history');
  assert.equal(new URL(page.url()).search, '?order=help');
  await retry.click();
  await page.waitForSelector('[data-discussion-stream] [data-question-id="901"]');
  assert.equal(await rows.count(), 2);
  assert.equal(await page.locator('.discussion-tabs a.active').getAttribute('href'), '/latest?order=help');
  assert.equal(await retry.count(), 0);
});

test('download deep link works as a guest; no asset host request until Android is clicked', options, async t => {
  const { page, externalHosts } = await open(t, '/download');
  const android = page.locator('.client-android');
  await android.waitFor();
  assert.equal(await page.locator('.client-ios').isDisabled(), true);
  await page.waitForFunction(() => [...document.querySelectorAll('.client-page img')].every(img => img.complete && img.naturalWidth));
  assert.deepEqual(externalHosts, []);
  const url = await android.getAttribute('href');
  assert.equal(new URL(url).hostname, 'github.com');
  const calls = [];
  await page.route(url, async route => {
    calls.push(route.request().method());
    await route.fulfill({ status: 200, body: 'synthetic Android fixture', contentType: 'application/vnd.android.package-archive',
      headers: { 'Content-Disposition': 'attachment; filename="METAR-Community-1.1.1-build8-arm64.apk"' } });
  });
  await page.locator('.client-ios').evaluate(button => button.click());
  assert.deepEqual(calls, []);
  const [download] = await Promise.all([page.waitForEvent('download'), android.click()]);
  assert.equal(download.suggestedFilename(), path.basename(url));
  assert.deepEqual(calls, ['GET']);
  assert.equal(new URL(page.url()).pathname, '/download');
});
