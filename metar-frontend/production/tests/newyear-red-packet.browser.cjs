// Use PACKET_BUILD_DIR or the shared KNOWLEDGE_BUILD_DIR verified production build. No listener or upstream.
'use strict';
const {test, before, after} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const dist = process.env.PACKET_BUILD_DIR || process.env.KNOWLEDGE_BUILD_DIR;
if (/^(true|1)$/i.test(process.env.CI) && (!dist || !fs.existsSync(path.join(dist, 'shell.html')))) {
  throw new Error('New Year browser tests require a production build in PACKET_BUILD_DIR or KNOWLEDGE_BUILD_DIR');
}
const shots = process.env.PACKET_SCREENSHOTS;
const options = {skip: !dist && 'Set PACKET_BUILD_DIR or KNOWLEDGE_BUILD_DIR to a production build'};
const origin = 'https://forum.invalid';
const entry = '/events?view=newyear';
const greetingEntry = '/events?view=greeting';
const resource = '/fixture/metar/events/newyear';
const start = Date.parse('2027-01-01T00:00:00+08:00');
const state = (phase, total_cents = 3620, ms = start) => ({phase, total_cents, server_time_ms:ms});
const paid = {...state('paid', 6178), amount_cents:2558};
let browser;

before(async () => {
  if (!dist) return;
  const {chromium} = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
  browser = await chromium.launch({headless:true, args:['--disable-background-networking','--no-pings','--host-resolver-rules=MAP * ~NOTFOUND']});
});
after(async () => browser?.close());

async function open(t, {signed = false, at = entry, snapshot = state('open'), width = 1440, height = 900} = {}) {
  const page = await browser.newPage({offline:true, serviceWorkers:'block', reducedMotion:'reduce',
    viewport:{width, height}, isMobile:width < 600, hasTouch:width < 600, timezoneId:'America/Los_Angeles'});
  page.setDefaultTimeout(3500);
  const errors = [], calls = [];
  const model = {page, calls, snapshot, signed, expired:false, drop:false, publicEvents:[]};
  t.after(async () => { await page.close(); assert.deepEqual(errors, []); });
  page.on('pageerror', e => errors.push(e.name));
  await page.route('**/*', async route => {
    const req = route.request(), url = new URL(req.url()), name = url.pathname;
    if (url.origin !== origin) { errors.push('unexpected origin'); return route.abort(); }
    if (req.isNavigationRequest()) {
      if (name === '/users/login') return route.fulfill({contentType:'text/html', body:'<!doctype html><title>Sign in</title>'});
      return route.fulfill({path:path.join(dist, name === '/latest' ? 'seo/latest.html' : 'shell.html')});
    }
    if (name === '/metar-runtime-config.js') return route.fulfill({contentType:'application/javascript',
      body:`window.__METAR_RUNTIME_CONFIG__ = {siteName:'社区预览', answerApiBase:'/fixture'};`});
    if (name.startsWith('/metar-assets/')) {
      const file = path.join(dist, 'assets', path.basename(name));
      if (name.endsWith('/adapters.js')) {
        const fixture = `window.MetarAdapters.AnswerAdapter.prototype.token = () => ${model.signed ? "'fixture'" : "''"};`;
        return route.fulfill({contentType:'application/javascript', body:fs.readFileSync(file, 'utf8') + '\n' + fixture});
      }
      return fs.existsSync(file) ? route.fulfill({path:file}) : route.abort();
    }
    const reply = (data, status = 200) => route.fulfill({status, json:{code:status, data}});
    const greeting = resource + '-community';
    const event = name.startsWith(greeting) ? greeting : resource;
    if (name === event || name === event + '-public') {
      if (at.startsWith(greetingEntry) && name === resource) errors.push('wrong event');
      const isPublic = name !== event, write = req.method() === 'POST';
      if (isPublic) model.publicEvents.push(event === greeting ? 'greeting' : 'packet');
      calls.push(isPublic ? 'public' : write ? 'write' : 'member');
      if (url.search || !!req.headers().authorization === isPublic) errors.push('wrong audience');
      if (isPublic && req.method() !== 'GET') errors.push('unsafe public operation');
      if (write && (req.postData() !== '{}' || req.headers()['x-metar-request'] !== '1')) errors.push('invalid submission');
      if (!isPublic && model.expired) return reply(null, model.expired);
      if (write) {
        model.snapshot = event === greeting ? (model.next || {...state('paid'), amount_cents:2027}) : paid;
        if (model.drop) return route.abort();
      }
      if (isPublic && event === greeting && 'greeting' in model) return model.greeting ? reply(model.greeting) : reply(null, 404);
      if (model.snapshot instanceof Error) return route.abort();
      if (!model.snapshot) return reply(null, 404);
      return reply(model.snapshot);
    }
    if (name.endsWith('/user/info')) return model.signed ? reply({id:'42', username:'sample', mail_status:1}) : reply(null, 401);
    return reply({items:[], count:0, list:[]});
  });
  await page.goto(origin + at);
  return model;
}
const phase = (page, value) => page.locator(`.nyp-page[data-phase="${value}"]`).waitFor();
async function visible(page, value) {
  await page.evaluate(value => {
    Object.defineProperty(document, 'hidden', {value:!value, configurable:true});
    document.dispatchEvent(new Event('visibilitychange'));
  }, value);
}
async function capture(page, variant, stage) {
  await phase(page, stage);
  await page.evaluate(() => document.fonts.ready);
  assert.ok(await page.evaluate(() => {
    const fits = node => {
      const rect = node.getBoundingClientRect();
      return rect.left >= 0 && rect.right <= innerWidth + 1 && rect.top >= 0 && rect.bottom <= innerHeight + 1;
    };
    const shown = selector => document.querySelector(selector).getClientRects().length;
    return !shown('.topbar') && !shown('.mobile-bottom') && document.documentElement.scrollWidth <= innerWidth &&
      document.documentElement.scrollHeight <= innerHeight + 1 &&
      [...document.querySelectorAll('.nyp-content,.nyp-back,.nyp-open,.nyp-credit,.nyp-total,.nyp-clock')].every(fits);
  }), `${variant} ${stage} must fit the viewport`);
  if (shots) await page.screenshot({path:path.join(shots, `${variant}-${stage}.png`), animations:'disabled'});
}

