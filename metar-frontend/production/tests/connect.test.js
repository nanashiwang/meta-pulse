'use strict';
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const connect = require('../src/connect');
let drafts;
before(async () => {
  await import('../../../services/forum-plugin/user-center-pulse/drafts-store.js');
  drafts = globalThis.MetarDrafts;
});
const origin = 'https://community.test:8443';
const account = { id: '9007199254740993', username: 'Reader', mail_status: 1, status: 'normal' };
const tools = [
  { name: 'find_posts', scope: '', description: 'Search questions' },
  { name: 'saved', scope: 'library.read', description: '收藏' },
  { name: 'draft', scope: 'draft.write', description: 'Draft a post' },
];
const status = { available: true, member: true, tools };
const briefingPath = '/connect/api/briefing';
const snapshot = (date, extra = {}) => ({ date, registered: 5, effective: 0, authors: 2, posts: 3, answers: 4, ...extra });
const preview = { client: 'Editor', scopes: ['profile.read', 'draft.write'], redirect_uri: 'http://127.0.0.1:4521/finish' };
const adminPreview = { ...preview, scopes: ['admin.read', 'admin.report', 'admin.request'], session: {
  refresh: true, access_minutes: 10, idle_minutes: 30,
  scope_minutes: { 'admin.read': 10080, 'admin.report': 1440, 'admin.request': 120 },
} };
const question = { id: 'one', kind: 'question', title: 'How?', body: 'Text\n\n**review it**' };
const answer = { id: 'two', kind: 'answer', question_id: '18446744073709551615', body: 'Answer' };

for (const member of [false, true]) {
  test(`${member ? 'Member' : 'Public'} settings use the current origin and the correct client dialect`, () => {
    const url = origin + (member ? '/mcp/member' : '/mcp');
    const expected = {
      codex: `[mcp_servers.metar]\nurl = "${url}"` + (member ? `\nscopes = ["profile.read"]\noauth_resource = '${url}'` : ''),
      claude: `claude mcp add --transport http metar ${url}`,
      cursor: { mcpServers: { metar: { url } } }, vscode: { mcpServers: { metar: { type: 'http', url, tools: ['*'] } } },
      'vscode-editor': { servers: { metar: { type: 'http', url } } }, other: url,
    };
    for (const [key, value] of Object.entries(expected)) {
      const config = connect.settings(origin, key, member);
      assert.equal(config.url, url);
      assert.deepEqual(typeof value === 'string' ? config.text : JSON.parse(config.text), value);
      assert.equal(connect.checkFormat(config.text, key, url), true, key);
      assert.equal(connect.checkFormat(config.text.replace(url, url + '/wrong'), key, url), false, key);
      assert.equal(connect.checkFormat(config.text + '\nextra', key, url), false, key);
    }
  });
}

test('Codex member settings bind only the selected scopes to the exact member resource', () => {
  const requested = ['library.read', 'inbox.read', 'draft.write'];
  const { text, url } = connect.settings(origin, 'codex', true, requested);
  assert.match(text, /oauth_resource = 'https:\/\/community\.test:8443\/mcp\/member'$/);
  assert.deepEqual(JSON.parse(text.split('\n')[2].slice('scopes = '.length)), requested);
  assert.equal(connect.checkFormat(text, 'codex', url), true);
  for (const invalid of [[], ['unknown'], ['draft.write', 'draft.write'], ['library.read', 'admin'], 'profile.read']) {
    assert.equal(connect.settings(origin, 'codex', true, invalid).text, '');
    assert.equal(connect.checkFormat(text.replace(JSON.stringify(requested), JSON.stringify(invalid)), 'codex', url), false);
  }
  assert.equal(connect.checkFormat(text.replace(`'${url}'`, `'${origin}/mcp'`), 'codex', url), false);
  assert.equal(connect.checkFormat(text.split('\n').slice(0, 2).join('\n'), 'codex', url), false);
  assert.doesNotMatch(connect.settings(origin, 'codex', false, requested).text, /scopes|oauth_resource/);
});

test('format check rejects foreign dialects, extra fields, non-web and insecure remote endpoints', () => {
  const { text, url } = connect.settings(origin, 'vscode', false);
  assert.equal(connect.checkFormat(text, 'cursor', url), false);
  assert.equal(connect.checkFormat(text, 'vscode-editor', url), false);
  assert.equal(connect.checkFormat(text.replace('"*"', '"wrong"'), 'vscode', url), false);
  assert.equal(connect.checkFormat(text.replace('"http"', '"sse"'), 'vscode', url), false);
  const extra = JSON.stringify({ mcpServers: { metar: { url, headers: {} } } });
  assert.equal(connect.checkFormat(extra, 'cursor', url), false);
  for (const address of ['file:///mcp', 'http://site.test/mcp', url + '?x=1', url + '#x', url + '/fake']) {
    assert.equal(connect.checkFormat(address, 'other', address), false);
  }
  const local = connect.settings('http://[::1]:9090', 'claude', false);
  assert.equal(connect.checkFormat(local.text, 'claude', local.url), true);
  assert.throws(() => connect.settings(origin, 'unsupported', false));
});

test('briefings compare adjacent Beijing dates only, preserving zeros and missing effective activity', () => {
  const items = [snapshot('2026-12-31', { effective: null }), snapshot('2027-01-02', { registered: 0, effective: 5 }),
    snapshot('2026-12-29'), snapshot('2027-01-01', { authors: 0, posts: 9 })];
  const rows = connect.briefingRows({ enabled: true, items });
  assert.deepEqual(rows.map(row => row.date), ['2027-01-02', '2027-01-01', '2026-12-31', '2026-12-29']);
  const changes = i => rows[i].metrics.map(m => m.delta);
  assert.deepEqual(changes(0), [-5, 5, 2, -6, 0]);
  assert.deepEqual(changes(1), [0, null, -2, 6, 0]);
  assert.deepEqual(changes(2), [null, null, null, null, null]);
  assert.equal(rows[2].metrics[1].value, null);
  assert.equal(rows[1].metrics[1].value, 0);
  assert.deepEqual(connect.briefingRows({ enabled: false, items }), []);
  assert.deepEqual(connect.briefingRows({ enabled: true, items: [] }), []);
});

test('briefings cap the latest seven, reject ambiguous dates and counts, and project aggregate fields only', () => {
  const items = Array.from({ length: 8 }, (_, i) => snapshot(`2028-02-${22 + i}`, { private: 'not-a-metric' }));
  const rows = connect.briefingRows({ enabled: true, items });
  assert.equal(rows.length, 7);
  assert.equal(rows[0].date, '2028-02-29');
  assert.equal(rows.at(-1).date, '2028-02-23');
  assert.doesNotMatch(JSON.stringify(rows), /not-a-metric/);
  for (const invalid of [[items[0], items[0]], [snapshot('2026-02-29')], [snapshot('2026-01-01', { posts: -1 })],
    [snapshot('2026-01-01', { effective: '0' })], [snapshot('2026-01-01', { answers: null })], null]) {
    assert.throws(() => connect.briefingRows({ enabled: true, items: invalid }));
  }
  assert.throws(() => connect.briefingRows({ enabled: 'false', items: [] }));
});

test('availability is not inferred from malformed data or a nonempty tool list', () => {
  for (const data of [null, {}, { ...status, member: 'no' }, { ...status, tools: null }, { ...status, tools: [{ name: 'no scope' }] }]) {
    assert.equal(connect.statusData(data), null);
  }
  const unavailable = { available: false, member: false, tools: [] };
  assert.deepEqual(connect.statusData(unavailable), unavailable);
  assert.deepEqual(connect.statusData(status).tools, tools);
});

