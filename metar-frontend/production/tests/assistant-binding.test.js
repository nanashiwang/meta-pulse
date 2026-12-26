'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const owner = '9007199254740993';
const snapshot = (state, revision, extra = {}) => ({
  state, owner, version:revision.repeat(64),
  ...(state !== 'idle' && {expires:state === 'expired' ? 999 : 1300}),
  ...(state === 'waiting' && {code:'a'.repeat(16)}),
  ...(['review','linked','expired'].includes(state) && {qq:'1',group:'2'}),
  ...(['linked','expired'].includes(state) && {check:true, draw:false}),
  ...extra,
});
const idle = snapshot('idle','a'), waiting = snapshot('waiting','b');
const review = snapshot('review','c'), linked = snapshot('linked','d');
const expired = snapshot('expired','e');

// Real AnswerAdapter and binding UI; only DOM, time and transport are local stand-ins.
function setup(...responses) {
  const calls = [], clipboard = [], fields = {}, notice = {}, timers = new Map();
  let now = 1000000, sequence = 0, active = true;
  const panel = {
    innerHTML:'',
    set textContent(text) { this.innerHTML = text; },
    querySelector(selector) {
      if (selector === '[data-assistant-notice]') return notice;
      return fields[selector.match(/field="(\w+)"/)[1]];
    },
  };
  const context = vm.createContext({
    Headers, AbortController, Date:class extends Date { static now() { return now; } },
    setTimeout(fn, delay) { timers.set(++sequence, {fn,delay}); return sequence; },
    clearTimeout(id) { timers.delete(id); },
    navigator:{clipboard:{writeText:async text => clipboard.push(text)}}, confirm:() => true,
    async fetch(url, options) {
      calls.push({url, options, body:options.body && JSON.parse(options.body)});
      const data = await responses.shift();
      if (data instanceof Error) throw data;
      const status = typeof data === 'number' ? data : 200;
      return {ok:status === 200, status, json:async () => ({data, msg:'<private-error>'})};
    },
  });
  context.window = context;
  for (const name of ['i18n','adapters','assistant-binding']) {
    vm.runInContext(fs.readFileSync(path.join(__dirname, `../src/${name}.js`), 'utf8'), context);
  }
  const answer = new context.MetarAdapters.AnswerAdapter({answerApiBase:'/offline'});
  const view = new context.MetarAssistantBinding.View(panel, {
    owner, answer, current:() => active, t:context.MetarI18n.t, esc:String,
    link:(href,label) => `<a href="${href}">${label}</a>`,
  });
  function choose({self = true, check = false, draw = false, days = 1} = {}) {
    Object.assign(fields, {self:{checked:self},check:{checked:check},draw:{checked:draw},days:{value:String(days)}});
  }
  return {view, calls, clipboard, panel, context, choose, notice, timers,
    switchUser() { active = false; },
    advance(ms) { now += ms; for (const {fn,delay} of [...timers.values()]) if (ms >= delay) fn(); },
    act:action => view.act(action), html:() => panel.innerHTML,
  };
}

function verifyRequests(calls) {
  for (const {url, options, body} of calls) {
    assert.equal(url, '/offline/metar/assistant-binding');
    assert.equal(options.cache, 'no-store');
    if (!body) { assert.equal(options.method ?? 'GET','GET'); continue; }
    assert.equal(options.method, 'POST');
    assert.equal(options.headers.get('X-Metar-Request'), '1');
    assert.equal(options.headers.get('Content-Type'), 'application/json');
  }
}