for (const [variant, width, height] of [['desktop',1440,900], ['mobile',390,844]]) {
  test(`${variant}: deep link, live clock, open once, confirmed amount and safe return`, options, async t => {
    const model = await open(t, {width, height, signed:true, snapshot:state('waiting', 0, start - 45000)});
    const {page, calls} = model;
    await capture(page, variant, 'waiting');
    assert.deepEqual(calls, ['member']);
    assert.match(await page.locator('.nyp-clock').textContent(), /^23:59:[0-5]\d$/);
    assert.equal(await page.locator('.nyp-open').isVisible(), false);
    await visible(page, false);
    model.snapshot = state('open');
    await visible(page, true);
    await capture(page, variant, 'open');
    assert.equal(await page.locator('.nyp-total').textContent(), '36.20 闪');
    assert.equal(model.snapshot.total_cents + paid.amount_cents, paid.total_cents);
    await page.locator('.nyp-open').click();
    await capture(page, variant, 'paid');
    assert.match(await page.locator('.nyp-credit').textContent(), /^25\.58 闪$/);
    assert.equal(await page.locator('.nyp-caption').textContent(), '已领出');
    assert.match(await page.locator('.nyp-total').textContent(), /^61\.78 闪$/);
    assert.deepEqual(calls, ['member','member','write']);
    await page.locator('.nyp-back').click();
    await page.waitForURL(origin + '/latest');
    await page.locator('.community-discussions').waitFor();
    assert.equal(await page.locator('.nyp-page').count(), 0);
  });
}

