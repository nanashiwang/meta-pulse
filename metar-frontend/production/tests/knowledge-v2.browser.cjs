// Optional local integration run: node --test metar-frontend/production/tests/knowledge-v2.browser.cjs
// Uses installed Playwright, synthetic Answer DOM and intercepted lists. Never contacts a forum or a model.
'use strict';
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
const read = name => fs.readFileSync(path.join(__dirname, name), 'utf8');
const plugin = '../../../services/forum-plugin/user-center-pulse/';
let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

const posts = [
  { id: 'Z3', metar_kind: 'help', accepted_answer_id: '0', title: 'Python SDK 429 限流', description: '建议检查客户端的并发设置。', tags: [{ display_name: 'Python' }], answer_count: 2 },
  { id: 'Z4', metar_kind: 'tutorial', title: '流式输出中断', description: '反向代理的缓冲配置会影响流式输出。', tags: [{ slug_name: 'sse' }], answer_count: 0 },
  { id: 'Z5', title: '<img src=x onerror=bad()>', description: 'Untrusted <svg> text only.', tags: ['x'.repeat(63)] },
  { id: 'ZH', title: 'Python excluded', show: 2 }, { id: 'ZP', title: 'Python pending', status: 11 },
].map(post => ({ status: 1, show: 1, created_at: Math.floor(Date.now() / 1000) - 60, ...post }));