test('tool filters combine access, exact scope and case-insensitive free text locally', () => {
  const filter = (text, access) => connect.filterTools(tools, text, access, zh => zh).map(tool => tool.name);
  assert.deepEqual(filter(' Search ', 'all'), ['find_posts']);
  assert.deepEqual(filter('', 'member'), ['saved', 'draft']);
  assert.deepEqual(filter('DRAFT', 'public'), []);
  assert.deepEqual(filter('关注', 'member'), ['saved']);
  assert.deepEqual(filter('read', 'library.read'), ['saved']);
  assert.deepEqual(filter('find', 'public'), ['find_posts']);
  assert.deepEqual(filter('missing', 'all'), []);
});

test('permission descriptions are searchable without treating public tools as member tools', () => {
  const list = [...tools, { name: 'me', scope: 'profile.read', description: '' }, { name: 'alerts', scope: 'inbox.read', description: '' }];
  const find = (term, english = false) => connect.filterTools(list, term, 'all', (zh, en) => english ? en : zh).map(tool => tool.name);
  assert.deepEqual(find('已报名活动的时间和标题'), ['me']);
  assert.deepEqual(find('本周统计'), ['me']);
  assert.deepEqual(find('关注的创作者'), ['saved']);
  assert.deepEqual(find('公开互动的提醒摘要'), ['alerts']);
  assert.deepEqual(find('不能发布'), ['draft']);
  assert.deepEqual(find('events you signed up for', true), ['me']);
  assert.deepEqual(find('other permission', true), []);
});

test('games.read is independent of the default profile permission in settings and consent', () => {
  const game = 'games.read';
  const config = connect.settings(origin, 'codex', true, [game]);
  assert.equal(connect.checkFormat(config.text, 'codex', config.url), true);
  assert.doesNotMatch(config.text, /profile\.read/);
  assert.doesNotMatch(connect.settings(origin, 'codex', true).text, /games\.read/);
  const request = connect.consentData({ ...preview, scopes: [game] });
  assert.deepEqual(connect.chosenScopes(request, []), []);
  assert.deepEqual(connect.chosenScopes(request, ['profile.read', game]), [game]);
  assert.deepEqual(connect.chosenScopes(connect.consentData(preview), [game]), []);
});

test('consent requires an explicit intersection with known permissions; unsupported requests fail closed', () => {
  const request = connect.consentData({ ...preview, scopes: [...preview.scopes, 'profile.read'] });
  assert.deepEqual(connect.chosenScopes(request, []), []);
  assert.deepEqual(connect.chosenScopes(request, ['draft.write', 'inbox.read', 'draft.write']), ['draft.write']);
  assert.deepEqual(connect.chosenScopes(request, ['profile.read']), ['profile.read']);
  for (const scopes of [[], ['profile.read', 'unexpected'], ['__proto__']]) {
    assert.deepEqual(connect.chosenScopes(connect.consentData({ ...preview, scopes }), scopes), []);
  }
  assert.equal(connect.consentData({ ...preview, scopes: 'profile.read' }), null);
});

test('session previews are restricted to requested scopes; only a missing preview means legacy short access', () => {
  const { session } = adminPreview;
  const read = connect.consentData({ ...adminPreview, scopes: ['admin.read'] }, true);
  assert.deepEqual(read.session.scope_minutes, { 'admin.read': 10080 });
  assert.deepEqual(connect.chosenScopes(read, adminPreview.scopes), ['admin.read']);
  assert.equal(connect.consentData(preview).session.access_minutes, 30);
  assert.equal(connect.consentData({ ...adminPreview, session: undefined }, true).session.access_minutes, 10);
  assert.equal(connect.consentData(preview).session.refresh, false);
  for (const bad of [null, {}, { ...session, refresh: 'false' }, { ...session, idle_minutes: 45 },
    { ...session, access_minutes: 1440 }, { ...session, scope_minutes: { 'admin.read': 120 } },
    { ...session, scope_minutes: { ...session.scope_minutes, 'admin.request': 10080 } }]) {
    const request = connect.consentData({ ...adminPreview, session: bad }, true);
    assert.equal(request.invalidSession, true);
    assert.deepEqual(connect.chosenScopes(request, adminPreview.scopes), []);
  }
});

test('only a safe, server-returned callback matching the preview origin, port and path may be followed', () => {
  const { callback } = connect.consentData(preview);
  const result = preview.redirect_uri + '?error=access_denied';
  assert.equal(connect.returnURL(callback, result), result);
  assert.ok(connect.consentData({ ...preview, redirect_uri: 'https://client.test/finish' }));
  assert.ok(connect.consentData({ ...preview, redirect_uri: 'http://[::1]:7890/finish' }));
  for (const value of ['javascript:void(0)', 'data:text/plain,x', '//site.test', 'http://site.test/finish',
    'https://example.test/#text', 'https://reader@example.test/finish', 'http://127.0.0.1.example.test:4521/finish']) {
    assert.equal(connect.consentData({ ...preview, redirect_uri: value }), null);
    assert.equal(connect.returnURL(callback, value), null);
  }
  for (const value of ['https://client.test/finish', 'http://127.0.0.1:4522/finish', preview.redirect_uri + '/other']) {
    assert.equal(connect.returnURL(callback, value), null);
  }
});

function browserStorage() {
  const values = new Map();
  return {
    get length() { return values.size; }, key: i => [...values.keys()][i],
    getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key),
  };
}

test('the actual Answer adapter restores both drafts for their owner and original target, without overwriting an older draft', () => {
  const storage = browserStorage();
  const store = drafts.create(storage, account.id);
  const old = store.save('question', { title: 'Existing', content: 'Local', tags: [] });
  for (const item of [question, answer]) {
    const destination = connect.handoff({ localStorage: storage, MetarDrafts: drafts }, account, item);
    const url = new URL(destination, origin);
    assert.equal(url.pathname, item === question ? '/questions/ask' : '/questions/' + answer.question_id);
    const id = url.searchParams.get('metar_draft');
    assert.notEqual(id, item.id);
    assert.equal(drafts.create(storage, 'another').read(id), null);
    const adapter = { get() {}, set() {}, remove() {} };
    const uninstall = drafts.install(adapter, { storage, getUser: () => account, url: () => url.href, error: assert.fail });
    const restored = adapter.get(item === question ? '_a_dq_' : '_a_da_');
    assert.deepEqual(restored, item === question ? { title: 'How?', content: question.body, tags: [], answer_content: '' } :
      { content: answer.body, questionId: answer.question_id });
    uninstall();
  }
  assert.deepEqual(store.read(old.id), old);
  assert.equal(store.list().length, 3);
});

test('invalid targets, inactive users and storage errors never become a fallback post', () => {
  const win = { localStorage: browserStorage(), MetarDrafts: drafts };
  for (const item of [{ ...answer, question_id: '../42' }, { ...answer, question_id: 2 ** 54 }, { ...answer, question_id: 0 }, { ...answer, question_id: '1'.repeat(21) },
    { ...question, kind: 'other' }, { ...question, title: '' }, { ...answer, body: ' ' }]) {
    assert.throws(() => connect.handoff(win, account, item), /draft_unavailable/);
  }
  for (const user of [null, {}, { ...account, status: 'suspended' }, { ...account, mail_status: 0 }]) {
    assert.throws(() => connect.handoff(win, user, question), /draft_unavailable/);
  }
  assert.equal(win.localStorage.length, 0);
  const store = drafts.create(win.localStorage, account.id);
  for (let i = 0; i < 30; i++) store.save('question', { title: 'Draft', content: String(i), tags: [] });
  assert.throws(() => connect.handoff(win, account, question), /draft_limit/);
  assert.equal(store.list().length, 30);
});