test('normal navigation uses public visibility only, without loading the page asset or disturbing other events', options, async t => {
  const {page, calls, publicEvents} = await open(t, {at:'/latest', signed:true});
  const nav = page.locator('[data-packet-nav]');
  const greeting = page.locator('[data-greeting-nav]');
  await Promise.all([nav.waitFor(), greeting.waitFor()]);
  assert.equal(await page.evaluate(() => !!(window.MetarNewYearPacket || window.MetarCommunityGreeting)), false);
  assert.deepEqual(publicEvents.slice().sort(), ['greeting','packet']);
  assert.deepEqual(calls, ['public','public']);
  for (const width of [1440,1280,1024,821,390,320]) {
    await page.setViewportSize({width, height:800});
    for (const link of [nav,greeting]) assert.ok(await link.evaluate(el => {
      const {left, right, top, bottom} = el.getBoundingClientRect();
      return left >= 0 && right <= innerWidth && el.contains(document.elementFromPoint((left+right)/2, (top+bottom)/2));
    }), `visible header at ${width}`);
  }
  await nav.click();
  await phase(page, 'open');
  assert.deepEqual(calls, ['public','public','member']);
  await page.locator('.nyp-back').click();
  await page.locator('.community-discussions').waitFor();
  await nav.waitFor();
  assert.equal(await page.locator('.nyp-page').count(), 0);
  await page.goForward();
  await phase(page, 'open');
  await page.goto(origin + '/events');
  await page.locator('#app[aria-busy=false]').waitFor();
  assert.equal(await page.locator('.nyp-page').count(), 0);
  assert.equal(await page.locator('.topbar').isVisible(), true);
});

test('header shows only enabled campaigns, and independently expires and restores both shortcuts', options, async t => {
  const model = await open(t, {at:'/latest', snapshot:null, width:320});
  const {page,calls} = model;
  const packet = page.locator('[data-packet-nav]'), greeting = page.locator('[data-greeting-nav]');
  await page.locator('.community-discussions').waitFor();
  await page.waitForLoadState('networkidle');
  assert.equal(await page.locator('.newyear-shortcuts').isVisible(), false);
  const refresh = async (first,second) => {
    await visible(page,false);
    model.snapshot = first; model.greeting = second;
    await visible(page,true);
    await page.waitForLoadState('networkidle');
  };
  await refresh(null,state('login',0,start+86400000));
  await greeting.waitFor();
  assert.equal(await packet.isVisible(),false);
  await refresh(state('login'),null);
  await packet.waitFor();
  await greeting.waitFor({state:'hidden'});
  await refresh(state('login',0,start+86400000-900),state('login',0,start+7*86400000-1800));
  await greeting.waitFor();
  await packet.waitFor({state:'hidden'});
  assert.ok(await greeting.isVisible());
  await greeting.waitFor({state:'hidden'});
  assert.equal(await page.locator('.newyear-shortcuts').isVisible(),false);
  assert.ok(calls.every(kind=>kind==='public'));
});

test('mobile invitation recovers from a temporary outage without navigating or signing in', options, async t => {
  const model = await open(t, {at:'/', width:320, height:568, snapshot:new Error('offline')});
  const {page, calls} = model;
  await page.locator('.community-discussions').waitFor();
  const nav = page.locator('[data-packet-nav]');
  assert.equal(await nav.isVisible(), false);
  model.snapshot = state('login');
  await nav.waitFor({timeout:9500});
  assert.ok(calls.length >= 2 && calls.every(kind => kind === 'public'));
  await nav.click();
  await capture(page, 'small-mobile', 'login');
});

test('guest reads only public data and returns to a fixed page after native login, with no automatic write', options, async t => {
  const model = await open(t, {at:entry + '&next=ignored', snapshot:paid});
  const {page, calls} = model;
  await phase(page, 'login');
  assert.deepEqual(calls, ['public']);
  assert.equal(await page.locator('.nyp-credit').textContent(), '');
  await page.locator('.nyp-open').click();
  await page.waitForURL(origin + '/users/login');
  assert.ok(calls.every(kind => kind === 'public'));
  const target = await page.evaluate(() => localStorage.getItem('_a_rp_'));
  assert.equal(target, entry);
  model.signed = true;
  model.snapshot = state('open');
  await page.goto(origin + target);
  await phase(page, 'open');
  assert.equal(calls.at(-1), 'member');
  assert.ok(!calls.includes('write'));
});