async function surface(context, url, width = 375, english = false) {
  const page = await browser.newPage({ viewport: { width, height: 812 } });
  const errors = [], calls = [];
  page.setDefaultTimeout(4500);
  page.on('pageerror', e => errors.push(e.message));
  await page.route('**/*', route => {
    const req = route.request(), target = new URL(req.url());
    if (req.resourceType() === 'document' && target.origin === 'http://localhost' && target.pathname === url)
      return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html lang="${english ? 'en' : 'zh-CN'}" data-theme="${width < 500 ? 'dark' : 'light'}"><head><meta charset="utf-8"></head><body><div id="app"></div></body></html>` });
    if (req.resourceType() === 'font') return route.abort();
    calls.push({ path: target.pathname, method: req.method(), data: req.postData(), url: req.url(), hasAuth: !!req.headers().authorization });
    if (target.origin === 'http://localhost' && target.pathname === '/answer/api/v1/question/page')
      return route.fulfill({ json: { data: { list: posts } } });
    return route.abort();
  });
  context.after(async () => { await page.close(); assert.deepEqual(errors, []); });
  await page.goto(`http://localhost${url}`);
  await page.addStyleTag({ content: read('../../shared/theme-tokens.css') });
  return { page, calls };
}
async function fit(page) {
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
}
async function knowledge(context, width, english, mode = 'ok') {
  const { page, calls } = await surface(context, '/knowledge', width, english);
  await page.addStyleTag({ content: read('../../src/styles.css') + '\n' + read('../src/styles.css') + '\n' + read('../src/knowledge-v2.css') });
  await page.addScriptTag({ content: read('../src/knowledge-v2.js') });
  await page.evaluate(({ english, mode, rows }) => {
    window.reads = []; window.fail = mode;
    const answer = { async listQuestions(options) {
      reads.push(options);
      if (fail === 'all' || (fail === 'partial' && options.order === 'hot')) throw new Error('not loaded');
      if (fail === 'delay') await new Promise(resolve => { (window.waiters ||= []).push(resolve); });
      if (fail === 'full' && options.page === 1) return { list: Array.from({ length: 50 }, (_, n) => ({ ...rows[0], id: 'P' + n })) };
      return { list: rows };
    } };
    const opts = { answer, english, query: new URLSearchParams() };
    const view = document.getElementById('app');
    view.innerHTML = window.MetarKnowledgeV2.page(opts);
    window.stopView = window.MetarKnowledgeV2.mount(view, opts);
  }, { english, mode, rows: posts });
  return { page, calls };
}

test('knowledge: discover, inspect sources, search, draft, code, cleanup; narrow dark and desktop light', async t => {
  for (const [width, english] of [[320, false], [390, true], [1200, true]]) {
    const { page, calls } = await knowledge(t, width, english);
    await page.waitForSelector('.kv2-post');
    assert.equal(await page.locator('.kv2-post').count(), 3);
    assert.equal(await page.locator('.kv2 img, .kv2-post svg').count(), 0);
    await fit(page);
    await page.locator('.kv2-digest summary').click();
    assert.equal(await page.locator('.kv2-digest a').count(), 3);
    await page.locator('.kv2-tags button').nth(1).click();
    assert.equal(await page.locator('.kv2-tags button').nth(1).getAttribute('aria-pressed'), 'true');
    const input = page.locator('[data-kv-query]');
    await input.fill('unmatchedphrase'); await input.press('Enter');
    assert.match(await page.locator('[data-kv-results]').innerText(), /没有匹配|No matches/);
    await input.fill('why am I getting 429?'); await input.press('Enter');
    assert.equal(await page.locator('.kv2-post h3 a').getAttribute('href'), '/questions/Z3');
    assert.match(await page.locator('.kv2-evidence').innerText(), /限流|429/);
    await page.locator('[data-kv="week"]').click();
    await page.locator('[data-kv="generate"]').click();
    assert.equal(await page.locator('[data-kv-help] a').count(), 1);
    assert.equal(await page.locator('[data-kv-help] a').getAttribute('href'), '/questions/Z3');
    const draft = page.locator('[data-kv-draft]');
    assert.match(await draft.inputValue(), /\/questions\/Z4/);
    assert.doesNotMatch(await draft.inputValue(), /excluded|pending/);
    await draft.fill('local edits');
    await page.locator('[data-kv="generate"]').click(); // unconfirmed replacement must not overwrite edits
    assert.equal(await draft.inputValue(), 'local edits');
    await fit(page);
    await page.locator('[data-kv="code"]').click();
    await page.locator('#kv2-code').fill('{"id":90071992547409934567}');
    await page.locator('[data-kv="review"]').click();
    assert.match(await page.locator('[data-kv-markdown]').inputValue(), /90071992547409934567/);
    await page.locator('#kv2-code').fill('password=example-only');
    await page.locator('[data-kv="review"]').click();
    assert.equal(await page.locator('[data-kv-markdown]').isVisible(), false);
    await fit(page);
    assert.deepEqual(await page.evaluate(() => reads), ['newest', 'hot'].map(order => ({ page: 1, pageSize: 50, order })));
    assert.equal(new URL(page.url()).search, '');
    assert.deepEqual(calls, []);
    await page.evaluate(() => { stopView(); stopView(); });
    assert.equal(await draft.inputValue(), '');
    assert.equal(await input.inputValue(), '');
    assert.equal(await page.locator('#kv2-code').inputValue(), '');
  }
});

test('knowledge: errors differ from no-match, retry is scoped, delayed responses do not repopulate after cleanup', async t => {
  for (const mode of ['all', 'partial', 'delay', 'full']) {
    const { page } = await knowledge(t, 375, true, mode);
    if (mode === 'delay') {
      await page.evaluate(() => { stopView(); waiters.forEach(resolve => resolve()); });
      assert.equal(await page.locator('.kv2-post').count(), 0);
    } else if (mode === 'full') {
      await page.locator('[data-kv="expand"]').click();
      assert.equal(await page.locator('.kv2-post').count(), 12);
      await page.locator('[data-kv="more"]').click();
      assert.equal(await page.evaluate(() => reads.at(-1).page), 2);
      assert.match(await page.locator('[data-kv-scope]').innerText(), /53/);
    } else {
      assert.match(await page.locator('[data-kv-scope]').innerText(), mode === 'all' ? /unavailable/ : /Partial/);
      if (mode === 'all') assert.match(await page.locator('[data-kv-results]').innerText(), /unknown/);
      await page.evaluate(() => { window.fail = ''; });
      await page.locator('[data-kv="retry"]').click();
      await page.waitForSelector('.kv2-post');
      assert.equal(await page.evaluate(() => reads.length), mode === 'all' ? 4 : 3);
    }
  }
});

async function native(context, url, width, english, mode = 'available') {
  const { page, calls } = await surface(context, url, width, english);
  await page.addStyleTag({ content: read(plugin + 'assistant-native.css') + '\n body {background:var(--metar-bg);color:var(--metar-text)} #header{position:sticky;top:0;height:50px} pre{white-space:pre-wrap} article p{line-height:2}' });
  await page.evaluate(({ mode, english }) => {
    window.events = []; window.aiMode = mode;
    Object.defineProperty(window, 'Summarizer', { configurable: true, value: {
      async availability(options) { events.push(['check', options]); return aiMode === 'downloadable' ? aiMode : 'available'; },
      async create(options) {
        events.push(['create', options.outputLanguage]);
        if (aiMode === 'creating') await new Promise(resolve => { window.finish = resolve; });
        return { async summarize(source, { signal }) {
          events.push(['summary', source]);
          if (aiMode === 'error') throw new Error('Unavailable');
          if (aiMode === 'pending') await new Promise(resolve => { window.finish = resolve; signal.addEventListener('abort', () => events.push(['abort'])); });
          return '<img src=x> literal summary';
        }, destroy() { events.push(['destroy']); } };
      },
    } });
    const body = (english ? 'This guide explains a streaming response. First, inspect the complete event. ' : '这篇帖子介绍如何读取流式响应。建议先检查最后一个事件。').repeat(26);
    document.getElementById('app').innerHTML = `<div id="header"></div><div class="questionDetailPage"><div class="page-main"><div><h1>Title</h1><div class="img-viewer"><article class="fmt"><h2>Start</h2><p>${body}</p><h2>Details</h2><p>Finally, check for a closing event.</p><p hidden>hidden-content</p><pre><code class="language-json">{"a":1}</code></pre></article></div></div><article class="fmt">unrelated-answer</article></div></div>`;
  }, { mode, english });
  await page.addScriptTag({ type: 'module', content: read(plugin + 'reading-progress.js') + '\ninstallReadingProgress();' });
  await page.addScriptTag({ type: 'module', content: read(plugin + 'assistant-native.js') + `
    window.stopNative = installAssistantNative({findEditor: () => ({state: {doc: {toString: () => window.fullBody || ''}}})});
    window.sameInstance = installAssistantNative() === window.stopNative;` });
  return { page, calls };
}

test('native reader: original only, anchor and progress, bilingual on-device summary opt-in rendered as plain text', async t => {
  for (const [width, english] of [[320, false], [1100, true]]) {
    const { page, calls } = await native(t, '/questions/B5/title', width, english);
    await page.locator('.xh-reader summary').click();
    await page.waitForSelector('.xh-device button');
    assert.equal(await page.evaluate(() => sameInstance), true);
    const before = await page.evaluate(() => events);
    const language = english ? 'en' : 'zh';
    assert.deepEqual(before, [['check', { type: 'key-points', format: 'plain-text', length: 'short', expectedInputLanguages: [language], outputLanguage: language }]]);
    await page.locator('.xh-device button').click();
    await page.waitForSelector('.xh-generated:not(:empty)');
    const after = await page.evaluate(() => events);
    assert.equal(after.filter(entry => entry[0] === 'destroy').length, 1);
    assert.doesNotMatch(after.find(entry => entry[0] === 'summary')[1], /unrelated-answer|hidden-content/);
    assert.equal(await page.locator('.xh-generated img').count(), 0);
    assert.equal(await page.locator('.xh-generated').textContent(), '<img src=x> literal summary');
    assert.match(await page.locator('.xh-reader').innerText(), /JSON/);
    assert.doesNotMatch(await page.locator('.xh-reader').innerText(), /unrelated-answer|hidden-content/);
    await fit(page);
    await page.locator('.xh-outline button').nth(1).click();
    assert.equal(await page.evaluate(() => document.activeElement.textContent), 'Details');
    await page.waitForFunction(() => document.querySelector('.xh-progress')?.textContent === '100%');
    assert.deepEqual(calls, []);
    await page.evaluate(() => { stopNative(); stopNative(); });
    assert.equal(await page.locator('.xh-reader').count(), 0);
    assert.equal(await page.locator('article.fmt').count(), 2);
  }
});

test('native reader: no language fallback or download; failures and mid-flight navigation retain original or release late sessions', async t => {
  for (const mode of ['downloadable', 'error', 'pending', 'creating']) {
    const { page, calls } = await native(t, '/questions/Z2', 390, false, mode);
    await page.locator('.xh-reader summary').click();
    await page.waitForFunction(() => events.length > 0);
    if (mode === 'downloadable') {
      assert.equal(await page.locator('.xh-device button').count(), 0);
      assert.deepEqual(await page.evaluate(() => events.map(row => row[0])), ['check']);
      assert.match(await page.locator('.xh-reader').innerText(), /原文节选/);
    } else {
      await page.locator('.xh-device button').click();
      if (mode === 'error') {
        await page.waitForFunction(() => events.some(row => row[0] === 'destroy'));
        assert.match(await page.locator('.xh-reader').innerText(), /不可用.*原文摘录/);
      } else {
        await page.waitForFunction(() => !!window.finish);
        await page.evaluate(() => { history.pushState({}, '', '/latest'); document.getElementById('app').replaceChildren(); });
        if (mode === 'pending') await page.waitForFunction(() => events.some(row => row[0] === 'abort'));
        await page.evaluate(() => window.finish());
        await page.waitForFunction(() => events.some(row => row[0] === 'destroy'));
        assert.equal(await page.locator('.xh-reader').count(), 0);
      }
      assert.equal(await page.evaluate(() => events.filter(row => row[0] === 'destroy').length), 1);
    }
    assert.deepEqual(calls, []);
  }
});

test('editor: uses the complete CodeMirror doc, only fixed anonymous lists, no form changes or submissions, handles SPA replacement', async t => {
  const { page, calls } = await native(t, '/questions/ask', 320, false);
  await page.evaluate(() => {
    window.submissions = 0;
    window.fullBody = 'Python 调用失败返回 429，如何降低并发？';
    document.getElementById('app').innerHTML = '<div class="page-main"><form><input id="title" value="Python 429"><div class="md-editor-wrap"><div class="cm-editor"><div class="cm-content"><div class="cm-line">Visible portion</div></div></div></div><button type="submit">Submit</button></form></div>';
    document.querySelector('form').onsubmit = e => { e.preventDefault(); submissions++; };
  });
  await page.waitForSelector('.xh-composer');
  assert.equal(calls.length, 0);
  await page.locator('.xh-composer summary').click();
  await page.waitForSelector('.xh-suggestions a');
  assert.equal(await page.locator('.xh-suggestions a').getAttribute('href'), '/questions/Z3');
  assert.match(await page.locator('.xh-title').innerText(), /降低并发/);
  assert.match(await page.locator('.xh-tags').innerText(), /Python/);
  assert.equal(calls.length, 2);
  for (const call of calls) {
    assert.equal(call.method, 'GET'); assert.equal(call.data, null); assert.equal(call.hasAuth, false);
    assert.match(new URL(call.url).search, /^\?page=1&page_size=50&order=(hot|newest)$/);
  }
  await fit(page);
  await page.evaluate(() => { window.fullBody = 'password = fixture-only'; document.querySelector('.cm-line').textContent = 'Still visible'; });
  await page.waitForSelector('.xh-warning:not([hidden])');
  assert.doesNotMatch(await page.locator('.xh-composer').innerText(), /fixture-only/);
  assert.equal(await page.locator('.xh-suggestions a').count(), 0);
  await page.locator('.xh-controls button').click();
  assert.equal(await page.inputValue('#title'), 'Python 429');
  assert.equal(await page.evaluate(() => submissions), 0);
  await page.evaluate(() => { document.documentElement.lang = 'en'; });
  await page.waitForFunction(() => document.querySelector('.xh-composer summary').textContent.includes('Writing guide'));
  assert.equal(await page.locator('.xh-composer').count(), 1);
  await page.evaluate(() => { history.pushState({}, '', '/users/login'); document.querySelector('form').append('changed'); });
  await page.waitForFunction(() => !document.querySelector('.xh-composer'));
  assert.equal(calls.length, 2);
});

// Pass a production build directory to exercise the real page loader and Answer adapter.
test('built knowledge route: shell, assets, language, real list adapter, local submit and weekly draft', { skip: !process.env.KNOWLEDGE_BUILD_DIR }, async t => {
  const dist = process.env.KNOWLEDGE_BUILD_DIR;
  for (const [width, language] of [[1280, 'zh_CN'], [320, 'en_US']]) {
    const page = await browser.newPage({ viewport: { width, height: 900 } });
    const errors = [], sent = [], assets = new Set();
    t.after(() => page.close());
    page.setDefaultTimeout(5000);
    page.on('pageerror', e => errors.push(e.stack?.split('\n').slice(0, 3).join('\n') || e.message || e.name));
    await page.addInitScript(lang => localStorage.setItem('metar-language', lang), language);
    await page.route('**/*', route => {
      const req = route.request(), url = new URL(req.url());
      if (url.origin !== 'http://localhost') return route.abort();
      if (url.pathname === '/metar-runtime-config.js') return route.fulfill({ path: path.join(dist, 'runtime-config.js') });
      if (url.pathname === '/knowledge') return route.fulfill({ path: path.join(dist, 'seo/knowledge.html') });
      if (url.pathname.startsWith('/metar-assets/')) {
        const asset = path.basename(url.pathname);
        assets.add(asset);
        const file = path.join(dist, 'assets', asset);
        if (fs.existsSync(file)) return route.fulfill({ path: file });
        return route.abort();
      }
      sent.push([req.method(), url.href, req.postData()]);
      if (url.pathname.endsWith('/question/page')) return route.fulfill({ json: { code: 200, data: { count: posts.length, list: posts } } });
      return route.fulfill({ json: { code: 200, data: null } });
    });
    await page.goto('http://localhost/knowledge', { waitUntil: 'domcontentloaded' });
    await page.waitForSelector('.kv2-post');
    assert.equal(await page.locator('.kv2-post').count(), 3);
    assert.equal(await page.locator('.kv2-head a').count(), 3);
    assert.equal(await page.locator('.kv2-head h1').innerText(), language === 'zh_CN' ? '知识库' : 'Knowledge base');
    assert.ok(assets.has('knowledge-v2.css') && assets.has('knowledge-v2.js'));
    await fit(page);
    const input = page.locator('[data-kv-query]');
    await input.fill('429 unusualwordxyz'); await input.press('Enter');
    assert.equal(await page.locator('.kv2-post h3 a').getAttribute('href'), '/questions/Z3');
    assert.ok(!JSON.stringify(sent).includes('unusualwordxyz'));
    await page.locator('[data-kv="week"]').click();
    await page.locator('[data-kv="generate"]').click();
    assert.match(await page.locator('[data-kv-draft]').inputValue(), /questions\/Z4/);
    await fit(page);
    assert.deepEqual(errors, []);
  }
});

test('native reader: handle availability changes before click and bfcache pagehide while the summarizer is running', async t => {
  const { page, calls } = await native(t, '/questions/ZZ9', 375, false);
  await page.locator('.xh-reader summary').click();
  await page.waitForSelector('.xh-device button');
  await page.evaluate(() => { window.aiMode = 'downloadable'; });
  await page.locator('.xh-device button').click();
  await page.waitForFunction(() => document.querySelector('.xh-device [role=status]').textContent.includes('不可用'));
  assert.deepEqual(await page.evaluate(() => events.map(row => row[0])), ['check', 'check']);
  await page.evaluate(() => { window.aiMode = 'pending'; });
  await page.locator('.xh-device button').click();
  await page.waitForFunction(() => !!window.finish);
  await page.evaluate(() => { dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })); finish(); });
  assert.equal(await page.locator('.xh-reader').count(), 0);
  assert.equal(await page.evaluate(() => events.filter(row => row[0] === 'destroy').length), 1);
  await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
  await page.waitForSelector('.xh-reader');
  assert.equal(await page.locator('.xh-generated:not(:empty)').count(), 0);
  assert.deepEqual(calls, []);
});

