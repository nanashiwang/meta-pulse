/* No persistent achievements: progress always reflects current public content. */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarShowcase = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const achievements = [
    ['posts', 1, '初次发帖', 'First post', 'M5 19h14M5 15l1-4 9-9 4 4-9 9-5 1Z'],
    ['accepted', 1, '乐于助人', 'Helpful answer', 'M20 5H4v12h4v4l5-4h7zM8 11l2 2 5-5'],
    ['columns', 1, '专栏作者', 'Columnist', 'M3 5q5-2 9 1 4-3 9-1v14q-5-2-9 1-4-3-9-1ZM12 6v14'],
    ['projects', 1, '作品上线', 'Creator', 'm12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5M12 12v10'],
    ['accepted', 10, '解答达人', 'Ten solutions', 'm12 2 3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1z'],
    ['collections', 100, '百次收藏', '100 bookmarks', 'M6 3h12v18l-6-4-6 4zM10 8h4'],
  ];
  function progress(data, english, owner) {
    if (!data) return [];
    return achievements.flatMap(([field, goal, zh, en, path]) => {
      const count = data[field];
      if (!Number.isSafeInteger(count) || count < 0 || (!owner && count < goal)) return [];
      return [{ field, goal, earned: count >= goal, count: Math.min(goal, count), name: english ? en : zh, path }];
    });
  }
  function mount(view, { english = false } = {}) {
    const t = (cn, en) => (english ? en : cn);
    function draw(event) {
      const slot = view.querySelector('[data-creator-showcase]');
      const { username, view: mode, milestones } = event.detail || {};
      if (!slot || slot.hidden || !username || slot.dataset.username !== username || mode !== slot.dataset.view)
        return;
      const owner = mode === 'profile';
      const badges = progress(milestones, english, owner);
      const address = new URL(
        '/latest?creator=' + encodeURIComponent(username),
        view.ownerDocument.location.origin
      ).href;
      const label = t('创作里程碑', 'Milestones');
      slot.innerHTML = `<section class="cr-panel ms-panel"><div class="cr-line"><h2>${badges.length ? label : t('公开名片', 'Public profile')}</h2>
        <button type="button" class="cr-btn" data-share-creator>${t('分享主页', 'Share profile')}</button></div>
        <div class="cr-note" data-share-status role="status" hidden></div>
        ${
          badges.length
            ? `<ul aria-label="${label}">${badges
                .map(
                  (
                    b
                  ) => `<li class="${b.earned ? 'earned' : 'locked'}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="${b.path}"/></svg><span>${b.name}</span>
        ${!b.earned ? `<small>${b.count} / ${b.goal}</small>` : `<small>${t('已达成', 'Earned')}</small>`}</li>`
                )
                .join('')}</ul>`
            : ''
        }
        ${owner && badges.length ? `<p class="cr-note">${t('仅按公开内容统计。专栏需收录公开文章，采纳不含自答。隐藏成就后访客看不到里程碑。', 'Public content only. Columns need a public post; self-accepted answers do not count. Hide badges to hide milestones from visitors.')}</p>` : ''}</section>`;
      const button = slot.querySelector('[data-share-creator]'),
        status = slot.querySelector('[data-share-status]');
      button.onclick = async () => {
        const nav = view.ownerDocument.defaultView.navigator;
        try {
          if (nav.share) {
            await nav.share({ title: `METAR · ${username}`, url: address });
            return;
          }
          await nav.clipboard.writeText(address);
          status.textContent = t('主页链接已复制', 'Profile link copied');
        } catch (e) {
          if (e?.name === 'AbortError') return;
          status.textContent = address;
        }
        if (button.isConnected) status.hidden = false;
      };
    }
    view.addEventListener('metar:creator-ready', draw);
    return () => view.removeEventListener('metar:creator-ready', draw);
  }
  return { mount, progress };
});
