/* The progress line is visual only. One explicit bookmark per account and tab;
   no post text, labels, credentials, timers, server requests or activity reports. */
export function readingProgress(top, bottom, viewport, inset = 0) {
  if (![top,bottom,viewport,inset].every(Number.isFinite) || bottom <= top || viewport <= inset) return 0;
  if (bottom <= viewport) return 1;
  const distance = bottom - top - (viewport - inset);
  return distance > 0 ? Math.max(0,Math.min(1,(inset-top)/distance)) : 0;
}

const validID = id => typeof id === 'string' && /^[a-zA-Z0-9]{1,64}$/.test(id) && !/^0+$/.test(id);
const validPercent = value => Number.isInteger(value) && value > 0 && value < 100;
function questionID(path) {
  const id = /^\/questions\/([a-zA-Z0-9]+)(?:\/|$)/.exec(path)?.[1];
  return validID(id) && !/^(?:ask|add|edit|linked)$/i.test(id) ? id : '';
}

// A second path segment can be an answer ID. A query may select a comment.
// Keep the line, but never offer or consume a position on a targeted link.
export function resumePost({pathname, search, hash}) {
  const id = questionID(pathname);
  return id && !hash && !search && (pathname === `/questions/${id}` || pathname === `/questions/${id}/`) ? id : '';
}

export function readingMark(raw) {
  if (typeof raw !== 'string' || raw.length > 128) return null;
  try {
    const data = JSON.parse(raw);
    if (validID(data?.id) && validPercent(data.percent) && Object.keys(data).length === 2) {
      return {id:data.id, percent:data.percent};
    }
  } catch (_) { /* Ignore malformed tab state. */ }
  return null;
}

// Inverse of readingProgress using the *current* body and sticky header, not
// the document height, the answer section or a historical scrollY value.
export function resumeOffset(top, bottom, viewport, inset, percent) {
  const distance = bottom - top - (viewport - inset);
  if (![top,bottom,viewport,inset].every(Number.isFinite) || !validPercent(percent) ||
      viewport <= inset || distance <= 0) return null;
  return top - inset + distance * percent / 100;
}

