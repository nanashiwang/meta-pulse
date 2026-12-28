/* Enhance the existing discussion DOM; routing, permissions and content stay with the shell. */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarHomeV2 = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const mounts = new WeakMap();
  const storageKey = 'metar.home.feed-mode';
  const kinds = new Set(['discussion','help','tutorial','resource','project','poll','announcement']);
  const isMode = mode => mode === 'compact' || mode === 'rich';
  let memoryMode;
  function preferredMode(host, narrow) {
    let mode = memoryMode;
    try { mode ??= host.localStorage.getItem(storageKey); } catch (_) { /* document only */ }
    return isMode(mode) ? mode : narrow ? 'compact' : 'rich';
  }
  function saveMode(host, mode) {
    if (!isMode(mode)) return;
    try { host.localStorage.setItem(storageKey,mode); memoryMode = undefined; }
    catch (_) { memoryMode = mode; }
  }

  const paths = {
    compact:'M4 5h16M4 12h16M4 19h16',
    rich:'M3 5h7v6H3zM14 6h7M14 10h7M3 15h18M3 19h12',
    views:'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z',
    replies:'M10 6 3 12l7 6v-4c5 0 8 1 11 5-1-7-4-10-11-10Z',
    comments:'M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-9l-5 3v-3a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM8 9h8M8 13h5',
    tutorial:'M12 6C8 3 5 4 2 5v14c3-1 6-2 10 1 4-3 7-2 10-1V5c-3-1-6-2-10 1Zm0 0v14',
    resource:'M3 5h7l2 3h9v11H3zM3 10h18',
    project:'m12 2 9 5v10l-9 5-9-5zM3 7l9 5 9-5M12 12v10',
    poll:'M4 20h16M6 16V9m6 7V4m6 12v-5',
    help:'M9 8a3 3 0 1 1 5 2c-2 1-2 2-2 3m0 3v.5M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0Z',
    announcement:'m3 10 16-5v14L3 14zM7 16l1 5h3l-1-4',
  };
  const icon = name => `<svg class="ico home-glyph" viewBox="0 0 24 24" aria-hidden="true"><path d="${paths[name]}"/></svg>`;

  function mount(view, {english = false} = {}) {
    if (!view) return () => {};
    mounts.get(view)?.();
    const home = view.querySelector('.community-discussions');
    const toolbar = home?.querySelector('.discussion-toolbar');
    const tabs = toolbar?.querySelector('.discussion-tabs');
    const list = home?.querySelector('[data-discussion-stream] .discussion-list');
    if (!list || !tabs) return () => {};
    const doc = view.ownerDocument, host = doc.defaultView;
    const t = (zh,en) => english ? en : zh;
    const narrow = host.matchMedia('(max-width: 900px)');
    const events = new AbortController();
    const listen = (target, type, fn, capture = false) => target.addEventListener(type,fn,{capture, signal:events.signal});
    home.classList.add('home-v2');

    // Only the direct sort links scroll. An overflow ancestor would clip the
    // two native details menus (including the follow management controls).
    const track = doc.createElement('div');
    track.className = 'home-orders';
    track.append(...tabs.querySelectorAll(':scope > a.discussion-tab'));
    tabs.prepend(track);
    const menus = [...tabs.querySelectorAll('details.discussion-more')];
    const more = tabs.querySelector('.discussion-more:not(.home-following) > div');
    const shortcuts = [];
    if (more) {
      for (const [url,label] of [['/topics',t('类别','Categories')],['/pulse','Pulse'],['/search',t('搜索','Search')]]) {
        if (more.querySelector(`a[href="${url}"]`)) continue;
        const a = doc.createElement('a');
        a.href = url; a.dataset.router = ''; a.className = 'home-mobile-route'; a.textContent = label;
        shortcuts.push(a);
      }
      more.prepend(...shortcuts);
    }
    const closeOutside = event => {
      for (const menu of menus) if (menu.open && !menu.contains(event.target)) menu.open = false;
    };
    function clearMenuPosition(menu) {
      menu.classList.remove('home-menu-up');
      menu.style.removeProperty('--menu-room');
      menu.style.removeProperty('--menu-right');
    }
    // The toolbar moves when the ad or chat opens. Leave the fixed header and
    // the entire safe-area bottom bar out of the menu's scrollable viewport.
    function fitMenu() {
      const menu = menus.find(item => item.open);
      if (!menu) return;
      const anchor = menu.getBoundingClientRect();
      const popup = menu.querySelector(':scope > div');
      const top = doc.querySelector('.topbar')?.getBoundingClientRect().bottom || 0;
      const bottom = doc.querySelector('.mobile-bottom')?.getBoundingClientRect().top || host.innerHeight;
      const above = anchor.top - top, below = bottom - anchor.bottom;
      const up = below < Math.min(300, above);
      const room = Math.max(0, Math.floor((up ? above : below) - 8));
      const edge = Math.min(doc.documentElement.clientWidth - 8, Math.max(popup.offsetWidth + 8,anchor.right));
      menu.classList.toggle('home-menu-up',up);
      menu.style.setProperty('--menu-room',room + 'px');
      menu.style.setProperty('--menu-right',(anchor.right - edge) + 'px');
    }
    for (const menu of menus) listen(menu, 'toggle', () => {
      if (!menu.open) return clearMenuPosition(menu);
      for (const other of menus) if (other !== menu) other.open = false;
      const panel = menu.querySelector(':scope > div');
      if (!panel.contains(doc.activeElement)) panel.scrollTop = 0;
      fitMenu();
    });
    listen(host,'resize',fitMenu);
    listen(host,'scroll',fitMenu);
    listen(doc, 'click', closeOutside);
    listen(doc, 'focusin', closeOutside);
    listen(tabs, 'keydown', event => {
      if (event.key !== 'Escape') return;
      for (const menu of menus) if (menu.open) {
        menu.open = false;
        menu.querySelector('summary').focus({preventScroll:true});
      }
    });

    // Reuse the native ask destination, including the tag selected on /topic/… .
    const compose = doc.querySelector('.mobile-bottom .mobile-compose');
    const ask = toolbar.querySelector(':scope > a.btn.primary');
    const original = compose?.getAttribute('href');
    if (compose && ask) {
      compose.setAttribute('href',ask.getAttribute('href'));
      home.classList.add('home-has-compose');
    }
    const controls = doc.createElement('div');
    controls.className = 'home-density';
    controls.setAttribute('role','group');
    controls.setAttribute('aria-label', t('信息流显示方式','Feed layout'));
    const toggle = doc.createElement('button');
    toggle.type = 'button'; toggle.className = 'home-density-toggle';
    controls.append(toggle);
    function apply(mode) {
      home.dataset.feedMode = mode;
      for (const button of controls.querySelectorAll('[data-mode]')) button.setAttribute('aria-pressed',String(button.dataset.mode === mode));
      const compact = mode === 'compact';
      toggle.setAttribute('aria-pressed',String(!compact));
      toggle.title = compact ? t('切换到丰富模式','Switch to rich view') : t('切换到紧凑模式','Switch to compact view');
      toggle.setAttribute('aria-label',toggle.title);
      toggle.innerHTML = icon(compact ? 'rich' : 'compact') + (compact ? t('丰富','Rich') : t('紧凑','Compact'));
    }
    function choose(mode) { apply(mode); saveMode(host,mode); }
    listen(toggle,'click',() => choose(home.dataset.feedMode === 'rich' ? 'compact' : 'rich'));
    for (const [mode,label] of [['compact',t('紧凑','Compact')],['rich',t('丰富','Rich')]]) {
      const b = doc.createElement('button');
      b.type = 'button'; b.dataset.mode = mode;
      b.title = t(`${label}模式`,`${label} view`);
      b.setAttribute('aria-label',b.title);
      b.innerHTML = icon(mode) + `<span>${label}</span>`;
      listen(b,'click',() => choose(mode));
      controls.append(b);
    }
    tabs.after(controls);
    apply(preferredMode(host,narrow.matches));
    listen(narrow,'change',() => apply(preferredMode(host,narrow.matches)));
    function revealSelection() {
      const active = track.querySelector('.active');
      if (!active) return;
      if (active.offsetLeft < track.scrollLeft) track.scrollLeft = active.offsetLeft;
      else if (active.offsetLeft + active.offsetWidth > track.scrollLeft + track.clientWidth) {
        track.scrollLeft = active.offsetLeft + active.offsetWidth - track.clientWidth;
      }
    }
    revealSelection();
    const size = host.ResizeObserver && new host.ResizeObserver(entries => {
      if (entries.some(entry => entry.target === track)) revealSelection();
      fitMenu();
    });
    size?.observe(track);
    size?.observe(home);

    // Keep this outside the stream's row/scroll bookkeeping. Append in feed
    // order, never rebuild from viewport intersections as the reader scrolls.
    const creators = doc.createElement('nav');
    creators.className = 'home-creators';
    creators.setAttribute('aria-label',t('本页创作者','Authors in this feed'));
    toolbar.after(creators);
    const profiles = new Set();
    function addCreator(row) {
      if (profiles.size >= 12 || row.hidden || row.parentElement !== list) return;
      const author = row.querySelector('.home-byline a.home-author');
      if (!author || profiles.has(author.href)) return;
      profiles.add(author.href);
      const link = author.cloneNode(true);
      link.className = 'home-creator';
      link.title = author.querySelector('b').textContent;
      link.setAttribute('aria-label',link.title);
      link.querySelector('.metar-exp-badge')?.remove();
      creators.append(link);
    }
    const counters = [['view','views'],['reply','replies'],['comment','comments']];
    function decorate(row) {
      if (!row.matches?.('article.discussion-row')) return;
      addCreator(row);
      for (const [type,glyph] of counters) {
        const counter = row.querySelector(`.discussion-${type}-count`);
        if (counter && !counter.querySelector('svg')) counter.insertAdjacentHTML('afterbegin',icon(glyph));
      }
      if (!kinds.has(row.dataset.kind)) row.dataset.kind = 'discussion';
      const badge = row.querySelector('.discussion-kind');
      if (badge && paths[row.dataset.kind] && !badge.querySelector('svg')) badge.insertAdjacentHTML('afterbegin',icon(row.dataset.kind));
      if (!row.hasAttribute('data-cover')) return;
      // Reuse the same public upload allowlist as questionRow, even for later batches.
      const src = host.MetarIntents?.thumbnail?.({metar_thumbnail:row.dataset.cover});
      const title = row.querySelector('.discussion-title');
      if (!src || !title) { delete row.dataset.cover; return; }
      if (title.querySelector('.home-cover')) return;
      const image = doc.createElement('img');
      image.className = 'home-cover'; image.alt = ''; image.width = 940; image.height = 400;
      image.loading = 'lazy'; image.decoding = 'async'; image.referrerPolicy = 'no-referrer';
      image.src = src;
      title.append(image);
    }
    listen(list,'error',event => {
      if (!event.target.matches?.('img.home-cover')) return;
      const row = event.target.closest('.discussion-row');
      event.target.remove();
      if (row) delete row.dataset.cover;
    }, true);
    for (const row of list.children) decorate(row);
    // Observe only new direct rows, not growth/avatar enhancements or chat traffic.
    const observer = typeof host.MutationObserver === 'function' ? new host.MutationObserver(changes => {
      if (changes.some(change => change.removedNodes.length)) {
        creators.replaceChildren(); profiles.clear();
        for (const row of list.children) addCreator(row);
      }
      for (const change of changes) for (const row of change.addedNodes) decorate(row);
    }) : null;
    observer?.observe(list,{childList:true});
    function cleanup() {
      if (events.signal.aborted) return;
      events.abort(); observer?.disconnect(); size?.disconnect();
      mounts.delete(view);
      controls.remove(); creators.remove(); shortcuts.forEach(a => a.remove());
      menus.forEach(clearMenuPosition);
      track.replaceWith(...track.children);
      if (compose && ask && compose.getAttribute('href') === ask.getAttribute('href')) {
        if (original == null) compose.removeAttribute('href'); else compose.setAttribute('href',original);
      }
      home.classList.remove('home-v2','home-has-compose');
      delete home.dataset.feedMode;
      list.querySelectorAll('.home-cover,.home-glyph').forEach(el => el.remove());
    }
    mounts.set(view,cleanup);
    return cleanup;
  }
  return {mount,preferredMode,saveMode};
});
