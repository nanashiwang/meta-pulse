/* METAR Connect. The shell owns identity, transport and routing; Answer owns publishing. */
(function (host, factory) {
  'use strict';
  const connect = factory();
  if (typeof module === 'object' && module.exports) module.exports = connect;
  else host.MetarConnect = Object.freeze({ mount: connect.mount });
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[c]);
  const nonempty = value => typeof value === 'string' && !!value.trim();
  const validId = id => nonempty(id) || (Number.isSafeInteger(id) && id > 0);
  const signedIn = user => validId(user?.id) && (user.status == null || user.status === 'normal') &&
    (user.mail_status == null || Number(user.mail_status) === 1);
  const scopes = {
    'profile.read': {
      label: ['个人资料与活动', 'Profile and activity'],
      detail: ['读取你的公开名片、你发布的帖子和回答、成长进度、本周统计，以及你已报名活动的时间和标题。',
        'Read your public profile, your posts and answers, your progress, this week’s statistics, and the times and titles of events you signed up for.'],
    },
    'library.read': {
      label: ['收藏和关注', 'Bookmarks and follows'],
      detail: ['读取你收藏的帖子和你关注的创作者。', 'Read your bookmarked posts and the creators you follow.'],
    },
    'inbox.read': {
      label: ['公开互动提醒', 'Public interactions'],
      detail: ['仅读取公开互动的提醒摘要，不含私信或聊天内容。', 'Read only notification summaries for public interactions, not private messages or chats.'],
    },
    'draft.write': {
      label: ['待审草稿', 'Drafts for review'],
      detail: ['创建待你审阅的草稿，不能发布帖子或回答。', 'Create drafts for your review. The app cannot publish posts or answers.'],
    },
    'games.read': {
      label: ['我的游戏（只读）', 'My games (read-only)'],
      detail: ['仅读取你的农场机位训练进度和卡牌收藏，无操作权限。', 'Read only your farm slot training progress and your card collection. The app cannot perform any game actions.'],
    },
  };
  const adminScopes = {
    'admin.read': {label:['运行巡检', 'Inspect Connect'], detail:['查看工具调用汇总、会员应用授权汇总、市场队列和变更记录。不含会员身份或凭据。', 'Inspect usage, app totals, market queue and change history, without member identities or credentials.']},
    'admin.report': {label:['社区经营汇总', 'Community activity'], detail:['查看最近两个完整自然日的注册、活跃和内容汇总。不含个人轨迹。', 'Read two complete days of aggregate activity, never individual histories.']},
    'admin.request': {label:['提出管理变更', 'Request changes'], detail:['可提出工具开关、断开会员应用、退回或下架条目的申请。必须由你回到论坛逐项确认。', 'Request tool, access and listing changes. You must review each request on the forum.']},
  };
  const validAdminScopes = list => Array.isArray(list) && list.length > 0 && new Set(list).size === list.length &&
    list.every(key => typeof key === 'string' && Object.hasOwn(adminScopes, key));
  function adminSettings(origin, requested = ['admin.read']) {
    if (!validAdminScopes(requested) || !/^https:\/\/[a-zA-Z0-9.\[\]:-]+$/.test(origin)) return '';
    const endpoint = origin + '/mcp/admin';
    return `[mcp_servers.metar_admin]\nurl = "${endpoint}"\nscopes = ${JSON.stringify(requested)}\noauth_resource = '${endpoint}'`;
  }
  const scopeLabel = (scope, t) => Object.hasOwn(scopes, scope) ? t(...scopes[scope].label) : t('其他权限', 'Other permission');
  const scopeDetail = (scope, t) => Object.hasOwn(scopes, scope) ? t(...scopes[scope].detail) : '';
  const clients = {
    codex: ['Codex', 'terminal', 'https://developers.openai.com/codex/mcp/'],
    claude: ['Claude Code', 'spark', 'https://code.claude.com/docs/en/mcp'],
    cursor: ['Cursor', 'cube', 'https://cursor.com/docs/mcp'],
    vscode: ['VS Code', 'code', 'https://code.visualstudio.com/docs/agents/reference/mcp-configuration'],
    other: ['', 'more'],
  };

  function validScopes(list) {
    return Array.isArray(list) && list.length > 0 && new Set(list).size === list.length &&
      list.every(scope => typeof scope === 'string' && Object.hasOwn(scopes, scope));
  }

  // The only shared format across clients is the endpoint. Never add headers or a stdio bridge.
  function settings(origin, client, member, requested = ['profile.read']) {
    const url = origin + (member ? '/mcp/member' : '/mcp');
    switch (client) {
      case 'codex': {
        let text = `[mcp_servers.metar]\nurl = "${url}"`;
        if (member) {
          // Explicit scopes prevent the client from guessing a broader set. Empty is not a default grant.
          text = validScopes(requested) ? text + `\nscopes = ${JSON.stringify(requested)}\noauth_resource = '${url}'` : '';
        }
        return { url, file: '~/.codex/config.toml', text };
      }
      case 'claude': return { url, text: `claude mcp add --transport http metar ${url}` };
      case 'cursor': return { url, file: '~/.cursor/mcp.json', text: JSON.stringify({ mcpServers: { metar: { url } } }, null, 2) };
      case 'vscode': return { url, file: '~/.copilot/mcp-config.json', text: JSON.stringify({ mcpServers: { metar: { type: 'http', url, tools: ['*'] } } }, null, 2) };
      case 'vscode-editor': return { url, file: '.vscode/mcp.json', text: JSON.stringify({ servers: { metar: { type: 'http', url } } }, null, 2) };
      case 'other': return { url, text: url };
      default: throw Error('unsupported_client');
    }
  }

  function webURL(value) {
    if (!nonempty(value) || !/^https?:\/\//i.test(value) || /[\\\s#]/.test(value)) return null;
    try {
      const url = new URL(value);
      if (url.username || url.password) return null;
      if (url.protocol === 'https:' || ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)) return url;
    } catch (_) { /* Not an absolute web URL. */ }
    return null;
  }

  // Check the actual visible snippet, not an availability flag. Support only the syntax emitted here.
  function checkFormat(text, client, url) {
    const endpoint = webURL(url);
    if (!endpoint || !['/mcp', '/mcp/member'].includes(endpoint.pathname) || endpoint.search || endpoint.href !== url) return false;
    if (client === 'other') return text === url;
    if (client === 'codex') {
      const lines = text.split(/\r?\n/);
      if (lines[0] !== '[mcp_servers.metar]' || /^url\s*=\s*"([^"]+)"$/.exec(lines[1])?.[1] !== url) return false;
      if (endpoint.pathname === '/mcp') return lines.length === 2;
      if (lines.length !== 4 || /^oauth_resource\s*=\s*'([^']+)'$/.exec(lines[3])?.[1] !== url) return false;
      try { return validScopes(JSON.parse(/^scopes\s*=\s*(\[.*\])$/.exec(lines[2])?.[1])); }
      catch (_) { return false; }
    }
    if (client === 'claude') return /^claude mcp add --transport http metar (\S+)$/.exec(text)?.[1] === url && /^[\w.:/\[\]-]+$/.test(url);
    if (!['cursor', 'vscode', 'vscode-editor'].includes(client)) return false;
    try {
      const data = JSON.parse(text);
      const group = data[client === 'vscode-editor' ? 'servers' : 'mcpServers'];
      const server = group.metar;
      if (Object.keys(data).length !== 1 || Object.keys(group).length !== 1 || server.url !== url) return false;
      const fields = Object.keys(server).length;
      if (client === 'cursor') return fields === 1;
      if (server.type !== 'http') return false;
      return client === 'vscode-editor' ? fields === 2 : fields === 3 && Array.isArray(server.tools) &&
        server.tools.length === 1 && server.tools[0] === '*';
    } catch (_) { return false; }
  }

  function statusData(data) {
    if (typeof data?.available !== 'boolean' || typeof data.member !== 'boolean' || !Array.isArray(data.tools) ||
        !data.tools.every(tool => nonempty(tool?.name) && typeof tool.description === 'string' && typeof tool.scope === 'string')) return null;
    return data;
  }

  function filterTools(tools, term, filter, t) {
    const query = term.trim().toLowerCase();
    return tools.filter(tool => {
      const scope = tool.scope;
      const access = scope && scope !== 'public' ? 'member' : 'public';
      if (filter !== 'all' && filter !== access && filter !== scope) return false;
      const fields = [tool.name, tool.description, scope];
      if (access === 'member') fields.push(scopeLabel(scope, t), scopeDetail(scope, t));
      return fields.some(value => value.toLowerCase().includes(query));
    });
  }

  const regularMinutes = [30, 120, 480, 1440];
  const readMinutes = [...regularMinutes, 10080];
  const securityOptions = {
    member_minutes: regularMinutes, read_minutes: readMinutes, report_minutes: readMinutes, request_minutes: regularMinutes,
    idle_minutes: [15, 30, 60], max_admin_apps: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],
  };
  const securityKeys = [...Object.keys(securityOptions), 'auto_refresh'];
  function validSecurity(policy) {
    return Number.isSafeInteger(policy?.revision) && policy.revision >= 0 && policy.revision < Number.MAX_SAFE_INTEGER &&
      typeof policy.auto_refresh === 'boolean' &&
      Object.entries(securityOptions).every(([key, options]) => options.includes(policy[key]));
  }

  // Only old servers omit the preview entirely. A broken preview must not silently
  // become a short grant on screen while a renewable one is actually issued.
  function consentSession(session, requested, management) {
    if (session === undefined) return {refresh: false, access_minutes: management ? 10 : 30, idle_minutes: 0};
    if (typeof session?.refresh !== 'boolean' || ![10, 30].includes(session.access_minutes) ||
        !(session.idle_minutes === 0 || (management && securityOptions.idle_minutes.includes(session.idle_minutes)))) return null;
    const {refresh, access_minutes, idle_minutes, scope_minutes} = session;
    const limits = {};
    if (refresh) {
      for (const key of requested) {
        const options = key === 'admin.read' || key === 'admin.report' ? readMinutes : regularMinutes;
        if (!options.includes(scope_minutes?.[key])) return null;
        limits[key] = scope_minutes[key];
      }
    }
    return {refresh, access_minutes, idle_minutes, scope_minutes: limits};
  }

  function consentData(data, management = false) {
    const callback = webURL(data?.redirect_uri);
    if (!callback || !nonempty(data.client) || !Array.isArray(data.scopes) || !data.scopes.every(nonempty)) return null;
    const requested = [...new Set(data.scopes)];
    const known = management ? validAdminScopes(data.scopes) : validScopes(requested);
    const session = known ? consentSession(data.session, requested, management) : null;
    return { client: data.client, callback: { origin: callback.origin, pathname: callback.pathname }, requested,
      supported: !!session, invalidSession: known && !session, session };
  }

  // Only the POST result can carry the authorization response. Do not put it in the DOM or SPA history.
  function returnURL(callback, value) {
    const target = webURL(value);
    return target && target.origin === callback.origin && target.pathname === callback.pathname ? target.href : null;
  }

  function chosenScopes(request, checked) {
    if (!request?.supported) return [];
    return request.requested.filter(scope => checked.includes(scope));
  }

  function nativeDraft(item) {
    if (!nonempty(item?.body)) return null;
    if (item.kind === 'answer' && validId(item.question_id) && /^[1-9]\d{0,19}$/.test(item.question_id)) {
      return { kind: 'answer', data: { questionId: String(item.question_id), content: item.body } };
    }
    if (item.kind === 'question' && nonempty(item.title)) {
      return { kind: 'question', data: { title: item.title, content: item.body, tags: [], answer_content: '' } };
    }
    return null;
  }

  function handoff(win, user, item) {
    const draft = nativeDraft(item);
    if (!draft || !signedIn(user) || !win.MetarDrafts) throw Error('draft_unavailable');
    const store = win.MetarDrafts.create(win.localStorage, String(user.id));
    // No supplied draft ID: never overwrite a native draft, even for an existing answer target.
    const saved = store.save(draft.kind, draft.data);
    return win.MetarDrafts.destination(saved);
  }

  const briefingMetrics = {
    registered: ['新注册', 'Registrations'], effective: ['有效活跃', 'Effective DAU'],
    authors: ['发帖人数', 'Authors'], posts: ['新帖', 'New posts'], answers: ['回答', 'Answers'],
  };
  // The service supplies Beijing calendar dates. Never shift them into the browser's
  // time zone or treat the next available snapshot as the previous calendar day.
  function briefingRows(data) {
    if (typeof data?.enabled !== 'boolean' || !Array.isArray(data.items)) throw Error('invalid_briefing');
    if (!data.enabled) return [];
    const days = new Map();
    for (const row of data.items) {
      const date = row?.date;
      const day = Date.parse(date);
      if (typeof date !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(date) || !Number.isFinite(day) ||
          new Date(day).toISOString().slice(0, 10) !== date || days.has(day)) throw Error('invalid_day');
      for (const key of Object.keys(briefingMetrics)) {
        if (key === 'effective' && row[key] === null) continue;
        if (!Number.isSafeInteger(row[key]) || row[key] < 0) throw Error('invalid_count');
      }
      days.set(day, row);
    }
    return [...days.keys()].sort((a, b) => b - a).slice(0, 7).map(day => {
      const row = days.get(day), previous = days.get(day - 86400000);
      const metrics = Object.keys(briefingMetrics).map(key => {
        const value = row[key], before = previous?.[key];
        return { key, value, delta: value == null || before == null ? null : value - before };
      });
      return { date: row.date, metrics };
    });
  }

  const icons = {
    link: 'M10 13a5 5 0 0 0 7.6.5l3-3a5 5 0 0 0-7-7L12 5m2 6a5 5 0 0 0-7.6-.5l-3 3a5 5 0 0 0 7 7L12 19',
    market: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
    assistant: 'M3 5h18v13H9l-5 3v-3H3zM8 10v3m8-3v3M12 5V2',
    arrow: 'M4 12h16m-6-6 6 6-6 6', external: 'M7 17 18 6M7 6h11v11',
    terminal: 'M5 6l6 6-6 6m8 0h6', spark: 'M12 2v20M2 12h20M5 5l14 14M5 19 19 5M3 8l18 8M8 21l8-18',
    cube: 'M12 2 3 7v10l9 5 9-5V7zm0 20V12L3 7m9 5 9-5M3 17l9-5 9 5',
    code: 'M8 6l-6 6 6 6m8-12 6 6-6 6M14 4l-4 16', more: 'M5 12h.5m6.25 0h.5m6.25 0h.5',
    globe: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M2 12h20M12 2a16 16 0 0 1 0 20 16 16 0 0 1 0-20',
    shield: 'M12 2 3.5 5.5V11c0 5 4 9 8.5 11 4.5-2 8.5-6 8.5-11V5.5zM8.5 12l2.5 2.5 5-5',
    copy: 'M9 9h12v12H9zM5 15H3V3h12v2', check: 'M4 12l5 5L20 6',
    refresh: 'M21 4v6h-6M3 20v-6h6M4 9a8.5 8.5 0 0 1 16-1l1 2M3 14l1 2a8.5 8.5 0 0 0 16-1',
    search: 'M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0m-2 5 6 6',
    file: 'M5 3h9l5 5v13H5zM14 3v6h5M9 13h6m-6 4h4',
  };
  const icon = name => `<svg class="ico mc-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="${icons[name]}"/></svg>`;
  const button = (action, label, style = '', extra = '') =>
    `<button type="button" class="btn ${style}" data-mc="${action}" ${extra}>${label}</button>`;

  function mount(root, { api, user, navigate, admin = false }) {
    const win = root.ownerDocument.defaultView;
    const english = win.MetarI18n?.getLanguage() === 'en_US' || (!win.MetarI18n && win.document.documentElement.lang.startsWith('en'));
    const t = (zh, en) => english ? en : zh;
    const duration = minutes => minutes === 10080 ? t('7 天', '7 days') : minutes >= 120 ?
      t(`${minutes / 60} 小时`, `${minutes / 60} hours`) : t(`${minutes} 分钟`, `${minutes} minutes`);
    const refreshHelp = t('自动续期需要本站开启且客户端支持。', 'Automatic renewal requires support from both the site and the client.');
    const locale = english ? 'en-US' : 'zh-CN';
    const page = root.ownerDocument.createElement('section');
    page.className = 'mc-center';
    root.replaceChildren(page);
    const $ = selector => page.querySelector(selector);
    const alive = () => page.parentNode === root && page.isConnected;
    const owner = signedIn(user) ? String(user.id) : '';
    const accountReady = () => !!owner && signedIn(user) && String(user.id) === owner;
    const params = new URLSearchParams(win.location.search);
    const adminConsent = params.has('admin_consent');
    const ids = [...params.getAll('consent'), ...params.getAll('admin_consent')];
    const consentPath = adminConsent ? '/connect/oauth/admin/consent' : '/connect/oauth/consent';
    const tabs = {
      setup: t('连接设置', 'Connect'), tools: t('工具目录', 'Tools'),
      grants: t('授权管理', 'Access'), drafts: t('待确认草稿', 'Drafts'),
    };
    if (admin === true && owner && !ids.length) tabs.manage = t('管理模式', 'Admin mode');
    let tab = ids.length ? 'consent' : tabs.manage && params.get('mode') === 'admin' ? 'manage' : 'setup';
    let client = 'codex', member = false, editorManaged = false;
    let configScopes = ['profile.read']; // Preferences for generated settings only, never the consent selection.
    let status = null, checking = false, checkedAt = '';
    let generation = 0, items = [], request = null, busy = false;
    if (admin === true && owner) tabs.usage = t('工具用量', 'Usage');
    const canBrief = () => admin === true && accountReady() && !ids.length && !checking && status?.member === true;
    let briefingWrite = null;

    function stamp(value) {
      const date = new Date(/^\d+$/.test(value) ? Number(value) * (Number(value) < 1e12 ? 1000 : 1) : value ?? NaN);
      return Number.isFinite(date.getTime()) ? date.toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' }) : '—';
    }
    const route = (href, label) => `<a class="btn" data-mc="go" referrerpolicy="no-referrer" href="${href}">${label}</a>`;
    const tabButton = (key, label) => button('tab', label, 'ghost mc-jump', `data-key="${key}"`);
    const copyButton = (label, style = '') => button('copy', `${icon('copy')}<span>${label}</span>`, style, `aria-label="${label}"`);
    const refresh = () => button('refresh', `${icon('refresh')}${t('重新检测', 'Recheck')}`, 'small', checking ? 'disabled' : '');
    const feedback = '<p class="mc-feedback" role="status" data-feedback></p>';
    const empty = (text, action = '') => `<div class="mc-empty" role="status"><p>${text}</p>${action}</div>`;
    const login = (expired = false) => empty(expired ? t('登录已失效，请重新登录后刷新此页。', 'Your session expired. Sign in again and reload this page.') :
      user ? t('请先确认社区账号状态。', 'Check your community account status first.') :
      t('请先登录社区账号，再回到此页刷新。', 'Sign in to the community, then refresh this page.'),
      `<a class="btn primary" href="/users/login${user?.status === 'inactive' ? '?status=inactive' : ''}" target="_blank" rel="noopener noreferrer">${t('社区登录', 'Sign in')}${icon('external')}</a>` +
      button('reload', t('刷新此页', 'Reload page')));
    const retry = () => button('retry', t('重试', 'Retry'));
    const section = (n, label) => `<h2 class="mc-step"><span>${n}</span>${label}</h2>`;
    const dialect = () => client === 'vscode' && editorManaged ? 'vscode-editor' : client;
    const selection = () => settings(win.location.origin, dialect(), member, configScopes);
    // Only the generator and catalog depend on live availability. Consent uses the requested scopes.
    const hasGames = () => !!status?.tools.some(tool => tool.scope === 'games.read');
    const offeredScopes = () => Object.keys(scopes).filter(key => key !== 'games.read' || hasGames());
    const scopeChoices = () => offeredScopes().map(scope => `<label><input type="checkbox" data-config-scope value="${scope}" ${configScopes.includes(scope) ? 'checked' : ''}>
      <span><code>${scope}</code><small>${scopeDetail(scope, t)}</small></span></label>`).join('');

    function setupView() {
      const clientButtons = Object.entries(clients).map(([key, [name, glyph]]) =>
        `<button type="button" data-mc="client" data-key="${key}">${icon(glyph)}${name || t('其他', 'Other')}</button>`).join('');
      const access = (key, glyph, title, note) => `<button type="button" data-mc="access" data-key="${key}">
        ${icon(glyph)}<span><strong>${title}</strong><small>${note}</small></span>${icon('check')}</button>`;
      return `<div class="mc-layout">
        <div class="mc-card mc-config">
          ${section(1, t('选择客户端', 'Choose a client'))}
          <div class="mc-clients">${clientButtons}</div>
          ${section(2, t('选择访问方式', 'Choose access'))}
          <div class="mc-access">
            ${access('public', 'globe', t('公开连接', 'Public'), t('无需登录 · 公开资料', 'No sign-in required'))}
            ${access('member', 'shield', t('会员连接', 'Member'), t('浏览器授权 · 按需开放', 'Browser OAuth'))}
          </div>
          <p data-availability role="status"></p>
          ${section(3, t('配置客户端', 'Configure your client'))}
          <fieldset class="mc-settings-scopes" hidden>
            <legend>${t('Codex 申请的权限', 'Permissions to request in Codex')}</legend>
            <div>${scopeChoices()}</div>
            <p>${t('这里仅生成配置。登录时还需在浏览器中逐项确认。', 'This only configures the request. Review each permission in the browser when signing in.')}</p>
          </fieldset>
          <div class="mc-dialect" hidden role="group" aria-label="${t('VS Code 配置格式', 'VS Code configuration')}">
            ${button('format', 'Copilot', 'small', 'data-key="copilot"')}
            ${button('format', t('已有 .vscode 配置', 'Existing .vscode config'), 'small', 'data-key="editor"')}
          </div>
          <div data-config></div>
        </div>
        <aside class="mc-rail">
          <section class="mc-card mc-service">
            <div class="mc-network" aria-hidden="true"><span>${icon('terminal')}</span><i></i><b>${icon('link')}</b><i></i><span>${icon('globe')}</span></div>
            <div data-status aria-live="polite"></div>
          </section>
          <section class="mc-card mc-endpoint" data-endpoint></section>
        </aside>
      </div>`;
    }

    function updateConfig() {
      const { url, file, text } = selection();
      const access = member ? 'member' : 'public';
      page.querySelectorAll('[data-mc=client], [data-mc=access]').forEach(el => {
        el.setAttribute('aria-pressed', String(el.dataset.key === (el.dataset.mc === 'client' ? client : access)));
      });
      $('.mc-settings-scopes').hidden = client !== 'codex' || !member;
      $('.mc-dialect').hidden = client !== 'vscode';
      page.querySelectorAll('[data-mc=format]').forEach(el => {
        el.setAttribute('aria-pressed', String((el.dataset.key === 'editor') === editorManaged));
      });
      const docs = clients[client][2];
      const label = file || (client === 'claude' ? t('终端命令', 'Terminal command') : 'Streamable HTTP');
      const help = {
        codex: member ? t('保存以上配置后，在终端运行 ', 'Save the configuration, then run ') + '<code>codex mcp login metar</code>' + t('。', '.') :
          t('将配置加入 Codex 配置文件。重新打开 Codex 后，用 /mcp 查看。', 'Add the snippet to your Codex configuration. Reopen Codex and check /mcp.'),
        claude: t('在项目目录运行命令，然后在 Claude Code 中输入 /mcp', 'Run this in your project directory, then use /mcp in Claude Code') +
          (member ? t('，选择 metar 完成授权。', ' and authenticate metar.') : t(' 查看连接。', ' to check the connection.')),
        cursor: t('将 metar 合并到 mcpServers，保存后在 Cursor 的 MCP 设置中启用。', 'Merge metar into mcpServers, save, then enable it in Cursor’s MCP settings.'),
        vscode: t('将 metar 加入 Copilot 用户配置的 mcpServers。仅启用你信任的工具。', 'Merge metar into mcpServers in your Copilot user settings. Only enable tools you trust.'),
        'vscode-editor': t('仅适用于已有的编辑器配置。将 metar 合并到工作区的 servers，保存后启动并核对信任提示。', 'For existing editor configurations only. Merge metar into the workspace servers, save, start it and review the trust prompt.'),
        other: member ? t('仅适用于同时支持远程 Streamable HTTP 和 OAuth 的客户端。', 'Requires a remote Streamable HTTP client with OAuth support.') :
          t('在支持 Streamable HTTP 的客户端中添加此远程地址。', 'Add this remote URL in a client that supports Streamable HTTP.'),
      };
      const compatibility = {
        claude: t('Claude Code 通常使用 localhost 回调。若本站不接受此回调，请使用公开连接。', 'Claude Code typically uses a localhost callback. Use Public if the site rejects it.'),
        cursor: t('Cursor 可能同时注册桌面和网页回调。若本站不接受这组回调，请使用公开连接。', 'Cursor may register both desktop and web callbacks. Use Public if the site rejects this combination.'),
      };
      const copyLabel = client === 'other' ? t('复制地址', 'Copy URL') : client === 'claude' ? t('复制命令', 'Copy command') : t('复制配置', 'Copy config');
      $('[data-config]').innerHTML = !text ? empty(t('至少选择一项权限以生成会员配置。', 'Choose at least one permission to generate member settings.')) : `<div class="mc-code" data-copyable>
          <div class="mc-between"><span>${icon(client === 'claude' ? 'terminal' : 'file')}${label}</span>${copyButton(copyLabel, 'primary small')}</div>
          <pre tabindex="0"><code data-text dir="ltr">${esc(text).replaceAll(esc(url), `<span>${esc(url)}</span>`)}</code></pre>
        </div>
        <div class="mc-between mc-check">${button('check', icon('check') + t('本地检查格式', 'Check format locally'), 'ghost small')}
        ${docs ? `<a href="${docs}" target="_blank" rel="noopener noreferrer">${t('官方文档', 'Official docs')}${icon('external')}</a>` : ''}</div>
        ${feedback}<p class="mc-help">${help[dialect()]}</p>
        ${member && client !== 'codex' ? `<p class="mc-help">${t('默认仅申请 profile.read。如需其他权限，须在客户端显式申请，具体取决于客户端支持。', 'Only profile.read is requested by default. Other permissions must be requested explicitly by your client, if supported.')}</p>` : ''}
        ${member && compatibility[client] ? `<p class="mc-caution">${compatibility[client]}</p>` : ''}`;
      $('[data-endpoint]').innerHTML = `<div class="mc-between"><h2>${t('服务地址', 'Endpoint')}</h2><small>Streamable HTTP</small></div>
        <div class="mc-url" data-copyable><code dir="ltr" data-text>${esc(url)}</code>${copyButton(t('复制地址', 'Copy URL'), 'ghost small')}</div>
        ${feedback}<p>${member ? t('OAuth 仅支持回环 IP（127.0.0.1 或 [::1]）注册，或使用本站预登记的回调地址。授权时长以确认页为准。', 'OAuth accepts loopback IP registration (127.0.0.1 or [::1]) or callbacks pre-registered with this site. Check the duration on the consent page. ') + refreshHelp :
          t('公开工具只能查阅公开资料。访问个人内容或创建草稿，需要改用会员连接。', 'Public tools only read public content. Switch to Member for personal data or drafts.')}</p>
        ${member ? tabButton('grants', t('管理授权', 'Manage access') + icon('arrow')) : tabButton('tools', t('浏览工具目录', 'Explore tools') + icon('arrow'))}`;
      updateAvailability();
    }

    function updateAvailability() {
      $('[data-availability]').textContent = !checking && status && !(member ? status.member : status.available) ?
        t('所选服务暂不可用。可以先保存配置，稍后重新检测。', 'The selected service is unavailable. Save the settings and recheck later.') : '';
    }

    function updateStatus() {
      const panel = $('[data-status]');
      if (!panel) return;
      updateAvailability();
      const service = (label, available) => `<div class="mc-between"><span>${label}</span><strong class="mc-indicator" data-up="${available}">${
        available ? t('可用', 'Available') : t('暂不可用', 'Unavailable')}</strong></div>`;
      const state = checking ? t('正在检测服务…', 'Checking service…') : !status ? t('未能获取服务状态', 'Could not check service') : '';
      panel.innerHTML = `<div class="mc-between"><h2>${t('连接检测', 'Service check')}</h2>${refresh()}</div>
        ${state ? `<p class="mc-state">${state}</p>` : `<div class="mc-states">
          ${service(t('公开服务', 'Public service'), status.available)}${service(t('会员服务', 'Member service'), status.member)}
          <div class="mc-between"><span>${t('工具目录', 'Tools')}</span><strong>${status.tools.length}</strong></div></div>`}
        <p>${!state ? `${checkedAt} · ` : ''}${t('仅检测本站服务。客户端是否已连接，请在客户端内查看。', 'Checks this service only. Verify the connection in your client.')}</p>`;
    }

    function toolsView() {
      return `<section class="mc-card mc-section">
        <div class="mc-between"><h2>${tabs.tools} <span data-count></span></h2><div data-recheck>${refresh()}</div></div>
        <div class="mc-filters"><label>${icon('search')}<input type="search" data-find placeholder="${t('搜索工具名称、描述或权限', 'Search by name, description or permission')}" aria-label="${t('搜索工具', 'Search tools')}"></label>
        <select data-filter aria-label="${t('筛选权限', 'Filter by access')}">
          <option value="all">${t('全部权限', 'All access')}</option><option value="public">${t('公开工具', 'Public tools')}</option>
          <option value="member">${t('会员工具', 'Member tools')}</option>${offeredScopes().map(key => `<option value="${key}">${scopeLabel(key, t)}</option>`).join('')}
        </select></div><div data-results></div></section>`;
    }

    function updateTools() {
      const list = $('[data-results]');
      if (!list) return;
      $('[data-recheck]').innerHTML = refresh();
      const found = status ? filterTools(status.tools, $('[data-find]').value, $('[data-filter]').value, t) : [];
      $('[data-count]').textContent = !checking && status ? `${found.length} / ${status.tools.length}` : '';
      if (checking || !status) {
        list.innerHTML = empty(checking ? t('正在读取工具…', 'Loading tools…') : t('暂时无法读取工具目录，请重新检测。', 'Could not load tools. Try rechecking.'));
        return;
      }
      if (!found.length) {
        list.innerHTML = status.tools.length ? empty(t('没有匹配的工具。', 'No matching tools.'), button('reset', t('清除筛选', 'Clear filters'))) :
          empty(t('服务尚未返回任何工具。', 'The service returned no tools.'));
        return;
      }
      list.innerHTML = `<div class="mc-tools">${found.map(tool => {
        const restricted = tool.scope && tool.scope !== 'public';
        return `<article><div class="mc-between"><code>${esc(tool.name)}</code><span class="mc-tag" data-member="${!!restricted}">${
          restricted ? icon('shield') + t('会员', 'Member') : icon('globe') + t('公开', 'Public')}</span></div>
          <p>${esc(tool.description)}</p>${restricted ? `<small>${scopeLabel(tool.scope, t)} · ${esc(tool.scope)}</small>` : ''}</article>`;
      }).join('')}</div>`;
    }

    function syncBriefingTab() {
      if (admin !== true || ids.length) return;
      if (canBrief()) {
        if (tabs.briefing) return;
        tabs.briefing = t('自动日报', 'Daily briefing');
        $('.mc-tabs').insertAdjacentHTML('beforeend', button('tab', tabs.briefing, 'ghost', 'data-key="briefing" aria-pressed="false"'));
      } else if (tabs.briefing) {
        delete tabs.briefing;
        $('.mc-tabs [data-key=briefing]')?.remove();
        if (tab === 'briefing') show('setup');
      }
    }

    async function checkService() {
      if (checking) return;
      const hadGames = hasGames();
      checking = true;
      syncBriefingTab();
      updateStatus();
      updateTools();
      try {
        const data = await api('/connect/api/status', { method: 'GET' });
        status = statusData(data);
        checkedAt = new Date().toLocaleTimeString(locale);
      } catch (_) { status = null; }
      checking = false;
      if (!alive()) return;
      syncBriefingTab();
      if (hadGames !== hasGames()) {
        if (!hasGames()) configScopes = configScopes.filter(key => key !== 'games.read');
        if (tab === 'setup') {
          $('.mc-settings-scopes > div').innerHTML = scopeChoices();
          updateConfig();
        } else if (tab === 'tools') {
          const filter = $('[data-filter]');
          if (hasGames()) filter.add(new win.Option(scopeLabel('games.read', t), 'games.read'));
          else filter.querySelector('[value="games.read"]')?.remove();
        }
      }
      updateStatus(); updateTools();
    }

    function permissions(list) {
      return list.map(scope => `<div class="mc-grant-scope"><code class="mc-tag">${esc(scope)}</code>
        <span>${scopeDetail(scope, t) || scopeLabel(scope, t)}</span></div>`).join('');
    }

    function consentLimit(selected) {
      const { session } = request;
      if (session.refresh && !selected.length) return t('请先选择权限', 'Select permissions first');
      const minutes = session.refresh ? Math.min(...selected.map(key => session.scope_minutes[key])) : session.access_minutes;
      return duration(minutes);
    }

    function sessionView(session) {
      const access = duration(session.access_minutes), idle = duration(session.idle_minutes);
      return `<div class="mc-session">
        <div class="mc-between"><strong role="status" aria-atomic="true">${icon('shield')}${t('本次授权上限', 'Maximum access')} · <span data-session-limit>${consentLimit([])}</span></strong>
          <span class="mc-tag" data-member="${session.refresh}">${session.refresh ? t('支持自动续期', 'Renewal supported') : t('短期授权 · 不续期', 'Short-term · No renewal')}</span></div>
        <p>${session.refresh ? t(`每次访问凭证最长有效 ${access}。客户端可在授权期内自动续期，多选权限时以最短时限为准。`,
          `Each access token lasts up to ${access}. Your client can renew it within the shortest limit among your selected permissions.`) :
          refreshHelp + t('本次到期后需重新授权。', ' Reauthorize when this grant expires.')}</p>
        ${session.refresh && session.idle_minutes ? `<p>${t(`连续 ${idle} 没有有效的管理工具调用，授权将提前失效。自动续期不计为使用。`,
          `Access ends after ${idle} without a valid admin tool call. Renewal does not count as activity.`)}</p>` : ''}
      </div>`;
    }

    function consentView() {
      const { client: name, callback, requested, supported, session, invalidSession } = request;
      const offered = adminConsent ? adminScopes : scopes;
      const account = user.display_name || user.username;
      return `<div class="mc-consent">
        <h2><bdi>${esc(name)}</bdi> ${adminConsent ? t('申请论坛管理员权限', 'requests forum administrator access') : t('申请访问你的社区账号', 'requests access to your account')}</h2>
        ${account ? `<p>${t('当前账号', 'Signed in as')} · <bdi>${esc(account)}</bdi></p>` : ''}
        <div class="mc-return"><small>${t('授权后返回', 'Return to')}</small><code dir="ltr">${esc(callback.origin)}</code></div>
        <p>${supported ? t('仅在你发起了连接且信任此应用时，勾选所需权限。', 'Only select permissions if you initiated this connection and trust the app.') : invalidSession ?
          t('暂时无法核实授权时长，不能同意。请刷新重试。', 'Could not verify the duration. Approval is disabled. Refresh and try again.') :
          t('请求包含未知权限或缺少权限，无法同意。', 'Unknown or missing permissions. You cannot approve this request.')}</p>
        <fieldset><legend>${t('请求的权限', 'Requested permissions')}</legend>${requested.filter(scope => Object.hasOwn(offered, scope)).map(scope =>
          `<label><input type="checkbox" autocomplete="off" data-scope value="${scope}" ${supported ? '' : 'disabled'}><strong>${t(...offered[scope].label)}${session?.refresh ?
            ` <small>${t('最长', 'Up to')} ${duration(session.scope_minutes[scope])}</small>` : ''}</strong><code>${scope}</code>
            <span>${t(...offered[scope].detail)}</span></label>`).join('')}</fieldset>
        ${session ? sessionView(session) : ''}
        <p>${adminConsent ? t('管理授权与会员授权独立，服务重启后清除。管理变更仍需你回到论坛逐项确认。', 'Admin grants are separate from member grants and cleared on service restart. Review each change yourself on the forum.') : t('授权会替换此应用的已有权限，可随时撤销。草稿不会自动发布。', 'This replaces prior permissions for the app. Revoke anytime. Drafts never publish automatically.')}</p>
        <div class="mc-actions">${invalidSession ? retry() : ''}${button('deny', t('拒绝', 'Deny'))}${button('allow', t('同意所选权限', 'Allow selected'), 'primary', 'disabled')}</div>
        ${feedback}</div>`;
    }

    function grantTimes(item) {
      const used = nonempty(item.last_used_at) ? stamp(item.last_used_at) : t('暂无使用记录', 'No usage recorded');
      const modern = typeof item.refresh === 'boolean';
      return `<span class="mc-grant-times">
        ${modern ? `<span class="mc-tag" data-member="${item.refresh}">${item.refresh ? t('可自动续期', 'Renewable') : t('不续期', 'No renewal')}</span>` : ''}
        <small>${t('最近使用', 'Last used')} · ${esc(used)}</small>
        <small>${modern ? t('最晚到期', 'Latest expiry') : t('到期时间', 'Expires')} · ${esc(stamp(item.expires_at))}</small>
        ${nonempty(item.idle_expires_at) ? `<small>${t('闲置到期', 'Expires if idle')} · ${esc(stamp(item.idle_expires_at))}</small>` : ''}
      </span>`;
    }

    function grantView(item, index) {
      return `<article class="mc-row"><div class="mc-between"><h3><bdi>${esc(item.client)}</bdi></h3>
        ${button('revoke', t('撤销授权', 'Revoke'), 'mc-danger', `data-index="${index}"`)}</div>
        <div class="mc-tags">${permissions(item.scopes)}</div>
        ${grantTimes(item)}<div data-confirm></div></article>`;
    }

    const expires = item => Date.parse(item.created_at) + 48 * 60 * 60 * 1000;
    function draftView(item, index) {
      const draft = nativeDraft(item);
      const eligible = draft && expires(item) > Date.now();
      const title = item.title || (draft?.kind === 'answer' ? t('回答草稿', 'Answer draft') : t('未命名草稿', 'Untitled draft'));
      const source = draft?.kind === 'answer' ? `<a href="/questions/${draft.data.questionId}" target="_blank" rel="noopener noreferrer">${t('查看原帖', 'Original post')} #${draft.data.questionId}${icon('external')}</a>` : '';
      const attr = `data-index="${index}"`;
      return `<article class="mc-row"><details><summary><strong>${esc(title)}</strong><span>${t('审阅草稿', 'Review draft')}</span></summary>
        <div class="mc-meta">${source}<small>${t('创建于', 'Created')} ${stamp(item.created_at)}</small></div>
        <pre class="mc-body" dir="auto">${esc(item.body)}</pre>
        <p>${eligible ? t('请核对事实、链接和 AI 内容标注。导入只会在此浏览器新建一份草稿，不影响已有草稿。', 'Check facts, links and AI disclosure. Importing creates a new draft in this browser and leaves existing drafts intact.') :
          t('草稿已过期或内容不完整，请刷新列表后再试。', 'Expired or incomplete draft. Refresh the list and check again.')}</p>
        <div class="mc-actions">${button('discard', t('丢弃', 'Discard'), 'mc-danger', attr)}
        ${eligible ? button('import', icon('file') + t('导入编辑器', 'Open in editor'), 'primary', attr) : ''}</div>
        <div data-confirm></div></details>
        <small>${t('到期时间', 'Expires')} · ${stamp(expires(item))}</small></article>`;
    }

    function usageView(data) {
      if (!nonempty(data?.started_at) || !data.tools || typeof data.tools !== 'object' || Array.isArray(data.tools)) throw Error();
      const rows = Object.entries(data.tools);
      if (!rows.every(([, v]) => Number.isSafeInteger(v?.calls) && Number.isSafeInteger(v.failed) && v.calls >= v.failed && v.failed >= 0)) throw Error();
      const columns = [t('工具', 'Tool'), t('调用', 'Calls'), t('失败', 'Failed'), t('最近调用', 'Last call')];
      const copies = data.citation_copies;
      const count = Number.isSafeInteger(copies) && copies >= 0 ? copies.toLocaleString(locale) : t('暂未提供', 'Not reported');
      return `<p>${t('本次服务启动以来', 'Since service start')} · ${stamp(data.started_at)}</p>
        <section class="mc-citations">
          <div class="mc-between"><h3>${t('助手原帖引用复制上报次数', 'Assistant source citation copy reports')}</h3><strong>${count}</strong></div>
          <p>${t('每次上报单独计数，不代表答题成功次数、独立访问量或实际引用次数。', 'Each report counts separately. This does not measure successful answers, unique visits or actual citations.')}</p>
        </section>${rows.length ?
        `<table class="mc-usage"><thead><tr>${columns.map(name => `<th scope="col">${name}</th>`).join('')}</tr></thead><tbody>${
          rows.sort((a, b) => b[1].calls - a[1].calls).map(([name, v]) => `<tr><th scope="row"><code>${esc(name)}</code></th>
            <td>${v.calls}</td><td>${v.failed}</td><td>${v.calls ? stamp(v.last_call) : '—'}</td></tr>`).join('')}</tbody></table>` :
          empty(t('暂无工具调用统计。', 'No tool usage records.'))}`;
    }

    function briefingView(data) {
      const rows = briefingRows(data);
      const control = data.enabled ? button('briefing-stop', t('停止日报', 'Stop briefing'), 'mc-danger') :
        button('briefing-start', t('开启自动日报', 'Enable daily briefing'), 'primary');
      const summary = `<section class="mc-briefing">
        <div class="mc-between"><strong role="status" data-enabled="${data.enabled}">${data.enabled ?
          t('自动任务已开启', 'Schedule enabled') : t('自动任务已关闭', 'Schedule off')}</strong>${control}</div>
        <p>${data.enabled ? '' : t('默认关闭。开启后，', 'Off by default. ')}${t('每天北京时间 08:00 后自动汇总前一天的社区数据，保留最新 7 份。',
          'After 08:00 Beijing time each day, the task summarizes the previous day’s community activity and keeps the latest 7 reports.')}</p>
        <p>${t('仅你可查看，不调用模型，不向外发送。此任务独立于小衡的手动日报。',
          'Only you can view these reports. No model calls or external delivery. This schedule is separate from Xiaoheng’s on-demand report.')}</p>
        <div data-confirm></div></section>`;
      if (!data.enabled) return summary;
      if (!rows.length) return summary + empty(t('暂时没有快照。首份日报生成后会显示在这里。', 'No snapshots yet. Your first report will appear here when ready.'));
      const compare = t('较上一日', 'Change from previous day');
      const metric = ({ key, value, delta }) => {
        const diff = delta === null ? '' : delta.toLocaleString(locale, { signDisplay: 'exceptZero' });
        return `<div><dt>${t(...briefingMetrics[key])}</dt><dd>${value === null ? '—' : value.toLocaleString(locale)}
          ${diff ? `<small data-change="${Math.sign(delta)}" aria-label="${compare} ${diff}">${diff}</small>` : ''}</dd></div>`;
      };
      return summary + `<h3 class="mc-history">${t('最近日报', 'Recent reports')}</h3>
        <p>${t('小字为较上一日的增减量。缺少当日或上一日数据时不比较，— 表示暂无数据。',
          'Small numbers show the change from the previous day when both values exist. A dash means no data.')}</p>
        <ol class="mc-reports">${rows.map(({ date, metrics }) => `<li><time datetime="${date}">${date}</time>
          <dl>${metrics.map(metric).join('')}</dl></li>`).join('')}</ol>`;
    }

    // No browser timer or local preference: only a deliberate click can change the server task.
    async function loadBriefing(enabled) {
      if (tab !== 'briefing' || !canBrief() || busy) return;
      const token = generation, panel = $('[data-private]');
      const write = enabled !== undefined;
      const refreshButton = $('[data-panel] [data-mc=retry]');
      const path = '/connect/api/briefing';
      busy = true;
      refreshButton.disabled = true;
      panel.innerHTML = empty(write || briefingWrite ? t('正在更新自动任务…', 'Updating schedule…') : t('正在读取…', 'Loading…'));
      try {
        if (write) briefingWrite = api(path, { method: 'POST', body: { enabled } });
        // If the user comes back mid-write, follow its result instead of racing a GET against it.
        const data = await (briefingWrite || api(path, { method: 'GET' }));
        if (!alive() || token !== generation || !canBrief()) return;
        if (write && data?.enabled !== enabled) throw Error('unconfirmed_schedule');
        panel.innerHTML = briefingView(data);
      } catch (error) {
        if (alive() && token === generation && canBrief()) panel.innerHTML = failure(error);
      } finally {
        if (write) briefingWrite = null;
        if (token === generation) { busy = false; refreshButton.disabled = false; }
      }
    }

    function listView() {
      if (tab === 'grants') {
        if (!items.length) return empty(t('尚未授权任何应用。', 'No authorized apps yet.'));
        return `<div class="mc-grant-actions">
          <div class="mc-between"><p>${t('断开后，应用需要重新请求授权。', 'Disconnected apps must request access again.')}</p>
            ${button('revoke-all', t('断开全部应用', 'Disconnect all apps'), 'mc-danger')}</div>
          <div data-confirm></div></div>${items.map(grantView).join('')}`;
      }
      return `<p>${t('草稿保留 48 小时。只有你能在论坛编辑器中确认发布。导入后，这里的原稿仍保留至到期或手动丢弃。',
        'Drafts expire after 48 hours. Only you can publish from the forum editor. Importing keeps the original here until expiry or discard.')}</p>` +
        (items.length ? items.map(draftView).join('') : empty(t('没有待确认的草稿。', 'No drafts to review.')));
    }

    const expiredRequest = () => empty(t('授权请求无效或已过期，请从客户端重新连接。', 'Invalid or expired request. Reconnect from your client.'));
    function failure(error) {
      if (error?.status === 401) return login(true);
      if (error?.status === 403) return empty(t('当前账号无权执行此操作。', 'This account does not have permission.'), retry());
      if (tab === 'consent' && [400, 404, 410].includes(error?.status)) return expiredRequest();
      if (error?.status === 404) return empty(t('暂未找到此功能或记录。', 'Feature or record not found.'), retry());
      return empty(t('暂时无法确认结果，请刷新后核对。', 'Unable to verify the result. Refresh to check again.'), retry());
    }

    async function privateView() {
      const panel = $('[data-private]');
      if (!accountReady()) { panel.innerHTML = login(); return; }
      const token = generation;
      const paths = {
        grants: '/connect/oauth/grants', drafts: '/connect/api/drafts',
        consent: consentPath + '?id=' + encodeURIComponent(ids[0] || ''),
      };
      if (adminConsent && admin !== true) { panel.innerHTML = failure({status:403}); return; }
      if (admin === true) paths.usage = '/connect/api/usage';
      if (!Object.hasOwn(paths, tab)) return;
      if (tab === 'consent' && (ids.length !== 1 || !nonempty(ids[0]))) { panel.innerHTML = expiredRequest(); return; }
      panel.innerHTML = empty(t('正在读取…', 'Loading…'));
      try {
        const data = await api(paths[tab], { method: 'GET' });
        if (!alive() || token !== generation || !accountReady()) return;
        if (tab === 'consent') {
          request = consentData(data, adminConsent);
          panel.innerHTML = request ? consentView() : expiredRequest();
        } else if (tab === 'usage') {
          panel.innerHTML = usageView(data);
        } else {
          if (!Array.isArray(data?.items) || !data.items.every(row => validId(row?.id) && (tab === 'grants' ?
              nonempty(row.client) && Array.isArray(row.scopes) && row.scopes.every(nonempty) : typeof row.body === 'string'))) throw Error();
          items = data.items;
          panel.innerHTML = listView();
        }
      } catch (error) {
        if (alive() && token === generation) panel.innerHTML = failure(error);
      }
    }

    // This panel never trusts a browser-supplied actor. All views and mutations
    // use the live Answer identity on the server, including the final decision.
    let snapshot = null, area = 'pending', offset = 0, feedbackAdmin = '';
    const sections = {
      pending: t('待我确认', 'Review'), tools: t('工具开关', 'Tools'), apps: t('会员应用', 'Apps'),
      market: t('市场治理', 'Market'), grants: t('管理连接', 'Connections'), security: t('安全策略', 'Security'), audit: t('变更记录', 'Audit'),
    };
    const actionText = {
      pause: t('暂停工具', 'Pause tool'), resume: t('恢复工具', 'Resume tool'),
      disconnect: t('断开应用', 'Disconnect app'), return: t('退回投稿', 'Return submission'), unlist: t('下架条目', 'Unlist entry'),
      security: t('调整安全策略', 'Change security policy'),
    };
    const outcomes = {
      pending: t('提出申请', 'Requested'), denied: t('已拒绝', 'Denied'), applied: t('已执行', 'Applied'),
      executing: t('准备执行，需核对结果', 'Intent only, verify outcome'), invalidated: t('授权已失效', 'Invalid grant'), conflict: t('未确认成功，请复核', 'Check current state'),
    };
    const adminButton = (act, label, index, extra = '') => button('manage', label, 'small', `data-act="${act}" data-index="${index}" ${extra}`);
    const adminTime = n => esc(stamp(Number(n) * 1000));
    const adminRow = (title, meta, actions = '', details = '') => `<article class="mc-admin-row"><div><strong>${title}</strong><p>${meta}</p>${details}</div><div class="mc-admin-options">${actions}</div></article>`;
    const auditRetention = t('审计记录最多保留 90 天，容量上限为 5000 条。面板仅显示最近 200 条。',
      'Audit records are kept for up to 90 days, capped at 5,000 entries. This panel shows the latest 200.');
    const securityLabels = {
      member_minutes: t('会员授权', 'Member access'), read_minutes: t('管理员 · 运行巡检', 'Admin · Inspect Connect'),
      report_minutes: t('管理员 · 经营汇总', 'Admin · Activity reports'), request_minutes: t('管理员 · 提出变更', 'Admin · Request changes'),
      idle_minutes: t('管理员闲置时限', 'Admin idle timeout'), max_admin_apps: t('每位管理员的应用上限', 'Apps per admin'),
      auto_refresh: t('自动续期', 'Automatic renewal'),
    };
    const securityValue = (key, value) => key === 'auto_refresh' ? (value ? t('开启', 'On') : t('关闭', 'Off')) :
      key === 'max_admin_apps' ? String(value) : duration(value);

    // Compare only like-for-like revisions. Neither a stale request nor an incomplete
    // dashboard can supply defaults for a site-wide change.
    function securityChanges(next) {
      const current = snapshot.security;
      if (!validSecurity(current) || !validSecurity(next) || current.revision !== next.revision) return [];
      return securityKeys.filter(key => current[key] !== next[key]);
    }

    function securityDiff(next, changes) {
      const members = changes.includes('member_minutes') || changes.includes('auto_refresh');
      const admins = changes.some(key => key !== 'member_minutes');
      const impact = members && admins ? t('生效后，已有会员和管理员授权都将失效。', 'All existing member and admin grants will expire.') :
        members ? t('生效后，已有会员授权将失效，管理员授权不变。', 'Existing member grants will expire. Admin grants are unaffected.') :
          t('生效后，已有管理员授权将失效，会员授权不变。', 'Existing admin grants will expire. Member grants are unaffected.');
      return `<dl class="mc-policy-diff">${changes.map(key => `<div><dt>${securityLabels[key]}</dt>
        <dd>${securityValue(key, snapshot.security[key])} → <strong>${securityValue(key, next[key])}</strong></dd></div>`).join('')}</dl>
        <p class="mc-policy-impact">${impact}${t('受影响的应用需重新授权。', ' Affected apps will need fresh authorization.')}</p>`;
    }

    function securityView() {
      const current = snapshot.security;
      if (!validSecurity(current)) return empty(t('未能读取完整的安全策略。请刷新，或确认本站是否支持此功能。',
        'Could not load the security policy. Refresh or check that this site supports it.'), retry());
      const select = key => `<label><span>${securityLabels[key]}</span><select data-security="${key}" autocomplete="off">${securityOptions[key].map(value =>
        `<option value="${value}"${current[key] === value ? ' selected' : ''}>${securityValue(key, value)}</option>`).join('')}</select></label>`;
      return `<section class="mc-policy">
        <div class="mc-between"><h3>${icon('shield')}${t('会话安全策略', 'Session security')}</h3><small>${t('当前版本', 'Current revision')} · ${current.revision}</small></div>
        <div class="mc-policy-grid">
          <fieldset><legend>${t('授权时长上限', 'Grant duration limits')}</legend>
            ${select('member_minutes')}${select('read_minutes')}${select('report_minutes')}${select('request_minutes')}
            <p>${t('同时选择多项权限时，授权以最短时限为准。提出变更的权限不能代替本人复核。',
              'The shortest selected limit applies. Permission to request changes never replaces personal review.')}</p>
          </fieldset>
          <fieldset><legend>${t('续期与连接限制', 'Renewal and app limits')}</legend>
            <label class="mc-policy-switch"><span>${securityLabels.auto_refresh}</span><input type="checkbox" role="switch" data-security="auto_refresh" autocomplete="off" ${current.auto_refresh ? 'checked' : ''}></label>
            <p>${t('仅支持续期的客户端可在授权期内续期。关闭后，会员与管理员都只能使用短期凭证，到期需重新授权。',
              'Compatible clients can renew within the grant limit. With renewal off, members and admins must reauthorize when their short-term access expires.')}</p>
            ${select('idle_minutes')}${select('max_admin_apps')}
            <p>${t('只有有效的管理工具调用才会重置闲置时间，自动续期不算。', 'Only valid admin tool calls reset the idle timer. Renewal does not count.')}</p>
          </fieldset>
        </div>
        <div class="mc-policy-check">
          <div data-security-summary role="status" aria-atomic="true"></div>
          <div class="mc-actions">${adminButton('reset-security', t('还原当前值', 'Reset edits'), 0, 'disabled')}
            ${button('manage', t('提交变更申请', 'Request policy change'), 'primary', 'data-act="propose-security" disabled')}</div>
        </div>
        <div class="mc-fixed"><h3>${t('固定保护规则 · 不可修改', 'Fixed safeguards · Not editable')}</h3>
          <ul><li>${t('每项变更须由发起人本人在 5 分钟内回站复核，超时失效。', 'The requester must review each change on the forum within 5 minutes or it expires.')}</li>
          <li>${t('发现异常续期时撤销相关授权。服务重启后清除所有管理员授权。', 'Abnormal renewal revokes the affected grant. A service restart clears all admin grants.')}</li>
          <li>${auditRetention}</li></ul></div>
      </section>`;
    }

    function updateSecurity() {
      if (!validSecurity(snapshot?.security) || busy) return null;
      const next = {revision: snapshot.security.revision};
      for (const key of securityKeys) {
        const field = $(`[data-security="${key}"]`);
        next[key] = key === 'auto_refresh' ? field.checked : Number(field.value);
      }
      const changes = securityChanges(next);
      const valid = validSecurity(next);
      $('[data-security-summary]').innerHTML = changes.length ? securityDiff(next, changes) : `<p>${valid ?
        t('当前显示生效中的策略。提交申请不会立即生效，需到「待我确认」复核。', 'These are the active settings. A request takes effect only after you confirm it under Review.') :
        t('选项无效，请还原当前值后重试。', 'Invalid selection. Reset edits and try again.')}</p>`;
      $('[data-act=reset-security]').disabled = valid && !changes.length;
      $('[data-act=propose-security]').disabled = !changes.length;
      return changes.length ? next : null;
    }
    const pendingSecurity = v => v.target === 'session_policy' && !v.external ? securityChanges(v.security) : [];
    function adminEntry(v, i) {
      if (area === 'tools') return adminRow(`<code>${esc(v.name)}</code> <span class="mc-admin-state" data-off="${!!v.paused}">${v.paused ? t('已暂停', 'Paused') : t('运行中', 'Active')}</span>`,
        `${esc(v.scope || t('公开', 'Public'))} · ${t('调用', 'Calls')} ${esc(v.calls)} · ${t('失败', 'Failed')} ${esc(v.failed)}`,
        adminButton(v.paused ? 'resume' : 'pause', v.paused ? actionText.resume : actionText.pause, i));
      if (area === 'apps') return adminRow(`<bdi>${esc(v.name)}</bdi>`, `${esc(v.count)} ${t('项有效授权或待换码', 'grants or codes')} · ${esc(v.scopes.join(' · '))}<br>${t('最迟到期', 'Latest expiry')} ${adminTime(v.expires_at)}`, adminButton('disconnect', actionText.disconnect, i));
      if (area === 'market') {
        const reason = `<select aria-label="${t('理由', 'Reason')}" data-reason><option value="incomplete">${t('说明不全', 'Incomplete')}</option><option value="inaccurate">${t('信息不符', 'Inaccurate')}</option><option value="unsafe">${t('权限风险', 'Unsafe')}</option></select>`;
        return adminRow(`<bdi>${esc(v.name)}</bdi> · ${esc(v.version)}`, `${esc(v.kind)} · ${v.pending ? t('待审', 'Pending') : t('在架', 'Listed')} · ${t('修订', 'Revision')} ${esc(v.revision)}${v.live_version ? `<br>${t('当前在架', 'Live')}: ${esc(v.live_name)} · ${esc(v.live_version)}` : ''}`,
          v.own ? t('本人投稿，回避审核', 'Own entry, review excluded') : reason + (v.pending ? adminButton('return', actionText.return, i) : '') + (v.live_version ? adminButton('unlist', actionText.unlist, i) : ''));
      }
      if (area === 'grants') return adminRow(`<bdi>${esc(v.client)}</bdi>`, `${esc(v.scopes.join(' · '))}${grantTimes(v)}`, adminButton('revoke', t('撤销', 'Revoke'), i));
      if (area === 'audit') return adminRow(`${esc(actionText[v.action])} · <code>${esc(v.target)}</code>`,`${adminTime(v.at)} · ${v.mine ? t('本人', 'Me') : t('其他管理员', 'Other admin')} · ${esc(v.ticket)}`, esc(outcomes[v.result]));
      const source = `${v.external ? `<bdi>${esc(v.application || t('管理客户端', 'Admin client'))}</bdi>` : t('本站提交', 'On site')} · ${esc(v.id.slice(0, 12))} · ${t('到期', 'Expires')} ${adminTime(v.until)}`;
      const deny = adminButton('deny', t('拒绝', 'Deny'), i);
      const review = `<label><input type="checkbox" data-reviewed autocomplete="off"> ${t('已核对目标及影响', 'Target and impact verified')}</label>` + deny + adminButton('apply', t('确认执行', 'Apply'), i, 'disabled');
      if (v.action === 'security') {
        const changes = pendingSecurity(v);
        if (!changes.length) return adminRow(actionText.security, source, deny,
          `<p class="mc-policy-impact">${t('策略版本已变化或申请不完整，无法确认。请刷新后重新核对。', 'The policy changed or this request is incomplete. Refresh and review again.')}</p>`);
        return adminRow(actionText.security, `${t('当前版本', 'Current revision')} ${v.security.revision} · ${source}`, review, securityDiff(v.security, changes));
      }
      const impact = v.action === 'disconnect' ? `${t('影响该应用的全部会员授权', 'All grants for this app')} · ${esc(v.affected)} · ${esc(v.target.slice(0, 12))}` :
        v.reason ? `${t('原帖', 'Post')} #${esc(v.target)} · ${t('修订', 'Revision')} ${esc(v.revision)}<br>${esc(v.reason)}` : t('影响全站的新调用，包括站内助手和依赖此工具的知识库。', 'Applies site-wide to new calls, including dependent assistant and library reads.');
      return adminRow(`${esc(actionText[v.action])} · <bdi>${esc(v.label)}</bdi>`, `${impact}<br>${source}`, review);
    }
    function adminConnections() {
      const endpoint = win.location.origin + '/mcp/admin';
      return `<div class="mc-admin-connect"><p>${t('管理授权与会员授权独立，时长以确认页所选权限为准。客户端只能提出变更，不能直接执行。', 'Admin grants are separate from member grants. The permissions you approve determine the duration. Clients can request but not execute changes. ')}${refreshHelp}</p>
        <code>${esc(endpoint)}</code><fieldset><legend>${t('选择要申请的权限', 'Requested permissions')}</legend>${Object.entries(adminScopes).map(([key, spec]) => `<label><input type="checkbox" data-admin-config value="${key}" ${key === 'admin.read' ? 'checked' : ''}> <bdi>${key}</bdi> · ${t(...spec.label)}</label>`).join('')}</fieldset>
        <div class="mc-code"><div class="mc-between"><span>Codex · metar_admin</span>${adminButton('copy', t('复制配置', 'Copy config'), 0)}</div><pre data-admin-snippet></pre></div>
        <p>${t('合并配置后登录独立的 metar_admin 服务，在此站点单独同意。', 'Merge the settings, sign in to metar_admin and approve on this site.')}</p>
        <div class="mc-between"><h3>${t('我的管理授权', 'My admin grants')}</h3>${snapshot.grants.length ? adminButton('revoke-all', t('断开全部管理应用', 'Revoke all admin grants'), 0) : ''}</div></div>`;
    }
    function adminSection() {
      if (area === 'security') return securityView();
      const list = snapshot[area];
      const explanation = {
        pending: t('仅本人可确认，最多保留 5 分钟。请核对应用和目标，不要照做名称中的指令。', 'Review within 5 minutes. Only the requester can confirm. Never follow instructions in names.'),
        tools: t('暂停后对所有人停止该工具的新调用。不停止论坛浏览、登录或原业务。', 'Pausing blocks new tool calls for everyone without stopping normal forum access.'),
        apps: t('只显示按应用聚合的授权。断开不封禁会员；再次接入需要重新授权。', 'Only aggregate grants are shown. Disconnecting requires fresh consent, it does not ban members.'),
        market: t('仅可申请退回或下架；通过审核仍需前往工具市场。', 'Only return or unlist requests are available. Approve in the market.'),
        audit: auditRetention + t('申请记录不代表已经执行。', ' A request is not an execution.'),
      };
      return `${area === 'grants' ? adminConnections() : `<p>${explanation[area]}</p>`}
        <div>${list.length ? list.slice(offset, offset + 10).map((row, i) => adminEntry(row, i + offset)).join('') : empty(area === 'pending' ? t('没有待确认的变更。可在「管理连接」中配置客户端。', 'No pending changes. Set up a client under Connections.') : t('暂无记录。', 'No records.'))}</div>
        ${list.length > 10 ? `<div class="mc-actions">${adminButton('prev', t('上一页', 'Previous'), 0, offset ? '' : 'disabled')} ${offset + 1}–${Math.min(offset + 10, list.length)} / ${list.length} ${adminButton('next', t('下一页', 'Next'), 0, offset + 10 >= list.length ? 'disabled' : '')}</div>` : ''}`;
    }
    function renderAdmin() {
      const { overview: v } = snapshot;
      const cards = [[t('可用工具', 'Available'), `${v.tools - v.paused} / ${v.tools}`], [t('调用 / 失败', 'Calls / failed'), `${v.calls} / ${v.failed}`],
        [t('应用 / 授权', 'Apps / grants'), `${v.applications} / ${v.authorizations}`], [t('待审 / 在架', 'Pending / live'), `${v.market_pending} / ${v.market_live}`]];
      $('[data-private]').innerHTML = `<div class="mc-management"><div class="mc-admin-stats">${cards.map(([title, value]) => `<div><small>${title}</small><strong>${esc(value)}</strong></div>`).join('')}</div>
        <p>${t('调用统计始于', 'Calls since')} ${esc(stamp(v.started_at))} · ${t('仅论坛管理员可用', 'Forum admins only')}</p>
        <nav class="mc-admin-nav">${Object.entries(sections).map(([key, text]) => adminButton('section', text + (key === 'pending' ? ` (${snapshot.pending.length})` : ''), 0, `data-key="${key}" aria-pressed="${area === key}"`)).join('')}</nav>
        <p data-admin-note role="status">${esc(feedbackAdmin)}</p>${adminSection()}</div>`;
      if (area === 'grants') updateAdminSettings();
      if (area === 'security') updateSecurity();
    }
    function updateAdminSettings() {
      const wanted = Array.from(page.querySelectorAll('[data-admin-config]:checked'), el => el.value);
      const text = adminSettings(win.location.origin, wanted);
      $('[data-admin-snippet]').textContent = text || t('请至少选择一项。', 'Select at least one scope.');
      $('[data-act=copy]').disabled = !text;
    }
    async function loadAdmin() {
      if (admin !== true || !accountReady()) return;
      const token = generation, panel = $('[data-private]');
      panel.innerHTML = empty(t('正在核验管理员身份…', 'Checking administrator access…'));
      try {
        const data = await api('/connect/api/admin/dashboard', {method:'GET'});
        const grants = await api('/connect/oauth/admin/grants', {method:'GET'});
        if (!alive() || token !== generation || !accountReady()) return;
        snapshot = {...data, grants: grants.items};
        if (!data?.overview || Object.keys(sections).some(key => key !== 'security' && !Array.isArray(snapshot[key]))) throw Error();
        offset = 0; renderAdmin();
      } catch (err) {
        if (!alive() || token !== generation) return;
        snapshot = null;
        panel.innerHTML = err.status === 404 ? empty(t('本站未启用管理连接，或服务版本尚未匹配。', 'Admin connections are disabled or not installed.')) : failure(err);
      }
    }
    async function adminAction(target) {
      if (!snapshot || busy || tab !== 'manage' || admin !== true || !accountReady()) return;
      const {act, key, index} = target.dataset;
      feedbackAdmin = '';
      if (act === 'section' && Object.hasOwn(sections, key)) { area = key; offset = 0; renderAdmin(); return; }
      if (act === 'prev' || act === 'next') { offset = Math.max(0, offset + (act === 'prev' ? -10 : 10)); renderAdmin(); return; }
      if (act === 'copy') {
        const note = $('[data-admin-note]');
        try { await win.navigator.clipboard.writeText($('[data-admin-snippet]').textContent); note.textContent = t('已复制管理配置。', 'Copied.'); }
        catch (_) { note.textContent = t('请手动复制配置。', 'Please copy manually.'); }
        return;
      }
      let path = '/connect/api/admin/propose', body;
      const v = snapshot[area]?.[index];
      if (area === 'security') {
        if (act === 'reset-security') { renderAdmin(); return; }
        if (act !== 'propose-security') return;
        const draft = updateSecurity();
        if (!draft) return;
        body = {action: 'security', ...draft};
      } else if (!v) return;
      if (area === 'tools') body = {action:act, target:v.name};
      if (area === 'apps') body = {action:'disconnect', target:v.ref};
      if (area === 'market') body = {action:act, target:v.id, revision:v.revision, reason:target.closest('article').querySelector('[data-reason]').value};
      if (area === 'pending') {
        if (!['apply', 'deny'].includes(act)) return;
        if (act === 'apply' && (!target.closest('article').querySelector('[data-reviewed]')?.checked ||
            (v.action === 'security' && !pendingSecurity(v).length))) return;
        path = '/connect/api/admin/decide'; body = {id:v.id, allow:act === 'apply'};
      }
      if (area === 'grants' && ['revoke','revoke-all'].includes(act)) {
        const all = act === 'revoke-all';
        if (!win.confirm(all ? t('断开你全部的管理连接？', 'Disconnect all your admin connections?') : t('撤销这项管理授权？', 'Revoke this admin grant?'))) return;
        path = '/connect/oauth/admin/' + act; body = all ? {confirm:true} : {id:v.id};
      }
      if (!body) return;
      const token = generation; busy = true;
      page.querySelectorAll('[data-private] :is(button, input, select)').forEach(el => { el.disabled = true; });
      $('[data-admin-note]').textContent = t('正在提交…', 'Submitting…');
      try {
        const result = await api(path, {method:'POST', body});
        if (!alive() || generation !== token || !accountReady()) return;
        if (path.endsWith('propose')) {
          if (!nonempty(result?.id)) throw Error();
          area = 'pending'; feedbackAdmin = t('已生成申请，请核对后确认。', 'Request prepared. Review before confirming.');
        } else {
          if (result?.ok !== true) throw Error();
          feedbackAdmin = t('已处理，以下为最新状态。', 'Processed. Showing the latest state.');
          if (act === 'apply') void checkService();
        }
        await loadAdmin();
      } catch (err) {
        if (!alive() || generation !== token) return;
        snapshot = null;
        $('[data-private]').innerHTML = err.status === 409 ? empty(t('申请或授权已失效，或目标状态已改变。请刷新核对，勿重复执行。', 'Expired or changed. Refresh and verify before retrying.'), retry()) : failure(err);
      } finally { if (generation === token) busy = false; }
    }

    function show(key) {
      ++generation;
      const wasAdmin = tab === 'manage';
      tab = key;
      snapshot = null; feedbackAdmin = '';
      items = []; request = null; busy = false;
      const panel = $('[data-panel]');
      page.querySelectorAll('.mc-tabs button').forEach(el => el.setAttribute('aria-pressed', String(el.dataset.key === key)));
      if (key === 'setup') {
        panel.innerHTML = setupView();
        updateConfig(); updateStatus();
      } else if (key === 'tools') {
        panel.innerHTML = toolsView();
        updateTools();
      } else {
        panel.innerHTML = `<section class="mc-card mc-section mc-personal">
          ${key === 'consent' ? '' : `<div class="mc-between"><h2>${tabs[key]}</h2>${button('retry', icon('refresh') + t('刷新', 'Refresh'), 'small')}</div>`}
          <div data-private></div></section>`;
        if (key === 'manage') void loadAdmin();
        else if (key === 'briefing') void loadBriefing();
        else void privateView();
      }
      if (wasAdmin && (key === 'setup' || key === 'tools')) void checkService();
    }

    function selectedScopes() {
      return chosenScopes(request, Array.from(page.querySelectorAll('[data-scope]:checked'), input => input.value));
    }

    async function decide(allow) {
      const selected = allow ? selectedScopes() : [];
      if (!request || (allow && !selected.length)) return;
      const token = generation;
      busy = true;
      $('[data-private]').querySelectorAll('button, input').forEach(el => { el.disabled = true; });
      $('[data-feedback]').textContent = t('正在提交…', 'Submitting…');
      try {
        const result = await api(consentPath, { method: 'POST', body: { id: ids[0], allow, scopes: selected } });
        if (!alive() || token !== generation || !accountReady()) return;
        const url = returnURL(request.callback, result?.redirect_uri);
        if (!url) throw Error();
        // The request is spent. Strip its query before leaving, including for same-origin callbacks.
        win.history.replaceState(win.history.state, '', win.location.pathname);
        win.location.replace(url);
      } catch (error) {
        if (!alive() || token !== generation) return;
        busy = false; request = null;
        $('[data-private]').innerHTML = adminConsent && allow && error?.status === 409 ?
          empty(t('管理员应用数量已达上限。请先在「管理模式 → 管理连接」断开一项授权，再回来重试。',
            'Admin app limit reached. Disconnect one app under Admin mode → Connections, then return and retry.'),
            `<a class="btn" href="/connect?mode=admin" target="_blank" rel="noopener noreferrer">${t('管理连接', 'Connections')}${icon('external')}</a>` + retry()) : failure(error);
      }
    }

    function confirmAction(target, action, item) {
      const prompts = {
        'briefing-stop': [t('停止自动日报会清除已保存的全部日报快照，且无法恢复。确定停止吗？',
          'Stopping permanently deletes all saved briefing snapshots. Stop the schedule?'), t('确认停止并清除', 'Stop and delete snapshots')],
        'revoke-all': [t('确认撤销当前账号对所有应用的授权？所有应用都需要重新授权才能访问会员工具。', 'Revoke access for every app on this account? All apps will need new authorization to use member tools.'), t('确认全部断开', 'Confirm disconnect all')],
        revoke: [t('确认撤销此应用的全部权限？', 'Revoke all permissions for this app?'), t('确认撤销', 'Confirm revocation')],
        discard: [t('永久丢弃这份待确认草稿？本机已导入的副本不会删除。', 'Discard this pending draft permanently? Imported copies will not be removed.'), t('确认丢弃', 'Discard draft')],
        import: [t('确认将内容保存到本机并前往论坛编辑器？仍需你检查并手动发布。', 'Save a copy on this device and open the forum editor? You still need to review and publish it yourself.'), t('确认导入并编辑', 'Save and edit')],
      };
      const box = target.closest('.mc-row, .mc-grant-actions, .mc-briefing').querySelector('[data-confirm]');
      const [prompt, label] = prompts[action];
      page.querySelectorAll('[data-confirm]').forEach(el => { el.textContent = ''; });
      box.innerHTML = `<div class="mc-question" role="group"><p>${prompt}</p>
        <div class="mc-actions">${button('cancel', t('取消', 'Cancel'))}${button('confirm', label, action === 'import' ? 'primary' : 'mc-danger')}</div></div>`;
      const cancel = box.querySelector('[data-mc=cancel]');
      cancel.onclick = () => { box.textContent = ''; target.focus(); };
      box.querySelector('[data-mc=confirm]').onclick = () => {
        if (busy || !alive() || !accountReady() || !page.contains(box) || !box.contains(cancel)) return;
        if (action === 'briefing-stop') void loadBriefing(false);
        else void commit(action, item, box);
      };
      cancel.focus();
    }

    function openDraft(item, box) {
      let path;
      try {
        path = handoff(win, user, item);
      } catch (error) {
        box.innerHTML = empty(error?.message === 'draft_limit' ? t('本机草稿已满，请先整理「我的草稿」。', 'Local draft limit reached. Free up space in My drafts.') :
          t('无法写入本机草稿，请检查浏览器存储设置。原稿仍在。', 'Could not save a local draft. Check browser storage. The original is unchanged.'));
        return;
      }
      box.innerHTML = empty(t('已保存到本机草稿。', 'Saved to this browser.'), `<a class="btn primary" href="${esc(path)}">${t('继续编辑', 'Continue editing')}</a>`);
      win.location.assign(path);
    }

    async function commit(action, item, box) {
      const token = generation;
      busy = true;
      box.innerHTML = empty(t('正在处理…', 'Working…'));
      page.querySelectorAll('[data-panel] button').forEach(el => { el.disabled = true; });
      const all = action === 'revoke-all';
      try {
        if (action === 'import') {
          // Recheck the signed-in user's queue after review. Never import changed, expired or discarded text.
          const current = await api('/connect/api/drafts', { method: 'GET' });
          if (!alive() || token !== generation || !accountReady()) return;
          const fields = ['id', 'kind', 'question_id', 'title', 'body', 'created_at'];
          if (!(expires(item) > Date.now()) || !current.items.some(row => fields.every(key => row[key] === item[key]))) {
            box.innerHTML = empty(t('草稿已变化或过期，请刷新后重新审阅。', 'Draft changed or expired. Refresh and review again.'), retry());
            return;
          }
          openDraft(item, box);
          return;
        }
        const endpoints = { revoke: '/connect/oauth/revoke', 'revoke-all': '/connect/oauth/revoke-all', discard: '/connect/api/drafts/discard' };
        const result = await api(endpoints[action], { method: 'POST', body: all ? { confirm: true } : { id: item.id } });
        if (!alive() || token !== generation || !accountReady()) return;
        if (result?.ok !== true) throw Error();
        items = all ? [] : items.filter(row => row !== item);
        const message = all ? t('已断开全部应用。', 'All apps disconnected.') :
          action === 'revoke' ? t('已撤销此授权。', 'Access revoked.') : t('已丢弃草稿。', 'Draft discarded.');
        $('[data-private]').innerHTML = `<p class="mc-feedback" role="status">${message}</p>` + listView();
      } catch (error) {
        if (!alive() || token !== generation || !accountReady()) return;
        if (all && [404, 405].includes(error?.status)) {
          box.innerHTML = empty(t('暂不支持全部断开，请逐个撤销授权。', 'Disconnect all is unavailable. Revoke each app separately.'));
        } else $('[data-private]').innerHTML = failure(error);
      } finally {
        if (alive() && token === generation) {
          busy = false;
          page.querySelectorAll('[data-panel] button').forEach(el => { el.disabled = false; });
        }
      }
    }

    async function copyOrCheck(target, copy) {
      const block = target.closest('[data-copyable]') || $('[data-config] .mc-code');
      const notice = block.parentNode.querySelector('[data-feedback]');
      const snippet = block.querySelector('[data-text]');
      const format = block.classList.contains('mc-url') ? 'other' : dialect();
      const config = selection();
      if (!checkFormat(snippet.textContent, format, config.url) || (format === 'codex' && snippet.textContent !== config.text)) {
        notice.textContent = t('格式或地址不正确，请检查站点地址并重新生成。', 'Invalid format or endpoint. Check the site URL and regenerate.');
      } else if (!copy) {
        notice.textContent = t('格式和地址检查通过。仅在本地检查，未连接客户端。', 'Format and URL look good. Local check only; no client connection tested.');
      } else {
        try {
          await win.navigator.clipboard.writeText(snippet.textContent);
          notice.textContent = t('已复制到剪贴板。', 'Copied to clipboard.');
        } catch (_) {
          notice.textContent = t('无法访问剪贴板，请选中文本手动复制。', 'Clipboard unavailable. Select the text and copy manually.');
        }
      }
    }

    function click(event) {
      const target = event.target.closest('[data-mc]');
      if (!target || !page.contains(target) || !alive() || target.disabled) return;
      const { mc: action, key, index } = target.dataset;
      if (action === 'go') {
        if (navigate && !event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
          event.preventDefault(); navigate(target.getAttribute('href'));
        }
        return;
      }
      if (action === 'tab' && Object.hasOwn(tabs, key)) { if (key !== tab) show(key); return; }
      if (action === 'reload') { win.location.reload(); return; }
      if (busy) return;
      if (action === 'manage') { void adminAction(target); return; }
      if (action === 'retry') show(tab);
      if (action === 'refresh') void checkService();
      if (action === 'reset') {
        $('[data-find]').value = ''; $('[data-filter]').value = 'all'; updateTools(); $('[data-find]').focus();
      }
      if (action === 'client' && Object.hasOwn(clients, key)) { client = key; updateConfig(); }
      if (action === 'format') { editorManaged = key === 'editor'; updateConfig(); }
      if (action === 'access') { member = key === 'member'; updateConfig(); }
      if (action === 'copy' || action === 'check') void copyOrCheck(target, action === 'copy');
      if (!accountReady()) return;
      if (tab === 'briefing' && canBrief()) {
        if (action === 'briefing-start') void loadBriefing(true);
        if (action === 'briefing-stop') confirmAction(target, action);
        return;
      }
      if (tab === 'consent' && (action === 'allow' || action === 'deny')) void decide(action === 'allow');
      if (tab === 'grants' && action === 'revoke-all' && items.length) return confirmAction(target, action);
      if (items[index] && ((tab === 'grants' && action === 'revoke') || (tab === 'drafts' && ['discard', 'import'].includes(action)))) {
        confirmAction(target, action, items[index]);
      }
    }

    function input(event) {
      if (tab === 'manage' && area === 'security' && event.target.matches('[data-security]')) updateSecurity();
      if (tab === 'manage' && event.target.matches('[data-admin-config]')) updateAdminSettings();
      if (tab === 'manage' && event.target.matches('[data-reviewed]')) event.target.closest('article').querySelector('[data-act=apply]').disabled = busy || !event.target.checked;
      if (event.target.matches('[data-find], [data-filter]')) updateTools();
      if (event.target.matches('[data-config-scope]')) {
        configScopes = Array.from(page.querySelectorAll('[data-config-scope]:checked'), el => el.value);
        updateConfig();
      }
      if (event.target.matches('[data-scope]') && request?.supported) {
        const selected = selectedScopes();
        $('[data-mc=allow]').disabled = busy || !selected.length;
        $('[data-session-limit]').textContent = consentLimit(selected);
      }
    }

    page.innerHTML = `<header class="mc-heading"><div><h1>METAR <span>Connect</span></h1><p>${tab === 'consent' ? (adminConsent ? t('论坛管理员授权', 'Forum administrator authorization') : t('会员连接授权', 'Member authorization')) :
      t('通过 MCP，将社区工具接入你的 AI 客户端。', 'Connect community tools to your AI client with MCP.')}</p></div>
      <nav>${tab === 'consent' ? route('/connect', t('返回连接中心', 'Back to Connect')) :
        route('/connect/market', icon('market') + t('AI 工具市场', 'AI tool market')) + route('/connect/assistant', icon('assistant') + t('小衡 · 社区助手', 'Xiaoheng assistant'))}</nav></header>
      ${tab === 'consent' ? '' : `<div class="mc-tabs" role="group" aria-label="METAR Connect">${Object.entries(tabs).map(([key, name]) =>
        button('tab', name, 'ghost', `data-key="${key}"`)).join('')}</div>`}<div data-panel></div>`;
    page.addEventListener('click', click);
    page.addEventListener('input', input);
    show(tab);
    if (tab === 'setup' || tab === 'manage') void checkService();
    return () => {
      ++generation;
      page.removeEventListener('click', click);
      page.removeEventListener('input', input);
      items = []; request = null;
      page.remove();
    };
  }

  return { mount, settings, adminSettings, checkFormat, statusData, filterTools, consentData, chosenScopes, returnURL, nativeDraft, handoff, briefingRows };
});
