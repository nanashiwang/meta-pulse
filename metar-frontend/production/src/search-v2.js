/* Search stays URL-driven: all sorting and filtering precede the server's count. */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarSearchV2 = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const size = 30;
  const orders = {
    relevance: ['相关度', 'Relevance'],
    newest: ['最新发布', 'Newest'],
    active: ['最近活跃', 'Active'],
    score: ['高赞', 'Top rated'],
  };
  const scopes = {
    all: ['全部', 'All'],
    title: ['仅标题', 'Titles'],
    post: ['帖子', 'Posts'],
    answer: ['回答', 'Answers'],
    solved: ['已解决', 'Solved'],
  };
  const periods = {
    '': ['不限时间', 'Any time'],
    7: ['近 7 天', 'Last 7 days'],
    30: ['近 30 天', 'Last 30 days'],
    90: ['近 90 天', 'Last 90 days'],
    365: ['近一年', 'Last year'],
  };
  const esc = (s) =>
    String(s ?? '').replace(
      /[&<>"']/g,
      (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]
    );
  const oneOf = (dict, value, other) => (Object.hasOwn(dict, value) ? value : other);
  const field = (query, key) => String(query.get(key) || '').trim();
  const recent = new Set(); // Memory only. Do not persist private queries in a browser profile.
  function parse(query) {
    const p = field(query, 'page');
    return {
      q: field(query, 'q'),
      page: /^[1-9]\d{0,6}$/.test(p) ? Number(p) : 1,
      order: oneOf(orders, field(query, 'order'), 'relevance'),
      scope: oneOf(scopes, field(query, 'scope'), 'all'),
      author: field(query, 'author').replace(/^@/, ''),
      tag: field(query, 'tag'),
      days: oneOf(periods, field(query, 'days'), ''),
    };
  }
  function href(state, override = {}) {
    const q = new URLSearchParams();
    const { page, order, scope, ...rest } = { ...state, ...override };
    for (const key of ['q', 'author', 'tag', 'days']) if (rest[key]) q.set(key, rest[key]);
    if (scope && scope !== 'all') q.set('scope', scope);
    if (order && order !== 'relevance') q.set('order', order);
    if (page > 1) q.set('page', String(page));
    return '/search' + (q.size ? '?' + q : '');
  }
  function highlight(text, q) {
    const words = q
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 5)
      .sort((a, b) => b.length - a.length);
    if (!words.length) return esc(text);
    const pattern = new RegExp(
      '(' + words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|') + ')',
      'giu'
    );
    return String(text || '')
      .split(pattern)
      .map((v, i) => (i % 2 ? '<mark>' + esc(v) + '</mark>' : esc(v)))
      .join('');
  }
  const anchor = (url, text, cl = '') => `<a href="${esc(url)}" data-router class="${cl}">${esc(text)}</a>`;
  function pager(state, total, en) {
    const n = Math.ceil(total / size),
      p = state.page;
    if (n < 2 && p === 1) return '';
    const link = (to, title) => anchor(href(state, { page: to }), title, 'btn small');
    return `<nav class="find-pages" aria-label="${en ? 'Search pages' : '搜索结果分页'}">${p > 1 ? link(Math.min(p - 1, n || 1), en ? 'Previous' : '上一页') : ''}
      ${p > 2 ? link(1, '1') : ''}<span aria-current="page">${en ? 'Page ' : ''}${p} / ${Math.max(1, n)}</span>
      ${p < n - 1 ? link(n, String(n)) : ''}${p < n ? link(p + 1, en ? 'Next' : '下一页') : ''}</nav>`;
  }
  async function page({ answer, english: en, query, time, searchHref, askPath }) {
    const s = parse(query),
      l = (cn, eng) => (en ? eng : cn),
      id = en ? 1 : 0;
    const sel = (name, dict, label) =>
      `<label>${esc(label)}<select name="${name}">${Object.entries(dict)
        .map(([v, t]) => `<option value="${esc(v)}"${s[name] === v ? ' selected' : ''}>${esc(t[id])}</option>`)
        .join('')}</select></label>`;
    const filters = s.tag || s.author || s.days || s.scope !== 'all' || s.order !== 'relevance';
    const heading = `<header class="find-heading"><h1>${l('搜索社区', 'Search the community')}</h1>${anchor('/knowledge', l('知识库', 'Knowledge base'))}</header>`;
    const form = `<form class="find-form" data-form="search" data-advanced-search action="/search" method="get">
      <div class="find-input"><input aria-label="${l('关键词', 'Keywords')}" name="q" type="search" autocomplete="off" maxlength="60" required placeholder="${l('查找帖子、教程与回答', 'Find posts, guides and answers')}" value="${esc(s.q)}"><button class="btn primary" type="submit">${l('搜索', 'Search')}</button></div>
      <details${filters ? ' open' : ''}><summary>${l('排序与筛选', 'Sort and refine')}</summary><div class="find-options">
      ${sel('order', orders, l('排序', 'Sort by'))}${sel('scope', scopes, l('内容', 'Content'))}${sel('days', periods, l('发布时间', 'Posted'))}
      <label>${l('作者', 'Author')}<input name="author" maxlength="50" autocomplete="off" value="${esc(s.author)}" placeholder="${l('用户名', 'Username')}"></label>
      <label>${l('标签', 'Tag')}<input name="tag" maxlength="64" autocomplete="off" value="${esc(s.tag)}" placeholder="${l('标签短名，如 develop', 'Tag slug, e.g. develop')}"></label></div>
      <div class="find-tools"><button type="submit" class="btn small">${l('应用筛选', 'Apply filters')}</button>${anchor(href({ q: s.q }), l('重置筛选', 'Reset filters'))}</div></details></form>`;
    let body = '';
    if (Array.from(s.q).length > 60 || Array.from(s.tag).length > 64 || Array.from(s.author).length > 50) {
      body = `<p role="alert">${l('输入过长，请缩短搜索内容或筛选条件。', 'Shorten your keywords or filters.')}</p>`;
    } else if (s.q) {
      const { q, ...options } = s;
      const result = await answer.search(q, { ...options, size });
      const total = Number(result?.count),
        list = result?.list ?? [];
      if (!Number.isSafeInteger(total) || total < 0 || !Array.isArray(list))
        throw Error('Invalid search response');
      const rows = list
        .map((item) => {
          const obj = item.object || {},
            user = obj.user_info || {},
            username = user.username;
          const name = esc(user.display_name || username || l('社区成员', 'Member'));
          const who = username ? `<a href="/users/${encodeURIComponent(username)}">${name}</a>` : name;
          const tagLinks = (Array.isArray(obj.tags) ? obj.tags : [])
            .filter((t) => t?.slug_name)
            .slice(0, 3)
            .map((t) => anchor(href(s, { tag: t.slug_name, page: 1 }), t.display_name || t.slug_name, 'find-tag'))
            .join('');
          const badge = item.object_type === 'answer' ? l('回答', 'Answer') : l('帖子', 'Post');
          return `<article class="result-row"><div class="find-info"><span>${badge}</span>${obj.accepted ? `<strong>${l('已采纳', 'Accepted')}</strong>` : ''}${who}<span>${esc(time(obj.created_at))}</span></div>
        <h2><a href="${esc(searchHref(item))}">${highlight(obj.title || l('社区内容', 'Community post'), q)}</a></h2>
        ${obj.excerpt ? `<p>${highlight(obj.excerpt, q)}</p>` : ''}${tagLinks ? `<div class="find-tags">${tagLinks}</div>` : ''}</article>`;
        })
        .join('');
      const noMatch =
        total === 0
          ? l('试试其他关键词，或移除筛选条件。', 'Try different keywords or remove filters.')
          : l('这页没有内容，返回前一页查看。', 'This page is empty. Return to a previous page.');
      body = `<div class="find-summary"><strong role="status">${en ? `${total} results` : `找到 ${total} 条社区内容`}</strong>${anchor('/knowledge?q=' + encodeURIComponent(q), l('在知识库查找', 'Search the knowledge base'))}</div>
        ${rows ? `<div class="find-results">${rows}</div>` : `<p class="find-empty">${noMatch} <a href="${esc(askPath)}">${l('发起提问', 'Ask a question')}</a></p>`}${pager(s, total, en)}`;
    } else {
      const suggestions = ['API', 'Codex', 'Agent', 'Claude Code'];
      body = `<div class="find-tags">${suggestions.map((v) => anchor(href({ q: v }), v, 'find-tag')).join('')}</div>`;
    }
    const history = recent.size
      ? `<div class="find-tools" data-recent>${l('本次浏览', 'Recent')}${[...recent]
          .reverse()
          .map((q) => anchor(href({ q }), q))
          .join(
            ''
          )}<button type="button" class="btn small" data-action="clear-recent">${l('清除', 'Clear')}</button></div>`
      : '';
    return `<section class="find-page">${heading}${form}${history}${body}</section>`;
  }
  function remember(q) {
    if (!q || q.length > 60) return;
    recent.delete(q);
    recent.add(q);
    if (recent.size > 5) recent.delete(recent.values().next().value);
  }
  return { page, parse, href, pager, highlight, remember, clear: () => recent.clear() };
});
