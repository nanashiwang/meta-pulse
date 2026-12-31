const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const {mount} = require('../src/newyear-red-packet.js');
const start = Date.UTC(2026, 11, 31, 16);
const snapshot = (phase, total_cents = 0, offset = 0) => ({server_time_ms: start + offset, phase, total_cents});
const settle = () => new Promise(setImmediate);
function deferred() {
  let resolve;
  const promise = new Promise(done => { resolve = done; });
  return {promise, resolve};
}

// Drive DOM events and elapsed time without depending on the machine clock or timezone.
function scene(t, options) {
  let elapsed = 0, nodes;
  const jobs = new Map();
  const doc = new EventTarget();
  doc.defaultView = {
    performance: {now: () => elapsed},
    setTimeout(fn, ms) { jobs.set(fn, elapsed + ms); return fn; },
    clearTimeout(fn) { jobs.delete(fn); },
  };
  const root = {
    ownerDocument: doc,
    set innerHTML(html) {
      this.markup = html;
      nodes = {};
      for (const [, name] of html.matchAll(/class="nyp-([a-z]+)"/g)) {
        nodes[name] = Object.assign(new EventTarget(), {
          textContent: '', dataset: {}, setAttribute(key, v) { this[key] = v; },
          remove() { this.removed = true; },
        });
      }
    },
    querySelector(selector) { return nodes[selector.slice(5)]; },
  };
  async function advance(ms) {
    await settle();
    const end = elapsed + ms;
    while (jobs.size) {
      const [fn, due] = [...jobs].sort((a, b) => a[1] - b[1])[0];
      if (due > end) break;
      jobs.delete(fn);
      elapsed = due;
      fn();
      await settle();
    }
    elapsed = end;
  }
  const view = mount(root, options);
  t.after(view.dispose);
  const click = () => nodes.open.dispatchEvent(new Event('click'));
  const visible = value => { doc.hidden = !value; doc.dispatchEvent(new Event('visibilitychange')); };
  return {view, root, nodes, jobs, advance, click, visible};
}

test('feature loader and CommonJS expose mount', () => {
  const window = {};
  vm.runInNewContext(fs.readFileSync(require.resolve('../src/newyear-red-packet.js'), 'utf8'), {window});
  assert.equal(typeof window.MetarNewYearPacket.mount, 'function');
  assert.equal(typeof mount, 'function');
});

test('confirmed credit increases the displayed total by exactly the credited cents', async t => {
  const initial = snapshot('open', 3620);
  const paid = {...snapshot('paid', 6178), amount_cents:2558};
  assert.equal(initial.total_cents + paid.amount_cents, paid.total_cents);
  const {nodes, advance, click} = scene(t, {fetchState: () => initial, claim: () => paid});
  await advance(0);
  assert.match(nodes.total.textContent, /^36\.20 闪$/);
  click();
  await advance(0);
  assert.match(nodes.credit.textContent, /^25\.58 闪$/);
  assert.match(nodes.total.textContent, /^61\.78 闪$/);
});

test('Beijing clock changes on server second boundaries and requires a fresh read exactly at midnight', async t => {
  const midnightRead = deferred();
  let reads = 0, claims = 0;
  const {nodes, advance, click} = scene(t, {
    fetchState: () => ++reads === 1 ? snapshot('preparing', 123, -60500) : midnightRead.promise,
    claim: () => { claims++; },
  });
  await advance(499);
  assert.equal(nodes.caption.textContent, '北京时间 · 2026年12月31日');
  assert.equal(nodes.clock.textContent, '23:58:59');
  assert.equal(nodes.total.textContent, '');
  assert.equal(nodes.open.hidden, true);
  await advance(1);
  assert.equal(nodes.clock.textContent, '23:59:00');
  await advance(1000);
  assert.equal(nodes.clock.textContent, '23:59:01');
  await advance(58999);
  assert.equal(nodes.clock.textContent, '23:59:59');
  assert.equal(reads, 1);
  await advance(1);
  assert.equal(reads, 2);
  assert.equal(nodes.clock.hidden, true);
  click();
  assert.equal(claims, 0);
  midnightRead.resolve(snapshot('open'));
  await settle();
  assert.equal(nodes.open.disabled, false);
  assert.equal(nodes.open['aria-label'], '拆红包');
  assert.equal(nodes.total.textContent, '0.00 闪');
});

