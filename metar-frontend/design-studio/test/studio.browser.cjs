// Run after `python build.py`. No test server, credentials or forum session.
'use strict';
const { before, after, test } = require('node:test');
const assert = require('node:assert/strict');
const { resolve } = require('node:path');
const { pathToFileURL } = require('node:url');
const { chromium } = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
const entry = pathToFileURL(resolve(__dirname, '../dist/METAR-Studio.html')).href;
let browser;
before(async () => {
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
});
after(async () => browser?.close());
async function open(t, query = 'device=all', width = 1440) {
  const page = await browser.newPage({ viewport: { width, height: 900 } });
  const errors = [],
    exits = [];
  page.setDefaultTimeout(4500);
  page.on('pageerror', (err) => errors.push(err.message));
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push(m.text().slice(0, 160));
  });
  page.on('request', (req) => {
    if (!req.url().startsWith(entry) && !req.url().startsWith('data:')) exits.push(req.resourceType());
  });
  await page.route(/^https?:/, (route) => route.abort());
  t.after(async () => {
    await page.close();
    assert.deepEqual(errors, []);
    assert.deepEqual(exits, []);
  });
  await page.goto(entry + '#' + query);
  await page.locator('.device').first().waitFor();
  return page;
}
const button = (root, action) => root.locator(`button[data-action="${action}"]`).first();
const click = (root, action) => button(root, action).click();
const part = (page, key) => page.locator(`[data-device="${key}"]`);
const field = (root, key) => root.locator(`[data-field="${key}"]`);
const showing = (page, route) =>
  page
    .locator('body')
    .getAttribute('data-page')
    .then((value) => assert.equal(value, route));