// The host supplies only the stable Answer account ID. An uninitialized or
// signed-out host still gets the original progress line and no storage access.
export function installReadingProgress(host = window, {getUserId, subscribeUser} = {}) {
  if (host.__metarReadingProgress) return host.__metarReadingProgress.dispose;
  const doc = host.document;
  let article, header, bar, fill, frame = 0, disposed = false, suspended = false;
  let boundPost = '', visit = null, controls = null;
  let returning = host.performance?.getEntriesByType?.('navigation')?.[0]?.type === 'back_forward'
    ? host.location.pathname : '';
  const resize = host.ResizeObserver ? new host.ResizeObserver(schedule) : null;
  const english = () => /^en(?:[_-]|$)/i.test(doc.documentElement.lang);
  const t = (zh,en) => english() ? en : zh;
  function account() {
    try {
      const raw = getUserId?.();
      const id = Number.isSafeInteger(raw) && raw > 0 ? String(raw) : raw;
      return validID(id) && !/^(?:anonymous|guest|null|undefined)$/i.test(id) ? id : '';
    } catch (_) { return ''; }
  }
  function locate() {
    if (!questionID(host.location.pathname)) return null;
    const heading = doc.querySelector('.questionDetailPage .page-main h1');
    return heading?.parentElement?.querySelector('article.fmt') || null;
  }
  function geometry() {
    if (!article?.isConnected || !article.getClientRects().length) return null;
    const {top,bottom} = article.getBoundingClientRect(), viewport = host.innerHeight;
    const inset = Math.max(0,Math.min(viewport,header?.getBoundingClientRect().bottom || 0));
    const value = readingProgress(top,bottom,viewport,inset);
    return {top,bottom,viewport,inset,value,percent:Math.round(value * 100),
      long:viewport > inset && bottom-top >= (viewport-inset)*1.5};
  }
  function reset() {
    controls?.root.remove(); controls = visit = null;
  }
  function read(key) {
    // Distinguish an unavailable store from a successfully read empty slot.
    try { return readingMark(host.sessionStorage.getItem(key)); } catch (_) { return undefined; }
  }
  function openVisit(owner, id) {
    const key = 'metar.reading.v1:' + owner;
    const mark = read(key);
    return {owner,id,key,mark,offer:!returning && !host.scrollY && mark?.id===id,
      dismissed:false, failed:false, lastY:host.scrollY, lastValue:null};
  }
  function valid(state) {
    return !disposed && !suspended && state === visit && state.owner === account() &&
      state.id === resumePost(host.location) && state.id === boundPost && article === locate();
  }
  function clearMark(state) {
    // A cached page must never clear a newer bookmark for another post.
    const stored = read(state.key);
    if (stored === undefined) { state.failed = true; return; }
    if (stored?.id !== state.id || stored.percent !== state.mark?.percent) {
      state.mark = stored;
      return;
    }
    try { host.sessionStorage.removeItem(state.key); state.mark = null; }
    catch (_) { state.failed = true; }
  }
  function act(state, action) {
    if (!valid(state)) { schedule(); return; }
    const g = geometry();
    if (!g?.long || g.value === 1) return;
    state.failed = false;
    if (action === 'resume') {
      const mark = read(state.key);
      if (mark === undefined) { state.failed = true; schedule(); return; }
      if (!state.offer || mark?.id !== state.id || mark.percent !== state.mark?.percent || host.scrollY > 0) {
        state.offer = false; state.mark = mark; schedule(); return;
      }
      const offset = resumeOffset(g.top,g.bottom,g.viewport,g.inset,mark.percent);
      if (offset === null) return;
      state.offer = false;
      host.scrollBy({top:offset,behavior:'instant'});
    } else if (action === 'save' && validPercent(g.percent)) {
      const mark = {id:state.id,percent:g.percent};
      try {
        host.sessionStorage.setItem(state.key,JSON.stringify(mark));
        state.mark = mark; state.offer = false;
      } catch (_) { state.failed = true; }
    } else if (action === 'clear') {
      state.offer = false; clearMark(state);
    } else if (action === 'ignore') {
      state.offer = false;
    } else if (action === 'hide') {
      state.dismissed = true;
    }
    schedule();
  }
  function makeControls(state) {
    // Outside React and article.fmt: no layout shift, extra reader excerpts or
    // changes to the measured length. Native buttons use the site's focus ring.
    const root = doc.createElement('div');
    root.id = 'metar-reading-resume';
    root.setAttribute('role','group');
    Object.assign(root.style, {
      position:'fixed', zIndex:'1019', bottom:'calc(12px + env(safe-area-inset-bottom, 0px))',
      right:'max(10px, env(safe-area-inset-right, 0px))', maxWidth:'calc(100% - 20px)',
      alignItems:'center', justifyContent:'center', flexWrap:'wrap', gap:'3px',
      boxSizing:'border-box', padding:'4px', border:'1px solid var(--metar-border)',
      background:'var(--metar-surface)',color:'var(--metar-text)', borderRadius:'12px',
      boxShadow:'0 4px 18px #12281b1c', fontSize:'13px',
    });
    const status = doc.createElement('span');
    status.setAttribute('role','status'); root.append(status);
    const buttons = {};
    for (const action of ['resume','save','ignore','clear','hide']) {
      const button = doc.createElement('button');
      button.type = 'button'; button.dataset.readingAction = action;
      button.className = 'btn btn-sm ' + (action === 'resume' ? 'btn-primary' : 'btn-link');
      Object.assign(button.style,{minHeight:'38px', minWidth:'36px',padding:'5px 8px',fontSize:'13px',
        textDecoration:'none',color:action === 'resume' ? 'var(--metar-on-primary)' : 'var(--metar-primary)'});
      button.addEventListener('click',()=>act(state,action));
      buttons[action] = button; root.append(button);
    }
    doc.body.append(root);
    return {root,status,buttons};
  }
  function render(g) {
    const state = visit;
    const show = (state.offer || validPercent(g.percent) || state.failed) &&
      !state.dismissed && g.long && g.value < 1 && g.viewport > 220;
    if (!show) {
      if (controls && !controls.root.hidden) {
        controls.root.style.display = 'none'; controls.root.hidden = true;
      }
      return;
    }
    controls ||= makeControls(state);
    const {root,buttons,status} = controls;
    const marked = state.mark?.id === state.id;
    const savedHere = marked && state.mark.percent === g.percent;
    const text = (node,value) => { if (node.textContent !== value) node.textContent = value; };
    const button = (action,visible,label) => {
      const b = buttons[action];
      if (b.hidden !== !visible) b.hidden = !visible;
      if (visible) text(b,label);
    };
    const label = t('本标签页稍后续读，仅保留一个位置','Read later in this tab · one saved position');
    if (root.getAttribute('aria-label') !== label) root.setAttribute('aria-label',label);
    button('resume',state.offer,t('继续上次阅读','Continue reading') + ` · ${state.mark?.percent}%`);
    button('ignore',state.offer,t('忽略','Ignore'));
    button('save',!state.offer && !savedHere && validPercent(g.percent),
      state.mark ? t('更新阅读位置','Update position') : t('保存阅读位置','Save position'));
    if (buttons.save.title !== label) buttons.save.title = label;
    button('clear',marked,t('清除','Clear'));
    button('hide',!state.offer,'×');
    const hideLabel = t('本次不再提示','Hide for this visit');
    if (buttons.hide.getAttribute('aria-label') !== hideLabel) buttons.hide.setAttribute('aria-label',hideLabel);
    text(status,state.failed ? t('无法修改本页签记录','Tab storage unavailable') :
      savedHere ? t('已保存至本标签页','Saved in this tab') + ` · ${g.percent}%` : '');
    if (root.hidden) root.hidden = false;
    if (root.style.display !== 'flex') root.style.display = 'flex';
  }
  function updateBookmark(g) {
    const id = resumePost(host.location);
    if (!id || id !== boundPost) { reset(); return; }
    const owner = account();
    if (!owner) { reset(); return; }
    if (visit?.owner !== owner || visit.id !== id) { reset(); visit = openVisit(owner,id); }
    const moved = host.scrollY !== visit.lastY;
    // Returning to a scrolled document or deliberately starting to scroll wins
    // over the suggestion. A direct jump to an answer is not proof of reading.
    if (host.scrollY > 0) visit.offer = false;
    if (moved) visit.failed = false;
    const reachedEnd = visit.lastValue !== null && visit.lastValue < 1 && g.value === 1 &&
      (visit.lastValue > 0 || (!returning && g.long && g.bottom >= g.inset));
    if (moved && host.scrollY > visit.lastY && reachedEnd && visit.mark?.id === id && valid(visit)) clearMark(visit);
    visit.lastY = host.scrollY; visit.lastValue = g.value;
    render(g);
  }
  function update() {
    frame = 0;
    if (disposed || suspended) return;
    if (returning && host.location.pathname !== returning) returning = '';
    const next = locate(), nextHeader = doc.querySelector('#header');
    if (next !== article || nextHeader !== header) {
      resize?.disconnect();
      if (next !== article) {
        reset(); article = next;
        boundPost = next ? questionID(host.location.pathname) : '';
      }
      header = nextHeader;
      if (article) resize?.observe(article);
      if (header) resize?.observe(header);
    }
    const g = geometry();
    if (!g) { reset(); if (bar && !bar.hidden) bar.hidden = true; return; }
    if (!bar) {
      bar = doc.createElement('div'); bar.id = 'metar-reading-progress';
      bar.setAttribute('role','progressbar'); bar.setAttribute('aria-valuemin','0'); bar.setAttribute('aria-valuemax','100');
      fill = doc.createElement('span'); bar.append(fill); doc.body.append(bar);
    }
    const percent = String(g.percent), label = t('帖子正文阅读进度','Post reading progress');
    if (bar.getAttribute('aria-label') !== label) bar.setAttribute('aria-label',label);
    if (bar.getAttribute('aria-valuenow') !== percent) bar.setAttribute('aria-valuenow',percent);
    const top = g.inset + 'px', scale = 'scaleX(' + g.value.toFixed(4) + ')';
    if (bar.style.top !== top) bar.style.top = top;
    if (fill.style.transform !== scale) fill.style.transform = scale;
    if (bar.hidden) bar.hidden = false;
    updateBookmark(g);
  }
  function schedule() { if (!frame && !disposed && !suspended) frame = host.requestAnimationFrame(update); }
  function accountChanged() {
    if (visit && account() !== visit.owner) reset();
    schedule();
  }
  function historyChanged() { returning = host.location.pathname; reset(); schedule(); }
  function pause() { suspended = true; host.cancelAnimationFrame(frame); frame = 0; reset(); }
  function show(event) { suspended = false; if (event.persisted) historyChanged(); else schedule(); }
  const mutation = new host.MutationObserver(records => {
    if (records.some(r => !bar?.contains(r.target) && !controls?.root.contains(r.target))) schedule();
  });
  mutation.observe(doc.documentElement,{childList:true,subtree:true,attributes:true,attributeFilter:['class','hidden','lang']});
  const unsubscribe = subscribeUser?.(accountChanged);
  host.addEventListener('scroll',schedule,{passive:true});
  host.addEventListener('resize',schedule); host.addEventListener('popstate',historyChanged);
  host.addEventListener('hashchange',historyChanged); host.addEventListener('pageshow',show);
  host.addEventListener('pagehide',pause); doc.addEventListener('load',schedule,true);
  doc.fonts?.ready.then(schedule).catch(()=>{});
  function dispose() {
    if (disposed) return;
    disposed = true; pause(); mutation.disconnect(); resize?.disconnect();
    if (typeof unsubscribe === 'function') unsubscribe();
    host.removeEventListener('scroll',schedule); host.removeEventListener('resize',schedule);
    host.removeEventListener('popstate',historyChanged); host.removeEventListener('hashchange',historyChanged);
    host.removeEventListener('pageshow',show); host.removeEventListener('pagehide',pause);
    doc.removeEventListener('load',schedule,true); bar?.remove(); delete host.__metarReadingProgress;
  }
  host.__metarReadingProgress = {dispose};
  schedule();
  return dispose;
}