test('expired membership falls back to an anonymous read even after clicking', options, async t => {
  const model = await open(t, {signed:true});
  const {page, calls} = model;
  await phase(page, 'open');
  model.expired = 401;
  await page.locator('.nyp-open').click();
  await phase(page, 'login');
  assert.deepEqual(calls, ['member','write','public']);
  await visible(page, false);
  await visible(page, true);
  await phase(page, 'login');
  assert.deepEqual(calls, ['member','write','public','public']);
  model.expired = 403;
  await page.reload();
  await phase(page, 'login');
  assert.deepEqual(calls.slice(-2), ['member','public']);
});

test('lost response is recovered from a read, then revalidated without leaking across identities', options, async t => {
  const model = await open(t, {signed:true});
  const {page, calls} = model;
  await phase(page, 'open');
  model.drop = true;
  await page.locator('.nyp-open').evaluate(button => {button.click(); button.click();});
  await phase(page, 'paid');
  assert.deepEqual(calls, ['member','write','member']);
  await visible(page, false);
  assert.equal(await page.locator('.nyp-credit').textContent(), '');
  model.signed = false;
  await page.evaluate(() => {
    window.MetarAdapters.AnswerAdapter.prototype.token = () => '';
    dispatchEvent(new StorageEvent('storage'));
  });
  await visible(page, true);
  await phase(page, 'login');
  assert.equal(await page.locator('.nyp-credit').textContent(), '');
  assert.equal(calls.at(-1), 'public');
});

for (const [name, snapshot, expected] of [['disabled', null, 'inactive'], ['closed', state('closed'), 'closed'], ['expired', state('open', 800, start+86400000), 'closed']]) {
  test(`${name}: no invitation or action on direct access`, options, async t => {
    const {page,calls} = await open(t, {at:'/latest', snapshot});
    await page.locator('.community-discussions').waitFor();
    assert.equal(await page.locator('[data-packet-nav]').isVisible(), false);
    await page.goto(origin + entry);
    await phase(page, expected);
    const labels = {disabled:'未开放', closed:'已领完', expired:'已结束'};
    assert.equal(await page.locator('.nyp-status').textContent(), labels[name]);
    assert.equal(await page.locator('.nyp-open').isVisible(), false);
    assert.ok(calls.length >= 2 && calls.every(kind => kind === 'public'));
  });
}

test('confirmed view updates the public counter without reloading the private result', options, async t => {
  const model = await open(t, {signed:true, snapshot:paid});
  const {page, calls} = model;
  await phase(page, 'paid');
  model.snapshot = state('closed', 7200, start+6100);
  await page.locator('.nyp-total').filter({hasText:'72.00 闪'}).waitFor({timeout:9500});
  assert.deepEqual(calls, ['member','public']);
  assert.match(await page.locator('.nyp-credit').textContent(), /^25\.58 闪$/);
  await visible(page, false);
  model.expired = 401;
  await visible(page, true);
  await phase(page, 'closed');
  assert.equal(await page.locator('.nyp-status').textContent(), '已领完');
  assert.equal(await page.locator('.nyp-credit').textContent(), '');
  assert.deepEqual(calls, ['member','public','member','public']);
});

const greetingPhase = (page, phase) => page.locator(`[data-greeting-root] .wrap[data-scene="${phase}"]`).waitFor();
async function checkGreeting(page, phase, variant) {
  await greetingPhase(page, phase);
  const view = page.locator('[data-greeting-root]');
  await view.locator('#mainButton').waitFor();
  await page.evaluate(() => document.fonts.ready);
  await view.evaluate(node => Promise.all([...node.shadowRoot.querySelectorAll('img')].map(image => image.decode())));
  assert.equal(await view.locator('.value').innerText(), '20.27');
  assert.match(await view.locator('#period').innerText(), /2027.*1.*7/);
  assert.ok(await view.evaluate(node => {
    const box = node.shadowRoot.getElementById('mainButton').getBoundingClientRect();
    return box.top >= 0 && box.bottom <= innerHeight && box.left >= 0 && box.right <= innerWidth &&
      document.documentElement.scrollWidth <= innerWidth && !document.querySelector('.topbar').getClientRects().length;
  }));
  assert.doesNotMatch(await view.evaluate(node => node.shadowRoot.textContent), /模拟|离线预览|切换场景/);
  if (shots) await page.screenshot({path:path.join(shots, `greeting-${variant}-${phase}.png`), animations:'disabled'});
}

