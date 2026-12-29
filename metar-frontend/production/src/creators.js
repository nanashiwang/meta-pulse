/* Answer owns membership, content, badges and favorites. Only the mounted view
   keeps an editing buffer; no private profile data goes into browser storage. */
(function (root) {
  'use strict';
  const esc = (value) =>
    String(value ?? '').replace(
      /[&<>"']/g,
      (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]
    );
  const enc = encodeURIComponent;
  const tr = (english) => (zh, en) => (english ? en : zh);
  const active = (u) =>
    u && !!u.username && Number(u.mail_status) === 1 && ['normal', '1'].includes(String(u.status ?? 'normal'));
  const authorURL = (name) => `/latest?creator=${enc(name)}`;
  const columnURL = (id) => `/latest?column=${enc(id)}`;
  const studioURL = (name) => `/me?studio=${name}`;
  const feedURL = '/latest?order=following';
  // Public directories have no access to the visitor's account. Use only a
  // canonical server-returned username/column, not the current query string.
  const libraryAddress = (kind, id) => {
    if (kind === 'creator' ? !/^[a-zA-Z0-9._-]{1,50}$/.test(id) || id === '.' || id === '..'
        : kind !== 'column' || !/^[1-9][0-9]{0,18}$/.test(id)) return '';
    return `/mcp/library/${kind}/${id}`;
  };
  const libraryButton = (kind, id, t) => libraryAddress(kind, id)
    ? button('library', t('复制知识库 MCP', 'Copy library MCP'), `data-kind="${kind}" data-id="${esc(id)}"`) : '';
  const link = (url, label, cls = '') => `<a data-router href="${esc(url)}" class="${cls}">${esc(label)}</a>`;
  const author = (u) => link(authorURL(u.username), u.display_name || `@${u.username}`, 'cr-name');
  const button = (op, label, data = '', cls = '') =>
    `<button type="button" class="cr-btn ${cls}" data-cr="${op}" ${data}>${esc(label)}</button>`;
  const submit = (text) => `<button class="cr-btn cr-primary" type="submit">${esc(text)}</button>`;
  const note = (text) => `<p class="cr-note">${esc(text)}</p>`;
  const heading = (title, actions = '') => `<div class="cr-line"><h2>${esc(title)}</h2>${actions}</div>`;
  const panel = (html) => `<section class="cr-panel">${html}</section>`;
  const post = (item) =>
    `<a class="cr-post" href="/questions/${enc(item.id)}${item.answer_id ? '/' + enc(item.answer_id) : ''}">${esc(item.title)}</a>`;
  const avatar = (user) =>
    root.MetarAvatars?.markup(user) ||
    `<span class="cr-initial">${esc(Array.from(user.username || '')[0])}</span>`;
  // Purely local decoration around the shared Answer avatar, never an image URL or a CSS fragment.
  const frames = {
    none: ['原样', 'Original'],
    bamboo: ['青竹', 'Bamboo'],
    tide: ['潮汐', 'Tide'],
    amber: ['琥珀', 'Amber'],
    orbit: ['星轨', 'Orbit'],
  };
  const frameKey = (key) => (typeof key === 'string' && Object.hasOwn(frames, key) ? key : 'none');
  const portrait = (p) => `<span class="cr-portrait" data-frame="${frameKey(p.avatar_frame)}">${avatar(p)}</span>`;
  const dateText = (n, english) =>
    new Date(Number(n) * 1000).toLocaleDateString(english ? 'en-US' : 'zh-CN', {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
    });
  const rows = (list) => (Array.isArray(list) ? list : []);
  const titleText = (v, t) =>
    v.key.startsWith('post-') ? t('优秀作者', 'Outstanding author') : t('学识渊博', 'Distinguished scholar');
  const presets = {
    forest: ['林间', 'Forest'],
    lake: ['湖光', 'Lake'],
    sunset: ['暮色', 'Sunset'],
    ink: ['墨色', 'Ink'],
    iris: ['鸢尾', 'Iris'],
  };
  const custom = (v) => /^#[a-f0-9]{6}$/i.test(v);
  const tabs = {
    profile: ['主页名片', 'Profile'],
    columns: ['我的专栏', 'My columns'],
    following: ['我的关注', 'Following'],
    bookmarks: ['收藏夹', 'Bookmarks'],
  };
  const login = (t) => `<a href="/users/login" class="cr-btn cr-primary">${t('登录社区', 'Sign in')}</a>`;
  function viewOf(query) {
    if (query.has('studio')) return Object.hasOwn(tabs, query.get('studio')) ? query.get('studio') : 'profile';
    if (query.has('creator')) return 'creator';
    if (query.has('column')) return 'column';
    return 'feed';
  }
  function page({ english, query, user }) {
    const t = tr(english),
      view = viewOf(query);
    const studio = Object.hasOwn(tabs, view);
    const nav = studio
      ? `<nav class="cr-tabs" aria-label="${t('创作者空间', 'Creator studio')}">${Object.entries(tabs)
          .map(
            ([key, label]) =>
              `<a data-router href="${studioURL(key)}" ${key === view ? 'aria-current="page"' : ''}>${t(...label)}</a>`
          )
          .join('')}</nav>`
      : '';
    const label = studio
      ? t('创作者空间', 'Creator studio')
      : view === 'feed'
        ? t('关注动态', 'Following feed')
        : view === 'column'
          ? t('专栏阅读', 'Column')
          : t('创作者主页', 'Creator profile');
    const right = studio
      ? user?.username
        ? link(authorURL(user.username), t('查看公开主页 ↗', 'View public profile ↗'), 'cr-link')
        : ''
      : view === 'feed'
        ? link(studioURL('following'), t('管理关注', 'Manage follows'), 'cr-link')
        : link('/latest', t('返回讨论', 'Back to discussions'), 'cr-link');
    const showcase =
      view === 'creator' || view === 'profile'
        ? `<div data-cr-card hidden></div><div data-creator-showcase data-view="${view}" hidden></div>`
        : '';
    return `<section data-creators data-view="${view}" class="cr-space"><header class="cr-line"><h1>${label}</h1>${right}</header>${nav}
      <div class="cr-status" role="status" data-cr-status></div>${showcase}<div data-cr-body>${note(t('正在加载…', 'Loading…'))}</div></section>`;
  }

  // Decode the selected file locally. Only send the displayed, cropped JPEG.
  async function thumbnail(file) {
    if (!file || !/^image\/(jpeg|png|webp)$/.test(file.type) || !file.size || file.size > 8 * 1024 * 1024)
      throw Error('file');
    const img = await root.createImageBitmap(file);
    try {
      if (!img.width || !img.height || img.width * img.height > 32000000) throw Error('dimensions');
      const canvas = root.document.createElement('canvas');
      canvas.width = 1024;
      canvas.height = 256;
      const ctx = canvas.getContext('2d');
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, 1024, 256);
      const w = Math.min(img.width, img.height * 4),
        h = w / 4;
      ctx.drawImage(img, (img.width - w) / 2, (img.height - h) / 2, w, h, 0, 0, 1024, 256);
      for (const quality of [0.84, 0.65, 0.48]) {
        const data = canvas.toDataURL('image/jpeg', quality).split(',')[1];
        if (data && data.length <= 218450) return data;
      }
      throw Error('size');
    } finally {
      img.close();
    }
  }

  class Space {
    constructor(node, { answer, english, query, user }) {
      this.node = node;
      this.api = answer;
      this.english = english;
      this.t = tr(english);
      this.query = new URLSearchParams(query);
      this.view = viewOf(query);
      this.user = user;
      this.actor = user?.id;
      this.token = answer.token?.();
      this.epoch = 0;
      this.cardSlot = node.querySelector('[data-cr-card]');
      this.showcase = node.querySelector('[data-creator-showcase]');
      this.body = node.querySelector('[data-cr-body]');
      this.status = node.querySelector('[data-cr-status]');
      this.number = 1;
      this.kind = 'authors';
      this.folder = '';
      this.pending = null;
      this.click = (e) => {
        const b = e.target.closest('button[data-cr]');
        if (b && !this.busy && this.current()) this.action(b);
        else if (!b && this.view === 'column') this.rememberChapter(e);
      };
      this.submit = (e) => {
        if (e.target.matches('[data-cr-form]')) {
          e.preventDefault();
          if (!this.busy && this.current()) this.send(e.target);
        }
      };
      this.input = (e) => this.preview(e.target);
      this.rememberChapter = (e) => {
        const link = e.target.closest?.('a[data-chapter]');
        if (!link || e.defaultPrevented || !this.current() || !this.chapterKey) return;
        try {
          root.sessionStorage.setItem(this.chapterKey, link.dataset.chapter);
        } catch (_) {
          /* Optional, tab-only. */
        }
      };
      this.storage = () => {
        if (!this.current()) this.invalidate();
      };
    }
    current(epoch = this.epoch) {
      return (
        !this.done &&
        this.node.isConnected !== false &&
        this.epoch === epoch &&
        this.user?.id === this.actor &&
        this.api.token?.() === this.token
      );
    }
    // A shell-owned milestone/share module may attach here. The node stays in
    // place across same-page refreshes; never derive its identity from the URL.
    attachCard() {
      const hero = this.body.querySelector('.cr-hero');
      if (!hero || !this.cardSlot || !this.showcase) return;
      const username = this.profile.username,
        view = this.view;
      this.cardSlot.replaceChildren(hero);
      this.cardSlot.hidden = false;
      this.renderCover(this.profile.background);
      this.trackExpiry();
      if (this.showcase.dataset.username && this.showcase.dataset.username !== username)
        this.showcase.replaceChildren();
      this.node.dataset.username = username;
      this.showcase.dataset.username = username;
      this.showcase.hidden = false;
      this.node.dispatchEvent(
        new root.CustomEvent('metar:creator-ready', {
          bubbles: true,
          detail: { username, view, milestones: this.profile.milestones },
        })
      );
    }
    hideCard() {
      if (!this.showcase?.dataset) return;
      this.cardSlot.hidden = true;
      this.showcase.hidden = true;
      this.cardSlot.replaceChildren();
      this.showcase.replaceChildren();
      delete this.node.dataset.username;
      delete this.showcase.dataset.username;
    }
    invalidate() {
      if (this.done) return;
      this.hideCard();
      this.destroy();
      this.body.innerHTML = '';
      this.status.textContent = this.t('登录状态已变化，请刷新页面。', 'Session changed. Reload this page.');
    }
    start() {
      this.node.addEventListener('click', this.click);
      this.node.addEventListener('submit', this.submit);
      this.node.addEventListener('input', this.input);
      root.addEventListener?.('storage', this.storage);
      root.addEventListener?.('pageshow', this.storage);
      this.load();
    }
    destroy() {
      this.done = true;
      this.epoch++;
      this.pending = null;
      this.photo = null;
      this.profile = null;
      this.node.removeEventListener('click', this.click);
      this.node.removeEventListener('submit', this.submit);
      this.node.removeEventListener('input', this.input);
      root.removeEventListener?.('storage', this.storage);
      root.removeEventListener?.('pageshow', this.storage);
      root.clearTimeout(this.expiry);
    }
    get(view, params = {}) {
      const q = new URLSearchParams(params).toString();
      return this.api.request('/metar/creators/' + view + (q ? '?' + q : ''));
    }
    badgeList(p) {
      if (!rows(p.options).length && !rows(p.badges).length) return Promise.resolve([]);
      return this.api
        .request(`/badge/user/awards?username=${enc(p.username)}`)
        .then((r) => {
          if (!Array.isArray(r?.list)) return null;
          return r.list.filter((b) => b?.id && b.name && Number(b.earned_count) > 0);
        })
        .catch(() => null);
    }
    async load(message = '') {
      const t = this.t,
        epoch = ++this.epoch;
      root.clearTimeout(this.expiry);
      this.status.textContent = message;
      if (!active(this.user) && !['creator', 'column'].includes(this.view)) {
        this.hideCard();
        this.body.innerHTML = panel(
          note(t('请先登录并激活社区账号。', 'Sign in with an active community account.')) + login(t)
        );
        return;
      }
      if (this.cardSlot) this.cardSlot.hidden = true;
      // Hiding the wall signals identity loss to the independently edited player spotlight.
      const sameOwner =
        this.view === 'profile' && this.actor && this.current(epoch) &&
        this.showcase?.dataset?.username === this.user.username;
      if (this.showcase && !sameOwner) this.showcase.hidden = true;
      this.photo = null;
      this.frameEdited = false;
      this.preparing = false;
      this.body.inert = false;
      if (this.cardSlot) this.cardSlot.inert = false;
      this.body.setAttribute('aria-busy', 'true');
      this.body.innerHTML = note(t('正在加载…', 'Loading…'));
      try {
        let html;
        switch (this.view) {
          case 'creator':
            html = await this.publicProfile();
            break;
          case 'column':
            html = await this.readColumn();
            break;
          case 'feed':
            html = await this.feed();
            break;
          case 'following':
            html = await this.following();
            break;
          case 'bookmarks':
            html = await this.bookmarks();
            break;
          default:
            html = await this.studio();
        }
        if (!this.current(epoch)) return;
        this.body.innerHTML = html;
        this.attachCard();
        if (this.body.querySelector('[data-cr-picker]')) this.renderPicker();
      } catch (err) {
        if (this.current(epoch)) {
          this.hideCard();
          this.body.innerHTML = panel(note(this.error(err)) + button('reload', t('重试', 'Retry')));
        }
      } finally {
        if (this.current(epoch)) this.body.removeAttribute('aria-busy');
      }
    }
    error(err) {
      const t = this.t;
      switch (err?.status) {
        case 400:
          return t('请检查填写内容和选择数量。', 'Check the fields and selection limits.');
        case 401:
          return t('登录已过期，请重新登录。', 'Your session expired. Sign in again.');
        case 403:
          return t('账号或所选内容不可用，请刷新核对。', 'Check your account and the selected content.');
        case 404:
          return t('找不到该成员或内容，可能已下架。', 'Member or content not available.');
        case 409:
          return t('内容已变更或名称重复，请刷新核对。', 'Changed elsewhere or duplicate name. Refresh to check.');
        case 422:
          return t('已达数量上限，请先整理已有内容。', 'Limit reached. Remove an item first.');
        case 429:
          return t('操作频繁，请稍后重试。', 'Too many changes. Try again later.');
        default:
          return t('暂时无法获取数据，请稍后重试。', 'Temporarily unavailable. Try again later.');
      }
    }
    pager(page, number = this.number, op = 'page') {
      const t = this.t;
      if (number === 1 && !page.more) return '';
      const jump = (n, text) => button(op, text, `data-page="${n}"`);
      return `<div class="cr-pager">${number > 1 ? jump(number - 1, t('上一页', 'Previous')) : ''}<span>${t(`第 ${number} 页`, `Page ${number}`)}</span>${page.more ? jump(number + 1, t('下一页', 'Next')) : ''}</div>`;
    }
    relationship(target, state) {
      const t = this.t;
      if (!this.user) return login(t);
      if (!active(this.user)) return note(t('账号激活后可关注', 'Activate your account to follow.'));
      if (!state) return button('reload', t('重新核对关注状态', 'Retry follow status'));
      if (state.self) return link(studioURL(target.column ? 'columns' : 'profile'), t('管理', 'Manage'), 'cr-btn');
      const label = state.following
        ? t('取消关注', 'Unfollow')
        : target.column
          ? t('关注专栏', 'Follow column')
          : t('关注作者', 'Follow author');
      const op = target.column
        ? state.following
          ? 'unsubscribe'
          : 'subscribe'
        : state.following
          ? 'unfollow'
          : 'follow';
      return button(
        op,
        label,
        `data-target="${esc(target.column || target.creator)}" aria-pressed="${state.following}"`,
        state.following ? '' : 'cr-primary'
      );
    }
    relation(target) {
      return active(this.user) ? this.get('state', target).catch(() => null) : Promise.resolve(null);
    }
    card(p, action, title, badges) {
      const t = this.t;
      const award =
        title?.expires_at * 1000 > Date.now()
          ? `<span class="cr-honor" data-expiry="${esc(title.expires_at)}">${esc(titleText(title, t))}</span>`
          : '';
      const marks = rows(p.badges)
        .map((id) => rows(badges).find((b) => b.id === id))
        .filter(Boolean);
      return `<section class="cr-panel cr-hero"><div class="cr-cover" aria-hidden="true"></div>
        <div class="cr-identity"><div class="cr-person">${portrait(p)}<div><h2>${esc(p.display_name || p.username)}</h2><span class="cr-muted">@${esc(p.username)}</span></div></div>${action}</div>
        <p class="cr-signature" data-cr-signature>${esc(p.signature)}</p>
        <div class="cr-meta"><strong>Lv.${esc(p.level)}</strong><span>${esc(p.followers)} ${t('位关注者', 'followers')}</span>${award}
        <a class="cr-link" href="/users/${enc(p.username)}">${t('论坛资料 ↗', 'Forum profile ↗')}</a>${libraryButton('creator', p.username, t)}</div>
        ${marks.length ? `<div class="cr-badges">${marks.map((b) => `<span class="cr-medal" data-rank="${esc(b.level)}">${esc(b.name)}${b.earned_count > 1 ? ' × ' + esc(b.earned_count) : ''}</span>`).join('')}</div>` : ''}
        ${badges === null ? note(t('暂时无法核对成就。', 'Achievements are temporarily unavailable.')) : ''}</section>`;
    }
    trackExpiry() {
      const el = this.cardSlot.querySelector('[data-expiry]');
      if (!el) return;
      const left = Number(el.dataset.expiry) * 1000 - Date.now();
      if (left <= 0) el.remove();
      else
        this.expiry = root.setTimeout(
          () => {
            if (this.current()) this.trackExpiry();
          },
          Math.min(2147483647, left)
        );
    }
    renderCover(color) {
      const el = this.cardSlot.querySelector('.cr-cover');
      if (!el) return;
      el.replaceChildren();
      el.dataset.paint = Object.hasOwn(presets, color) ? color : 'forest';
      const data = this.photo || this.profile?.cover;
      if (color === 'photo' && data) {
        const img = this.node.ownerDocument.createElement('img');
        img.alt = '';
        img.src = 'data:image/jpeg;base64,' + data;
        el.append(img);
      }
      if (custom(color)) el.style.setProperty('--cr-color', color);
      else el.style.removeProperty('--cr-color');
    }
    columns(items, mode) {
      const t = this.t;
      return `<div class="cr-columns">${rows(items)
        .map(
          (c) => `<article class="cr-series">
        <h3>${link(columnURL(c.id), c.name)}</h3>${c.description ? note(c.description) : ''}
        <div class="cr-line"><div class="cr-meta">${mode === 'following' ? author(c.author) : ''}<span>${esc(c.count)} ${t('篇', 'posts')} · ${esc(c.subscribers)} ${t('关注', 'followers')}</span></div>
        ${mode === 'own' ? button('edit', t('编辑', 'Edit'), `data-id="${esc(c.id)}"`) : mode === 'following' ? this.relationship({ column: c.id }, { following: true }) : ''}</div></article>`
        )
        .join('')}</div>`;
    }
    timeline(result) {
      const t = this.t;
      return (
        (rows(result.items)
          .map(
            (e) =>
              `<article class="cr-event">${avatar(e)}<div><div class="cr-meta">${author(e)}<span>${e.answer_id ? t('回答了', 'answered') : t('发布了', 'published')}</span><time>${dateText(e.created, this.english)}</time></div>${post(e)}</div></article>`
          )
          .join('') || note(t('还没有可见的新动态。', 'No activity to show yet.'))) + this.pager(result)
      );
    }
    async publicProfile() {
      const t = this.t,
        creator = this.query.get('creator');
      const p = (this.profile = await this.get('profile', { creator }));
      if (!this.current()) return '';
      const name = enc(p.username);
      const [state, honors, badges, activity, works] = await Promise.all([
        this.relation({ creator: p.username }),
        this.api.request(`/metar/awards/profile?username=${name}`).catch(() => null),
        this.badgeList(p),
        this.get('activity', { creator: p.username, page: this.number }).catch(() => null),
        this.api.request(`/metar/marketplace/items?creator=${name}`).catch(() => null),
      ]);
      const projects = rows(works?.items).filter(
        (x) =>
          x.author?.username === p.username &&
          x.status === 'published' &&
          x.entry?.kind === 'project' &&
          x.entry.relation === 'self'
      );
      const featured = rows(p.featured);
      return (
        this.card(p, this.relationship({ creator: p.username }, state), honors?.selected, badges) +
        `<div class="cr-grid"><div>${featured.length ? panel(heading(t('精选帖', 'Featured posts')) + `<ol class="cr-reading">${featured.map((e) => `<li>${post(e)}</li>`).join('')}</ol>`) : ''}
          ${panel(heading(t('作者动态', 'Recent activity')) + (activity ? this.timeline(activity) : button('reload', t('重新加载动态', 'Reload activity'))))}</div>
         <aside>${p.columns?.length ? panel(heading(t('专栏', 'Columns')) + this.columns(p.columns)) : ''}
         ${
           projects.length
             ? panel(
                 heading(
                   t('作品', 'Projects'),
                   link(`/marketplace?creator=${name}`, t('全部作品', 'All projects'), 'cr-link')
                 ) +
                   projects
                     .slice(0, 5)
                     .map((x) => link('/marketplace/item/' + enc(x.id), x.title, 'cr-work'))
                     .join('')
               )
             : ''
         }
         ${!projects.length && !p.columns?.length ? panel(heading(t('更多内容', 'Explore')) + `<a href="/users" class="cr-link">${t('社区成员', 'Community members')}</a>` + link('/marketplace', t('作品集市', 'Marketplace'), 'cr-link')) : ''}</aside></div>`
      );
    }
    async readColumn() {
      const column = this.query.get('column'),
        t = this.t;
      const [c, state] = await Promise.all([this.get('column', { column }), this.relation({ column })]);
      const articles = rows(c.posts);
      const chapter = (v, label, cls) =>
        `<a class="${cls}" href="/questions/${enc(v.id)}" data-chapter="${esc(v.id)}">${esc(label)}</a>`;
      this.chapterKey = this.actor && active(this.user) ? `metar.column.last:${this.actor}:${c.id}` : '';
      let last;
      if (this.chapterKey) {
        try {
          const saved = root.sessionStorage.getItem(this.chapterKey);
          last = articles.find((item) => item.id === saved);
          if (saved && !last) root.sessionStorage.removeItem(this.chapterKey);
        } catch (_) {
          /* No local fallback outside this tab. */
        }
      }
      return panel(
        link('/knowledge?view=series', t('← 发现更多专栏', '← Discover more columns'), 'cr-link') +
          heading(c.name, this.relationship({ column: c.id }, state)) +
          `<div class="cr-meta">${author(c.author)} · ${esc(c.subscribers)} ${t('关注', 'followers')}${libraryButton('column', c.id, t)}</div>` +
          (c.description ? note(c.description) : '') +
          (articles.length
            ? `<div class="cr-tools">${chapter(articles[0], t('从第一篇读起', 'Start reading'), 'cr-btn cr-primary')}
             ${last ? chapter(last, t('继续上次打开的文章', 'Reopen last article'), 'cr-btn') + button('forget-chapter', t('忘记位置', 'Forget position')) : ''}</div>
             <ol class="cr-reading">${articles.map((item) => `<li>${chapter(item, item.title, 'cr-post')}</li>`).join('')}</ol>`
            : note(t('暂时没有公开文章。', 'No public posts yet.')))
      );
    }
    async feed() {
      const t = this.t,
        r = await this.get('feed', { page: this.number });
      return `<div class="cr-grid"><div>${panel(heading(t('最新动态', 'Latest activity')) + this.timeline(r))}</div><aside>${panel(heading(t('发现作者', 'Find creators')) + this.lookup() + note(t('关注的作者和专栏按帖子和回答的发布时间排列。', 'Posts and answers from authors and columns you follow, newest first.')) + link('/latest', t('浏览全部讨论', 'Browse discussions'), 'cr-link'))}</aside></div>`;
    }
    lookup() {
      const t = this.t;
      return `<form data-cr-form="lookup" class="cr-inline"><input name="creator" maxlength="50" autocomplete="off" aria-label="${t('用户名', 'Username')}" placeholder="${t('输入用户名', 'Enter username')}" required>${submit(t('查看主页', 'View profile'))}</form>`;
    }
    async following() {
      const t = this.t,
        people = this.kind === 'authors';
      const r = await this.get('following', { kind: this.kind, page: this.number });
      return panel(
        heading(t('我的关注', 'Following'), link(feedURL, t('查看动态', 'View feed'), 'cr-link')) +
          this.lookup() +
          `<div class="cr-actions">${button('authors', t('作者', 'Authors'), `aria-pressed="${people}"`, people ? 'cr-primary' : '')}${button('columns', t('专栏', 'Columns'), `aria-pressed="${!people}"`, people ? '' : 'cr-primary')}</div>` +
          (r.items.length
            ? people
              ? r.items
                  .map(
                    (m) =>
                      `<div class="cr-line cr-row"><div class="cr-person">${avatar(m)}<div>${author(m)}<p class="cr-note">@${esc(m.username)}</p></div></div>${this.relationship({ creator: m.username }, { following: true })}</div>`
                  )
                  .join('')
              : this.columns(r.items, 'following')
            : note(t('还没有关注。', 'Not following anyone here yet.'))) +
          this.pager(r)
      );
    }
    async studio() {
      const t = this.t;
      const p = (this.profile = await this.get('studio'));
      if (!this.current()) return '';
      if (this.view === 'columns') {
        if (this.editor !== undefined) {
          const c = this.editor
            ? await this.get('column', { column: this.editor })
            : { name: '', description: '', posts: [] };
          if (c.id && c.author?.username !== p.username) throw { status: 403 };
          this.column = c;
          this.chosen = rows(c.posts).slice();
          this.limit = 60;
          this.postPage = 1;
          return panel(
            heading(
              c.id ? t('编辑专栏', 'Edit column') : t('创建专栏', 'New column'),
              button('cancel', t('返回列表', 'Back'))
            ) +
              `<form data-cr-form="column" class="cr-form"><label>${t('专栏名称', 'Column title')}<input required name="name" maxlength="60" value="${esc(c.name)}"></label>
            <label>${t('简介', 'Description')}<input name="description" maxlength="300" value="${esc(c.description)}"></label>
            ${this.picker(t('编排文章', 'Organize posts'))}${note(t('专栏保存后公开。移除文章或删除专栏不会删除原帖。', 'Columns are public. Removing a post or deleting a column never deletes the original.'))}
            <div class="cr-line">${submit(t('保存专栏', 'Save column'))}${c.id ? button('delete_column', t('删除专栏', 'Delete column'), '', 'cr-danger') : ''}</div></form>`
          );
        }
        return panel(
          heading(t('我的专栏', 'My columns'), button('new', t('创建专栏', 'New column'), '', 'cr-primary')) +
            (p.columns?.length
              ? this.columns(p.columns, 'own')
              : note(
                  t(
                    '将自己发布的帖子编成系列，读者可按顺序阅读或关注。',
                    'Collect your posts into a series readers can follow.'
                  )
                ))
        );
      }
      const [badges, h] = await Promise.all([
        this.badgeList(p),
        this.api.request('/metar/awards/honors').catch(() => null),
      ]);
      this.chosen = rows(p.featured).slice();
      this.limit = 4;
      this.postPage = 1;
      const color = custom(p.background);
      const swatches = Object.entries(presets)
        .map(
          ([key, label]) =>
            `<label><input type="radio" name="paint" value="${key}" ${p.background === key ? 'checked' : ''}><span data-paint="${key}"></span>${t(...label)}</label>`
        )
        .join('');
      return (
        this.card(p, '', h?.selected, badges) +
        `<div class="cr-grid"><div>${panel(
          heading(t('编辑公开名片', 'Edit public profile')) +
            `<form data-cr-form="profile" class="cr-form">${this.framePicker(p)}<fieldset><legend>${t('主页背景', 'Background')}</legend><div class="cr-colors">${swatches}
         <label><input type="radio" name="paint" value="custom" ${color ? 'checked' : ''}>${t('自定义', 'Custom')}<input aria-label="${t('自选背景色', 'Custom color')}" type="color" name="color" value="${color ? p.background : '#2f7063'}"></label>
         <label><input type="radio" name="paint" value="photo" ${p.cover ? 'checked' : 'disabled'}>${t('背景图片', 'Photo')}</label></div>
         <label class="cr-file">${t('选择图片 · 4:1 居中裁剪，最大 8 MB', 'Choose a photo · 4:1 center crop, up to 8 MB')}<input type="file" name="photo" accept="image/jpeg,image/png,image/webp"></label></fieldset>
         <label>${t('签名', 'Signature')}<input name="signature" maxlength="160" value="${esc(p.signature)}" placeholder="${t('写一句自我介绍', 'A short introduction')}"></label>
         ${this.picker(t('精选帖', 'Featured posts'))}${this.achievementForm(p, badges)}
         ${submit(t('保存名片', 'Save profile'))}</form>`
        )}</div><aside>${this.titleForm(h)}${panel(
          heading(t('更多设置', 'More settings')) +
            link('/me/settings', t('修改头像和昵称', 'Edit avatar and name'), 'cr-link') +
            link('/me/badges', t('查看全部成就', 'See all badges'), 'cr-link') +
            link('/awards?view=honors', t('查看评选荣誉', 'Selection honors'), 'cr-link')
        )}</aside></div>`
      );
    }
    framePicker(p) {
      const t = this.t;
      const current = frameKey(p.avatar_frame);
      const options = Object.entries(frames)
        .map(
          ([key, label]) =>
            `<label><input type="radio" name="avatar_frame" value="${key}" ${current === key ? 'checked' : ''}><span class="cr-frame-swatch" data-frame="${key}" aria-hidden="true"></span>${t(...label)}</label>`
        )
        .join('');
      const hint = p.frame_allowed
        ? t(
            '只在创作者名片上展示。选回原样并保存即可移除。',
            'Only on your creator card. Choose Original and save to remove the frame.'
          )
        : t(
            'Lv.3 解锁。现在可以试戴，保存时不会应用头像框。',
            'Unlocked at Lv.3. You can preview frames now, but they will not be saved.'
          );
      return `<fieldset class="cr-frame-picker"><legend>${t('头像框', 'Avatar frame')}</legend>
        <div class="cr-frame-options"><div aria-hidden="true">${portrait(p)}</div><div class="cr-choices">${options}</div></div>${note(hint)}</fieldset>`;
    }
    achievementForm(p, badges) {
      const t = this.t;
      const mode = p.badge_mode;
      const selected = rows(p.badges);
      const revoked = mode === 'chosen' && !selected.length;
      const available = rows(badges).filter((b) => rows(p.options).includes(b.id));
      const incomplete = mode === 'chosen' && selected.some((id) => !available.some((b) => b.id === id));
      if ((!badges && !revoked) || incomplete)
        return note(
          t('成就目录暂不可用，保存时保留现有选择。', 'Badges are unavailable. Your selection will be kept.')
        );
      return `<fieldset><legend>${t('展示成就', 'Showcase badges')}</legend>
        ${note(t('选择不展示时，公开主页也会隐藏创作里程碑。', 'Hiding badges also hides creation milestones on your public profile.'))}
        ${revoked ? note(t('原自选勋章已失效，已达成的里程碑仍公开。保存前请重新选择勋章或展示方式。', 'Your selected badges are no longer available. Earned milestones are still public. Choose new badges or another display mode before saving.')) : ''}
        <select name="badge_mode" aria-label="${t('展示方式', 'Badge display')}">
        <option value="auto" ${mode === 'auto' ? 'selected' : ''}>${t('最近获得的 6 枚', 'Six most recent')}</option>
        <option value="hidden" ${mode === 'hidden' ? 'selected' : ''}>${t('不展示', 'Hidden')}</option>
        ${available.length || mode === 'chosen' ? `<option value="chosen" ${mode === 'chosen' ? 'selected' : ''}>${t('自选（最多 6 枚）', 'Choose up to six')}</option>` : ''}</select>
        <div class="cr-choices" data-cr-badges ${mode === 'chosen' ? '' : 'hidden'}>${available.map((b) => `<label><input type="checkbox" name="badge" value="${esc(b.id)}" ${selected.includes(b.id) ? 'checked' : ''}>${esc(b.name)}</label>`).join('')}</div></fieldset>`;
    }
    titleForm(h) {
      const t = this.t,
        head = heading(t('荣誉称号', 'Honor title'));
      if (!h) return panel(head + note(t('暂时无法核对称号。', 'Titles are temporarily unavailable.')));
      const options = rows(h.titles)
        .filter((v) => v.expires_at * 1000 > Date.now())
        .map(
          (v) =>
            `<option value="${esc(v.key)}" ${h.selection === v.key ? 'selected' : ''}>${esc(titleText(v, t))} · ${v.style === 'glow' ? t('月度', 'Monthly') : t('每周', 'Weekly')} · ${dateText(v.expires_at, this.english)}</option>`
        )
        .join('');
      const medal = rows(h.badges)
        .filter((b) => b.count > 0)
        .map(
          (b) =>
            `<span class="cr-medal" data-rank="3">${b.kind === 'post' ? t('编辑者', 'Editor') : t('学者', 'Scholar')} × ${esc(b.count)}</span>`
        )
        .join('');
      return panel(
        head +
          (options || h.selection
            ? `<form class="cr-form" data-cr-form="title">
        <label>${t('与帖子作者署名同步，到期后隐藏', 'Also shown on posts until expiry')}<select name="title"><option value="">${t('不展示', 'Hidden')}</option>${options}</select></label>
        ${submit(t('保存称号', 'Save title'))}</form>`
            : note(t('目前没有可用的评选称号。', 'No active titles.'))) +
          (medal ? `<div class="cr-badges">${medal}</div>` : '')
      );
    }
    picker(label) {
      const t = this.t;
      return `<fieldset data-cr-picker><legend>${esc(label)} · ${t(`最多 ${this.limit} 篇`, `Up to ${this.limit}`)}</legend>
        <div data-cr-chosen></div><details><summary>${t('从我的公开帖子中选择', 'Choose from my public posts')}</summary><div data-cr-posts></div></details></fieldset>`;
    }
    renderPicker() {
      const t = this.t;
      this.body.querySelector('[data-cr-chosen]').innerHTML =
        this.chosen
          .map(
            (p, i) => `<div class="cr-row cr-line">${post(p)}<div class="cr-tools">
        ${button('up', '↑', `data-index="${i}" aria-label="${t('上移', 'Move up')}" ${i === 0 ? 'disabled' : ''}`)}
        ${button('down', '↓', `data-index="${i}" aria-label="${t('下移', 'Move down')}" ${i === this.chosen.length - 1 ? 'disabled' : ''}`)}
        ${button('remove', t('移除', 'Remove'), `data-index="${i}"`)}</div></div>`
          )
          .join('') || note(t('尚未选择帖子。', 'No posts selected.'));
      const details = this.body.querySelector('[data-cr-picker] details');
      details.ontoggle = () => {
        if (details.open && !this.posts) this.fetchPosts(1);
      };
      if (this.posts) this.renderPosts();
    }
    async fetchPosts(n) {
      const epoch = this.epoch,
        t = this.t,
        box = this.body.querySelector('[data-cr-posts]');
      box.innerHTML = note(t('正在读取帖子…', 'Loading posts…'));
      this.postPage = n;
      this.posts = null;
      try {
        const result = await this.get('posts', { page: n });
        if (!this.current(epoch) || n !== this.postPage) return;
        this.posts = result;
        this.renderPosts();
      } catch (_) {
        if (this.current(epoch))
          box.innerHTML = button('options', t('重新加载帖子', 'Reload posts'), `data-page="${n}"`);
      }
    }
    renderPosts() {
      const t = this.t;
      this.body.querySelector('[data-cr-posts]').innerHTML =
        (this.posts.items
          .map((p, i) => {
            const taken = this.chosen.some((e) => e.id === p.id);
            return `<div class="cr-row cr-line">${post(p)}${button('add', taken ? t('已添加', 'Added') : t('添加', 'Add'), `data-index="${i}" ${taken || this.chosen.length >= this.limit ? 'disabled' : ''}`)}</div>`;
          })
          .join('') || note(t('还没有公开帖子。', 'No public posts yet.'))) +
        this.pager(this.posts, this.postPage, 'options');
    }
    async preparePhoto(field) {
      if (!field.files.length) return;
      const t = this.t,
        epoch = this.epoch,
        form = field.form;
      field.disabled = true;
      this.preparing = true;
      try {
        const data = await thumbnail(field.files[0]);
        if (!this.current(epoch)) return;
        this.photo = data;
        form.querySelector('[name="paint"][value="photo"]').disabled = false;
        form.elements.paint.value = 'photo';
        this.renderCover('photo');
        this.notify(t('预览已更新，保存名片后公开。', 'Preview updated. Save your profile to publish it.'));
      } catch {
        if (this.current(epoch))
          this.notify(
            t(
              '请选择有效的 JPG、PNG 或 WebP 图片，最大 8 MB、3200 万像素。',
              'Choose a valid JPEG, PNG or WebP under 8 MB and 32 MP.'
            )
          );
      } finally {
        if (this.current(epoch)) {
          field.value = '';
          field.disabled = false;
          this.preparing = false;
        }
      }
    }
    preview(field) {
      const form = field.form;
      if (!form || form.dataset.crForm !== 'profile') return;
      if (field.name === 'avatar_frame') {
        this.frameEdited = true;
        this.node.querySelectorAll('.cr-portrait').forEach((el) => {
          el.dataset.frame = frameKey(field.value);
        });
        return;
      }
      if (field.name === 'badge_mode')
        this.body.querySelector('[data-cr-badges]').hidden = field.value !== 'chosen';
      if (field.name === 'signature') this.cardSlot.querySelector('[data-cr-signature]').textContent = field.value;
      if (field.name === 'photo') return this.preparePhoto(field);
      if (field.name === 'color') form.elements.paint.value = 'custom';
      if (['paint', 'color'].includes(field.name))
        this.renderCover(
          form.elements.paint.value === 'custom' ? form.elements.color.value : form.elements.paint.value
        );
    }
    async bookmarks() {
      const t = this.t;
      const r = await this.get('bookmarks', {
        page: this.number,
        ...(this.folder ? { folder: this.folder } : {}),
      });
      const name = (f) => (f.default ? t('默认收藏夹', 'Default folder') : f.name);
      const tab = (id, label) =>
        button(
          'folder',
          label,
          `data-id="${esc(id)}" aria-pressed="${id === this.folder}"`,
          id === this.folder ? 'cr-primary' : ''
        );
      const current = r.folders.find((f) => f.id === this.folder);
      const folderForm = (op, label, value = '') =>
        `<form class="cr-inline" data-cr-form="${op}"><input name="name" required maxlength="50" value="${esc(value)}" placeholder="${t('收藏夹名称', 'Folder name')}" aria-label="${label}">${submit(label)}</form>`;
      const controls = panel(
        heading(t('我的收藏夹', 'My folders'), `<span class="cr-private">${t('仅自己可见', 'Private')}</span>`) +
          note(
            t(
              '使用论坛原有收藏。在帖子页收藏后，可在这里归类。',
              'Bookmark a post in the forum, then organize it here.'
            )
          ) +
          folderForm('create_folder', t('新建收藏夹', 'New folder')) +
          `<div class="cr-actions">${tab('', t('全部收藏', 'All bookmarks'))}${r.folders.map((f) => tab(f.id, `${name(f)} · ${f.count}`)).join('')}</div>` +
          (current && !current.default
            ? `<div class="cr-line">${folderForm('rename_folder', t('重命名', 'Rename'), current.name)}${button('delete_folder', t('删除此夹', 'Delete folder'), '', 'cr-danger')}</div>`
            : '')
      );
      const items = r.items
        .map((item) => {
          const dest = r.folders.filter((f) => f.id !== item.folder);
          return `<article class="cr-row cr-line"><div>${post(item)}${note(name(r.folders.find((f) => f.id === item.folder) || { default: true }))}</div>
          <div class="cr-tools">${dest.length ? `<form class="cr-inline" data-cr-form="move" data-id="${esc(item.bookmark)}" data-from="${esc(item.folder)}"><select name="folder" aria-label="${t('移至收藏夹', 'Move to folder')}" required><option value="">${t('移至…', 'Move to…')}</option>${dest.map((f) => `<option value="${esc(f.id)}">${esc(name(f))}</option>`).join('')}</select>${submit(t('移动', 'Move'))}</form>` : ''}
          ${button('unbookmark', t('取消收藏', 'Remove'), `data-id="${esc(item.id)}"`)}</div></article>`;
        })
        .join('');
      return (
        controls +
        panel(
          heading(current ? name(current) : t('全部收藏', 'All bookmarks')) +
            (items || note(t('这里还没有收藏。', 'No bookmarks here yet.'))) +
            this.pager(r)
        )
      );
    }
    action(b) {
      const d = b.dataset,
        t = this.t,
        i = Number(d.index);
      if (d.cr === 'retry') return this.commit();
      if (d.cr === 'reload') {
        this.posts = null;
        this.pending = null;
        return this.load();
      }
      if (this.pending) return;
      switch (d.cr) {
        case 'library': {
          const path = libraryAddress(d.kind, d.id);
          if (!path) return;
          const url = root.location.origin + path;
          const done = (ok) => {
            if (!this.current()) return;
            const status = ok ? t('已复制本库的公开 MCP 地址。', 'Public library MCP address copied.') : url;
            this.notify(status, ' ' + link('/connect', t('查看连接方法', 'How to connect'), 'cr-link'));
          };
          if (!root.navigator?.clipboard?.writeText) return done(false);
          return root.navigator.clipboard.writeText(url).then(() => done(true), () => done(false));
        }
        case 'forget-chapter':
          try {
            root.sessionStorage.removeItem(this.chapterKey);
          } catch (_) {
            /* Storage unavailable. */
          }
          return this.load();
        case 'page':
          this.number = Number(d.page);
          return this.load();
        case 'authors':
        case 'columns':
          this.kind = d.cr;
          this.number = 1;
          return this.load();
        case 'folder':
          this.folder = d.id;
          this.number = 1;
          return this.load();
        case 'options':
          return this.fetchPosts(Number(d.page));
        case 'new':
        case 'edit':
        case 'cancel':
          this.editor = d.cr === 'cancel' ? undefined : d.id || '';
          this.posts = null;
          return this.load();
        case 'add': {
          const item = this.posts?.items[i];
          if (item && this.chosen.length < this.limit && !this.chosen.some((p) => p.id === item.id))
            this.chosen.push(item);
          return this.renderPicker();
        }
        case 'remove':
          this.chosen.splice(i, 1);
          return this.renderPicker();
        case 'up':
        case 'down': {
          const next = d.cr === 'up' ? i - 1 : i + 1;
          if (this.chosen[i] && this.chosen[next]) {
            [this.chosen[i], this.chosen[next]] = [this.chosen[next], this.chosen[i]];
            this.renderPicker();
            this.body.querySelector(`[data-cr="remove"][data-index="${next}"]`)?.focus();
          }
          return;
        }
        case 'follow':
        case 'unfollow':
          return this.write({ op: d.cr, creator: d.target });
        case 'subscribe':
        case 'unsubscribe':
          return this.write({ op: d.cr, column: d.target });
        case 'delete_column':
          if (
            root.confirm(
              t(
                '删除专栏并解除所有专栏关注？原帖将保留。',
                'Delete this column and all its subscriptions? Original posts will remain.'
              )
            )
          )
            return this.write({ op: d.cr, column: this.column.id, version: this.column.version });
          return;
        case 'delete_folder':
          if (
            root.confirm(
              t(
                '删除收藏夹？其中收藏将移回默认收藏夹。',
                'Delete this folder and move its bookmarks to the default folder?'
              )
            )
          )
            return this.write({ op: d.cr, folder: this.folder });
          return;
        case 'unbookmark':
          if (root.confirm(t('从论坛收藏中移除此帖？', 'Remove this bookmark from the forum?')))
            return this.write({ object_id: d.id, bookmark: false, group_id: '0' }, '/collection/switch');
      }
    }
    send(form) {
      if (this.pending) return;
      const f = new root.FormData(form),
        op = form.dataset.crForm,
        t = this.t;
      if (this.preparing)
        return this.notify(t('图片正在处理，请稍候。', 'Preparing the photo. Try again shortly.'));
      switch (op) {
        case 'lookup': {
          const creator = f.get('creator').trim().replace(/^@/, '');
          if (creator) root.location.assign(authorURL(creator));
          return;
        }
        case 'profile': {
          const frame = frameKey(f.get('avatar_frame'));
          // A downgrade hides a saved choice; only an explicit reset should discard it.
          const saveFrame =
            this.profile.frame_allowed ||
            (this.frameEdited && frame === 'none' && Object.hasOwn(this.profile, 'avatar_frame'));
          const mode = f.get('badge_mode') || this.profile.badge_mode;
          const badges = mode === 'chosen' ? (f.has('badge_mode') ? f.getAll('badge') : rows(this.profile.badges)) : [];
          if (mode === 'chosen' && (!badges.length || badges.length > 6))
            return this.notify(t('请选择 1 至 6 枚成就，或改选其他展示方式。', 'Select one to six badges or choose another display mode.'));
          return this.write({
            op,
            version: this.profile.version,
            ...(this.photo && f.get('paint') === 'photo' ? { cover: this.photo } : {}),
            background: f.get('paint') === 'custom' ? f.get('color') : f.get('paint'),
            ...(saveFrame ? { avatar_frame: frame } : {}),
            signature: f.get('signature').trim(),
            badge_mode: mode,
            badges,
            posts: this.chosen.map((p) => p.id),
          });
        }
        case 'title':
          return this.write({ op, title_key: f.get('title') }, '/metar/awards/command');
        case 'column': {
          const c = this.column;
          return this.write({
            ...(c.id ? { op: 'edit_column', column: c.id, version: c.version } : { op: 'create_column' }),
            name: f.get('name').trim(),
            description: f.get('description').trim(),
            posts: this.chosen.map((p) => p.id),
          });
        }
        case 'rename_folder':
          return this.write({ op, name: f.get('name').trim(), folder: this.folder });
        case 'create_folder':
          return this.write({ op, name: f.get('name').trim() });
        case 'move':
          return this.write({ op, from: form.dataset.from, bookmark: form.dataset.id, folder: f.get('folder') });
      }
    }
    notify(text, actions = '') {
      this.status.innerHTML = esc(text) + actions;
      if (this.status.getBoundingClientRect?.().top < 0) this.status.scrollIntoView({ block: 'center' });
    }
    write(data, path = '/metar/creators/command') {
      if (!active(this.user) || !this.current() || this.busy || this.pending) return;
      if (!root.crypto?.randomUUID)
        return this.notify(this.t('当前环境无法安全保存，请使用 HTTPS。', 'Use HTTPS to save changes securely.'));
      this.pending = { path, body: JSON.stringify(data), key: root.crypto.randomUUID(), op: data.op };
      return this.commit();
    }
    async commit() {
      if (!this.pending || this.busy || !this.current()) return;
      const t = this.t,
        epoch = this.epoch,
        { path, body, key, op } = this.pending;
      this.busy = true;
      this.body.inert = true;
      if (this.cardSlot) this.cardSlot.inert = true;
      this.status.textContent = t('正在保存…', 'Saving…');
      try {
        const data = await this.api.request(path, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-Metar-Request': '1', 'Idempotency-Key': key },
          body,
        });
        if (!this.current(epoch)) return;
        if (path === '/metar/creators/command' && data?.ok !== true) throw Error('unconfirmed');
        this.pending = null;
        if (op === 'title') {
          // The separate honors preference must not discard an unsaved profile.
          const h = await this.api.request('/metar/awards/honors').catch(() => null);
          if (!this.current(epoch)) return;
          this.body.querySelector('aside .cr-panel').outerHTML = this.titleForm(h);
          this.cardSlot.querySelector('[data-expiry]')?.remove();
          root.clearTimeout(this.expiry);
          const selected = h?.selected;
          if (selected?.expires_at * 1000 > Date.now()) {
            const tag = this.node.ownerDocument.createElement('span');
            tag.className = 'cr-honor';
            tag.dataset.expiry = String(selected.expires_at);
            tag.textContent = titleText(selected, t);
            this.cardSlot.querySelector('.cr-hero .cr-meta').append(tag);
            this.trackExpiry();
          }
          this.notify(t('称号已保存', 'Title saved'));
          return;
        }
        if (op === 'create_folder') {
          this.folder = data.id;
          this.number = 1;
        }
        if (op === 'delete_folder') {
          this.folder = '';
          this.number = 1;
        }
        if (this.view === 'columns') this.editor = undefined;
        this.posts = null;
        await this.load(t('已保存', 'Saved'));
      } catch (err) {
        if (!this.current(epoch)) return;
        if (err?.status >= 400 && err.status < 500 && err.status !== 408) {
          this.pending = null;
          this.notify(this.error(err), button('reload', t('刷新', 'Refresh')));
        } else {
          this.notify(
            t('尚未确认结果。', 'Result not confirmed.'),
            button('retry', t('重试原操作', 'Retry original change')) + button('reload', t('重新读取', 'Reload'))
          );
        }
      } finally {
        if (this.current()) {
          this.busy = false;
          this.body.inert = !!this.pending;
          if (this.cardSlot) this.cardSlot.inert = !!this.pending;
        }
      }
    }
  }
  function mount(node, options) {
    const el = node.matches?.('[data-creators]') ? node : node.querySelector('[data-creators]');
    if (!el) return () => {};
    const space = new Space(el, options);
    space.start();
    return () => space.destroy();
  }
  root.MetarCreators = Object.freeze({ page, mount });
})(window);
