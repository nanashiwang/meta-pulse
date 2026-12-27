/* A member-only preview of the native Answer inbox and opt-in lobby updates.
   Only the toast preference persists. The inbox page remains the fallback. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.MetarNotices = factory();
})(typeof window === 'undefined' ? globalThis : window, () => {
  'use strict';
  const valid = (id) => !!id && String(id) !== '0' && /^[A-Za-z0-9]{1,64}$/.test(id);
  const kind = (item) =>
    String(item.notification_kind || '').replace(/^notification\.action\./, '');
  const alertable = (item) =>
    !item.is_read &&
    (item.chat
      ? ['reply', 'mention'].includes(item.kind)
      : [
          'answer_the_question',
          'comment_question',
          'comment_answer',
          'reply_to_you',
          'mention_you',
          'accept_answer',
        ].includes(kind(item)));
  function destination(item) {
    const fallback = '/me/notifications';
    if (item.chat)
      return valid(item.question_id) && Number.isSafeInteger(item.seq)
        ? `/questions/${item.question_id}?chatMessage=${item.seq}`
        : fallback;
    const ref = item.object_info || {},
      map = ref.object_map || {};
    const q = ref.object_type === 'question' ? ref.object_id : map.question;
    if (!valid(q)) return fallback;
    const a = ref.object_type === 'answer' ? ref.object_id : map.answer;
    const c = ref.object_type === 'comment' ? map.comment || ref.object_id : null;
    return '/questions/' + q + (valid(a) ? '/' + a : '') + (valid(c) ? '?commentId=' + c : '');
  }
  function combine(rows) {
    const likes = new Map(),
      result = [];
    for (const item of rows) {
      const like = kind(item).startsWith('up_voted_');
      const url = destination(item);
      const group = like && likes.get(url);
      if (group) {
        group.entries.push(item);
        group.is_read = group.is_read && item.is_read;
      } else {
        const row = { ...item, url, entries: [item] };
        result.push(row);
        if (like && url !== '/me/notifications') likes.set(url, row);
      }
    }
    return result.sort((a, b) => b.update_time - a.update_time);
  }
  const bell = '.account-notifications, .mobile-bottom a[href="/me/notifications"]';
  function mount({ api, user, current, english, esc, time }) {
    const events = new AbortController();
    const on = (el, event, fn, capture = false) =>
      el.addEventListener(event, fn, { signal: events.signal, capture });
    const active = () => !events.signal.aborted && current();
    const t = (zh, en) => (english ? en : zh);
    const key = 'metar.notice.quiet.' + user;
    let quiet = false;
    try {
      quiet = localStorage.getItem(key) === '1';
    } catch (_) {
      /* session only */
    }
    const labels = {
      all: t('全部', 'All'),
      replies: t('回复我的', 'Replies'),
      mentions: t('提及我', 'Mentions'),
      likes: t('点赞', 'Likes'),
      chat: t('相关聊天', 'Chat'),
    };
    const chatLabel = {
      mention: t('在聊天中提到了你', 'mentioned you in chat'),
      share: t('分享了你的帖子', 'shared your post'),
      reply: t('在聊天中回复了你', 'replied in chat'),
      watch: t('参与了你订阅的讨论', 'joined a discussion you follow'),
    };
    let inbox,
      topics = [],
      topicCount = 0,
      timer,
      toastTimer,
      panel,
      toast,
      trigger,
      filter = 'all',
      revision = 0,
      cycle = 0;
    const tabId = 'metar-notice-preview';
    const put = (path, body) =>
      api.request(path, {
        method: 'PUT',
        keepalive: true,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
    const readTopic = (seq, id) =>
      api.request('/metar/chat/command', {
        method: 'POST',
        keepalive: true,
        headers: { 'Content-Type': 'application/json', 'Idempotency-Key': crypto.randomUUID() },
        body: JSON.stringify({ op: 'read_topic', room_id: 'lobby', seq, question_id: id }),
      });
    function badges() {
      const total = (inbox || 0) + topicCount;
      document.querySelectorAll(bell).forEach((el) => {
        const badge = el.querySelector('[data-account-unread]');
        if (!badge) return;
        badge.hidden = !total;
        badge.textContent = total > 99 ? '99+' : total ? String(total) : '';
        el.setAttribute('aria-expanded', String(!!panel && el === trigger));
        el.setAttribute('aria-haspopup', 'dialog');
        el.setAttribute(
          'aria-label',
          t('消息通知', 'Notifications') + (total ? ' · ' + total : ''),
        );
      });
    }
    function dismiss() {
      clearTimeout(toastTimer);
      toast?.remove();
      toast = null;
    }
    function close(restore = false) {
      revision++;
      panel?.remove();
      panel = null;
      trigger?.setAttribute('aria-expanded', 'false');
      if (restore) trigger?.focus();
      trigger = null;
    }
    function entry(row) {
      const link = document.createElement('a');
      link.className = 'notice-row' + (row.is_read ? '' : ' is-new');
      link.href = row.url;
      const who = row.chat ? row.sender : row.user_info?.display_name || t('社区成员', 'Member');
      const action = row.chat
        ? chatLabel[row.kind]
        : row.entries.length > 1
          ? t(
              `等人点赞了你的内容（${row.entries.length}）`,
              `and others liked your post (${row.entries.length})`,
            )
          : row.notification_action;
      const ref = row.object_info || {},
        data = ref.object_map || {};
      const text = data.comment_preview || data.answer_preview;
      link.innerHTML = `<span class="notice-actor"><strong>${esc(who)}</strong> ${esc(action || '')}</span><time>${esc(time(row.update_time))}</time><span class="notice-title">${esc(row.chat ? row.title : ref.title || '')}</span>${text ? `<span class="notice-quote">${esc(text)}</span>` : ''}`;
      link.addEventListener('click', () => {
        const work = row.entries
          .filter((m) => !m.is_read)
          .map((m) =>
            m.chat
              ? readTopic(m.through_seq || m.seq, m.question_id)
              : put('/notification/read/state', { id: m.id }),
          );
        Promise.allSettled(work).then(() => {
          if (active() && !document.hidden) refresh(true);
        });
        close();
        dismiss();
      });
      return link;
    }
    function preview(item) {
      if (quiet || !item || panel || document.hidden || !active()) return;
      dismiss();
      toast = document.createElement('aside');
      toast.className = 'notice-toast';
      toast.setAttribute('role', 'status');
      toast.innerHTML = `<button aria-label="${t('关闭', 'Close')}">×</button>`;
      toast.querySelector('button').onclick = dismiss;
      toast.append(entry(item));
      document.body.append(toast);
      toastTimer = setTimeout(dismiss, 6500);
    }
    function chatList() {
      const box = document.querySelector('[data-topic-notices]');
      if (!box || box.contains(document.activeElement)) return;
      box.hidden = !topics.length;
      box.replaceChildren();
      if (topics.length) {
        const title = document.createElement('strong');
        title.textContent = labels.chat + ' · ' + topicCount;
        box.append(title, ...combine(topics).map(entry));
      }
    }
    async function fetchRows(name) {
      if (name === 'chat') return [];
      const data = await api.request(
        '/notification/page?type=inbox&page=1&page_size=12&inbox_type=' + name,
      );
      return Array.isArray(data?.list) ? data.list : [];
    }
    async function render() {
      if (!panel) return;
      const version = ++revision;
      const list = panel.querySelector('.notice-list');
      panel
        .querySelectorAll('[data-notice-filter]')
        .forEach((button) =>
          button.setAttribute('aria-pressed', String(button.dataset.noticeFilter === filter)),
        );
      list.textContent = t('正在加载…', 'Loading…');
      let items = [],
        failed = false;
      try {
        items = await fetchRows(filter);
      } catch (_) {
        failed = true;
      }
      if (version !== revision || !active()) return;
      const linked = topics.filter(
        (m) =>
          filter === 'all' ||
          filter === 'chat' ||
          (filter === 'mentions' && m.kind === 'mention') ||
          (filter === 'replies' && m.kind === 'reply'),
      );
      const rows = combine([...items, ...linked]);
      list.replaceChildren(...rows.slice(0, filter === 'chat' ? 20 : 10).map(entry));
      if (!rows.length || failed) {
        const empty = document.createElement('p');
        empty.textContent = failed
          ? t(
              '通知加载失败，可打开完整消息。',
              'Could not load inbox. Open all notifications below.',
            )
          : t('暂无消息', 'No notifications');
        list.append(empty);
      }
    }
    async function refresh(silent = false) {
      clearTimeout(timer);
      if (!active() || document.hidden) return;
      const run = ++cycle;
      const previous = inbox,
        last = topics[0]?.through_seq || topics[0]?.seq || 0;
      const oldTopics = topics;
      try {
        const [status, related] = await Promise.allSettled([
          api.request('/notification/status?unread=1'),
          api.request('/metar/chat/topic-notices'),
        ]);
        if (!active() || run !== cycle || document.hidden) return;
        if ([401, 403].includes(status.reason?.status)) {
          dispose();
          return;
        }
        if (status.status === 'fulfilled') inbox = Math.max(0, Number(status.value?.inbox) || 0);
        if (related.status === 'rejected') {
          topics = [];
          topicCount = 0;
        }
        if (related.status === 'fulfilled') {
          topics = (related.value?.items || []).map((m) => ({
            ...m,
            chat: true,
            update_time: m.created_at,
          }));
          topicCount = Number(related.value?.count) || 0;
        }
        badges();
        chatList();
        const fresh = topics.filter((m) => m.seq > last);
        if (
          panel &&
          (silent ||
            oldTopics.length !== topics.length ||
            topics.some((m, i) => m.seq !== oldTopics[i]?.seq) ||
            previous !== inbox)
        )
          await render();
        if (
          !silent &&
          previous !== undefined &&
          !quiet &&
          !panel &&
          (previous < inbox || fresh.length)
        ) {
          const rows = previous < inbox ? (await fetchRows('all')).slice(0, inbox - previous) : [];
          if (active() && run === cycle) preview(combine([...fresh, ...rows]).find(alertable));
        }
      } catch (_) {
        /* The full inbox and content navigation remain available. */
      } finally {
        if (active() && !document.hidden && run === cycle) timer = setTimeout(refresh, 20000);
      }
    }
    async function clearAll(button) {
      button.disabled = true;
      try {
        const tasks = [put('/notification/read/state/all', { type: 'inbox' })];
        if (topics.length) tasks.push(readTopic(topics[0].through_seq || topics[0].seq));
        await Promise.all(tasks);
        if (active()) await refresh(true);
      } catch (_) {
        button.textContent = t('重试', 'Retry');
      } finally {
        button.disabled = false;
      }
    }
    function position() {
      if (!panel) return;
      const rect = trigger.getBoundingClientRect();
      panel.style.setProperty('--notice-right', Math.max(12, innerWidth - rect.right) + 'px');
      panel.style.setProperty('--notice-top', Math.max(8, rect.bottom + 10) + 'px');
    }
    function open(el) {
      dismiss();
      trigger = el;
      filter = 'all';
      panel = document.createElement('section');
      panel.id = tabId;
      panel.className = 'notice-panel';
      panel.setAttribute('role', 'dialog');
      panel.setAttribute('aria-label', t('消息通知', 'Notifications'));
      panel.innerHTML = `<div class="notice-head"><strong>${t('消息通知', 'Notifications')}</strong><button data-read-all>${t('全部已读', 'Mark all read')}</button><button data-close aria-label="${t('关闭', 'Close')}">×</button></div>
        <div class="notice-filters">${Object.entries(labels)
          .map(([value, label]) => `<button data-notice-filter="${value}">${label}</button>`)
          .join('')}</div>
        <div class="notice-list" aria-live="polite"></div>
        <footer><label><input type="checkbox" ${quiet ? '' : 'checked'} /> ${t('实时提示', 'Live alerts')}</label><a href="/me/notifications" data-router>${t('查看全部消息 →', 'All notifications →')}</a></footer>`;
      document.body.append(panel);
      position();
      badges();
      panel.querySelector('[data-close]').onclick = () => close(true);
      panel.querySelector('[data-read-all]').onclick = (e) => clearAll(e.currentTarget);
      panel.querySelector('input').onchange = (e) => {
        quiet = !e.target.checked;
        try {
          localStorage.setItem(key, quiet ? '1' : '0');
        } catch (_) {
          /* session only */
        }
      };
      panel.querySelectorAll('[data-notice-filter]').forEach(
        (btn) =>
          (btn.onclick = () => {
            filter = btn.dataset.noticeFilter;
            render();
          }),
      );
      panel.querySelector('footer a').onclick = () => close();
      panel.querySelector('[data-notice-filter]').focus();
      render();
    }
    function dispose() {
      cycle++;
      events.abort();
      clearTimeout(timer);
      close();
      dismiss();
      document.querySelectorAll('[data-account-unread]').forEach((dot) => {
        dot.hidden = true;
        dot.textContent = '';
      });
      document.querySelector('[data-topic-notices]')?.replaceChildren();
    }
    on(
      document,
      'click',
      (event) => {
        if (
          !active() ||
          event.button ||
          event.ctrlKey ||
          event.metaKey ||
          event.shiftKey ||
          event.altKey
        )
          return;
        const el = event.target.closest(bell);
        if (el) {
          event.preventDefault();
          if (panel) close(true);
          else open(el);
        } else if (panel && !panel.contains(event.target)) close();
      },
      true,
    );
    on(document, 'keydown', (e) => {
      if (e.key === 'Escape' && panel) close(true);
    });
    on(window, 'popstate', () => close());
    on(window, 'resize', position);
    on(document, 'visibilitychange', () => {
      if (document.hidden) {
        cycle++;
        clearTimeout(timer);
        dismiss();
        close();
      } else refresh(true);
    });
    refresh(true);
    return { dispose, refresh, chatList, badges };
  }
  return { mount, combine, destination, alertable };
});