test('editor: question edit excludes current post, answer edit checks code without similarity requests', async t => {
  const { page, calls } = await native(t, '/posts/Z3/edit', 375, true);
  await page.evaluate(() => {
    window.fullBody = 'Python returns 429 on every call';
    document.getElementById('app').innerHTML = '<div class="page-main"><form><input id="title" value="Python 429"><div class="md-editor-wrap"><div class="cm-editor"></div></div></form></div>';
  });
  await page.locator('.xh-composer summary').click();
  await page.waitForFunction(() => document.querySelector('.xh-suggestions').innerText.includes('No matches'));
  assert.equal(calls.length, 2);
  await page.evaluate(() => {
    history.pushState({}, '', '/posts/Z3/AB1/edit');
    window.fullBody = '```json\n{"x":1,}\n```';
    document.querySelector('form').innerHTML = '<div class="md-editor-wrap"><div class="cm-editor"></div></div>';
  });
  await page.locator('.xh-composer summary').click();
  await page.waitForFunction(() => document.querySelector('.xh-suggestions').innerText.includes('Not complete JSON'));
  assert.equal(await page.locator('.xh-title').count(), 0);
  assert.equal(calls.length, 2);
});


test('forum search is click-only: typing, local submission, sensitive and long inputs do not navigate', async t => {
  for (const english of [false, true]) {
    const { page, calls } = await knowledge(t, 320, english);
    await page.route('http://localhost/search?*', route => route.fulfill({ contentType: 'text/html', body: 'Forum search' }));
    const input = page.locator('[data-kv-query]');
    const button = page.getByRole('button', { name: english ? 'Search forum' : '在论坛搜索', exact: true });
    await input.fill('first local question'); await input.press('Enter');
    for (const query of ['contact@example.invalid', '标题'.repeat(31), 'password = example-only', '']) {
      await input.fill(query); await button.click();
      assert.equal(page.url(), 'http://localhost/knowledge');
      assert.ok(await page.locator('#kv2-alert').textContent());
      assert.equal(await page.locator('[href*="/search?"]').count(), 0);
    }
    const question = '现在的问题 & q=C++ #2';
    await input.fill(question);
    assert.deepEqual(calls, []);
    await button.click();
    await page.waitForURL('http://localhost/search?*');
    const target = new URL(page.url());
    assert.deepEqual([...target.searchParams], [['q', question]]);
    assert.equal(target.hash, '');
  }
});

