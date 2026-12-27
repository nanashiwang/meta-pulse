'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const source = path.resolve(__dirname, '../src/adapters.js');
global.window = global;
window.localStorage = {
  values: new Map([['_a_ltk_', 'answer-token']]),
  getItem(key) { return this.values.get(key) || null; },
};
require(source);

const jsonResponse = (data, status = 200) => new Response(JSON.stringify({ code: status, data }), {
  status,
  headers: { 'content-type': 'application/json' },
});

test('Answer Adapter 只请求同源 API 并携带 Answer token', async () => {
  let request;
  global.fetch = async (url, options) => {
    request = { url, options };
    return jsonResponse({ count: 0, list: [] });
  };
  const client = new window.MetarAdapters.AnswerAdapter({ answerApiBase: 'https://evil.example/api' });
  await client.listQuestions({ page: 2, pageSize: 5, order: 'unanswered', tag: 'agent' });
  assert.match(request.url, /^\/answer\/api\/v1\/question\/page\?/);
  assert.match(request.url, /page=2/);
  assert.match(request.url, /tag=agent/);
  assert.equal(request.options.credentials, 'same-origin');
  assert.equal(request.options.headers.get('Authorization'), 'Bearer answer-token');
});

test('绑定状态只读取 Pulse Connector，不接受浏览器 user_id', async () => {
  global.fetch = async () => jsonResponse([
    { name: 'GitHub', link: '/answer/api/v1/connector/login/github', binding: true, external_id: 'github-user' },
    { name: '元衡', link: '/answer/api/v1/connector/login/pulse_user_center', binding: true, external_id: '42' },
  ]);
  const client = new window.MetarAdapters.AnswerAdapter({ answerApiBase: '/answer/api/v1' });
  const result = await client.getBindingState();
  assert.equal(result.status, 'bound');
  assert.match(result.connector.link, /pulse_user_center/);
});

test('异常响应失败关闭，不构造空业务数据', async () => {
  global.fetch = async () => new Response('not-json', { status: 200 });
  const client = new window.MetarAdapters.AnswerAdapter({ answerApiBase: '/answer/api/v1' });
  await assert.rejects(() => client.getCurrentUser(), (error) => error.code === 'invalid_response');
});

test('身份读取失败与真实访客状态严格区分', async () => {
  const failure = new window.MetarAdapters.AdapterError('身份服务超时', { code: 'timeout' });
  const unavailable = await window.MetarAdapters.loadIdentitySnapshot(async () => { throw failure; });
  assert.equal(unavailable.state, 'unavailable');
  assert.equal(unavailable.user, null);
  assert.equal(unavailable.error, failure);

  const guest = await window.MetarAdapters.loadIdentitySnapshot(async () => null);
  assert.deepEqual(guest, { state: 'ready', user: null, error: null });

  const expired = await window.MetarAdapters.loadIdentitySnapshot(async () => {
    throw new window.MetarAdapters.AdapterError('登录已过期', { code: 'unauthorized' });
  });
  assert.deepEqual(expired, { state: 'ready', user: null, error: null });
});

test('导航状态能区分待回答筛选与话题页', () => {
  const active = window.MetarAdapters.routeMatchesNavigation;
  assert.equal(active('/latest', 'order=unanswered', '/latest?order=unanswered'), true);
  assert.equal(active('/latest', 'order=unanswered', '/latest'), false);
  assert.equal(active('/latest', 'order=active', '/latest'), true);
  assert.equal(active('/question/42', '', '/latest'), true);
  assert.equal(active('/topics', '', '/topics'), true);
  assert.equal(active('/topic/agent', '', '/topics'), true);
});


test('抽奖请求包含原选择快照，超时后保留同一幂等键', async () => {
  window.sessionStorage = { values: new Map(), getItem(key) { return this.values.get(key) || null; }, setItem(key, value) { this.values.set(key, value); }, removeItem(key) { this.values.delete(key); } };
  const store = new window.MetarAdapters.PulseOperation('user-a');
  const first = store.begin(1, {selection_version:3,draws:[{selection:'server-choice'}]});
  assert.deepEqual(store.begin(1, {selection_version:3,draws:[{selection:'server-choice'}]}), first);
  let request;
  global.fetch = async (url, options) => { request = { url, options }; throw new Error('lost response'); };
  const pulse = new window.MetarAdapters.PulseAdapter(new window.MetarAdapters.AnswerAdapter({}));
  await assert.rejects(() => pulse.act(first), (error) => error.code === 'action_pending');
  assert.equal(request.url, '/metar/api/pulse/actions');
  assert.equal(request.options.headers.get('X-Metar-Request'), '1');
  assert.equal(request.options.headers.get('Idempotency-Key'), first.idempotencyKey);
  assert.deepEqual(JSON.parse(request.options.body), { action_id: first.actionId,protocol_version:3,selection:'server-choice' });
  assert.deepEqual(store.read(), first);
  assert.equal(new window.MetarAdapters.PulseOperation('user-b').read(), null);
  store.clear();
  assert.notEqual(store.begin(1, {selection_version:3,draws:[{selection:'server-choice'}]}).actionId, first.actionId);
});