test('waiting clock rolls the Beijing date without relying on local time and cannot open early', async t => {
  const {nodes, advance} = scene(t, {fetchState: () => snapshot('open', 454, -86400500)});
  await advance(0);
  assert.match(nodes.caption.textContent, /2026年12月30日/);
  await advance(500);
  assert.match(nodes.caption.textContent, /2026年12月31日/);
  assert.equal(nodes.clock.textContent, '00:00:00');
  assert.equal(nodes.open.disabled, true);
});

test('confirmed total polls at a bounded rate, suspends while hidden and stops when closed', async t => {
  const states = [snapshot('open', 1), snapshot('open', 123456, 6000), snapshot('closed', 123499, 86400000)];
  let reads = 0;
  const {nodes, advance, visible, jobs} = scene(t, {fetchState: () => states[reads++]});
  await advance(5999);
  assert.equal(nodes.caption.textContent, '已领出');
  assert.equal(nodes.total.textContent, '0.01 闪');
  await advance(1);
  assert.equal(nodes.total.textContent, '1234.56 闪');
  visible(false);
  await advance(84000);
  assert.equal(reads, 2);
  visible(true);
  await advance(60000);
  assert.equal(nodes.total.textContent, '1234.99 闪');
  assert.equal(nodes.open.hidden, true);
  assert.equal(nodes.status.textContent, '已结束');
  assert.equal(jobs.size, 0);
});

test('only one claim is sent, an older in-flight poll cannot overwrite the receipt, and paid shows live total and personal credit', async t => {
  const oldRead = deferred(), receipt = deferred();
  let reads = 0, claims = 0;
  const {nodes, advance, click, jobs} = scene(t, {
    fetchState: () => ++reads === 1 ? snapshot('open', 945) : oldRead.promise,
    claim: () => { claims++; return receipt.promise; },
  });
  await advance(6000);
  assert.equal(reads, 2);
  click(); click();
  assert.equal(claims, 1);
  assert.equal(nodes.open.disabled, true);
  assert.equal(nodes.total.textContent, '9.45 闪');
  receipt.resolve({...snapshot('paid', 1050, 7000), amount_cents: 105});
  await settle();
  oldRead.resolve(snapshot('open', 1000, 6001));
  await advance(18000);
  click();
  assert.equal(claims, 1);
  assert.equal(nodes.credit.textContent, '1.05 闪');
  assert.equal(nodes.slip.hidden, false);
  assert.equal(nodes.readout.hidden, false);
  assert.equal(nodes.total.hidden, false);
  assert.equal(nodes.total.textContent, '10.50 闪');
  assert.equal(jobs.size, 1, 'only the public total timer remains');
});

test('pending is not credited, summed locally or reopened by a stale open state', async t => {
  const states = [snapshot('open', 100), snapshot('open', 100, 6000), {...snapshot('paid', 101, 12000), amount_cents: 1}];
  let claims = 0;
  const {nodes, advance, click} = scene(t, {
    fetchState: () => states.shift(),
    claim: () => { claims++; return {...snapshot('pending', 100, 100), amount_cents: 5890}; },
  });
  await settle();
  click();
  await advance(6000);
  assert.equal(nodes.status.textContent, '到账中');
  assert.equal(nodes.credit.textContent, '');
  assert.equal(nodes.slip.hidden, true);
  assert.equal(nodes.total.textContent, '1.00 闪');
  click();
  await advance(6000);
  assert.equal(nodes.credit.textContent, '0.01 闪');
  assert.equal(claims, 1);
});

test('an empty or malformed credit never opens the receipt; public zero is still valid', async t => {
  const amounts = [0, -1, 1.5, undefined, 1];
  const {nodes, advance} = scene(t, {
    fetchState: () => ({...snapshot('paid'), amount_cents: amounts.shift()}),
  });
  for (const delay of [0, 6000, 6000, 6000]) {
    await advance(delay);
    assert.equal(nodes.total.textContent, '0.00 闪');
    assert.equal(nodes.slip.hidden, true);
    assert.equal(nodes.open.disabled, true);
    assert.equal(nodes.credit.textContent, '');
  }
  await advance(6000);
  assert.equal(nodes.credit.textContent, '0.01 闪');
});