test('发起、只复制指令、手动刷新、核对最新版本并单独授权，撤销只修改本人许可', async () => {
  const h = setup(idle,waiting,review,linked,idle);
  await h.view.refresh();
  assert.match(h.html(), /获取关联编号/);
  await h.act('begin');
  assert.match(h.html(), /@小衡 \/关联 编号/);
  assert.match(h.html(), /纯文字 @ 无效/);
  assert.match(h.html(), /5 分钟/);
  assert.doesNotMatch(h.html(), new RegExp(waiting.version));
  await h.act('copy');
  assert.deepEqual(h.clipboard, [`/关联 ${waiting.code}`]);
  h.context.navigator.clipboard = undefined;
  await h.act('copy');
  assert.match(h.notice.textContent, /手动复制/);
  await h.act('refresh');
  assert.doesNotMatch(h.html(), / checked|\/关联|type="text"/);
  assert.match(h.html(), /仅单抽，每次仍需本人再次确认/);
  assert.deepEqual(Array.from(h.html().matchAll(/<option value="(\d+)"/g), m => m[1]), ['1','7','30']);
  h.choose({self:false,check:true});
  await h.act('approve');
  assert.match(h.notice.textContent, /本人确认/);
  h.choose({check:true,days:3});
  await h.act('approve');
  assert.equal(h.calls.length,3);
  h.choose({check:true,days:7});
  await h.act('approve');
  assert.match(h.html(), /代签到：已允许 · 代抽奖：未授权/);
  assert.match(h.html(), /href="\/me"/);
  assert.match(h.html(), /href="\/pulse"/);
  h.context.confirm = () => false;
  await h.act('revoke');
  assert.equal(h.calls.length,4);
  h.context.confirm = () => true;
  await h.act('revoke');
  assert.match(h.html(), /尚未关联 QQ/);
  assert.deepEqual(h.calls.map(c => c.body), [undefined,{operation:'begin',version:idle.version},undefined,
    {operation:'approve',version:review.version,check:true,draw:false,days:7},{operation:'revoke',version:linked.version}]);
  verifyRequests(h.calls);
});

test('本人已核对但两项均未选择时有明确提示，不提交；允许同时选两项', async () => {
  const h = setup(review, {...linked,draw:true});
  await h.view.refresh();
  assert.match(h.html(),/至少选择一项权限/);
  h.choose();
  await h.act('approve');
  assert.match(h.notice.textContent,/至少选择一项权限/);
  assert.equal(h.calls.length,1);
  h.choose({check:true,draw:true});
  await h.act('approve');
  assert.deepEqual(h.calls[1].body,{operation:'approve',version:review.version,check:true,draw:true,days:1});
});

test('抽奖单项授权、已过期与重新绑定：先撤销，再明确获取新编号', async () => {
  const h = setup(review, snapshot('linked','d',{draw:true,check:false}),expired,idle,waiting);
  await h.view.refresh();
  h.choose({draw:true,days:30});
  await h.act('approve');
  assert.deepEqual(h.calls[1].body,{operation:'approve',version:review.version,check:false,draw:true,days:30});
  assert.match(h.html(), /仅限单抽/);
  await h.act('refresh');
  assert.match(h.html(), /授权已过期/);
  assert.doesNotMatch(h.html(), /已允许/);
  await h.act('rebind');
  assert.deepEqual(h.calls[3].body,{operation:'revoke',version:expired.version});
  assert.equal(h.calls.length,4);
  await h.act('begin');
  assert.deepEqual(h.calls[4].body,{operation:'begin',version:idle.version});
  verifyRequests(h.calls);
});

test('待发送和待确认都能取消，未处于核对步骤不能授权', async () => {
  for (const state of [waiting, review]) {
    const h = setup(state,idle);
    await h.view.refresh();
    await h.act('cancel');
    await h.act('approve');
    assert.equal(h.calls.length,2);
    assert.deepEqual(h.calls[1].body,{operation:'cancel',version:state.version});
    assert.match(h.html(), /尚未关联/);
  }
});

test('冲突、超时与未开放不宣称成功、不自动提交，刷新必须重新确认', async () => {
  for (const [error, message] of [[404,/暂未开放/],[503,/暂未开放/],[409,/状态已变化/],[401,/重新登录/],[403,/重新登录/],
    [Object.assign(new Error('timeout'), {name:'AbortError'}),/请求超时/],[500,/无法确认结果/]]) {
    const h = setup(review,error,snapshot('review','f'));
    await h.view.refresh();
    h.choose({check:true});
    await h.act('approve');
    assert.match(h.html(),message);
    assert.doesNotMatch(h.html(), /已绑定<|private-error|data-assistant-field/);
    await h.act('approve');
    assert.equal(h.calls.length,2);
    await h.act('refresh');
    assert.equal(h.calls[2].body,undefined);
    assert.doesNotMatch(h.html(),/ checked/);
  }
});