test('站点存储失败时不能发起不可恢复抽奖', () => {
  window.sessionStorage = { getItem() { return null; }, setItem() { throw new Error('blocked'); } };
  assert.throws(() => new window.MetarAdapters.PulseOperation('user').begin(1, {selection_version:3,draws:[{selection:'server-choice'}]}), (error) => error.code === 'storage_unavailable');
});

test('额度仅按配置的整数单位展示，不猜测币种', () => {
  const format = window.MetarAdapters.formatPulseQuota;
  assert.equal(format(50000, 500000), '0.1 ⚡️');
  assert.equal(format(1, 500000), '0.000002 ⚡️');
  assert.equal(format(10, 0), '10 quota');
  assert.equal(format(2 ** 53, 500000), '待核对');
  assert.equal(format(50000, 500000, 'en-US'), '0.1 ⚡️');
  assert.equal(format(1, 3, 'en_US'), '≈0.333333 ⚡️');
  assert.equal(format(2 ** 53, 500000, 'en-US'), 'Awaiting verification');
  assert.equal(format(10, 0, 'en-US'), '10 quota');
});

test('公开列表合并并发请求，短暂复用后过期，刷新可主动清空', async () => {
  const client = new window.MetarAdapters.AnswerAdapter({});
  let count = 0, release;
  global.fetch = () => { count++; return new Promise(resolve => { release = () => resolve(jsonResponse({list:[], count})); }); };
  const first = client.listQuestions(), second = client.listQuestions();
  assert.equal(first, second);
  assert.equal(count, 1);
  release(); await first;
  await client.listQuestions();
  assert.equal(count, 1);
  global.fetch = async () => { count++; return jsonResponse({list:[], count}); };
  for (const entry of client.contentCache.values()) entry.expires = Date.now() - 1;
  await client.listQuestions(); assert.equal(count, 2);
  client.clearContentCache();
  await client.listQuestions(); assert.equal(count, 3);
});

test('公开列表按令牌、语言、筛选和分页隔离，旧请求完成不能污染新会话', async () => {
  const client = new window.MetarAdapters.AnswerAdapter({});
  const previous = window.MetarI18n;
  let language = 'zh-CN', count = 0, finishOld;
  window.MetarI18n = {locale:()=>language};
  const oldToken = window.localStorage.values.get('_a_ltk_');
  try {
    global.fetch = () => { count++; return new Promise(resolve => { finishOld = () => resolve(jsonResponse({source:'old'})); }); };
    const old = client.listQuestions();
    window.localStorage.values.set('_a_ltk_', 'new-session');
    global.fetch = async () => { count++; return jsonResponse({source:'new'}); };
    assert.equal((await client.listQuestions()).source, 'new');
    finishOld(); await old;
    assert.equal((await client.listQuestions()).source, 'new');
    assert.equal(count, 2);
    language = 'en-US'; await client.listQuestions();
    await client.listQuestions({page:2}); await client.listQuestions({order:'hot'});
    assert.equal(count, 5);
    for (let i=0;i<30;i++) await client.listQuestions({page:i+1});
    assert.ok(client.contentCache.size <= 24);
  } finally { window.MetarI18n = previous; window.localStorage.values.set('_a_ltk_', oldToken); }
});

test('失败不进入内容缓存，身份、绑定和权益每次重新读取', async () => {
  const client = new window.MetarAdapters.AnswerAdapter({});
  let count = 0;
  global.fetch = async () => { count++; throw Error('offline'); };
  await assert.rejects(client.listTags()); await assert.rejects(client.listTags());
  assert.equal(count, 2);
  global.fetch = async url => { count++; return url.startsWith('/metar/') ? new Response('{}') : jsonResponse(null); };
  await client.getCurrentUser(); await client.getCurrentUser();
  await client.getBindingState(); await client.getBindingState();
  await client.content('/user/info'); await client.content('/user/info');
  const pulse = new window.MetarAdapters.PulseAdapter(client);
  await pulse.summary(); await pulse.summary();
  assert.equal(count, 10);
});

test('search and help use distinct cache keys for URL, date, types, and pagination', async () => {
  const client = new window.MetarAdapters.AnswerAdapter({answerApiBase:'/forum'});
  const seen=[];
  global.fetch=async url=>{seen.push(new URL(url,'https://example.invalid').searchParams);return jsonResponse({count:0,list:[]});};
  await client.search('API');
  await client.search('API',{scope:'solved',days:'30',tag:'how-to',author:'alice',page:2});
  await client.listQuestions({page:1,pageSize:50,order:'newest',metar_kind:'help',unsolved:'1'});
  await client.listQuestions({page:6,pageSize:10,order:'newest',metar_kind:'help',unsolved:'1'});
  await client.listQuestions({page:6,pageSize:10,order:'newest'});
  assert.equal(seen.length,5);
  assert.deepEqual(Object.fromEntries(seen[0]),{q:'API',page:'1',size:'30',order:'relevance'});
  assert.deepEqual(Object.fromEntries(seen[1]),{q:'API',page:'2',size:'30',order:'relevance',scope:'solved',days:'30',tag:'how-to',author:'alice'});
  for(const p of seen.slice(2,4)) {assert.equal(p.get('metar_kind'),'help');assert.equal(p.get('unsolved'),'1');}
  assert.equal(seen[3].get('page'),'6');assert.equal(seen[4].has('unsolved'),false);
});