test('a delayed retry read from before closing cannot restore the button on Jan 2', async t => {
  const reply = deferred(), end = 86400000;
  let reads = 0, writes = 0;
  const {nodes, advance, click, jobs} = scene(t, {
    fetchState: () => ++reads === 1 ? snapshot('open', 100, end - 1000) : reply.promise,
    claim() { writes++; throw Error('offline'); },
  });
  await advance(0);
  click();
  await advance(1100);
  reply.resolve(snapshot('open', 100, end - 500));
  await advance(0);
  assert.equal(nodes.status.textContent, '已结束');
  assert.equal(nodes.open.hidden, true);
  click();
  assert.equal(writes, 1);
  assert.equal(jobs.size, 0);
});

test('lost claim response reconciles with reads only and never renders adapter errors', async t => {
  let reads = 0, claims = 0;
  const {nodes, advance, click} = scene(t, {
    fetchState: () => ++reads === 1 ? snapshot('open') : {...snapshot('paid', 250), amount_cents: 250},
    claim() { claims++; throw Error('private error'); },
  });
  await settle();
  click();
  assert.equal(nodes.status.textContent, '确认中');
  await advance(6000);
  assert.equal(nodes.credit.textContent, '2.50 闪');
  assert.equal(claims, 1);
});

test('login delegates once without claiming, and disposal invalidates late results and visibility hooks', async t => {
  let logins = 0, reads = 0, claims = 0;
  const late = deferred();
  const {nodes, view, jobs, click, visible} = scene(t, {
    fetchState: () => ++reads === 1 ? snapshot('login') : late.promise,
    login() { logins++; }, claim() { claims++; },
  });
  await settle();
  assert.equal(nodes.open.textContent, '登录');
  click(); click();
  await settle();
  view.dispose(); view.dispose();
  late.resolve({...snapshot('paid', 350), amount_cents: 115});
  await settle();
  visible(true);
  click();
  assert.equal(logins, 1);
  assert.equal(claims, 0);
  assert.equal(reads, 2);
  assert.equal(nodes.credit.textContent, '');
  assert.equal(nodes.page.removed, true);
  assert.equal(jobs.size, 0);
});

test('no published rules, rankings, pool size, denominator, breakdown, or eligibility details in any phase', async t => {
  for (const phase of ['waiting', 'preparing', 'login', 'open', 'pending', 'paid', 'unavailable', 'closed', 'bad']) {
    const {root, nodes, view} = scene(t, {
      fetchState: () => ({...snapshot(phase, 3333, phase === 'waiting' ? -2000 : 0), amount_cents: 876,
        reason: '不可公开', breakdown: '不可公开', rules: '不可公开', cap_cents: 202700}), login() {},
    });
    await settle();
    const output = root.markup + Object.values(nodes).map(n => n.textContent).join(' ');
    assert.doesNotMatch(output, /不可公开|资格|门槛|规则|条件|名额|剩余|上限|奖池|排名|排行|贡献|消耗|消费|202700|\/\s*2,?027/);
    if (phase !== 'paid') assert.doesNotMatch(output, /8\.76/);
    view.dispose();
  }
});


test('paid refreshes the public total only, preserves the receipt on error, and stops at closing', async t => {
  let privateReads = 0, reads = 0;
  const updates = [snapshot('closed', 7000, 6000), null, snapshot('open', -1, 18000),
    {...snapshot('paid', 7550, 24000), amount_cents:999}, snapshot('closed', 8050, 86400000)];
  const {nodes, advance, jobs} = scene(t, {
    fetchState: () => { privateReads++; return {...snapshot('paid', 6178), amount_cents:2558}; },
    fetchTotal() { reads++; const value = updates.shift(); if (!value) throw Error('offline'); return value; },
  });
  await advance(5999);
  assert.equal(reads, 0);
  for (const expected of ['70.00 闪','70.00 闪','70.00 闪','75.50 闪','80.50 闪']) {
    await advance(6000);
    assert.equal(nodes.page.dataset.phase, 'paid');
    assert.equal(nodes.caption.textContent, '已领出');
    assert.equal(nodes.total.textContent, expected);
    assert.match(nodes.credit.textContent, /^25\.58 闪$/);
    assert.equal(nodes.open.hidden, true);
  }
  assert.equal(privateReads, 1);
  assert.equal(reads, 5);
  assert.equal(jobs.size, 0);
});

