import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { backDestination } from './native-shell.js';

test('native administration pages return to me instead of the community feed', () => {
 for (const path of ['/admin', '/admin/', '/admin/dashboard', '/admin/users', '/admin/settings']) {
  assert.equal(backDestination(path), '/me', path);
 }
});
test('home placeholders and other return destinations remain intact', () => {
 for (const path of ['/', '/latest', '/questions', '/discover']) assert.equal(backDestination(path), null);
 for (const path of ['/badges', '/users/settings/profile', '/settings/binding']) assert.equal(backDestination(path), '/me');
 for (const path of ['/questions/123', '/users/example', '/administrator']) assert.equal(backDestination(path), '/latest');
});

// The plugin has no browser dependency. Use the same optional local runner as
// reading-progress.test.js, serving only this fixture and local ES modules.
const browserModule = process.env.PLAYWRIGHT_PACKAGE || process.env.METAR_PLAYWRIGHT;
const read = file => readFileSync(new URL(file, import.meta.url), 'utf8');

test('native shell keeps controls, author order and editor state at both breakpoints', {
  skip: !browserModule && 'Set PLAYWRIGHT_PACKAGE for offline browser tests',
}, async t => {
  const {chromium} = createRequire(import.meta.url)(browserModule);
  const browser = await chromium.launch({args: ['--disable-background-networking']});
  t.after(() => browser.close());
  const page = await browser.newPage({offline: true, serviceWorkers: 'block'});
  page.setDefaultTimeout(3000);
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  const css = ['language-switcher', 'intent-native', 'theme-tokens', 'native-shell', 'back-button']
    .map(name => read(`${name}.css`)).join('\n');
  const html = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><style>
    *{box-sizing:border-box}body{margin:0;font:16px/1.5 var(--metar-font)}.w-100{width:100%}
    .d-flex{display:flex;align-items:center}.flex-wrap{flex-wrap:wrap}.position-relative{position:relative}.search-wrap,.unread-dot{position:absolute;top:0;left:0}
    .btn-primary{color:var(--bs-btn-color);background:var(--bs-btn-bg)}.d-none{display:none!important}
    @media(min-width:1200px){.d-xl-none{display:none!important}.d-xl-block{display:block!important}}
    ${css}</style><body><nav id="header"><div class="w-100 d-flex">
    <a class="navbar-brand" href="/"></a>
    <form class="position-relative"><div class="search-wrap"></div><input type="search" class="form-control w-100"></form>
    <div class="navbar-nav">
      <div class="nav-item d-xl-none"><a class="nav-link icon-link" href="/questions/add?tags=css"><i>+</i></a></div>
      <div class="nav-item d-none d-xl-block"><a class="nav-link" href="/questions/add?tags=css"><i>+</i><span>创建</span></a></div>
      <div class="navbar-nav"><a href="/users"></a><a href="/users/notifications/inbox"><i></i><b class="unread-dot rounded-pill">99+</b></a>
      <a href="/users/notifications/achievement"></a></div><div class="dropdown"><a id="dropdown-basic"></a></div>
    </div></div></nav>
    <main class="questionDetailPage"><div class="page-main"><div>
      <h1 class="h3">Title</h1><div class="border-bottom d-flex flex-wrap"><a href="/users/u">Author</a></div>
      <div class="img-viewer"><article class="fmt">Body</article></div>
      <div class="comments-wrap bg-light"><div class="comment-item"><div class="d-block">Comment</div><div class="d-flex small">Byline</div></div></div>
    </div><section class="metar-related"><div class="metar-related-lines"><div data-chat-line="1"><div>Sender</div><div>Message</div></div></div></section>
    <div class="answer-item" id="1">Answer</div><form id="metar-answer-editor"><textarea class="form-control"></textarea><button type="button" class="btn-primary">Reply</button></form>
    </div></main><script type="module">
    import { installNativeShell } from './native-shell.js';
    import { installLanguageSwitcher } from './language-switcher.js';
    const host = {getUser:()=>({username:'u',role_id:2,mail_status:1,status:'normal'}),getLanguage:()=> 'en_US',
      onLanguageChanged(){},subscribeUser(){},setDateLocale(){}};
    window.clicks = 0;
    for (const a of document.querySelectorAll('.nav-item a')) a.onclick = e => { e.preventDefault(); clicks++; };
    installNativeShell(host); installLanguageSwitcher(host);
    </script>`;
  await page.route('**/*', route => {
    const {hostname, pathname} = new URL(route.request().url());
    if (hostname === 'native.invalid') {
      if (pathname === '/') return route.fulfill({contentType: 'text/html', body: html});
      if (/^\/[\w-]+\.js$/.test(pathname)) return route.fulfill({contentType: 'text/javascript', body: read(pathname.slice(1))});
      if (route.request().resourceType() === 'image') return route.fulfill({status: 204});
    }
    errors.push('unexpected request');
    return route.abort();
  });
  await page.goto('https://native.invalid/');
  await page.waitForSelector('.metar-social-nav');
  const download = page.locator('.metar-header-tools a[href="/download"]');
  assert.equal(await download.count(), 1);
  assert.match(await download.textContent(), /^(客户端下载|Get the app)$/);
  await page.locator('#metar-answer-editor textarea').fill('Unsaved');
  const widths = [320, 360, 390, 768, 1280, 1400, 1440];
  for (const width of widths) {
    await page.setViewportSize({width, height: 800});
    await page.locator('.metar-gift-nav').evaluate(gift => {
      gift.hidden = false;
      gift.querySelector('span').textContent = 'Extended title';
      gift.querySelector('time').textContent = '10:00:00';
    });
    const ask = page.locator('.nav-item a:visible');
    assert.equal(await ask.count(), 1);
    assert.equal(await ask.getAttribute('href'), '/questions/add?tags=css');
    await ask.click();
    await page.mouse.move(0, 0);
    assert.equal(await page.locator('.unread-dot').textContent(), '99+');
    assert.equal(await page.locator('.metar-header-review').count(), 1);
    assert.equal(await page.locator('.metar-header-chat').count(), 1);
    assert.equal(await page.locator('.metar-search-shortcut').count(), 1);
    for (const theme of ['light','dark']) {
      await page.evaluate(value => window.__metarTheme.select(value), theme);
      const checks = await page.evaluate(() => {
        const rect = s => document.querySelector(s).getBoundingClientRect();
        const style = s => getComputedStyle(document.querySelector(s));
        return {
          fits: document.documentElement.scrollWidth <= innerWidth && rect('#header').height < 110,
          authorFirst: rect('.border-bottom').top < rect('h1').top,
          commentFirst: rect('.comment-item .small').top < rect('.comment-item .d-block').top,
          button: style('.btn-primary').backgroundColor === style('.nav-item a').backgroundColor && style('.btn-primary').color === 'rgb(255, 255, 255)',
          brand: getComputedStyle(document.querySelector('.navbar-brand'), '::before').backgroundImage ===
            `url("${location.origin}/metar-assets/brand-logo.jpg")`,
        };
      });
      for (const [key, ok] of Object.entries(checks)) assert.ok(ok, `${key}: ${width} ${theme}`);
    }
  }
  assert.equal(await page.evaluate(() => window.clicks), widths.length);
  assert.equal(await page.locator('#metar-answer-editor textarea').inputValue(), 'Unsaved');
  assert.deepEqual(errors, []);
});