test('long post: full on-device key points cover the last paragraph and never include hidden or answer content', async t => {
  for (const english of [false, true]) {
    const { page, calls } = await native(t, '/questions/ZZ4', 320, english);
    await page.waitForSelector('.xh-reader');
    await page.evaluate(english => {
      const p = document.createElement('p');
      p.textContent = (english ? 'More sample text. ' : '这里是全文中的不同段落。').repeat(540) + 'FINAL-PASSAGE';
      document.querySelector('article.fmt').append(p);
    }, english);
    await page.waitForFunction(() => document.querySelectorAll('.xh-device-actions button').length === 2);
    assert.equal(await page.evaluate(() => events.some(row => row[0] === 'create')), false);
    await page.locator('.xh-reader summary').click();
    await page.getByRole('button', { name: english ? 'AI key points · full post' : 'AI 全文要点' }).click();
    await page.waitForSelector('.xh-generated:not(:empty)');
    const result = await page.evaluate(() => events);
    const segments = result.filter(row => row[0] === 'summary');
    assert.ok(segments.length > 1);
    assert.match(segments.at(-1)[1], /FINAL-PASSAGE/);
    assert.doesNotMatch(segments.map(s => s[1]).join(''), /hidden-content|unrelated-answer/);
    assert.equal(result.filter(row => row[0] === 'create').length, 1);
    assert.equal(result.filter(row => row[0] === 'destroy').length, 1);
    assert.match(await page.locator('.xh-generated').textContent(), english ? /Part 2/ : /第 2 段/);
    assert.equal(await page.locator('.xh-generated img').count(), 0);
    assert.deepEqual(calls, []);
    await fit(page);
  }
});

test('related reading is explicit and compares fixed public lists without sending the source text', async t => {
  const {page,calls} = await native(t,'/questions/B5/title',375,false);
  await page.locator('.xh-reader summary').click();
  assert.deepEqual(calls,[]);
  await page.getByRole('button',{name:'查找相关阅读'}).click();
  await page.waitForSelector('.xh-related a');
  assert.equal(await page.locator('.xh-related a[href="/questions/Z4"]').count(),1);
  assert.equal(calls.length,2);
  assert.doesNotMatch(JSON.stringify(calls),/B5|Title|streaming response|这篇帖子/);
  await fit(page);
});
