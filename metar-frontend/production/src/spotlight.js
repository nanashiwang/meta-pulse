/* A user's recommendations, never a claim of ownership, play history or achievement. */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarSpotlight = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const limit = 3;
  const mounted = new WeakMap();
  const validID = (id) => typeof id === 'string' && /^[1-9]\d{0,19}$/.test(id) &&
    (id.length < 20 || id <= '18446744073709551615');
  const validIDs = (ids) => Array.isArray(ids) && ids.length <= limit && ids.every(validID) && new Set(ids).size === ids.length;
  const esc = (text) => String(text).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const pictures = {
    game: 'M8 14h8m-4-4v8m14-5h.1M30 17h.1M9 6h20c6 0 7 8 8 15s-3 10-7 6l-5-5H13l-5 5c-4 4-8 1-7-6S4 6 9 6Z',
    farm: 'M19 29V15M19 21C9 22 5 17 4 10c9-1 14 2 15 11Zm0-6C20 6 25 3 34 3c-1 9-6 14-15 12ZM9 29h20',
    treasure: 'M4 14h30v15H4zm0 0V9c0-3 2-5 5-5h20c3 0 5 2 5 5v5M13 4v10M25 4v10M16 14v6h6v-6',
  };
  function clean(item) {
    if (!validID(item?.id) || typeof item.title !== 'string' || !item.title.trim()) return null;
    const cover = typeof item.cover === 'string' && /^\/uploads\/post\/[a-zA-Z0-9_-]{1,128}\.(?:png|jpe?g|webp)$/.test(item.cover) ? item.cover : '';
    const art = item.art === 'farm' || item.art === 'treasure' ? item.art : 'game';
    return { id: item.id, title: item.title, cover, art };
  }
  function cards(items) {
    if (!Array.isArray(items)) return [];
    const unique = new Map();
    for (const item of items) {
      const game = clean(item);
      if (game) unique.set(game.id, game);
    }
    return [...unique.values()];
  }
  function change(ids, action, id) {
    if (!validIDs(ids) || !validID(id)) return ids;
    const i = ids.indexOf(id);
    if (action === 'add') return ids.length < limit && i < 0 ? [...ids, id] : ids;
    if (i < 0) return ids;
    if (action === 'remove') return ids.filter(x => x !== id);
    const to = action === 'up' ? i - 1 : action === 'down' ? i + 1 : i;
    if (to === i || to < 0 || to >= ids.length) return ids;
    const result = ids.slice();
    [result[i], result[to]] = [result[to], result[i]];
    return result;
  }
  function face(item) {
    const img = item.cover ? `<img src="${item.cover}" alt="" loading="lazy" referrerpolicy="no-referrer">` : '';
    return `<span class="sp-face" data-art="${item.art}" aria-hidden="true"><svg viewBox="0 0 38 34" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linejoin="round" stroke-linecap="round"><path d="${pictures[item.art]}"/></svg>${img}</span>`;
  }
  function link(item,t) {
    return `<a data-router class="sp-link" href="/marketplace/item/${item.id}">${face(item)}<span><strong>${esc(item.title)}</strong><small>${t('集市介绍','Marketplace details')} →</small></span></a>`;
  }
  const button = (action,label,id='',disabled=false,description='') =>
    `<button type="button" data-sp="${action}" data-game="${id}"${disabled?' disabled':''}${description?` aria-label="${esc(description)}"`:''}>${label}</button>`;

  function mount(view, {answer,user,english=false}={}) {
    if (!view?.querySelector || !answer?.request) return () => {};
    mounted.get(view)?.();
    const node = view.matches?.('[data-creators]') ? view : view.querySelector('[data-creators]');
    const wall = node?.querySelector('[data-creator-showcase]');
    const mode = node?.dataset.view;
    if (!wall || !['creator','profile'].includes(mode)) return () => {};
    const studio = mode === 'profile';
    const host = node.ownerDocument.defaultView;
    const token = answer.token?.(), actor = user?.id, account = user?.username;
    const active = () => actor && account && Number(user?.mail_status)===1 && ['normal','1'].includes(String(user.status ?? 'normal'));
    if (studio && (!active() || (answer.token && !token))) return () => {};
    const t = (zh,en) => english ? en : zh;
    const slot = node.ownerDocument.createElement('section');
    slot.dataset.playerSpotlight = '';
    slot.setAttribute('aria-label',t('玩家展台','Player spotlight'));
    slot.hidden = true;
    wall.after(slot);
    const title = `<h2>${t('玩家展台','Player spotlight')}</h2>`;
    const endpoint = '/metar/spotlight/';
    let name='', epoch=0, done=false, busy=false, pending=null, blocked=false;
    let ids=[], saved=[], version=0, selected=new Map(), editing=false, picker=[], page=1, next=0, hint='';
    const sameSession = () => user?.id===actor && user?.username===account && answer.token?.()===token && (!studio || active());
    const matched = () => node.dataset.view===mode && !wall.hidden && node.dataset.username &&
      (!wall.dataset.username || node.dataset.username===wall.dataset.username) && (!studio || node.dataset.username===account);
    function clear() {
      epoch++; name=''; ids=[];saved=[];version=0;picker=[];selected.clear();pending=null;
      editing=false;busy=false;blocked=false;hint='';page=1;next=0;
      slot.hidden=true;slot.replaceChildren();
    }
    function live(seq=epoch) {
      if (done || seq!==epoch) return false;
      if (!sameSession() || !slot.isConnected || !node.contains(wall)) {stop();return false;}
      if (!matched() || name!==node.dataset.username) {clear();return false;}
      return true;
    }
    function render(message='', focus='') {
      if (!live()) return;
      const chosen = ids.map((id,i)=>{
        const item=selected.get(id);
        if (!item && !editing) return '';
        const text = item?.title || t('已不可用','Unavailable');
        const main = item ? link(item,t) : `<span class="sp-missing">${t('该游戏已不可用，请撤下。','This game is unavailable. Remove it to save.')}</span>`;
        const tools = editing ? `<div class="sp-tools">
          ${button('up','↑',id,i===0,t('上移：','Move up: ')+text)}
          ${button('down','↓',id,i===ids.length-1,t('下移：','Move down: ')+text)}
          ${button('remove',t('撤下','Remove'),id,false,t('撤下：','Remove: ')+text)}
        </div>` : '';
        return `<li>${main}${tools}</li>`;
      }).join('');
      if (!studio && !chosen) {slot.hidden=true;slot.replaceChildren();return;}
      const count = studio ? `<span class="sp-count">${ids.length} / ${limit}</span>` : '';
      const manage = studio && !editing ? button('edit',t('选择游戏','Choose games')) : '';
      const note = studio ? t('自选最多 3 款游戏，保存后公开。只展示推荐，不读取游戏数据。','Choose up to 3 games to share publicly. No gameplay data is read.') : t('这位成员推荐的游戏','Games recommended by this member');
      let controls='';
      if (editing) {
        const options=picker.map(item=>{
          const has=ids.includes(item.id);
          return `<li>${link(item,t)}${button('add',has?t('已选','Added'):t('添加','Add'),item.id,has||ids.length===limit,t('添加：','Add: ')+item.title)}</li>`;
        }).join('');
        const pager = page>1 || next ? `<div class="sp-tools">${button('prev',t('上一页','Previous'),'',page<=1)}<span>${t(`第 ${page} 页`,`Page ${page}`)}</span>${button('next',t('下一页','Next'),'',!next)}</div>` : '';
        const disableSave = ids.join()===saved.join() || ids.some(id=>!selected.has(id));
        controls=`<div class="sp-picker"><div class="sp-line"><h3>${t('从集市选择','From the marketplace')}</h3>${pager}</div>
          ${hint ? `<p>${hint}</p>` : ''}${options?`<ul>${options}</ul>`:''}</div>
          <div class="sp-tools">${button('save',t('保存展台','Save spotlight'),'',disableSave)}${button('cancel',t('取消','Cancel'))}</div>`;
      }
      const uncertain = pending && !busy;
      const recovery = uncertain || blocked ? `<div class="sp-tools">${uncertain?button('retry',t('重试原操作','Retry original change')):''}${button('reload',t('重新读取','Reload'))}</div>` : '';
      slot.innerHTML=`<div class="sp-line">${title}${count}${manage}</div><p>${note}</p>
        <div data-sp-content${busy||pending||blocked?' inert':''}>
          ${chosen?`<ol class="sp-games">${chosen}</ol>`:studio?`<p>${ids.length?t('有游戏已不可用，请重新选择。','Some games are no longer available.'):t('还没有选择游戏。','No games selected.')}</p>`:''}
          ${controls}</div><div role="status" aria-live="polite">${esc(message)}</div>${recovery}`;
      slot.hidden=false;
      slot.setAttribute('aria-busy',String(busy));
      if (focus) slot.querySelector(focus)?.focus({preventScroll:true});
    }
    async function load(message='') {
      clear();
      if (done || !matched() || !sameSession()) return;
      name=node.dataset.username;
      const seq=epoch;
      try {
        const data=await answer.request(endpoint+(studio?'studio':'profile?creator='+encodeURIComponent(name)));
        if (!live(seq) || data?.username!==name || !Array.isArray(data.items)) return;
        const games=cards(data.items).slice(0,limit);
        if (studio) {
          if (!validIDs(data.ids) || !Number.isSafeInteger(data.version) || data.version<0) return;
          saved=data.ids.slice();version=data.version;
        } else saved=games.map(item=>item.id);
        ids=saved.slice();selected=new Map(games.filter(item=>ids.includes(item.id)).map(item=>[item.id,item]));
        render(message);
      } catch (_) {
        // This optional projection must never replace the creator profile or wall.
        if (live(seq)) clear();
      }
    }
    async function catalog(number) {
      if (number<1 || number>1000) return;
      busy=true;picker=[];hint=t('正在读取集市…','Loading games…');render();
      const seq=epoch;
      try {
        const data=await answer.request(`${endpoint}games?page=${number}`);
        if (!live(seq)) return;
        if (!Array.isArray(data?.items)) throw Error('missing catalog');
        picker=cards(data.items).slice(0,24);page=number;
        next=data.next===number+1 && number<1000 ? data.next : 0;
        hint=picker.length?'':t('暂时没有可选的游戏。','No games available right now.');
      } catch (err) {
        if (!live(seq)) return;
        if (err?.status===401 || err?.status===403) {stop();return;}
        hint=t('集市暂时不可用，请稍后重试。','Marketplace unavailable. Try again later.');
      }
      busy=false;render();
    }
    async function save() {
      if (!pending) {
        if (ids.join()===saved.join() || !validIDs(ids) || ids.some(id=>!selected.has(id))) return;
        if (!host.crypto?.randomUUID) {render(t('请使用安全连接保存。','Use a secure connection to save.'));return;}
        pending={key:host.crypto.randomUUID(),body:JSON.stringify({ids,version})};
      }
      const seq=epoch;
      busy=true;render(t('正在保存…','Saving…'));
      try {
        const data=await answer.request(endpoint+'command',{method:'POST',headers:{'Content-Type':'application/json','X-Metar-Request':'1','Idempotency-Key':pending.key},body:pending.body});
        if (!live(seq)) return;
        if (data?.ok!==true || data.version!==version+1) throw Error('unconfirmed');
        return load(t('展台已保存。','Spotlight saved.'));
      } catch (err) {
        if (!live(seq)) return;
        busy=false;
        if (err?.status===401 || err?.status===403) {stop();return;}
        if (!(err?.status>=400 && err.status<500 && err.status!==408)) {
          render(t('结果尚未确认，请重试原操作或重新读取。','Save not confirmed. Retry the same change or reload.'));return;
        }
        pending=null;
        blocked=err.status===409 || err.status===422;
        render(blocked?t('展台或游戏状态已变化，请重新读取。','The spotlight or game availability changed. Reload to continue.'):t('未保存，请稍后重试。','Not saved. Please try again later.'));
      }
    }
    function click(event) {
      const b=event.target.closest('button[data-sp]');
      if (!b || !studio || b.disabled || !slot.contains(b) || !live() || busy) return;
      const {sp:action,game:id}=b.dataset;
      if (action==='reload') {void load();return;}
      if (blocked) return;
      if (pending) {if (action==='retry') void save();return;}
      if (action==='edit') {editing=true;void catalog(1);return;}
      if (!editing) return;
      if (action==='cancel') {void load();return;}
      if (action==='save') {void save();return;}
      if (action==='prev' || action==='next') {void catalog(action==='next'?next:page-1);return;}
      const changed=change(ids,action,id);
      if (changed===ids) return;
      if (action==='add') {
        const item=picker.find(v=>v.id===id);if(!item)return;
        selected.set(id,item);
      }
      ids=changed;
      const focus=action==='remove'?'[data-sp=save]':`[data-sp=remove][data-game="${id}"]`;
      render(t(`已选择 ${ids.length} 款，保存后生效。`,`${ids.length} selected. Save to publish.`),focus);
    }
    function ready(event) {
      if (event && (event.target!==node || event.detail?.view!==mode || event.detail?.username!==node.dataset.username)) return;
      if (!sameSession()) {stop();return;}
      if (!matched()) {clear();return;}
      if (name===node.dataset.username && studio && (editing || busy || pending)) return;
      void load();
    }
    function check() {
      if (!sameSession() || !node.isConnected || !node.contains(wall)) {stop();return;}
      if (!matched() || (name && name!==node.dataset.username)) clear();
    }
    function resume() {
      check();
      if (!done && !node.ownerDocument.hidden && matched() && (!studio || !name)) ready();
    }
    function imageError(event){ if (event.target.matches?.('.sp-face img')) event.target.remove(); }
    const observer=new host.MutationObserver(check);
    observer.observe(node,{attributes:true,attributeFilter:['data-username','data-view'],childList:true});
    observer.observe(wall,{attributes:true,attributeFilter:['hidden','data-username']});
    function stop(){
      if (done) return;
      done=true;observer.disconnect();clear();slot.remove();
      slot.removeEventListener('click',click);slot.removeEventListener('error',imageError,true);
      view.removeEventListener('metar:creator-ready',ready);
      host.removeEventListener('storage',check);host.removeEventListener('pageshow',resume);
      host.removeEventListener('pagehide',clear);host.removeEventListener('focus',check);
      node.ownerDocument.removeEventListener('visibilitychange',resume);
      if (mounted.get(view)===stop) mounted.delete(view);
    }
    mounted.set(view,stop);
    slot.addEventListener('click',click);slot.addEventListener('error',imageError,true);
    view.addEventListener('metar:creator-ready',ready);
    host.addEventListener('storage',check);host.addEventListener('pageshow',resume);
    host.addEventListener('pagehide',clear);host.addEventListener('focus',check);
    node.ownerDocument.addEventListener('visibilitychange',resume);
    if (matched()) ready();
    return stop;
  }
  return Object.freeze({mount, cards, change});
});
