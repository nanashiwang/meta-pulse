/* Preferences contain tag slugs only; Answer remains the catalog and content source. */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarTagShortcuts = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const defaults = ['gossip','wiki','cloud-asset','feeds','reading','resource','original','feedback'];
  const limit = 12;
  function clean(values) {
    if (!Array.isArray(values)) return null;
    return [...new Set(values.filter(v => typeof v === 'string' && v.length > 0 && v.length <= 100))].slice(0, limit);
  }
  function items(catalog) {
    const seen = new Set();
    return [...(catalog.categories || []), ...(catalog.tags || [])].filter(v => {
      if (!v || typeof v.slug_name !== 'string' || !v.slug_name || seen.has(v.slug_name)) return false;
      seen.add(v.slug_name);
      return true;
    });
  }
  function initial(list) {
    const known = new Set(list.map(v => v.slug_name));
    const picked = defaults.filter(v => known.has(v));
    return picked.length ? picked : list.slice(0, limit).map(v => v.slug_name);
  }
  function href(slug, order = 'active', kind = '') {
    const base = slug ? '/topic/' + encodeURIComponent(slug) : '/latest';
    const allowed = ['active','newest','recent','hot','score','unanswered','help'];
    if (!slug) allowed.push('featured');
    const params = new URLSearchParams({order:allowed.includes(order) ? order : 'active'});
    if (kind && order !== 'help' && order !== 'featured') params.set('kind',kind);
    return base + '?' + params;
  }
  function preferences(storage, owner) {
    const key = 'metar-tag-shortcuts-v1:' + encodeURIComponent(owner || 'guest');
    return {
      read() { try { return clean(JSON.parse(storage.getItem(key) || 'null')); } catch (_) { return null; } },
      write(values) {
        const next = clean(values);
        if (next === null) throw Error('invalid preference');
        storage.setItem(key, JSON.stringify(next));
        return next;
      },
    };
  }

  async function mount(node, {catalog, allTags, owner, selected = '', order = 'active', english = false, host = window}) {
    const t = (zh, en) => english ? en : zh;
    const saved = preferences({getItem:k => host.localStorage.getItem(k), setItem:(k,v) => host.localStorage.setItem(k,v)}, owner);
    const el = (tag, text, cls) => {
      const n = node.ownerDocument.createElement(tag);
      if (text !== undefined) n.textContent = text;
      if (cls) n.className = cls;
      return n;
    };
    const link = (url, text, cls = 'textlink') => {
      const a = el('a', text, cls);
      a.href = url; a.setAttribute('data-router', '');
      return a;
    };
    const button = (text, fn, cls = 'tag-shortcut-control') => {
      const b = el('button', text, cls);
      b.type = 'button'; b.onclick = fn;
      return b;
    };
    const directory = () => link('/topics', t('类别','Categories'));
    const stream = node.closest('.community-discussions')?.querySelector('[data-discussion-stream]');
    const kind = host.MetarIntents?.kind({metar_kind:stream?.dataset.kind}) || '';
    let list = [], pinned = [], disposed = false, loading, current = null;
    const name = slug => list.find(v => v.slug_name === slug)?.display_name || slug;
    const shortcut = slug => {
      const a = link(href(slug, order, kind), slug ? name(slug) : t('全部','All'), 'tag-shortcut');
      a.title = a.textContent;
      if (selected === slug) a.setAttribute('aria-current', 'page');
      return a;
    };
    const bar = el('div', undefined, 'tag-shortcuts-bar');
    const nav = el('nav', undefined, 'tag-shortcuts-track');
    nav.setAttribute('aria-label', t('按常用标签筛选帖子','Filter posts by favorite tag'));
    function renderNav() {
      // An unpinned selection belongs in this row, not in a second status row.
      const slugs = selected && !pinned.includes(selected) ? [selected, ...pinned] : pinned;
      nav.replaceChildren(shortcut(''), ...slugs.map(shortcut));
      const active = nav.querySelector('[aria-current]');
      nav.scrollLeft = Math.max(0, active.offsetLeft - (nav.clientWidth - active.offsetWidth) / 2);
    }
    function completeCatalog() {
      // Share an in-flight request; on failure the next disclosure retries.
      return loading ||= Promise.resolve().then(allTags).then(extra => {
        if (disposed || !bar.isConnected) return;
        list = items({categories:list, tags:extra});
      }).catch(error => { loading = null; throw error; });
    }
    const all = button(t('全部标签','All tags'), () => toggle(all), 'tag-shortcut-control tag-shortcuts-all');
    const edit = button('', () => toggle(edit), 'tag-shortcut-control tag-shortcuts-edit');
    edit.title = t('自定义常用标签','Customize shortcuts');
    edit.setAttribute('aria-label', edit.title);
    edit.innerHTML = '<svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h4m4 0h8M4 17h8m4 0h4"/><circle cx="10" cy="7" r="2"/><circle cx="14" cy="17" r="2"/></svg>';
    const panel = el('section');
    panel.id = 'home-shortcut-panel'; panel.hidden = true;
    for (const b of [all,edit]) {
      b.setAttribute('aria-expanded','false');
      b.setAttribute('aria-controls', panel.id);
    }
    bar.append(nav, all, edit);
    function close(focus = true) {
      if (!current) return;
      current.setAttribute('aria-expanded','false');
      if (focus) current.focus({preventScroll:true});
      panel.hidden = true; panel.replaceChildren(); current = null;
    }
    function onKey(event) {
      if (event.key === 'Escape' && current) { event.preventDefault(); close(); }
    }
    async function toggle(trigger) {
      if (current === trigger) return close();
      close(false);
      current = trigger;
      const editing = trigger === edit;
      let draft = [...pinned];
      trigger.setAttribute('aria-expanded','true');
      panel.className = editing ? 'tag-shortcuts-editor' : 'tag-shortcuts-more';
      panel.setAttribute('aria-label', editing ? edit.title : all.textContent);
      panel.hidden = false;
      const head = el('div', undefined, 'tag-shortcuts-head');
      head.append(directory(), link('/topics?view=tags',t('标签目录','Tag directory')), button(t('关闭','Close'), () => close()));
      const search = el('input');
      search.type = 'search';
      search.placeholder = editing ? t('搜索并添加标签','Find a tag to add') : t('搜索标签','Search tags');
      search.setAttribute('aria-label',search.placeholder);
      const results = el('div', undefined, editing ? 'tag-shortcuts-available-tags' : 'tag-shortcuts-grid');
      const status = el('p', t('加载标签…','Loading tags…'), 'tag-shortcuts-hint');
      status.setAttribute('role', 'status');
      const chosen = el('div', undefined, 'tag-shortcuts-chosen');
      const count = el('span');
      count.setAttribute('role', 'status');
      function showResults() {
        const q = search.value.trim().toLowerCase();
        const matches = list.filter(v => (!editing || !draft.includes(v.slug_name)) &&
          `${v.display_name || ''} ${v.slug_name}`.toLowerCase().includes(q));
        results.replaceChildren();
        for (const {slug_name:slug} of matches.slice(0, editing ? 60 : 80)) {
          if (!editing) { results.append(shortcut(slug)); continue; }
          const add = button('＋ ' + name(slug), () => {
            if (draft.length >= limit) return;
            draft.push(slug); showDraft(); search.focus({preventScroll:true});
          });
          add.disabled = draft.length >= limit; results.append(add);
        }
        if (!matches.length) results.append(el('p',t('没有匹配标签','No matching tags')));
      }
      function showDraft() {
        chosen.replaceChildren();
        count.textContent = `${draft.length} / ${limit}`;
        draft.forEach((slug, i) => {
          const chip = el('div', undefined, 'tag-shortcuts-chip');
          chip.append(el('span', name(slug)));
          for (const dir of [-1, 1, 0]) {
            const to = i + dir;
            const label = dir === 0 ? t('移除','Remove') : dir < 0 ? t('左移','Move left') : t('右移','Move right');
            const b = button(dir === 0 ? '×' : dir < 0 ? '←' : '→', () => {
              if (dir) [draft[i],draft[to]] = [draft[to],draft[i]];
              else draft.splice(i,1);
              showDraft();
              const buttons = chosen.children[Math.min(to,draft.length - 1)]?.querySelectorAll('button');
              const target = buttons?.[dir < 0 ? 0 : dir > 0 ? 1 : 2];
              (target && !target.disabled ? target : buttons?.[2] || search).focus();
            });
            b.disabled = to < 0 || to >= draft.length;
            b.setAttribute('aria-label', `${label} · ${name(slug)}`);
            chip.append(b);
          }
          chosen.append(chip);
        });
        showResults();
      }
      panel.append(head);
      let saveError = false;
      if (editing) {
        const actions = el('div', undefined, 'tag-shortcuts-actions');
        actions.append(button(t('保存','Save'), () => {
          try { pinned = saved.write(draft); renderNav(); close(); }
          catch (_) {
            saveError = true;
            status.textContent = t('保存失败，请允许站点存储后重试。','Save failed. Allow site storage and retry.');
            status.scrollIntoView({block:'nearest'});
          }
        },'btn primary'), button(t('取消','Cancel'), () => close(),'btn'),
        button(t('恢复默认','Reset'), () => { draft = initial(list); showDraft(); }), count);
        panel.append(el('p',t('最多 12 个，仅保存在本浏览器；左右箭头调整顺序。','Up to 12 shortcuts, saved in this browser. Use arrows to reorder.')), chosen, actions);
      }
      panel.append(search, status, results);
      search.oninput = showResults;
      if (editing) showDraft(); else showResults();
      panel.scrollTop = 0;
      // Keep the input and draft in place when the full directory arrives.
      try {
        await completeCatalog();
        if (disposed || !search.isConnected) return;
        if (!saveError) status.textContent = '';
        showResults();
      } catch (_) {
        if (!disposed && search.isConnected && !saveError) status.textContent = t('完整目录暂时不可用，重新打开可重试。','Some tags are unavailable. Reopen to retry.');
      }
    }
    try {
      list = items(await catalog());
      if (!node.isConnected) return () => {};
      pinned = saved.read() ?? initial(list);
      node.classList.add('tag-shortcuts'); node.replaceChildren(bar, panel);
      node.addEventListener('keydown',onKey);
      renderNav();
      if ([selected,...pinned].some(s => s && !list.some(v => v.slug_name === s))) {
        completeCatalog().then(() => { if (!disposed && bar.isConnected) renderNav(); }).catch(() => {});
      }
    } catch (_) {
      if (node.isConnected) node.replaceChildren(directory(), el('span',t('标签暂时无法加载，可继续浏览帖子。','Tags unavailable. You can still browse posts.')));
    }
    return () => { disposed = true; node.removeEventListener('keydown',onKey); };
  }
  return {clean, items, initial, href, preferences, mount};
});