test('an in-flight public counter cannot reveal the last member after an account switch', async t => {
  const reply = deferred();
  let current = true;
  const {nodes, advance, jobs} = scene(t, {
    fetchState: () => ({...snapshot('paid', 6178), amount_cents:2558}),
    fetchTotal: () => reply.promise, isCurrent: () => current,
  });
  await advance(6000);
  current = false;
  reply.resolve(snapshot('login', 8000, 7000));
  await advance(10000);
  assert.equal(nodes.credit.textContent, '');
  assert.equal(nodes.slip.hidden, true);
  assert.equal(jobs.size, 0);
});

test('at the end of the Beijing day, no new click, late confirmation remains visible without polling', async t => {
  let writes = 0;
  const end = 86400000;
  const inactive = scene(t, {fetchState:() => snapshot('open', 30, end - 50), claim:() => { writes++; }});
  await inactive.advance(50);
  inactive.click();
  assert.equal(writes, 0);
  assert.equal(inactive.nodes.page.dataset.phase, 'closed');
  assert.equal(inactive.jobs.size, 0);
  const states = [snapshot('pending', 30, end), {...snapshot('paid', 130, end + 6000), amount_cents:100}];
  const pending = scene(t, {fetchState:() => states.shift()});
  await pending.advance(6000);
  assert.equal(pending.nodes.credit.textContent, '1.00 闪');
  assert.equal(pending.nodes.open.hidden, true);
  assert.equal(pending.jobs.size, 0);
});

test('only an authoritative fresh open restores a manual retry if the first click never arrived', async t => {
  let writes = 0, reads = 0;
  const {nodes, click, advance} = scene(t, {
    fetchState() { if (++reads === 2) throw Error('offline'); return snapshot('open', 200, reads * 1000); },
    claim() { writes++; return undefined; },
  });
  await advance(0);
  click(); click();
  await advance(5999);
  assert.equal(nodes.open.disabled, true);
  assert.equal(nodes.total.textContent, '2.00 闪');
  await advance(1);
  assert.equal(nodes.open.disabled, false);
  assert.equal(writes, 1);
});

test('backgrounding during a write defers reconciliation until it finishes, never replays it', async t => {
  const reply = deferred();
  let reads = 0, writes = 0;
  const {nodes, click, advance, visible, jobs} = scene(t, {
    fetchState:() => ++reads === 1 ? snapshot('open') : {...snapshot('paid', 6178, 20000), amount_cents:2558},
    claim() { writes++; return reply.promise; },
  });
  await advance(0);
  click(); visible(false); await advance(15000);
  assert.equal(jobs.size, 0);
  visible(true); click();
  assert.equal(reads, 1);
  reply.resolve(snapshot('pending'));
  await advance(0);
  assert.equal(reads, 2);
  assert.equal(writes, 1);
  assert.match(nodes.credit.textContent, /^25\.58 闪$/);
});

test('a disabled event never guesses a starting time; returning to a sleeping tab reads before ticking', async t => {
  let reads = 0;
  const {nodes, advance, visible, jobs} = scene(t, {
    fetchState() {
      if (++reads === 1) throw Object.assign(Error('not enabled'), {status:404});
      return reads === 2 ? snapshot('waiting', 0, -1000) : snapshot('open', 0, 5000);
    },
  });
  await advance(30000);
  assert.equal(nodes.page.dataset.phase, 'inactive');
  assert.equal(nodes.open.hidden, true);
  assert.equal(jobs.size, 0);
  visible(false); visible(true);
  await advance(0);
  assert.equal(nodes.clock.textContent, '23:59:59');
  visible(false); await advance(9000);
  assert.equal(reads, 2);
  assert.equal(jobs.size, 0);
  visible(true);
  await advance(0);
  assert.equal(nodes.page.dataset.phase, 'open');
});


test('exhausted is distinct from expired, even if the page stays open across midnight', async t => {
  let reads = 0, writes = 0;
  const {nodes, advance, click, jobs} = scene(t, {
    fetchState:() => { reads++; return snapshot('closed', 6178, 86400000 - 12000); },
    claim:() => { writes++; },
  });
  await advance(11999);
  assert.equal(nodes.status.textContent, '已领完');
  assert.match(nodes.total.textContent, /^61\.78 闪$/);
  assert.equal(nodes.open.hidden, true);
  click();
  await advance(1);
  assert.equal(nodes.status.textContent, '已结束');
  assert.match(nodes.total.textContent, /^61\.78 闪$/);
  assert.equal(reads, 1);
  assert.equal(writes, 0);
  assert.equal(jobs.size, 0);
});