test('all three directions, seven routes, four devices, density, dark theme and grouped view remain on screen', async (t) => {
  const p = await open(t);
  const scenarios = [
    ['web', 1440],
    ['web', 790],
    ['android', 360],
    ['ios', 390],
    ['h5', 320],
    ['all', 1366],
    ['all', 375],
  ];
  for (const [device, width] of scenarios) {
    await p.setViewportSize({ width, height: width < 500 ? 700 : 900 });
    const problems = await p.evaluate(async (device) => {
      const select = (action) => document.querySelector(`#controls button[data-action="${action}"]`).click();
      const issues = [];
      select('device:' + device);
      for (const style of ['ion', 'pop', 'folio']) {
        select('skin:' + style);
        for (const mode of ['no', 'yes']) {
          if (document.body.dataset.dark !== mode) select('theme');
          for (const view of [
            'home',
            'compact',
            'post',
            'related',
            'messages',
            'discover',
            'compose',
            'me',
          ]) {
            if (view === 'compact') document.querySelector('.density').click();
            else select('page:' + view);
            await Promise.all([...document.images].map((img) => img.decode()));
            const surfaces = [...document.querySelectorAll('.device')];
            const where = `${device} ${style} ${mode} ${view}`;
            if (surfaces.length !== (device === 'all' ? 3 : 1)) issues.push(where + ' screen count');
            const tags =
              '.layout,.webgrid,.selector,.stats,.people-strip,.scroller,.stream,.device aside,.pane-head,.tools-top,.tools-sub,.device-choices,.looks,.pages,.slimline,.device,.frame,.viewport,.thread,.menu-row,.dock,.tabs,.meta';
            for (const node of document.querySelectorAll(tags)) {
              if (node.clientWidth > 0 && node.scrollWidth > node.clientWidth + 2)
                issues.push([where, node.className, node.scrollWidth - node.clientWidth]);
            }
            if (document.documentElement.scrollWidth > innerWidth + 1)
              issues.push(where + ' document overflow');
            if (device === 'all' && innerWidth > 1100) {
              const positions = surfaces.map((d) => d.getBoundingClientRect().top);
              if (Math.max(...positions) - Math.min(...positions) > 12)
                issues.push(where + ' wrapped devices');
            }
            if (device === 'web' && !document.querySelector('aside').clientWidth)
              issues.push(where + ' missing desktop rail');
            if (view === 'compact') document.querySelector('.density').click();
          }
        }
      }
      return issues;
    }, device);
    assert.deepEqual(problems, []);
  }
});
test('related chat, question, comments, opt-in and draft stay in sync; publication is explicit', async (t) => {
  const p = await open(t),
    w = part(p, 'web'),
    a = part(p, 'android'),
    ios = part(p, 'ios');
  await click(w.locator('.story').first(), 'post:0');
  await showing(p, 'post');
  assert.match(await a.locator('.related-link').innerText(), /6 条/);
  await click(ios, 'section:comments');
  assert.equal(await w.locator('.entry').count(), 4);
  await click(a, 'related:0');
  assert.equal(await ios.locator('.stream .bubble').count(), 6);
  await click(w, 'watch:0');
  assert.equal(await button(ios, 'watch:0').innerText(), '已订阅');
  const text = '仅作本机示例：<b>核对结果</b>';
  await field(a, 'thread').fill(text);
  assert.equal(await field(ios, 'thread').inputValue(), text);
  await field(ios, 'thread').press('Enter');
  assert.equal(await w.locator('.stream p').last().innerText(), text);
  assert.equal(await w.locator('.stream p b').count(), 0);
  await click(ios, 'review');
  assert.ok(await button(w, 'summarize').isDisabled());
  await click(a, 'pick:6');
  await click(w, 'pick:1');
  await click(ios, 'summarize');
  await showing(p, 'response');
  assert.match(await field(w, 'answer').inputValue(), /交接笔记。[\s\S]+核对结果/);
  await click(w, 'back');
  await click(ios, 'post:0');
  assert.equal(await ios.locator('.entry').count(), 3);
  await click(a, 'response:0');
  await field(w, 'answer').fill('请把结论和下一步写在交接笔记里。');
  await click(w, 'publish-answer');
  assert.equal(await ios.locator('.entry').count(), 4);
  await click(p, 'reset');
  await click(w.locator('.story').first(), 'post:0');
  assert.equal(await ios.locator('.entry').count(), 3);
});
test('a non-author only selects their own contribution, never another topic or DM', async (t) => {
  const p = await open(t, 'device=android&style=pop', 390);
  const d = part(p, 'android');
  await click(d, 'related:1');
  assert.equal(await d.locator('.pick,[data-action=review]').count(), 0);
  await field(d, 'thread').fill('这是我本人在这个话题里写的内容');
  await click(d, 'send');
  await click(d, 'review');
  assert.equal(await d.locator('.pick').count(), 1);
  await click(d, 'back');
  await click(d, 'back');
  await click(d, 'page:messages');
  await click(d, 'mail:direct');
  await click(d, 'page:dm');
  assert.equal(await d.locator('[data-action=review]').count(), 0);
  assert.doesNotMatch(await d.locator('.stream').innerText(), /这个话题/);
});
test('notifications lead to the right thread and never clear conversation counts', async (t) => {
  const p = await open(t, 'device=ios&style=folio', 375),
    d = part(p, 'ios');
  assert.equal(await d.locator('.dock .counter').innerText(), '3');
  await click(d, 'page:messages');
  assert.equal(await d.locator('.new-dot').count(), 2);
  await click(d, 'notice:0');
  await showing(p, 'related');
  assert.match(await d.locator('.thread-title').innerText(), /新开对话/);
  await click(d, 'back');
  assert.equal(await d.locator('.new-dot').count(), 1);
  await click(d, 'notice:1');
  await showing(p, 'comments');
  assert.match(await d.locator('.detail h1').innerText(), /离线图书馆/);
  await click(d, 'back');
  assert.equal(await d.locator('.dock .counter').innerText(), '1');
  await click(d, 'mail:direct');
  await click(d, 'page:dm');
  await click(d, 'back');
  assert.equal(await d.locator('.dock .counter').count(), 0);
  await click(p, 'reset');
  await click(d, 'page:messages');
  await click(d, 'clear');
  assert.equal(await d.locator('.dock .counter').innerText(), '1');
});
test('discovery, bookmarks, following, search and draft preview survive design switches, not reloads', async (t) => {
  const p = await open(t, 'device=web&style=ion');
  const w = part(p, 'web');
  await click(w, 'save:0');
  await click(w, 'page:me');
  assert.match(await w.locator('.profile-page').innerText(), /新开对话/);
  await click(w, 'page:discover');
  await click(w, 'channel:创作者');
  await click(w, 'author:1');
  await click(w, 'follow:1');
  await click(w, 'page:home');
  await click(w, 'filter:1');
  assert.equal(await w.locator('.headline[data-action="post:1"]').count(), 0);
  await p.keyboard.press('/');
  await field(w, 'search').fill('离线图书馆');
  assert.equal(await w.locator('.results button').count(), 1);
  await click(w, 'page:compose');
  const title = '实验笔记 <i>示例</i>';
  await field(w, 'caption').fill(title);
  await field(w, 'body').fill('仅存本页');
  await click(p, 'skin:folio');
  await click(p, 'device:ios');
  const ios = part(p, 'ios');
  await click(ios, 'page:preview');
  assert.equal(await ios.locator('.detail h1').innerText(), title);
  assert.equal(await ios.locator('.detail h1 i').count(), 0);
  await p.reload();
  await click(w, 'page:compose');
  assert.equal(await field(w, 'caption').inputValue(), '');
});