// Optional DOM regression suite: set PLAYWRIGHT_PACKAGE to an existing local Playwright install.
// No HTTP server, real accounts or external requests; all navigations are intercepted.
if (process.env.PLAYWRIGHT_PACKAGE) {
  const { chromium } = require(process.env.PLAYWRIGHT_PACKAGE);
  const fs = require('node:fs');
  const path = require('node:path');
  const read = name => fs.readFileSync(path.resolve(__dirname, name), 'utf8');
  const css = ['../../src/styles.css', '../../shared/theme-tokens.css', '../src/styles.css', '../src/connect.css'].map(read).join('\n');
  let browser;
  before(async () => { browser = await chromium.launch({ headless: true, args: ['--disable-background-networking'] }); });
  after(async () => browser?.close());

  const adminPath = '/connect/api/admin/dashboard';
  const adminGrantPath = '/connect/oauth/admin/grants';
  const adminConsentPath = '/connect/oauth/admin/consent';
  const policy = { revision: 0, member_minutes: 1440, read_minutes: 1440, report_minutes: 1440, request_minutes: 120,
    idle_minutes: 30, max_admin_apps: 5, auto_refresh: true };
  const securityRequest = security => ({ id: 'policy-review-1', action: 'security', security, target: 'session_policy',
    label: '<img src=x>', external: false, until: 1798616000 });
  const mockPanel = {
    overview: {tools:32, paused:1, calls:71, failed:2, applications:1, authorizations:2, market_pending:1, market_live:2, started_at:'2026-12-30T03:00:00Z'},
    tools: [{name:'list_latest',scope:'',calls:13,failed:1,paused:false}],
    market: [{name:'Research tools',id:'345',version:'2.0',kind:'agent',revision:7,pending:true,own:true}],
    pending: [{id:'study-review-123',action:'pause',target:'list_latest',label:'list_latest',external:true,until:1798616000}],
    apps:[{ref:'untrusted-ref',name:'<i>Application</i>',count:2,expires_at:1798616000,scopes:['profile.read']}],audit:[],
  };
  test('ordinary members cannot open management from a deep link or an admin approval URL', async t => {
    const plain = await open(t, {query:'?mode=admin'});
    assert.equal(await plain.page.locator('[data-key=manage]').count(),0);
    assert.ok(!plain.calls.some(([p]) => p.includes('/admin/')));
    const delegated = await open(t, {query:'?admin_consent=test'});
    await delegated.page.getByText(/当前账号无权/).waitFor();
    assert.equal(delegated.calls.length,0);
    const mixed = await open(t, {query:'?consent=member&admin_consent=admin',admin:true});
    await mixed.page.getByText(/无效或已过期/).waitFor(); assert.equal(mixed.calls.length,0);
  });
  test('admin consent is separate, explicit and cannot authorize member access', async t => {
    const path = '/connect/oauth/admin/consent';
    const {page,calls,action}=await open(t,{query:'?admin_consent=example', admin:true, replies:{
      [path+'?id=example']:{...preview,scopes:['admin.read','admin.request']},[path]:{redirect_uri:preview.redirect_uri+'?code=fixture'},
    }});
    await page.getByText(/申请论坛管理员权限/).waitFor();
    assert.equal(await page.locator('[data-scope]:checked').count(),0);
    assert.ok(await page.locator('[data-mc=allow]').isDisabled());
    await page.locator('[data-scope][value="admin.read"]').check(); await action('allow');
    await page.waitForURL(preview.redirect_uri+'?code=fixture');
    assert.deepEqual(calls.at(-1),[path,{method:'POST',body:{id:'example',allow:true,scopes:['admin.read']}}]);
  });
  for (const width of [390,1440]) test(`admin review and configuration require a verified session at ${width}px`,async t=>{
    const {page,calls,fits}=await open(t,{query:'?mode=admin',admin:true,width,replies:{[adminPath]:mockPanel,[adminGrantPath]:{items:[]},'/connect/api/admin/decide':{ok:true},'/connect/api/admin/propose':{id:'new'}}});
    const section = key => page.locator(`[data-act=section][data-key=${key}]`).click();
    const run = key => page.locator(`[data-act="${key}"]`).click();
    await page.locator('[data-reviewed]').waitFor();await fits();
    assert.ok(await page.locator('[data-act=apply]').isDisabled());
    await page.locator('[data-reviewed]').check(); await run('apply');await page.getByText(/已处理/).waitFor();
    assert.deepEqual(calls.find(([p])=>p.endsWith('/decide'))[1].body,{id:'study-review-123',allow:true});
    await section('market');assert.equal(await page.locator('[data-act=return]').count(),0);
    await section('apps');assert.equal(await page.locator('.mc-admin-row i').count(),0);
    await section('grants');assert.equal(await page.locator('[data-admin-config]:checked').count(),1);
    await page.locator('[data-admin-config][value="admin.report"]').check();await run('copy');
    assert.equal(await page.evaluate(()=>window.copied.at(-1)),connect.adminSettings(origin,['admin.read','admin.report']));await fits();
    await section('tools');await run('pause');await page.getByText(/已生成申请/).waitFor();
    assert.deepEqual(calls.find(([p])=>p.endsWith('/propose'))[1].body,{action:'pause',target:'list_latest'});
    assert.equal(calls.filter(([p])=>p.endsWith('/decide')).length,1);
    await page.evaluate(()=>{window.replies['/connect/api/admin/dashboard']={error:403};});await page.locator('[data-mc=retry]').click();
    await page.getByText(/当前账号无权/).waitFor();assert.equal(await page.locator('.mc-management').count(),0);
  });

  async function open(t, { query = '', user = account, admin = false, en = false, width = 390, replies = {} } = {}) {
    const page = await browser.newPage({ viewport: { width, height: 820 }, serviceWorkers: 'block' });
    page.setDefaultTimeout(3000);
    const errors = [], calls = [], navigations = [];
    page.on('pageerror', e => errors.push(e.message));
    t.after(async () => { await page.close(); assert.deepEqual(errors, []); });
    await page.route('**/*', route => {
      if (!route.request().isNavigationRequest()) return route.abort();
      navigations.push(route.request().url());
      return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html data-theme="${en ? 'light' : 'dark'}"><style>${css}</style><main class="page"><section id="root" class="page-inner"></section></main></html>` });
    });
    await page.goto(origin + '/connect' + query);
    await page.addScriptTag({ content: read('../../../services/forum-plugin/user-center-pulse/drafts-store.js') });
    await page.addScriptTag({ content: read('../src/connect.js') });
    await page.exposeFunction('record', (path, options) => { calls.push([path, options]); });
    await page.evaluate(({ user, admin, en, replies }) => {
      window.MetarI18n = { getLanguage: () => en ? 'en_US' : 'zh_CN' };
      window.replies = replies;
      window.copied = [];
      window.links = [];
      Object.defineProperty(navigator, 'clipboard', { value: { writeText: async value => window.copied.push(value) } });
      window.cleanup = window.MetarConnect.mount(document.querySelector('#root'), {
        user, admin, navigate: path => window.links.push(path),
        async api(path, options) {
          await window.record(path, options);
          const reply = window.replies[path];
          if (reply === 'pending') return new Promise(resolve => { window.resolveRequest = resolve; });
          if (reply?.error) throw Object.assign(Error('untrusted-server-message'), { status: reply.error });
          if (!reply) throw Error('Unexpected request');
          return structuredClone(reply);
        },
      });
    }, { user, admin, en, replies: { '/connect/api/status': status, ...replies } });
    const action = name => page.locator(`[data-mc="${name}"]`).first().click();
    const tab = name => page.locator(`.mc-tabs [data-key="${name}"]`).click();
    const fits = async () => assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
    return { page, calls, navigations, action, tab, fits };
  }

  for (const [width, en] of [[320, true], [1280, false]]) test(`policy changes require a separate personal review at ${width}px`, async t => {
    const propose = '/connect/api/admin/propose', decide = '/connect/api/admin/decide';
    const next = { ...policy, report_minutes: 10080, request_minutes: 30, idle_minutes: 15, max_admin_apps: 10, auto_refresh: false };
    const pending = securityRequest(next);
    const { page, calls, fits } = await open(t, { width, en, query: '?mode=admin', admin: true, replies: {
      [adminPath]: { ...mockPanel, pending: [], security: { ...policy, extra: '<img src=x>' } },
      [adminGrantPath]: { items: [] }, [propose]: pending, [decide]: { ok: true },
    } });
    const section = key => page.locator(`[data-act=section][data-key=${key}]`).click();
    const field = key => page.locator(`[data-security=${key}]`);
    const submit = page.locator('[data-act=propose-security]');
    const posts = () => calls.filter(([, opts]) => opts.method === 'POST');
    const impact = page.locator('.mc-policy-impact');
    await section('security');
    assert.ok(await submit.isDisabled());
    assert.ok(await field('auto_refresh').isChecked());
    const regular = [30, 120, 480, 1440], extended = [...regular, 10080];
    for (const [key, options] of Object.entries({ member_minutes: regular, read_minutes: extended, report_minutes: extended,
      request_minutes: regular, idle_minutes: [15, 30, 60], max_admin_apps: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] })) {
      assert.deepEqual(await field(key).evaluate(el => [...el.options].map(option => Number(option.value))), options);
      assert.equal(await field(key).inputValue(), String(policy[key]));
    }
    assert.match(await page.locator('.mc-fixed').innerText(), en ? /5 minutes.*revokes.*restart.*90 days.*5,000.*200/s : /5 分钟.*异常.*撤销.*重启.*90 天.*5000.*200/s);
    await field('member_minutes').selectOption('480');
    assert.match(await impact.innerText(), en ? /member grants will expire.*Admin grants are unaffected/ : /会员授权将失效，管理员授权不变/);
    await page.locator('[data-act=reset-security]').click();
    assert.equal(await field('member_minutes').inputValue(), '1440');
    assert.ok(await submit.isDisabled());
    await field('max_admin_apps').selectOption('10');
    assert.match(await impact.innerText(), en ? /admin grants will expire.*Member grants are unaffected/ : /管理员授权将失效，会员授权不变/);
    for (const key of ['report_minutes', 'request_minutes', 'idle_minutes']) await field(key).selectOption(String(next[key]));
    await field('auto_refresh').uncheck();
    const both = en ? /member and admin grants will expire/ : /会员和管理员授权都将失效/;
    assert.match(await impact.innerText(), both);
    const diff = await page.locator('.mc-policy-diff > div').allTextContents();
    assert.equal(diff.length, 5);
    assert.match(diff[0], en ? /24 hours → 7 days/ : /24 小时 → 7 天/);
    assert.match(diff.at(-1), en ? /On → Off/ : /开启 → 关闭/);
    await fits();
    assert.deepEqual(posts(), []);
    await page.evaluate(({ path, pending }) => { window.replies[path].pending = [pending]; }, { path: adminPath, pending });
    await submit.click();
    await page.locator('[data-reviewed]').waitFor();
    assert.deepEqual(posts(), [[propose, { method: 'POST', body: { action: 'security', ...next } }]]);
    assert.deepEqual(await page.locator('.mc-policy-diff > div').allTextContents(), diff);
    assert.match(await impact.innerText(), both);
    assert.equal(await page.locator('.mc-management img').count(), 0);
    const apply = page.locator('[data-act=apply]');
    assert.ok(await apply.isDisabled());
    await page.locator('[data-reviewed]').check();
    assert.ok(await apply.isEnabled());
    await fits();
    await page.evaluate(({ path, next }) => {
      const data = window.replies[path];
      data.security = { ...next, revision: 1 };
      data.pending = [];
      data.audit = [{ at: 1798616000, action: 'security', target: 'session_policy', result: 'applied', ticket: '<img src=x>', mine: true }];
    }, { path: adminPath, next });
    await apply.click();
    await page.locator('[data-admin-note]').filter({ hasText: en ? 'Processed' : '已处理' }).waitFor();
    assert.deepEqual(posts().slice(1), [[decide, { method: 'POST', body: { id: pending.id, allow: true } }]]);
    await section('security');
    assert.equal(await field('auto_refresh').isChecked(), false);
    assert.ok(await submit.isDisabled());
    assert.match(await page.locator('.mc-policy small').first().innerText(), /1/);
    await section('audit');
    assert.match(await page.locator('.mc-management').innerText(), en ? /90 days.*5,000.*200.*Change security policy.*Applied/s : /90 天.*5000.*200.*调整安全策略.*已执行/s);
    assert.equal(await page.locator('.mc-management img').count(), 0);
    await fits();
  });

  test('older dashboards, malformed settings and stale policy requests cannot trigger a blind change', async t => {
    const stale = securityRequest({ ...policy, idle_minutes: 15 });
    const { page, calls, action } = await open(t, { admin: true, query: '?mode=admin', replies: {
      [adminPath]: mockPanel, [adminGrantPath]: { items: [] }, '/connect/api/admin/propose': { error: 409 },
    } });
    const security = page.locator('[data-act=section][data-key=security]');
    const reload = async data => {
      await page.evaluate(({ path, data }) => Object.assign(window.replies[path], data), { path: adminPath, data });
      await action('retry'); await security.waitFor();
    };
    await security.click();
    await page.getByText(/未能读取完整的安全策略/).waitFor();
    assert.equal(await page.locator('[data-security]').count(), 0);
    await reload({ security: { ...policy, max_admin_apps: '<img src=x>' } });
    assert.equal(await page.locator('[data-security], .mc-management img').count(), 0);
    await reload({ security: { ...policy, revision: 2 }, pending: [stale,
      { ...stale, id: 'bad', security: { ...policy, revision: 2, read_minutes: '<img src=x>' } },
      { ...stale, id: 'foreign', external: true, security: { ...stale.security, revision: 2 } }] });
    await page.locator('[data-act=section][data-key=pending]').click();
    assert.equal(await page.locator('[data-act=apply], [data-reviewed], .mc-management img').count(), 0);
    assert.equal(await page.locator('[data-act=deny]').count(), 3);
    await security.click();
    await page.locator('[data-security=idle_minutes]').selectOption('60');
    await page.locator('[data-act=propose-security]').click();
    await page.getByText(/状态已改变/).waitFor();
    await action('retry'); await security.waitFor();
    assert.ok(await page.locator('[data-act=propose-security]').isDisabled());
    assert.deepEqual(calls.filter(([, opts]) => opts.method === 'POST').map(([, opts]) => opts.body),
      [{ action: 'security', ...policy, revision: 2, idle_minutes: 60 }]);
  });

  test('guest setup, local copy/check, live status retry, filtering, navigation and private gates', async t => {
    const { page, calls, tab, action, fits } = await open(t, { width: 320, user: null, replies: { '/connect/api/status': { error: 503 } } });
    await page.getByText('未能获取服务状态').waitFor();
    await page.locator('[data-key=member]').click();
    for (const client of ['codex', 'claude', 'cursor', 'vscode', 'other']) {
      await page.locator(`[data-key=${client}]`).click();
      await action('check');
      assert.match(await page.locator('[data-config] [role=status]').innerText(), /检查通过/);
      await action('copy');
      assert.equal(await page.evaluate(() => window.copied.at(-1)), connect.settings(origin, client, true).text);
      if (client === 'vscode') {
        await page.locator('[data-key=editor]').click(); await action('copy');
        assert.equal(await page.evaluate(() => window.copied.at(-1)), connect.settings(origin, 'vscode-editor', true).text);
      }
      await fits();
    }
    assert.deepEqual(calls, [['/connect/api/status', { method: 'GET' }]]);
    await page.evaluate(data => { window.replies['/connect/api/status'] = data; }, { ...status, member: false });
    await action('refresh');
    await page.getByText('所选服务暂不可用', { exact: false }).waitFor();
    await tab('tools');
    await page.locator('[data-filter]').selectOption('member');
    await page.locator('[data-find]').fill('draft');
    assert.equal(await page.locator('[data-results] article').count(), 1);
    await page.locator('[data-find]').fill('unmatched');
    await action('reset');
    assert.equal(await page.locator('[data-results] article').count(), tools.length);
    await tab('grants');
    await tab('drafts');
    await page.locator('[href="/users/login"]').waitFor();
    assert.equal(await page.locator('[data-key=usage]').count(), 0);
    for (const link of ['market', 'assistant']) await page.locator(`[href="/connect/${link}"]`).click();
    assert.deepEqual(await page.evaluate(() => window.links), ['/connect/market', '/connect/assistant']);
    assert.equal(calls.length, 2);
  });

  test('member settings are local only; Codex selection never turns into an implicit authorization', async t => {
    const { page, action, calls, fits } = await open(t, { en: true, width: 320 });
    await page.locator('[data-key=member]').click();
    const checked = () => page.locator('[data-config-scope]:checked').evaluateAll(inputs => inputs.map(el => el.value));
    assert.deepEqual(await checked(), ['profile.read']);
    await page.locator('[data-config-scope][value="profile.read"]').uncheck();
    assert.equal(await page.locator('[data-config] [data-mc=copy]').count(), 0);
    for (const scope of ['draft.write', 'library.read']) await page.locator(`[data-config-scope][value="${scope}"]`).check();
    await action('check'); await action('copy');
    assert.equal(await page.evaluate(() => window.copied.at(-1)), connect.settings(origin, 'codex', true, ['library.read', 'draft.write']).text);
    assert.match(await page.locator('[data-endpoint]').innerText(), /loopback IP.*consent page.*renewal.*client/s);
    assert.doesNotMatch(await page.locator('[data-endpoint]').innerText(), /Reconnect after 30 minutes/);
    await fits();
    for (const client of ['cursor', 'claude', 'vscode', 'other']) {
      await page.locator(`[data-key=${client}]`).click();
      assert.equal(await page.locator('.mc-settings-scopes').isVisible(), false);
      assert.match(await page.locator('[data-config]').innerText(), /profile.read.*explicitly/);
    }
    await page.locator('[data-key=codex]').click();
    await page.locator('[data-key=public]').click();
    assert.doesNotMatch(await page.locator('[data-config]').innerText(), /scopes|oauth_resource/);
    assert.deepEqual(calls, [['/connect/api/status', { method: 'GET' }]]);
  });

  test('optional game access appears only when advertised and is removed from generated settings on loss', async t => {
    const game = { name: 'my_games', scope: 'games.read', description: 'My games' };
    const enabled = { ...status, tools: [...tools, game] };
    const { page, action, tab, fits } = await open(t, { width: 320 });
    const option = page.locator('[data-config-scope][value="games.read"]');
    const checked = () => page.locator('[data-config-scope]:checked').evaluateAll(inputs => inputs.map(input => input.value));
    const refresh = async data => {
      await page.evaluate(next => { window.replies['/connect/api/status'] = next; }, data);
      await action('refresh');
      await page.locator('[data-mc=refresh]:enabled').waitFor();
    };
    await page.locator('[data-key=member]').click();
    assert.equal(await option.count(), 0);
    await refresh(enabled);
    assert.equal(await option.isVisible(), true);
    assert.deepEqual(await checked(), ['profile.read']);
    assert.match(await page.locator('.mc-settings-scopes').innerText(), /农场机位训练进度.*卡牌收藏.*无操作权限/);
    await option.check(); await action('copy');
    assert.match(await page.evaluate(() => window.copied.at(-1)), /games\.read/);
    await fits();
    await refresh(status);
    assert.equal(await option.count(), 0);
    assert.doesNotMatch(await page.locator('[data-config]').innerText(), /games\.read/);
    await tab('tools'); await refresh(enabled);
    await page.locator('[data-filter]').selectOption('games.read');
    assert.equal(await page.locator('[data-results] article').count(), 1);
    await tab('setup');
    assert.deepEqual(await checked(), ['profile.read']);
    await option.check(); await refresh({ error: 503 });
    assert.equal(await option.count(), 0);
    assert.doesNotMatch(await page.locator('[data-config]').innerText(), /games\.read/);
  });

  test('renewable admin consent follows the shortest checked limit; app capacity errors allow a deliberate retry', async t => {
    for (const en of [false, true]) {
      const { page, calls, action, fits } = await open(t, { en, width: 320, admin: true, query: '?admin_consent=P', replies: {
        [adminConsentPath + '?id=P']: adminPreview, [adminConsentPath]: { error: 409 },
      } });
      const limit = page.locator('[data-session-limit]');
      const scope = key => page.locator(`[data-scope][value="admin.${key}"]`);
      assert.match(await limit.innerText(), en ? /Select permissions/ : /请先选择权限/);
      assert.match(await page.locator('.mc-session').innerText(), en ? /10 minutes.*shortest.*30 minutes.*does not count/s : /10 分钟.*最短.*30 分钟.*不计为使用/s);
      assert.equal(await page.locator('[data-scope]:checked').count(), 0);
      await scope('read').check(); assert.equal(await limit.innerText(), en ? '7 days' : '7 天');
      await scope('report').check(); assert.equal(await limit.innerText(), en ? '24 hours' : '24 小时');
      await scope('request').check(); assert.equal(await limit.innerText(), en ? '2 hours' : '2 小时');
      await scope('request').uncheck(); assert.equal(await limit.innerText(), en ? '24 hours' : '24 小时');
      await fits();
      assert.equal(calls.length, 1);
      await action('allow');
      await page.getByText(en ? /Disconnect one app.*retry/ : /断开一项授权.*重试/).waitFor();
      assert.deepEqual(calls.at(-1), [adminConsentPath, { method: 'POST', body: { id: 'P', allow: true, scopes: ['admin.read', 'admin.report'] } }]);
      assert.equal(await page.locator('[data-private] a[target=_blank][rel~=noreferrer]').getAttribute('href'), '/connect?mode=admin');
      await fits();
      await action('retry'); await limit.waitFor();
      assert.equal(await page.locator('[data-scope]:checked').count(), 0);
      assert.ok(await page.locator('[data-mc=allow]').isDisabled());
      assert.equal(calls.filter(([, opts]) => opts.method === 'POST').length, 1);
    }
  });

  test('member consent separates short access from renewal, and never enables approval for unverified limits', async t => {
    const path = '/connect/oauth/consent';
    for (const refresh of [true, false]) {
      const session = { refresh, access_minutes: 30, idle_minutes: 0, scope_minutes: { 'profile.read': 480, 'draft.write': 480 } };
      const { page, fits } = await open(t, { en: true, query: '?consent=P', width: 320, replies: {
        [path + '?id=P']: { ...preview, session },
      } });
      await page.locator('[data-scope]').first().check();
      assert.equal(await page.locator('[data-session-limit]').innerText(), refresh ? '8 hours' : '30 minutes');
      assert.match(await page.locator('.mc-session').innerText(), refresh ? /30 minutes.*renew/s : /No renewal.*client.*Reauthorize/s);
      assert.doesNotMatch(await page.locator('.mc-consent').innerText(), /idle|admin tool/);
      if (!refresh) assert.doesNotMatch(await page.locator('.mc-consent').innerText(), /8 hours/);
      await fits();
    }
    const { page, action, calls } = await open(t, { query: '?consent=P', replies: {
      [path + '?id=P']: { ...preview, session: { refresh: true, access_minutes: 30, idle_minutes: 0,
        scope_minutes: { 'profile.read': '<img src=x>', 'draft.write': 30 } } }, [path]: { redirect_uri: preview.redirect_uri },
    } });
    await page.getByText(/无法核实授权时长/).waitFor();
    assert.equal(await page.locator('[data-scope]:enabled, [data-mc=allow]:enabled, .mc-consent img').count(), 0);
    await action('deny'); await page.waitForURL(preview.redirect_uri);
    assert.deepEqual(calls.at(-1), [path, { method: 'POST', body: { id: 'P', allow: false, scopes: [] } }]);
  });

  test('member and admin grants distinguish the latest expiry from an optional earlier idle cutoff', async t => {
    const grant = { id: 'g', client: '<img src=x>', refresh: true, scopes: ['admin.read'],
      expires_at: '2027-01-02T03:00:00Z', idle_expires_at: '2027-01-01T03:30:00Z' };
    const { page, tab, fits } = await open(t, { query: '?mode=admin', admin: true, width: 320, replies: {
      [adminPath]: mockPanel, [adminGrantPath]: { items: [grant] },
      '/connect/oauth/grants': { items: [{ id: 'm', client: 'Viewer', scopes: ['profile.read'], refresh: false, expires_at: grant.expires_at }] },
    } });
    await page.locator('[data-act=section][data-key=grants]').click();
    const times = await page.evaluate(values => values.map(value => new Date(value).toLocaleString('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })),
      [grant.expires_at, grant.idle_expires_at]);
    assert.deepEqual(await page.locator('.mc-grant-times small').allTextContents(),
      ['最近使用 · 暂无使用记录', '最晚到期 · ' + times[0], '闲置到期 · ' + times[1]]);
    assert.match(await page.locator('.mc-grant-times').innerText(), /可自动续期/);
    assert.equal(await page.locator('.mc-admin-row img').count(), 0);
    await fits(); await tab('grants');
    const member = await page.locator('.mc-grant-times').innerText();
    assert.match(member, /不续期.*最晚到期/s);
    assert.doesNotMatch(member, /闲置到期/);
    await fits();
  });

  test('OAuth displays only requested game access, unchecked, without a service discovery request', async t => {
    const { page, calls, action } = await open(t, { en: true, query: '?consent=G', replies: {
      '/connect/oauth/consent?id=G': { ...preview, scopes: ['games.read'] },
      '/connect/oauth/consent': { redirect_uri: preview.redirect_uri },
    } });
    const option = page.locator('[data-scope]');
    await option.waitFor();
    assert.equal(await option.count(), 1);
    assert.equal(await option.inputValue(), 'games.read');
    assert.equal(await option.isChecked(), false);
    assert.equal(await page.locator('[data-mc=allow]').isDisabled(), true);
    assert.match(await page.locator('fieldset').innerText(), /My games \(read-only\).*farm slot training progress.*card collection.*cannot perform/s);
    await option.check(); await action('allow');
    await page.waitForURL(preview.redirect_uri);
    assert.deepEqual(calls, [['/connect/oauth/consent?id=G', { method: 'GET' }],
      ['/connect/oauth/consent', { method: 'POST', body: { id: 'G', allow: true, scopes: ['games.read'] } }]]);
  });

  test('settings, consent and grants disclose the same full permissions in both languages', async t => {
    const scopes = ['profile.read', 'library.read', 'inbox.read', 'draft.write'];
    for (const en of [false, true]) {
      const { page, tab, fits } = await open(t, { width: 320, en, replies: {
        '/connect/oauth/grants': { items: [{ id: 'g', client: 'Editor', scopes }] },
      } });
      await page.locator('[data-key=member]').click();
      const details = await page.locator('.mc-settings-scopes small').allTextContents();
      const patterns = en ? [/public profile.*posts and answers.*progress.*week’s statistics.*times and titles of events you signed up for/,
        /your bookmarked posts.*creators you follow/, /only notification summaries for public interactions/, /drafts for your review.*cannot publish/] :
        [/公开名片.*你发布的帖子和回答.*成长进度.*本周统计.*已报名活动的时间和标题/, /你收藏的帖子.*你关注的创作者/, /仅读取公开互动的提醒摘要/, /待你审阅的草稿.*不能发布/];
      patterns.forEach((pattern, i) => assert.match(details[i], pattern));
      await fits();
      await tab('grants');
      await page.locator('.mc-grant-scope').first().waitFor();
      assert.deepEqual(await page.locator('.mc-grant-scope span').allTextContents(), details);
      await fits();
      const consent = await open(t, { query: '?consent=S', en, width: 320, replies: {
        '/connect/oauth/consent?id=S': { ...preview, scopes },
      } });
      await consent.page.locator('fieldset').waitFor();
      assert.deepEqual(await consent.page.locator('.mc-consent label > span').allTextContents(), details);
      assert.equal(await consent.page.locator('input:checked').count(), 0);
      await consent.fits();
    }
  });

  test('consent is isolated; submit only checked scopes or deny with an empty list, then follow the verified result', async t => {
    for (const allow of [true, false]) {
      const callback = preview.redirect_uri + '?result=finished';
      const { page, calls, navigations, action, fits } = await open(t, { en: true, query: '?consent=A%26B', replies: {
        '/connect/oauth/consent?id=A%26B': preview, '/connect/oauth/consent': { redirect_uri: callback },
      } });
      const approve = page.locator('[data-mc=allow]');
      assert.equal(await approve.isEnabled(), false);
      assert.equal(await page.locator('input:checked').count(), 0);
      assert.equal(await page.locator('[data-config-scope]').count(), 0);
      assert.equal(await page.locator('.mc-return code').innerText(), new URL(preview.redirect_uri).origin);
      assert.doesNotMatch(await page.locator('#root').innerHTML(), /A%26B|A&amp;B|\/finish/);
      assert.equal(calls.length, 1);
      await page.locator('[data-scope][value="draft.write"]').check();
      assert.equal(await approve.isEnabled(), true);
      await fits();
      await action(allow ? 'allow' : 'deny');
      await page.waitForURL(callback);
      assert.equal(navigations.at(-1), callback);
      assert.deepEqual(calls, [['/connect/oauth/consent?id=A%26B', { method: 'GET' }],
        ['/connect/oauth/consent', { method: 'POST', body: { id: 'A&B', allow, scopes: allow ? ['draft.write'] : [] } }]]);
    }
  });

  test('consent rejects duplicate IDs, unsigned users, unsafe redirects and responses after unmount', async t => {
    for (const options of [{ user: null, query: '?consent=X' }, { query: '?consent=X&consent=Y' }]) {
      const { calls, page } = await open(t, options);
      assert.equal(await page.locator('[data-mc=allow]').count(), 0);
      assert.deepEqual(calls, []);
    }
    for (const pending of [false, true]) {
      const { page, action, navigations } = await open(t, { query: '?consent=X', replies: {
        '/connect/oauth/consent?id=X': preview, '/connect/oauth/consent': pending ? 'pending' : { redirect_uri: 'https://wrong.test/finish' },
      } });
      await action('deny');
      if (pending) {
        await page.waitForFunction(() => !!window.resolveRequest);
        await page.evaluate(url => {
          window.cleanup();
          window.resolveRequest({ redirect_uri: url });
        }, preview.redirect_uri);
        assert.equal(await page.locator('#root').innerHTML(), '');
      } else await page.locator('[data-mc=retry]').waitFor();
      assert.equal(navigations.length, 1);
    }
  });

  test('grants, admin usage, draft discard and rejected requests render only verified results', async t => {
    const created_at = new Date().toISOString();
    const { page, action, tab, calls, fits } = await open(t, { en: true, width: 320, admin: true, replies: {
      '/connect/oauth/grants': { items: [{ id: 'grant', client: '<img src=x>', scopes: preview.scopes, expires_at: created_at }] },
      '/connect/oauth/revoke': { ok: true }, '/connect/api/drafts': { items: [{ ...question, created_at, body: '<script>unsafe</script>' }] },
      '/connect/api/drafts/discard': { ok: true }, '/connect/api/usage': { started_at: created_at, tools: { find_posts: { calls: 7, failed: 2, last_call: created_at } } },
    } });
    await tab('grants');
    await action('revoke');
    assert.match(await page.locator('.mc-grant-times').innerText(), /Last used · No usage recorded/);
    assert.equal(await page.locator('[data-private] img').count(), 0);
    await action('cancel');
    assert.ok(!calls.some(([, options]) => options.method === 'POST'));
    await action('revoke'); await action('confirm');
    await page.getByText('Access revoked.').waitFor();
    await tab('drafts');
    await page.locator('summary').click();
    assert.equal(await page.locator('.mc-body').textContent(), '<script>unsafe</script>');
    await action('discard'); await action('confirm');
    await page.getByText('Draft discarded.').waitFor();
    assert.deepEqual(calls.filter(([, options]) => options.method === 'POST'), [
      ['/connect/oauth/revoke', { method: 'POST', body: { id: 'grant' } }],
      ['/connect/api/drafts/discard', { method: 'POST', body: { id: 'one' } }],
    ]);
    await tab('usage');
    await page.locator('tbody').waitFor();
    assert.equal(await page.locator('.mc-citations strong').innerText(), 'Not reported');
    assert.deepEqual((await page.locator('td').allTextContents()).slice(0, 2), ['7', '2']);
    await fits();
    await page.evaluate(() => { window.replies['/connect/api/usage'] = { error: 403 }; });
    await action('retry');
    await page.getByText(/does not have permission/).waitFor();
    assert.doesNotMatch(await page.locator('#root').innerText(), /find_posts|untrusted-server-message/);
  });

  test('last use and expiry are separate; only a second confirmation disconnects all apps for the current user', async t => {
    const last = '2026-12-01T08:16:00+08:00', expires_at = '2026-12-01T00:46:00Z';
    const { page, calls, tab, action, fits } = await open(t, { width: 320, replies: {
      '/connect/oauth/grants': { items: [
        { id: 'a', client: 'First', scopes: ['library.read'], expires_at, last_used_at: last },
        { id: 'b', client: 'Second', scopes: ['profile.read'], expires_at },
      ] },
      '/connect/oauth/revoke-all': 'pending',
    } });
    await tab('grants');
    await page.locator('.mc-grant-times').first().waitFor();
    const times = await page.evaluate(values => values.map(value => new Date(value).toLocaleString('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })), [last, expires_at]);
    assert.deepEqual(await page.locator('.mc-grant-times small').allTextContents(), [
      '最近使用 · ' + times[0], '到期时间 · ' + times[1], '最近使用 · 暂无使用记录', '到期时间 · ' + times[1],
    ]);
    const posts = () => calls.filter(([, opts]) => opts.method === 'POST');
    await action('revoke-all');
    await fits();
    await action('cancel');
    assert.deepEqual(posts(), []);
    await action('revoke-all');
    assert.deepEqual(posts(), []);
    await action('confirm');
    await page.waitForFunction(() => !!window.resolveRequest);
    assert.equal(await page.locator('[data-mc=revoke-all]').isDisabled(), true);
    assert.equal(await page.locator('.mc-row').count(), 2);
    assert.deepEqual(posts(), [['/connect/oauth/revoke-all', { method: 'POST', body: { confirm: true } }]]);
    await page.evaluate(() => window.resolveRequest({ ok: true }));
    await page.getByText('已断开全部应用。').waitFor();
    assert.equal(await page.locator('.mc-row, [data-mc=revoke-all]').count(), 0);
  });

  test('an older server keeps single revocation usable and an unconfirmed response never shows success', async t => {
    const { page, tab, action } = await open(t, { en: true, replies: {
      '/connect/oauth/grants': { items: [{ id: 'a', client: 'App', scopes: ['profile.read'] }] },
      '/connect/oauth/revoke-all': { error: 404 },
    } });
    await tab('grants');
    await action('revoke-all'); await action('confirm');
    await page.getByText(/Revoke each app separately/).waitFor();
    assert.equal(await page.locator('[data-mc=revoke]').isEnabled(), true);
    await page.evaluate(() => { window.replies['/connect/oauth/revoke-all'] = { ok: false }; });
    await action('revoke-all'); await action('confirm');
    await page.getByText(/Unable to verify/).waitFor();
    assert.doesNotMatch(await page.locator('#root').innerText(), /All apps disconnected|No authorized apps/);
  });

  test('admin copy reports never inflate tool calls and distinguish real zero from missing counts', async t => {
    const started_at = '2026-12-01T00:00:00Z';
    const { page, tab, action, fits } = await open(t, { admin: true, width: 320, replies: {
      '/connect/api/usage': { started_at, citation_copies: 19, tools: { search: { calls: 6, failed: 1, last_call: started_at } } },
    } });
    await tab('usage');
    const count = page.locator('.mc-citations strong');
    assert.equal(await count.innerText(), '19');
    assert.match(await page.locator('.mc-citations p').innerText(), /答题成功.*独立访问.*实际引用/);
    assert.deepEqual((await page.locator('td').allTextContents()).slice(0, 2), ['6', '1']);
    await fits();
    for (const value of [0, null, -1, 3.5, '4']) {
      await page.evaluate(n => Object.assign(window.replies['/connect/api/usage'], { tools: {}, citation_copies: n }), value);
      await action('retry');
      assert.equal(await count.innerText(), value === 0 ? '0' : '暂未提供');
    }
  });

  test('only an admin with confirmed member service sees the briefing tab; consent stays isolated', async t => {
    for (const opts of [{}, { admin: 'true' }, { admin: true, user: null },
      { admin: true, replies: { '/connect/api/status': { ...status, member: false } } },
      { admin: true, replies: { '/connect/api/status': { error: 503 } } }]) {
      const { page, calls } = await open(t, opts);
      await page.locator('[data-mc=refresh]:enabled').waitFor();
      assert.equal(await page.locator('[data-key=briefing]').count(), 0);
      assert.deepEqual(calls, [['/connect/api/status', { method: 'GET' }]]);
    }
    const { page, calls } = await open(t, { admin: true, query: '?consent=admin', replies: { '/connect/oauth/consent?id=admin': preview } });
    await page.locator('.mc-consent').waitFor();
    assert.equal(await page.locator('.mc-tabs, input:checked').count(), 0);
    assert.deepEqual(calls, [['/connect/oauth/consent?id=admin', { method: 'GET' }]]);
  });

  test('delayed member status appends a lazy tab after Usage without interrupting it, and rechecks can remove it', async t => {
    const { page, calls, tab, action } = await open(t, { admin: true, en: true, replies: {
      '/connect/api/status': 'pending', '/connect/api/usage': { started_at: '2026-12-01T00:00:00Z', tools: {}, citation_copies: 12 },
    } });
    await page.waitForFunction(() => !!window.resolveRequest);
    assert.equal(await page.locator('[data-key=briefing]').count(), 0);
    await tab('usage');
    await page.locator('.mc-citations').waitFor();
    await page.evaluate(data => window.resolveRequest(data), status);
    await page.locator('[data-key=usage] + [data-key=briefing]').waitFor();
    assert.equal(await page.locator('.mc-citations strong').innerText(), '12');
    assert.equal(await page.locator('.mc-tabs [aria-pressed=true]').getAttribute('data-key'), 'usage');
    await tab('setup');
    await page.evaluate(data => { window.replies['/connect/api/status'] = data; }, { ...status, member: false });
    await action('refresh'); await page.locator('[data-mc=refresh]:enabled').waitFor();
    assert.equal(await page.locator('[data-key=briefing]').count(), 0);
    assert.equal(await page.locator('[data-key=usage]').count(), 1);
    assert.ok(!calls.some(([path]) => path === briefingPath));
  });

  test('briefings require deliberate enabling and confirmed stop, render server results, and do not touch assistant or usage', async t => {
    const off = { enabled: false, items: [] };
    const on = { enabled: true, items: [snapshot('2026-12-27', { effective: null }), snapshot('2026-12-28', { registered: 7, posts: 0 })] };
    const { page, calls, tab, action, fits } = await open(t, { width: 320, admin: true, replies: { [briefingPath]: off } });
    const reply = data => page.evaluate(([path, data]) => { window.replies[path] = data; }, [briefingPath, data]);
    await tab('briefing');
    await page.locator('[data-mc=briefing-start]').waitFor();
    assert.match(await page.locator('.mc-briefing').innerText(), /默认关闭.*北京时间 08:00.*前一天.*7 份.*仅你可查看.*不调用模型.*不向外发送/s);
    assert.deepEqual(calls, [['/connect/api/status', { method: 'GET' }], [briefingPath, { method: 'GET' }]]);
    await reply(on); await action('briefing-start');
    await page.locator('.mc-reports').waitFor();
    assert.deepEqual(await page.locator('.mc-reports time').allTextContents(), ['2026-12-28', '2026-12-27']);
    assert.deepEqual(await page.locator('.mc-reports li').first().locator('small').allTextContents(), ['+2', '0', '-3', '0']);
    assert.equal(await page.locator('.mc-reports li').last().locator('dd').nth(1).innerText(), '—');
    await action('briefing-stop');
    await page.getByText(/清除已保存的全部日报快照/).waitFor(); await fits();
    await action('cancel');
    assert.equal(calls.length, 3);
    assert.equal(await page.locator('.mc-reports li').count(), 2);
    await reply(off); await action('briefing-stop'); await action('confirm');
    await page.locator('[data-mc=briefing-start]').waitFor();
    assert.equal(await page.locator('.mc-reports').count(), 0);
    assert.deepEqual(calls.slice(2), [true, false].map(enabled => [briefingPath, { method: 'POST', body: { enabled } }]));
  });

  test('a pending schedule change is not duplicated on return; failed stop does not pretend success', async t => {
    const { page, calls, tab, action, fits } = await open(t, { admin: true, en: true, width: 1200,
      replies: { [briefingPath]: { enabled: false, items: [] } } });
    await tab('briefing');
    await page.locator('[data-mc=briefing-start]').waitFor();
    await page.evaluate(path => { window.replies[path] = 'pending'; }, briefingPath);
    await action('briefing-start'); await page.waitForFunction(() => !!window.resolveRequest);
    await tab('tools'); await tab('briefing');
    assert.equal(await page.locator('[data-mc=retry]').isDisabled(), true);
    await page.evaluate(() => window.resolveRequest({ enabled: true, items: [] }));
    await page.getByText(/No snapshots yet/).waitFor(); await fits();
    assert.equal(calls.filter(([path]) => path === briefingPath).length, 2);
    await page.evaluate(path => { window.replies[path] = { error: 403 }; }, briefingPath);
    await action('briefing-stop'); await action('confirm');
    await page.getByText(/does not have permission/).waitFor();
    assert.doesNotMatch(await page.locator('[data-private]').innerText(), /Schedule off|untrusted-server-message/);
  });

  test('private views do not leave stale results on tab switch, failed login or expired drafts', async t => {
    const past = new Date(Date.now() - 49 * 3600000).toISOString();
    const { page, action, tab, calls } = await open(t, { admin: 'true', replies: {
      '/connect/oauth/grants': 'pending', '/connect/api/drafts': { items: [{ ...question, created_at: past }] },
    } });
    assert.equal(await page.locator('[data-key=usage]').count(), 0);
    await tab('grants');
    await page.waitForFunction(() => !!window.resolveRequest);
    await tab('drafts');
    await page.locator('summary').click();
    await page.evaluate(() => window.resolveRequest({ items: [{ id: 'g', client: 'stale-client', scopes: ['library.read'] }] }));
    await page.getByText(/已过期或内容不完整/).waitFor();
    assert.equal(await page.locator('[data-mc=import]').count(), 0);
    assert.doesNotMatch(await page.locator('#root').innerText(), /stale-client/);
    await page.evaluate(() => { window.replies['/connect/api/drafts'] = { error: 401 }; });
    await action('retry');
    await page.getByText(/登录已失效/).waitFor();
    assert.doesNotMatch(await page.locator('#root').innerHTML(), /How\?|untrusted-server-message/);
    assert.ok(calls.every(([path]) => !path.endsWith('/usage')));
  });

  test('confirmed import rechecks the snapshot without implicit removal or publishing', async t => {
    const entry = { ...answer, created_at: new Date().toISOString() };
    const { page, action, tab, calls } = await open(t, { replies: { '/connect/api/drafts': { items: [entry] } } });
    await tab('drafts');
    await page.locator('summary').click(); await action('import');
    assert.equal(await page.evaluate(() => localStorage.length), 0);
    await page.evaluate(() => { window.replies['/connect/api/drafts'].items[0].body = 'changed'; });
    await action('confirm');
    await page.getByText(/草稿已变化/).waitFor();
    assert.equal(await page.evaluate(() => localStorage.length), 0);
    await action('retry'); await page.locator('summary').click(); await action('import'); await action('confirm');
    await page.waitForURL(`${origin}/questions/${answer.question_id}?metar_draft=*`);
    const saved = await page.evaluate(() => JSON.parse(localStorage.getItem(localStorage.key(0))));
    assert.equal(saved.id, new URL(page.url()).searchParams.get('metar_draft'));
    assert.equal(saved.data.content, 'changed');
    assert.equal(saved.data.questionId, answer.question_id);
    assert.ok(calls.every(([, opts]) => opts.method === 'GET'));
  });
}

test('separate admin config and consent never import member or unknown permissions', () => {
  assert.match(connect.adminSettings(origin), /metar_admin\][\s\S]*\/mcp\/admin[\s\S]*\["admin.read"\]/);
  assert.equal(connect.adminSettings('http://community.test'), '');
  for (const list of [[], ['admin.read', 'games.read'], ['admin.read', 'admin.read'], ['__proto__'], ['profile.read']]) {
    assert.equal(connect.adminSettings(origin, list), '');
    assert.equal(connect.consentData({ ...preview, scopes: list }, true).supported, false);
  }
  const scopes = ['admin.read', 'admin.request', 'admin.report'];
  assert.equal(connect.settings(origin, 'codex', true, scopes).text, '');
  assert.equal(connect.consentData({ ...preview, scopes }).supported, false);
  const view = connect.consentData({ ...preview, scopes }, true);
  assert.equal(view.supported, true); assert.deepEqual(connect.chosenScopes(view, []), []);
  assert.deepEqual(connect.chosenScopes(view, ['profile.read', 'admin.request']), ['admin.request']);
});