test('community week: direct visit is read-only, claim is separate, responsive and never repeated', options, async t => {
  for (const [variant,width,height] of [['desktop',1440,900],['mobile',390,844],['small',320,568]]) {
    const {page,calls} = await open(t,{at:greetingEntry, signed:true, width, height});
    await checkGreeting(page,'open',variant);
    assert.deepEqual(calls,['member']);
    const view = page.locator('[data-greeting-root]');
    await view.locator('#rules').click();
    assert.match(await view.locator('#panel').innerText(),/人数和发放总额均不设上限/);
    await view.locator('#ok').click();
    await view.locator('#mainButton').evaluate(button => {button.click();button.click();});
    await checkGreeting(page,'paid',variant);
    assert.ok(await view.locator('#mainButton').isDisabled());
    await page.reload(); await greetingPhase(page,'paid');
    assert.equal(calls.filter(c=>c==='write').length,1);
  }
});

test('community week: guest and late binding return to the event without auto-claim', options, async t => {
  const model = await open(t,{at:greetingEntry+'&next=ignored',snapshot:state('open')});
  const {page,calls}=model;
  await greetingPhase(page,'login');
  const button=page.locator('[data-greeting-root] #mainButton');
  await button.click(); await page.waitForURL(url=>url.pathname!== '/events');
  const back = await page.evaluate(()=>localStorage.getItem('_a_rp_'));
  assert.equal(back,greetingEntry);
  model.signed=true;model.snapshot=state('unbound');
  await page.goto(origin+back); await checkGreeting(page,'unbound','desktop');
  await button.click(); await page.waitForURL(url=>url.pathname==='/settings/binding');
  model.snapshot=state('open');
  await page.locator(`a[href="${greetingEntry}"]`).first().click();
  await greetingPhase(page,'open');
  assert.ok(!calls.includes('write'));
});

test('community week: delay, expiry and lost replies never produce optimistic credit', options, async t => {
  const model=await open(t,{at:greetingEntry,signed:true,snapshot:state('waiting',0,start-3600000)});
  const {page,calls}=model;
  const button=page.locator('[data-greeting-root] #mainButton');
  await checkGreeting(page,'waiting','desktop'); assert.ok(await button.isDisabled());
  const refresh=async next=>{model.snapshot=next;await visible(page,false);await visible(page,true);};
  await refresh(state('open'));await greetingPhase(page,'open');
  model.next=state('pending'); await button.click(); await greetingPhase(page,'pending');
  assert.ok(await button.isDisabled());
  await refresh({...state('paid'),amount_cents:2027});await greetingPhase(page,'paid');
  await refresh(state('closed',0,start+7*86400000));await greetingPhase(page,'closed');assert.ok(await button.isDisabled());
  assert.equal(calls.filter(c=>c==='write').length,1);
  const lost=await open(t,{at:greetingEntry,signed:true});lost.drop=true;
  await greetingPhase(lost.page,'open');await lost.page.locator('[data-greeting-root] #mainButton').click();
  await greetingPhase(lost.page,'unknown');await greetingPhase(lost.page,'paid');
  assert.equal(lost.calls.filter(c=>c==='write').length,1);
});

test('community invitation is distinct in the event list and hidden if disabled', options, async t => {
  const {page,calls} = await open(t,{at:'/events',snapshot:state('login')});
  const entryLink = page.locator('[data-greeting-entry]');
  await entryLink.waitFor();
  assert.equal(await entryLink.getAttribute('href'),greetingEntry);
  await entryLink.click();await greetingPhase(page,'login');
  assert.ok(!calls.includes('write'));
  const disabled = await open(t,{at:'/events',snapshot:null});
  await disabled.page.locator('[data-greeting-entry]').waitFor({state:'attached'});
  assert.equal(await disabled.page.locator('[data-greeting-entry]').isVisible(),false);
});
