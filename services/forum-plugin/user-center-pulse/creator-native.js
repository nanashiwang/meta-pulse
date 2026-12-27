// A small enhancement to Answer's Personal/UserInfo, not a replacement for
// its tabs, settings, moderation messages, or its React navigation.
export function installCreatorNative(options, host = window) {
  const doc = host.document;
  let slot,
    pending,
    stopped = false,
    queued = false;
  const token = () => {
    try {
      return options.getToken?.() ?? host.localStorage.getItem('_a_ltk_') ?? '';
    } catch {
      return '';
    }
  };
  const language = () => /^en(?:[_-]|$)/i.test(options.getLanguage?.() || '');
  const account = () => {
    const user = options.getUser?.();
    return user?.username && Number(user.mail_status) === 1 && ['normal', '1'].includes(String(user.status ?? 'normal'))
      ? String(user.id || user.username)
      : '';
  };
  function element(tag, text, cls) {
    const e = doc.createElement(tag);
    e.className = cls;
    e.textContent = text;
    return e;
  }
  function target() {
    const m = /^\/users\/([^/]+)(?:\/[^/]+)?\/?$/.exec(host.location.pathname);
    if (!m) return;
    try {
      const username = decodeURIComponent(m[1]);
      if (!username || /[/\\?#]/.test(username) || ['settings', 'notifications', 'login', 'register'].includes(username))
        return;
      const anchor = doc.querySelector(
        '.d-md-flex.d-block.flex-wrap.justify-content-between a.h3.link-dark[href^="/users/"]'
      );
      if (!anchor || decodeURIComponent(anchor.getAttribute('href')) !== '/users/' + username) return;
      const header = anchor.closest('.d-md-flex.d-block.flex-wrap.justify-content-between');
      if (header) return { header, username };
    } catch {
      /* A partial route is not a member profile. */
    }
  }
  function valid(s) {
    return (
      !stopped &&
      slot === s &&
      s.el.isConnected &&
      s.token === token() &&
      s.actor === account() &&
      s.english === language() &&
      target()?.username === s.username
    );
  }
  async function request(s, view, data, key) {
    if (!valid(s)) throw Error('stale');
    const headers = { Accept: 'application/json' };
    if (view !== 'profile') {
      if (!s.actor || !s.token) throw Error('inactive');
      headers.Authorization = s.token.startsWith('Bearer ') ? s.token : 'Bearer ' + s.token;
    }
    if (data) Object.assign(headers, { 'Content-Type': 'application/json', 'Idempotency-Key': key, 'X-Metar-Request': '1' });
    const timer = host.setTimeout(() => s.abort.abort(), 10000);
    try {
      const res = await host.fetch(
        `/answer/api/v1/metar/creators/${view}` + (data ? '' : '?creator=' + encodeURIComponent(s.username)),
        {
          method: data ? 'POST' : 'GET',
          credentials: 'same-origin',
          redirect: 'error',
          cache: 'no-store',
          signal: s.abort.signal,
          headers,
          body: data ? JSON.stringify(data) : undefined,
        }
      );
      if (!res.ok) throw Error('unavailable');
      const result = (await res.json())?.data;
      if (!result || !valid(s)) throw Error('stale');
      return result;
    } finally {
      host.clearTimeout(timer);
    }
  }
  function clear() {
    if (!slot) return;
    slot.abort.abort();
    slot.el.remove();
    slot = undefined;
    pending = undefined;
  }
  async function paint(s) {
    const t = (zh, en) => (s.english ? en : zh);
    const profile = await request(s, 'profile').catch(() => null);
    if (!valid(s) || !profile || profile.username !== s.username) return;
    if (profile.background === 'photo' && profile.cover) {
      const image = element('img', '', 'w-100 rounded object-fit-cover');
      image.alt = '';
      image.height = 90;
      image.src = 'data:image/jpeg;base64,' + profile.cover;
      s.el.append(image);
    }
    const info = element('div', '', 'small text-secondary text-break');
    const label = () => `Lv.${profile.level} · ${profile.followers} ${t('位关注者', 'followers')}`;
    info.textContent = label();
    s.el.append(info);
    if (profile.signature) s.el.append(element('div', profile.signature, 'text-break'));
    const tools = element('div', '', 'd-flex flex-wrap align-items-center gap-2');
    const link = element('a', t('创作者主页', 'Creator profile'), 'btn btn-sm btn-outline-secondary');
    link.href = '/latest?creator=' + encodeURIComponent(s.username);
    tools.append(link);
    s.el.append(tools);
    s.el.hidden = false;
    s.el.className = 'border rounded p-3 mb-3 d-grid gap-2';
    if (!s.actor || !s.token) return;
    const state = await request(s, 'state').catch(() => null);
    if (!valid(s) || !state) return;
    if (state.self) {
      const edit = element('a', t('管理名片', 'Edit profile card'), 'btn btn-sm btn-outline-primary');
      edit.href = '/me?studio=profile';
      tools.append(edit);
      return;
    }
    const btn = element('button', '', 'btn btn-sm btn-outline-primary');
    btn.type = 'button';
    const message = element('span', '', 'small text-secondary');
    message.setAttribute('role', 'status');
    function refresh() {
      btn.textContent = state.following ? t('取消关注', 'Unfollow') : t('关注作者', 'Follow author');
      btn.setAttribute('aria-pressed', String(state.following));
    }
    refresh();
    tools.append(btn, message);
    btn.addEventListener('click', async () => {
      if (!valid(s) || btn.disabled) return;
      btn.disabled = true;
      message.textContent = '';
      try {
        pending ||= {
          key: host.crypto.randomUUID(),
          command: { op: state.following ? 'unfollow' : 'follow', creator: s.username },
        };
        const receipt = await request(s, 'command', pending.command, pending.key);
        if (!valid(s)) return;
        if (receipt.ok !== true) throw Error('unconfirmed');
        pending = undefined;
        const [next, updated] = await Promise.all([request(s, 'state'), request(s, 'profile')]);
        if (!valid(s)) return;
        state.following = next.following;
        profile.followers = updated.followers;
        info.textContent = label();
        refresh();
      } catch {
        if (valid(s)) {
          if (s.abort.signal.aborted) s.abort = new host.AbortController();
          message.textContent = t('未能核对，请重试或刷新。', 'Could not verify. Retry or reload.');
        }
      } finally {
        if (valid(s)) btn.disabled = false;
      }
    });
  }
  function render() {
    queued = false;
    if (stopped) return;
    const found = target();
    if (slot && valid(slot) && found?.header === slot.header) return;
    clear();
    if (!found) return;
    const el = element('section', '', 'd-none');
    el.dataset.creatorNative = '';
    el.hidden = true;
    slot = { ...found, el, abort: new host.AbortController(), actor: account(), token: token(), english: language() };
    found.header.after(el);
    paint(slot).catch(() => {
      /* Never replace or block native Answer UI. */
    });
  }
  function schedule() {
    if (queued || stopped) return;
    queued = true;
    host.queueMicrotask(render);
  }
  const observer = new host.MutationObserver(schedule);
  observer.observe(doc.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ['href'] });
  const unsubs = [options.subscribeUser?.(schedule), options.onLanguageChanged?.(schedule)];
  const events = ['popstate', 'storage', 'pageshow'];
  for (const e of events) host.addEventListener(e, schedule);
  schedule();
  return () => {
    stopped = true;
    observer.disconnect();
    clear();
    for (const e of events) host.removeEventListener(e, schedule);
    for (const fn of unsubs) if (typeof fn === 'function') fn();
  };
}
