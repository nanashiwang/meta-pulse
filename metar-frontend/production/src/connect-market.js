/* Connect directory. All publication, discussion and account links stay on Answer. */
(function (win) {
  'use strict';
  const base = '/connect/market';
  const endpoint = '/connect/api/market/';
  const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[c]);
  const params = data => new URLSearchParams(Object.entries(data).filter(([, v]) => v != null && v !== '')).toString();
  const url = data => base + (params(data) ? '?' + params(data) : '');
  const kinds = { mcp: 'MCP', skill: 'Skill', agent: 'Agent', workflow: 'Workflow' };
  const permissions = {
    none: ['无额外权限', 'No extra permissions'], read_files: ['读取文件', 'Read files'],
    write_files: ['修改文件', 'Modify files'], network: ['网络访问', 'Network access'],
    execute: ['执行命令', 'Run commands'], account: ['账号授权', 'Account access'], billing: ['可能收费', 'May incur costs'],
  };
  const icons = {
    mcp: 'M9 2v5m6-5v5M5 7h14v3a7 7 0 0 1-14 0V7zm7 10v5',
    skill: 'M10 3Q9 11 2 12q7 1 8 9 1-8 8-9-7-1-8-9zm9-1v6m-3-3h6',
    agent: 'M5 7h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2zm7 0V3m-2 0h4M8 12v3m8-3v3',
    workflow: 'M3 4h6v6H3zM15 14h6v6h-6zM9 7h6a3 3 0 0 1 3 3v4M3 17h6m-3-3 3 3-3 3',
    search: 'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0zm-2 5 6 6',
    favorite: 'M5 4q0-1 1-1h12q1 0 1 1v17l-7-5-7 5z',
    follow: 'M12 3a6 6 0 0 0-6 6v4l-2 4h16l-2-4V9a6 6 0 0 0-6-6zm-2 17q2 3 4 0',
    shield: 'M12 2 3 6v5q1 7 9 11 8-4 9-11V6zM8 12l3 3 5-6',
    add: 'M12 5v14M5 12h14', arrow: 'M5 12h14m-6-6 6 6-6 6',
  };
  const icon = key => `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${icons[key]}"/></svg>`;
  const idOK = id => typeof id === 'string' && /^[1-9]\d{0,19}$/.test(id);
  const unsafe = /:\/\/|-----BEGIN [A-Z ]*PRIVATE KEY|\bbearer\s+\S+|\b(?:sk|rk|gh[pousr]|github_pat|xox[baprs])[-_][a-z0-9_-]{6,}|\bmcp_[a-z0-9_-]{16,}|\beyJ[\w-]+\.[\w-]+\.[\w-]+|(?:authorization|cookie|passw(?:or)?d|pwd|api[ _-]?key|secret|token|credential|密钥|密码|口令|令牌)[\s"'`]*[:=：]\s*\S|[a-z_][a-z_0-9-]*\s*=\s*\S|[a-z0-9_+/=-]{36,}/i;

  function postID(input, origin) {
    if (/^[a-zA-Z0-9]{1,20}$/.test(input) && input !== 'ask') return input;
    try {
      const u = new URL(input, origin);
      const m = u.pathname.match(/^\/questions?\/([a-zA-Z0-9]{1,20})(?:\/|$)/);
      if (u.origin === origin && !u.username && !u.password && !u.search && !u.hash && m && m[1] !== 'ask') return m[1];
    } catch (_) { /* Invalid input never becomes an outbound link. */ }
    return '';
  }

  function mount(root, { api, user, navigate, admin }) {
    const doc = root.ownerDocument;
    const english = /^en/i.test(win.MetarI18n?.getLanguage?.() || doc.documentElement.lang || '');
    const t = (zh, en) => english ? en : zh;
    const states = { pending: t('待审阅', 'In review'), published: t('已上线', 'Published'), returned: t('需修改', 'Changes requested'), offline: t('已下架', 'Offline') };
    const tabs = { browse: t('发现', 'Explore'), favorite: t('我的收藏', 'Saved'), follow: t('关注更新', 'Following'), mine: t('开发者中心', 'Developer center') };
    const active = () => user?.id && (!user.status || user.status === 'normal') && (user.mail_status == null || Number(user.mail_status) === 1);
    const subject = active() ? String(user.id) : '';
    const canReview = !!subject && (admin === true || (admin == null && user?.role_id === 2));
    if (canReview) tabs.admin = t('市场审阅', 'Review queue');
    const query = new URLSearchParams(win.location.search);
    const view = [...Object.keys(tabs), 'submit', 'admin'].includes(query.get('view')) ? query.get('view') : 'browse';
    const managed = view === 'mine' || view === 'admin';
    const id = query.get('id') || '';
    const kind = Object.hasOwn(kinds, query.get('kind')) ? query.get('kind') : '';
    const q = (query.get('q') || '').trim().slice(0, 80);
    const status = ['all', 'live', ...Object.keys(states)].includes(query.get('status')) ? query.get('status') : view === 'admin' ? 'pending' : '';
    const filters = { view: view === 'browse' ? '' : view, kind, q, status: managed ? status || 'all' : '' };
    const page = doc.createElement('section');
    page.className = 'cmk';
    root.replaceChildren(page);
    const $ = selector => page.querySelector(selector);
    const current = () => page.parentNode === root && (active() ? String(user.id) : '') === subject;
    const go = href => { if (current()) navigate ? navigate(href) : win.location.assign(href); };
    const get = (name, data) => api(endpoint + name + (params(data) ? '?' + params(data) : ''), { method: 'GET' });
    const link = (href, label, cls = '') => `<a class="${cls}" href="${esc(href)}" data-cmk-go>${label}</a>`;
    const external = (href, label) => `<a class="cmk-btn" href="${esc(href)}" target="_blank" rel="noopener noreferrer">${label} ↗</a>`;
    const button = (key, label, extra = '') => `<button class="cmk-btn" type="button" data-cmk="${key}" ${extra}>${label}</button>`;
    const post = key => external('/questions/' + key, t('原帖与讨论', 'Post & discussion'));
    const when = ms => new Date(ms).toLocaleDateString(english ? 'en-US' : 'zh-CN', { month: 'short', day: 'numeric', year: 'numeric' });
    const label = p => Object.hasOwn(permissions, p) ? t(...permissions[p]) : t('未声明', 'Unspecified');
    const login = () => `<div class="cmk-panel cmk-stack"><p>${t('请登录已激活的社区账号后继续，无需绑定 API 账号。', 'Continue with an active community account. No API account required.')}</p><div class="cmk-row">${external('/users/login' + (user?.status === 'inactive' ? '?status=inactive' : ''), t('社区登录', 'Sign in'))}${button('reload', t('刷新页面', 'Reload'))}</div></div>`;
    const warning = t('只写配置步骤和变量名。不要粘贴密钥、凭据、变量赋值或网址。', 'Describe steps and variable names only. Never paste secrets, credentials, assignments or URLs.');
    const safety = t('审核只核对收录资料，不保证程序安全。安装前请核对原帖与源码，按最小权限配置，在隔离环境中验证。本站不执行这些工具。', 'Review covers listing details, not code safety. Check the original post and source, limit permissions and test in isolation. This site does not run these tools.');
    const feedback = '<div role="status" class="cmk-feedback" data-feedback></div>';
    const permissionRequired = new Error('permission_required');
    const errors = {
      400: t('请核对字段、标签和版本号。更新须使用未发布的新版本。', 'Check the fields and tags. Updates need a new version number.'),
      401: t('登录已失效，请重新登录。', 'Your session expired. Sign in again.'),
      403: t('当前账号无此权限。', 'This action is not permitted.'),
      404: t('找不到条目，或原帖已不可见。', 'Listing unavailable or original post no longer visible.'),
      409: t('状态已变化或原帖已收录，请刷新开发者中心或审阅列表。', 'Changed or already submitted. Refresh your developer center or review queue.'),
      422: warning,
      424: t('未核实本人公开原帖。请确认帖子可见、作者未变，并从对应页选择原帖。', 'Could not verify the public post. Check ownership and visibility, then choose the post from its page.'),
      507: t('已达容量上限，请联系管理员。', 'Capacity reached. Contact an administrator.'),
    };
    const failure = err => err === permissionRequired
      ? t('请选择所需权限，或明确选择无额外权限。', 'Select permissions, or explicitly choose no extra permissions.')
      : errors[err?.status] || t('暂时无法确认结果，请刷新核对后再试。', 'Could not confirm the result. Refresh to check before retrying.');
    const busyText = t('正在读取…', 'Loading…');
    let records = [], next = '', editing, detail, busy = false, sourcePage = 1, generation = 0;

    page.innerHTML = `<header class="cmk-head cmk-between"><div>
      ${link('/connect', 'METAR <span>/</span> Connect', 'cmk-crumb')}
      <h1>${t('工具市场', 'Tool market')}</h1></div>
      ${link(url({ view: 'submit' }), icon('add') + t('投稿', 'Submit a tool'), 'cmk-btn cmk-primary')}</header>
      <nav class="cmk-tabs" aria-label="${t('市场导航', 'Market navigation')}">${Object.entries(tabs).map(([key, title]) =>
        `<a data-cmk-go href="${url({ view: key === 'browse' ? '' : key })}" ${key === (view === 'submit' ? 'mine' : view) ? 'aria-current="page"' : ''}>${title}</a>`).join('')}</nav>
      <div class="cmk-body cmk-stack" data-body></div>`;
    const body = $('[data-body]');
    function badge(e) {
      return `<span class="cmk-kind cmk-${e.kind}">${icon(e.kind)}${kinds[e.kind]}</span><span class="cmk-version">${esc(e.version)}</span>`;
    }
    function tags(e) {
      return `<div class="cmk-tags">${e.tags.map(tag => `<span>${esc(tag)}</span>`).join('')}</div>`;
    }
    function stats(s) {
      return `<div class="cmk-stats"><span>${s.ratings ? `★ ${(s.stars / s.ratings).toFixed(1)} (${s.ratings})` : t('暂未评分', 'Not rated')}</span>
        <span aria-label="${t('收藏', 'Saved')} ${s.favorites}">${icon('favorite')}${s.favorites}</span><span aria-label="${t('关注', 'Followers')} ${s.followers}">${icon('follow')}${s.followers}</span></div>`;
    }
    function intro(row) {
      const e = row.entry;
      return `<div class="cmk-row">${badge(e)}</div><h2>${esc(e.name)}</h2>
        <small>@${esc(row.username)} · ${when(row.published_at || row.updated_at)}</small>
        <p>${esc(e.summary)}</p>${tags(e)}`;
    }
    function guide(e) {
      return `<div class="cmk-stack"><h3>${t('权限与数据去向', 'Permissions & data use')}</h3>
        <div class="cmk-tags">${e.permissions.map(p => `<span class="${['write_files', 'execute', 'billing', 'account'].includes(p) ? 'cmk-risk' : ''}">${label(p)}</span>`).join('')}</div>
        <p class="cmk-lines">${esc(e.safety)}</p>
        <h3>${t('配置说明', 'Configuration')}</h3><p class="cmk-lines cmk-config">${esc(e.config)}</p></div>`;
    }
    function caution() {
      return `<aside class="cmk-note"><strong>${icon('shield')}${t('使用前检查', 'Before you use it')}</strong><p>${safety}</p></aside>`;
    }
    function readerControls(row) {
      if (!subject) return login();
      if (!row.mine) return `<p>${errors[401]}</p>`;
      const reaction = (action, value, text, pressed) => button('react', text, `data-action="${action}" data-value="${value}" aria-pressed="${!!pressed}"`);
      const m = row.mine;
      return `<div class="cmk-row">
        ${reaction('favorite', +!m.favorite, icon('favorite') + (m.favorite ? t('已收藏', 'Saved') : t('收藏', 'Save')), m.favorite)}
        ${reaction('follow', +!m.follow, icon('follow') + (m.follow ? t('已关注', 'Following') : t('关注更新', 'Follow')), m.follow)}</div>
        <small>${t('关注的条目按最新发布排序，不会发送通知。', 'Followed tools appear newest first, without notifications.')}</small>
        ${row.owner ? link(url({ view: 'mine' }), t('管理我的投稿', 'Manage my submissions') + ' →') : `<h3>${t('我的评价', 'My rating')}</h3>
        <div class="cmk-stars" role="group" aria-label="${t('评分', 'Rating')}">${[1, 2, 3, 4, 5].map(n => button('react', '★', `data-action="rating" data-value="${n}" aria-pressed="${n === m.rating}" aria-label="${n} ${t('星', 'stars')}" ${n <= m.rating ? 'data-gold' : ''}`)).join('')}</div>
        ${m.rating ? button('react', t('撤回评价', 'Remove rating'), 'data-action="rating" data-value="0"') : ''}`}`;
    }
    function showDetail(row) {
      return `${link(url(filters), '← ' + t('返回列表', 'Back to list'), 'cmk-back')}
        <div class="cmk-split"><article class="cmk-panel cmk-stack cmk-feature">${intro(row)}${guide(row.entry)}
        <h3>${t('版本记录', 'Version history')}</h3><ol class="cmk-timeline">${row.history.map(v =>
          `<li><strong>${esc(v.version)}</strong> <small>${when(v.published_at)}</small><p class="cmk-lines">${esc(v.changes)}</p></li>`).join('')}</ol></article>
        <aside class="cmk-stack">${caution()}<div class="cmk-panel cmk-stack">${post(row.id)}<div class="cmk-stack" data-reader>${stats(row.stats)}${readerControls(row)}</div>${feedback}</div></aside></div>`;
    }
    function choice(action, title, reason = false) {
      const approve = action === 'approve';
      return `<details class="cmk-choice"><summary>${title}</summary><form data-form="decide" data-action="${action}" class="cmk-stack">
        ${approve ? `<label class="cmk-check"><input type="checkbox" required> ${t('已检查原帖、版权、版本、数据去向及所需权限。', 'I checked the post, licensing, version, data use and permissions.')}</label>` : ''}
        ${reason ? `<label>${t('给作者的原因（必填）', 'Reason for author (required)')}<textarea name="note" maxlength="300" rows="3" required></textarea></label>` : ''}
        ${action === 'unlist' ? `<small>${t('同时撤回待审版本和公开版本记录。重新上架需要送审。', 'Also withdraws pending changes and public history. Relisting requires review.')}</small>` : ''}
        <button class="cmk-btn ${approve ? 'cmk-primary' : ''}">${t('确认', 'Confirm')} · ${title}</button></form></details>`;
    }
    function management(row) {
      const e = row.entry, pending = row.status === 'pending', review = view === 'admin';
      return `<article data-record="${row.id}" class="cmk-panel cmk-stack">
        <div class="cmk-between"><strong class="cmk-state cmk-${row.status}">${states[row.status]}</strong>
        ${row.live ? link(url({ id: row.id }), t('查看线上版', 'View live') + ' · ' + esc(row.live.version)) : ''}</div>
        ${intro(row)}${row.note ? `<p class="cmk-note cmk-lines">${t('审阅意见', 'Review note')} · ${esc(row.note)}</p>` : ''}
        <details ${review && pending ? 'open' : ''}><summary>${t('投稿详情', 'Submission details')}</summary>
          <p class="cmk-lines">${esc(e.changes)}</p>${guide(e)}</details>
        <div class="cmk-between">${post(row.id)}${stats(row.stats)}</div>
        ${!review && !pending ? link(url({ view: 'submit', id: row.id }), row.live ? t('提交新版', 'Submit update') : t('修改后送审', 'Edit and resubmit'), 'cmk-btn') : ''}
        ${!review && pending ? choice('withdraw', t('撤回待审版本', 'Withdraw submission')) : ''}
        ${review && pending && !row.owner ? choice('approve', t('批准上线', 'Approve')) + choice('return', t('退回修改', 'Request changes'), true) : ''}
        ${review && row.owner ? `<small>${t('本人投稿由其他管理员审阅。', 'Another administrator must review your submission.')}</small>` : ''}
        ${row.live && (!review || !row.owner) ? choice('unlist', t('下架', 'Unlist'), review) : ''}${feedback}</article>`;
    }
    function publicCard(row) {
      return `<a class="cmk-panel cmk-stack cmk-card" data-cmk-go href="${esc(url({ ...filters, id: row.id }))}">
        ${intro(row)}${view === 'follow' ? `<p class="cmk-lines cmk-update">${esc(row.entry.changes)}</p>` : ''}
        <div class="cmk-between">${stats(row.stats)}${icon('arrow')}</div></a>`;
    }
    function searchBar() {
      const choices = { all: t('全部状态', 'All states'), ...states, live: t('含线上版', 'Has a live version') };
      return `<div class="cmk-filters cmk-stack">
        <form class="cmk-search" data-form="search" role="search"><label>${icon('search')}
          <input type="search" name="q" value="${esc(q)}" maxlength="80" aria-label="${t('搜索市场', 'Search the market')}" placeholder="${t('名称、标签或作者', 'Name, tag, author')}"></label>
          ${managed ? `<select name="status" aria-label="${t('审核状态', 'Review status')}">${Object.entries(choices).map(([key, title]) => `<option value="${key}" ${key === status ? 'selected' : ''}>${title}</option>`).join('')}</select>` : ''}
          <button class="cmk-btn cmk-primary">${t('搜索', 'Search')}</button></form>
        <div class="cmk-row cmk-kinds">${Object.entries({ '': t('全部', 'All'), ...kinds }).map(([key, title]) =>
          `<a data-cmk-go href="${esc(url({ ...filters, kind: key }))}" ${key === kind ? 'aria-current="true"' : ''}>${key ? icon(key) : ''}${title}</a>`).join('')}</div>
        ${feedback}</div>`;
    }
    function editor(row) {
      const e = row?.entry || {};
      const field = (name, title, max, rows = 0, value = e[name], required = true) => {
        const attrs = `name="${name}" maxlength="${max}" ${required ? 'required' : ''}`;
        return `<label>${title}${rows ? `<textarea ${attrs} rows="${rows}">${esc(value)}</textarea>` : `<input ${attrs} value="${esc(value)}">`}</label>`;
      };
      const published = row?.live && row.live.version === e.version;
      return `<form class="cmk-stack cmk-editor" data-form="submit" autocomplete="off">
        <div class="cmk-between"><h2>${row ? t('修改投稿', 'Edit submission') : t('提交工具', 'Submit a tool')}</h2>${external('/questions/ask', t('撰写原帖', 'Create a post'))}</div>
        ${row?.note ? `<p class="cmk-note cmk-lines">${esc(row.note)}</p>` : ''}
        <div class="cmk-panel cmk-stack"><h3>01 · ${t('关联本人公开原帖', 'Link your public post')}</h3>
          ${row ? `<div class="cmk-row">${post(row.id)}<code>${row.id}</code></div>` : `<p>${t('先在论坛介绍工具、安装来源和许可。一篇原帖仅可收录一次。', 'Describe the tool, installation source and license on the forum first. One listing per post.')}</p>`}
          <div class="cmk-stack" data-sources></div>
          ${row ? '' : field('id', t('或填写本站原帖地址 / ID', 'Or enter the post URL or ID on this site'), 512)}
        </div>
        <div class="cmk-panel cmk-stack"><h3>02 · ${t('目录资料', 'Listing')}</h3>
          <div class="cmk-pair"><label>${t('类别（发布后不可更改）', 'Category (cannot change later)')}
            <select name="kind" ${row ? 'disabled' : ''}>${Object.entries(kinds).map(([key, title]) => `<option value="${key}" ${key === e.kind ? 'selected' : ''}>${title}</option>`).join('')}</select></label>
            ${field('name', t('名称', 'Name'), 64)}</div>
          ${field('summary', t('一句话简介', 'Short description'), 240)}
          ${field('tags', t('标签（选填，逗号分隔，最多 6 个）', 'Tags (optional, up to 6, comma separated)'), 154, 0, e.tags?.join(', '), false)}
          <div class="cmk-pair">${field('version', t('版本号，例如 1.2.0', 'Version, e.g. 1.2.0'), 32, 0, published ? '' : e.version)}
          ${row?.live ? `<small>${t('当前线上版', 'Live version')}: ${esc(row.live.version)} · ${t('新版通过审核前，线上内容不变。', 'The current version stays live during review.')}</small>` : ''}</div>
          ${field('changes', t('版本说明', 'Release notes'), 400, 3, published ? '' : e.changes)}
        </div>
        <div class="cmk-panel cmk-stack"><h3>03 · ${t('配置与安全', 'Configuration & safety')}</h3>
          <p class="cmk-note">${warning}</p>${field('config', t('配置步骤与环境要求', 'Setup steps and requirements'), 1600, 5)}
          <fieldset><legend>${t('所需权限（必选，可多选）', 'Required permissions (choose at least one)')}</legend><div class="cmk-row">
          ${Object.keys(permissions).map(p => `<label class="cmk-check"><input type="checkbox" name="permissions" value="${p}" ${e.permissions?.includes(p) ? 'checked' : ''}>${label(p)}</label>`).join('')}</div></fieldset>
          ${field('safety', t('说明权限用途、数据去向、费用与风险', 'Explain permissions, data use, costs and risks'), 500, 3)}
          <label class="cmk-check"><input type="checkbox" required>${t('确认内容可公开、无凭据，已说明来源和许可。', 'I can share these details publicly, have provided attribution and included no credentials.')}</label>
          ${feedback}<div class="cmk-row"><button class="cmk-btn cmk-primary">${t('提交审阅', 'Submit for review')}</button>${link(url({ view: 'mine' }), t('取消', 'Cancel'), 'cmk-btn')}</div>
        </div></form>`;
    }
    async function loadPosts(n) {
      const host = $('[data-sources]');
      const seq = ++generation;
      host.textContent = busyText;
      try {
        const data = await get('posts', { username: user.username, page: n });
        if (!current() || seq !== generation) return;
        if (!Array.isArray(data.items) || data.items.some(p => !idOK(p.id))) throw Error();
        sourcePage = n;
        const input = $('[name=id]');
        if (input && !data.items.some(p => p.id === input.value) && input.dataset.picked) input.value = '';
        host.innerHTML = `${editing ? `<small>${data.items.some(p => p.id === id) ? t('已在本页找到原帖。', 'Original post found.') : t('若原帖已移到其他页，请切换到对应页。', 'Find the original on its current page if it has moved.')}</small>` : ''}
          <label>${t('本人公开帖', 'Your public posts')} · ${n}<select data-post ${editing ? 'disabled' : ''}>
          <option value="">${data.items.length ? t('选择原帖', 'Select post') : t('暂无可选原帖', 'No posts on this page')}</option>
          ${data.items.map(p => `<option value="${p.id}" ${p.id === (id || input?.value) ? 'selected' : ''}>${esc(p.title)}</option>`).join('')}</select></label>
          <div class="cmk-row">${n > 1 ? button('posts', t('上一页', 'Previous'), `data-page="${n - 1}"`) : ''}
          ${data.more ? button('posts', t('下一页', 'Next'), `data-page="${n + 1}"`) : ''}</div>`;
      } catch (err) {
        if (current() && seq === generation) host.innerHTML = `<p>${failure(err)}</p>${button('posts', t('重新加载原帖', 'Retry posts'), `data-page="${n}"`)}`;
      }
    }
    function validRow(row, full = true) {
      const e = row?.entry, s = row?.stats;
      return idOK(row?.id) && e && typeof e.kind === 'string' && Object.hasOwn(kinds, e.kind) && Array.isArray(e.tags) &&
        (!full || (Array.isArray(e.permissions) && typeof e.config === 'string' && typeof e.safety === 'string')) && s &&
        [s.stars, s.ratings, s.followers, s.favorites].every(n => Number.isSafeInteger(n) && n >= 0);
    }
    async function more() {
      const data = await get(managed ? view : 'items', {
        kind, q, after: next, status: managed && status !== 'all' ? status : '', scope: ['favorite', 'follow'].includes(view) ? view : '',
      });
      if (!current()) return;
      if (!Array.isArray(data.items) || !data.items.every(row => validRow(row, managed) &&
          (!managed || (Object.hasOwn(states, row.status) && Number.isSafeInteger(row.revision)))) || (data.next && !idOK(data.next))) throw Error();
      const fresh = data.items.filter(row => !records.some(r => r.id === row.id));
      records.push(...fresh);
      next = data.next || '';
      const grid = $('[data-grid]');
      if (!records.length) {
        const empty = {
          favorite: t('还没有可见的收藏。到工具详情中点击收藏。', 'No visible saved tools. Save one from its detail page.'),
          follow: t('关注感兴趣的工具，在这里查看版本更新。', 'Follow a tool to see its new releases here.'),
          mine: t('暂无投稿。先发一篇介绍帖，再提交工具。', 'No submissions. Create a post, then submit your tool.'),
          admin: t('当前没有符合条件的投稿。', 'No submissions in this view.'),
        };
        grid.innerHTML = `<div class="cmk-empty cmk-panel">${icon('search')}<p>${!q && !kind && empty[view] || t('没有匹配的工具。试试其他关键词或类别。', 'No matching tools. Try another keyword or category.')}</p>
          ${link(url(q || kind ? { view } : view === 'browse' || view === 'mine' ? { view: 'submit' } : {}), q || kind ? t('重置筛选', 'Reset filters') : view === 'browse' || view === 'mine' ? t('提交工具', 'Submit a tool') : t('浏览市场', 'Explore tools'))}</div>`;
      } else grid.insertAdjacentHTML('beforeend', fresh.map(managed ? management : publicCard).join(''));
      $('[data-more]').innerHTML = next ? button('more', t('加载更多', 'Load more')) : '';
    }
    async function load() {
      generation++;
      records = []; next = '';
      body.innerHTML = `<p role="status">${busyText}</p>`;
      if (view !== 'browse' && !subject) { body.innerHTML = login(); return; }
      try {
        if (view === 'admin' && !canReview) throw { status: 403 };
        if (id && !idOK(id)) throw { status: 400 };
        if (q && unsafe.test(q)) throw { status: 422 };
        if (view === 'submit') {
          if (!user.username) throw { status: 401 };
          if (id) {
            const data = await get('mine', { id });
            if (!current()) return;
            editing = data.items?.[0];
            if (!validRow(editing) || editing.id !== id || !editing.owner || !Number.isSafeInteger(editing.revision) || !['published', 'returned', 'offline'].includes(editing.status)) throw { status: 409 };
          }
          sourcePage = editing?.source_page || 1;
          body.innerHTML = editor(editing);
          await loadPosts(sourcePage);
        } else if (id) {
          detail = await get('detail', { id });
          if (!current()) return;
          if (!validRow(detail) || detail.id !== id || !Array.isArray(detail.history)) throw Error();
          body.innerHTML = showDetail(detail);
        } else {
          body.innerHTML = `${managed ? `<p>${view === 'admin' ? t('原帖公开且作者匹配才能批准。新版待审或退回时，已批准的版本仍然在线。', 'Approval requires a matching public post. Published versions stay live during revisions.') : t('在这里管理投稿和更新。下架不会删除论坛原帖。', 'Manage submissions and releases here. Unlisting does not delete the original post.')}</p>` : ''}
            ${searchBar()}<div data-grid class="cmk-grid ${managed ? 'cmk-manage' : ''}"></div><div data-more class="cmk-row" role="status">${busyText}</div>`;
          await more();
        }
      } catch (err) {
        if (current()) body.innerHTML = `<div class="cmk-panel cmk-stack"><p role="alert">${failure(err)}</p><div class="cmk-row">${button('retry', t('重试', 'Retry'))}${link(base, t('返回市场', 'Back to market'))}</div></div>`;
      }
    }
    function collect(form) {
      const data = new win.FormData(form);
      const read = name => String(data.get(name) || '').trim();
      const key = editing?.id || postID(read('id'), win.location.origin);
      if (!key) throw { status: 424 };
      const entry = { kind: editing?.entry.kind || read('kind'), name: read('name'), summary: read('summary'),
        tags: read('tags').split(/[,，]/).map(v => v.trim()).filter(Boolean), version: read('version'), changes: read('changes'),
        config: read('config'), permissions: data.getAll('permissions'), safety: read('safety') };
      if ([entry.name, entry.summary, ...entry.tags, entry.version, entry.changes, entry.config, entry.safety].some(v => unsafe.test(v))) throw { status: 422 };
      if (!entry.permissions.length) throw permissionRequired;
      if (entry.tags.length > 6 || new Set(entry.tags.map(v => v.toLowerCase())).size !== entry.tags.length ||
          entry.tags.some(v => v.length > 24) || !/^[A-Za-z0-9][A-Za-z0-9._+-]{0,31}$/.test(entry.version) || editing?.live?.version === entry.version) throw { status: 400 };
      return { id: key, revision: editing?.revision || 0, username: user.username, source_page: sourcePage, entry };
    }
    async function write(target, action) {
      if (!current() || busy || !subject) return;
      const host = target.closest('[data-record]') || body;
      const notice = host.querySelector('[data-feedback]');
      const controls = [...host.querySelectorAll('button:not(:disabled)')];
      const send = (name, data) => api(endpoint + name, { method: 'POST', body: data });
      busy = true;
      controls.forEach(b => { b.disabled = true; });
      notice.dataset.state = 'busy';
      notice.textContent = t('正在保存…', 'Saving…');
      try {
        if (action === 'submit') {
          const result = await send('submit', collect(target));
          if (!idOK(result?.id) || result.revision !== (editing?.revision || 0) + 1) throw Error();
          go(url({ view: 'mine' }));
        } else if (action === 'decide') {
          const row = records.find(r => r.id === host.dataset.record);
          const note = target.elements.note?.value.trim() || '';
          if (unsafe.test(note)) throw { status: 422 };
          const result = await send('decide', { id: row.id, revision: row.revision, action: target.dataset.action, note });
          if (result?.id !== row.id || result.revision !== row.revision + 1) throw Error();
          if (current()) await load();
        } else {
          const result = await send('react', { id, action: target.dataset.action, value: Number(target.dataset.value) });
          if (!current()) return;
          if (!result?.mine || !validRow({ ...detail, stats: result.stats })) throw Error();
          detail = { ...detail, mine: result.mine, stats: result.stats };
          $('[data-reader]').innerHTML = stats(detail.stats) + readerControls(detail);
          notice.dataset.state = 'saved';
          notice.textContent = t('已保存', 'Saved');
        }
      } catch (err) {
        if (current()) { notice.dataset.state = 'error'; notice.textContent = failure(err); }
      } finally {
        busy = false;
        controls.forEach(b => { b.disabled = false; });
      }
    }
    function onSubmit(event) {
      const form = event.target;
      event.preventDefault();
      if (!current() || busy) return;
      if (form.dataset.form === 'search') {
        const term = form.elements.q.value.trim();
        if (unsafe.test(term)) { $('[data-feedback]').textContent = warning; return; }
        go(url({ ...filters, q: term, status: form.elements.status?.value }));
      } else if (['submit', 'decide'].includes(form.dataset.form)) void write(form, form.dataset.form);
    }
    function onChange(event) {
      const input = event.target;
      if (input.matches('[data-post]') && !editing) {
        const field = $('[name=id]'); field.value = input.value; field.dataset.picked = '1';
      } else if (input.name === 'id') {
        delete input.dataset.picked;
      } else if (input.name === 'permissions' && input.checked) {
        for (const choice of page.querySelectorAll('[name=permissions]')) {
          if (choice !== input && (input.value === 'none' || choice.value === 'none')) choice.checked = false;
        }
      }
    }
    async function onClick(event) {
      const target = event.target.closest('[data-cmk-go], [data-cmk]');
      if (!target || !current() || !page.contains(target)) return;
      if (target.hasAttribute('data-cmk-go')) {
        if (!event.defaultPrevented && event.button === 0 && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
          event.preventDefault(); go(target.getAttribute('href'));
        }
        return;
      }
      if (busy) return;
      switch (target.dataset.cmk) {
        case 'retry': await load(); break;
        case 'reload': win.location.reload(); break;
        case 'react': await write(target, 'react'); break;
        case 'posts': await loadPosts(Number(target.dataset.page)); break;
        case 'more':
          busy = true; target.disabled = true;
          try { await more(); } catch (err) { if (current() && err?.status === 409) await load(); else if (current()) $('[data-more]').innerHTML = `<p>${failure(err)}</p>${button('more', t('重试', 'Retry'))}`; }
          finally { busy = false; }
      }
    }
    page.addEventListener('click', onClick);
    page.addEventListener('submit', onSubmit);
    page.addEventListener('change', onChange);
    void load();
    return () => {
      generation++;
      page.removeEventListener('click', onClick);
      page.removeEventListener('submit', onSubmit);
      page.removeEventListener('change', onChange);
      page.remove();
    };
  }
  win.MetarConnectMarket = Object.freeze({ mount });
})(window);