test('错误归属、注入、无效版本、异常过期时间及缺失状态均不可操作', async () => {
  for (const data of [undefined,{}, {...review,owner:'9'}, {...review,owner:Number(owner)}, {...review,group:'<img>'},
    {...review,qq:'<script>'},{...idle,version:'x'.repeat(64)},{...waiting,code:'<svg>'},{...waiting,expires:1.5},
    ...[waiting,review,linked,expired].map(data => ({...data,expires:undefined})),
    {...linked,check:'yes'}, {...idle,state:'constructor'}]) {
    const h = setup(data);
    await h.view.refresh();
    assert.match(h.html(), /无法核对/);
    assert.doesNotMatch(h.html(), /<script>|<img>|<svg>|data-assistant-state/);
    await h.act('begin');
    assert.equal(h.calls.length,1);
  }
  const h = setup(idle,{...waiting,version:idle.version});
  await h.view.refresh();
  await h.act('begin');
  assert.match(h.html(), /无法核对/);
});

test('待关联或核对超时后只读一次，返回空闲才允许获取新编号', async () => {
  for (const state of [waiting,review]) {
    const h = setup({...state,expires:1001},idle,waiting);
    await h.view.refresh();
    assert.match(h.html(), /有效期至/);
    h.advance(1000);
    assert.doesNotMatch(h.html(),/\/关联|data-assistant-field/);
    await new Promise(setImmediate);
    assert.match(h.html(),/获取关联编号/);
    await h.act('approve');
    assert.deepEqual(h.calls.map(c => c.body),[undefined,undefined]);
    await h.act('begin');
    assert.deepEqual(h.calls[2].body,{operation:'begin',version:idle.version});
    h.view.dispose();
    assert.equal(h.timers.size,0);
    assert.equal(h.html(),'');
  }
});

test('若服务端仍返回过时状态则停止读取，不循环或自行判定为空闲；已授权过期须复核', async () => {
  for (const state of [waiting, review, linked]) {
    const old = {...state,expires:1001};
    const h = setup(old, old);
    await h.view.refresh();
    h.advance(1000);
    await new Promise(setImmediate);
    assert.match(h.html(), /有效期已到/);
    assert.equal(h.calls.length, state === linked ? 1 : 2);
    assert.equal(h.timers.size,0);
  }
});

test('提交不能重入；账号切换或离开页面后旧响应不得回填', async () => {
  for (const exit of ['switch','leave']) {
    let resolve;
    const h = setup(idle,new Promise(done => { resolve = done; }));
    await h.view.refresh();
    const task = h.act('begin');
    await h.act('begin');
    await h.act('refresh');
    if (exit === 'switch') h.switchUser(); else h.view.dispose();
    resolve(waiting);
    await task;
    assert.doesNotMatch(h.html(), /\/关联/);
    assert.equal(h.calls.length,2);
  }
  const h = setup(review);
  await h.view.refresh();
  h.switchUser();
  await h.act('approve');
  assert.equal(h.calls.length,1);
  assert.match(h.html(),/登录状态已变化/);
});

test('授权确认必须与本人刚核对过的 QQ、群、所选权限和操作一致', async () => {
  for (const changed of [{...linked,qq:'3'}, {...linked,group:'3'}, {...linked,draw:true}, idle]) {
    const h = setup(review,changed);
    await h.view.refresh();
    h.choose({check:true});
    await h.act('approve');
    assert.match(h.html(), /无法核对绑定信息/);
    assert.doesNotMatch(h.html(), /已绑定|已允许/);
  }
});

test('绑定成功后只提示已授权的群指令；页面不执行代办', async () => {
  const h = setup(linked);
  await h.view.refresh();
  assert.match(h.html(), /<code>\/签到<\/code>/);
  assert.doesNotMatch(h.html(), /<code>\/抽一次<\/code>/);
  assert.equal(h.calls.length,1);
});
