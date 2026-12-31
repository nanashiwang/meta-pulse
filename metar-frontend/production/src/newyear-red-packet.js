(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarNewYearPacket = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const midnight = Date.parse('2027-01-01T00:00:00+08:00');
  const close = midnight + 86400000;
  const pollMs = 6000;
  const mounts = new WeakMap();
  let instance = 0;

  // The clock can trigger a fresh read, never grant permission to open a packet.
  function beijing(ms, english) {
    const [day, time] = new Date(ms + 8 * 3600000).toISOString().split('T');
    const [y, m, d] = day.split('-');
    return [english ? `Beijing time · ${day}` : `北京时间 · ${y}年${m}月${d}日`, time.slice(0, 8)];
  }
  function flash(cents) {
    if (!Number.isSafeInteger(cents) || cents < 0) return '';
    const digits = String(cents).padStart(3, '0');
    return `${digits.slice(0, -2)}.${digits.slice(-2)} 闪`;
  }

  // Inline foil and paper-cut artwork. Prefix SVG references per mounted view.
  const rays = Array.from({length: 18}, (_, i) =>
    `<path transform="rotate(${20 * i})" d="M0-23V-68m0-7v-6m0-9v-2M6-32l8-30m2-6 1-3"/>`).join('');
  const sky = `
    <svg class="nyp-wing" aria-hidden="true" viewBox="0 0 440 620">
      <defs>
        <radialGradient id="ny-art-lacquer" cy="62%" r="65%">
          <stop stop-color="#ff9956"/><stop offset=".48" stop-color="#ed3920"/><stop offset="1" stop-color="#790219"/>
        </radialGradient>
        <linearGradient id="ny-art-gold" x2=".87" y2=".32">
          <stop stop-color="#bf6726"/><stop offset=".23" stop-color="#ffe9a4"/><stop offset=".44" stop-color="#f6af4f"/>
          <stop offset=".78" stop-color="#fff4bf"/><stop offset="1" stop-color="#efaa46"/>
        </linearGradient>
        <g id="ny-art-lamp" stroke="#ffc564" stroke-width="1.3">
          <path d="M0-310V-53M0 48v28M-3 86l-2 55M0 86v59M3 86l2 52"/>
          <path d="M-23-55h46v106h-46zM0 66l7 9-7 10-7-10z" fill="url(#ny-art-gold)"/>
          <rect x="-61" y="-49" width="122" height="96" rx="45" fill="url(#ny-art-lacquer)"/>
          <path d="M-17-49c-30 18-30 78 0 96M-6-49c-11 22-11 74 0 96M17-49c30 18 30 78 0 96M6-49c11 22 11 74 0 96" fill="none" opacity=".5"/>
          <path d="M-54-27q54-20 108 0M-56-23q56-20 112 0M-54 25q54 20 108 0M-56 21q56 20 112 0" fill="none"/>
        </g>
        <g id="ny-art-firework" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="2">${rays}</g>
        <path id="ny-art-star" d="M0-10Q1-1 8 0Q1 1 0 10Q-1 1-8 0Q-1-1 0-10" fill="#ffebaa"/>
        <g id="ny-art-wing">
          <use href="#ny-art-lamp" transform="translate(70 59) scale(.57)" opacity=".64"/>
          <use href="#ny-art-lamp" transform="translate(168 148)"/>
          <use href="#ny-art-firework" transform="translate(300 390) scale(1.14)" opacity=".62"/>
          <use href="#ny-art-firework" transform="translate(135 454) scale(.51)" opacity=".42"/>
          <use href="#ny-art-star" x="330" y="142"/><use href="#ny-art-star" x="90" y="328"/>
          <use href="#ny-art-star" x="334" y="546"/>
        </g>
      </defs>
      <use href="#ny-art-wing"/>
    </svg>
    <svg class="nyp-wing nyp-east" aria-hidden="true" viewBox="0 0 440 620"><use href="#ny-art-wing"/></svg>
    <svg class="nyp-hills" aria-hidden="true" viewBox="0 0 1440 340" preserveAspectRatio="none">
      <defs>
        <linearGradient id="ny-art-silk" x2="0" y2="1"><stop stop-color="#b22621"/><stop offset="1" stop-color="#490318"/></linearGradient>
        <pattern id="ny-art-comb" width="55" height="28" patternUnits="userSpaceOnUse">
          <path d="M0 28Q0 3 27.5 3T55 28M5 28Q5 8 27.5 8T50 28M10 28Q10 13 27.5 13T45 28M15 28Q15 18 27.5 18T40 28" fill="none" stroke="#ffad51" opacity=".24"/>
        </pattern>
        <path id="ny-art-ridge" d="M-10 48C172 47 203 226 498 256S864 336 1180 190Q1340 103 1450 109V350H-10Z"/>
      </defs>
      <path d="M0 30C191 30 526 357 1016 212C1259 140 1269 6 1440 14V340H0Z" fill="url(#ny-art-silk)" opacity=".6"/>
      <use href="#ny-art-ridge" fill="url(#ny-art-silk)" stroke="url(#ny-art-gold)"/>
      <use href="#ny-art-ridge" fill="url(#ny-art-comb)"/>
      <path d="M-5 208C320 84 316 389 1078 294Q1256 273 1445 163V347H-5Z" fill="#570519" stroke="#cf6938"/>
      <path d="M-5 257C303 102 386 380 897 353M-5 276C303 103 386 394 897 366M1035 340Q1285 304 1445 206M1100 340Q1285 319 1445 218" fill="none" stroke="#dd7d37" opacity=".64"/>
    </svg>`;

  const packet = `
    <svg class="nyp-portrait" aria-hidden="true" viewBox="0 0 360 480">
      <defs>
        <linearGradient id="ny-art-paper" x1=".22" y1="0" x2=".66" y2="1">
          <stop stop-color="#ff532d"/><stop offset=".38" stop-color="#eb2318"/><stop offset=".78" stop-color="#c91119"/><stop offset="1" stop-color="#8d0619"/>
        </linearGradient>
        <linearGradient id="ny-art-flap" x1="0" y1=".35" x2="1" y2=".7">
          <stop stop-color="#d31816"/><stop offset=".48" stop-color="#ff5431"/><stop offset="1" stop-color="#e21e17"/>
        </linearGradient>
        <linearGradient id="ny-art-ivory" x2=".12" y2="1"><stop stop-color="#fffef2"/><stop offset=".74" stop-color="#ffebbf"/><stop offset="1" stop-color="#e4964e"/></linearGradient>
        <linearGradient id="ny-art-sun" x2="0" y2="1"><stop stop-color="#fff1ae"/><stop offset="1" stop-color="#ff9229" stop-opacity=".18"/></linearGradient>
        <clipPath id="ny-art-cut"><rect x="1" y="1" width="358" height="478" rx="26"/></clipPath>
        <path id="ny-art-lid" d="M-1-1H361V90Q361 107 344 116Q180 222 16 116Q-1 107-1 90Z"/>
        <path id="ny-art-scroll" d="M0 0h52q11 0 11-8c0-11-14-11-14-2q0 5 5 4M34 7h43q13 0 13-11c0-9-8-13-15-9-3-24-38-22-39 0-6-9-18-5-18 4H4" fill="none" stroke="url(#ny-art-gold)" stroke-width="1.4" stroke-linecap="round"/>
        <g id="ny-art-flower" fill="url(#ny-art-gold)">
          <path d="M0-5C-18-25-24-2-9 1C-26 10-9 24 0 9C8 25 26 10 9 1C25-2 19-25 3-6C10-26-10-26 0-5Z"/>
          <circle r="5" fill="#c5381f"/><circle r="2" fill="#ffedb3"/>
        </g>
      </defs>
      <g clip-path="url(#ny-art-cut)">
        <rect width="360" height="480" fill="url(#ny-art-paper)"/>
        <rect width="360" height="480" fill="url(#ny-art-comb)" opacity=".35"/>
        <rect x="12" y="12" width="336" height="456" rx="16" fill="none" stroke="url(#ny-art-gold)" opacity=".76"/>
        <circle cx="242" cy="317" r="64" fill="url(#ny-art-sun)"/>
        <circle cx="242" cy="317" r="69" fill="none" stroke="#ffe19a" stroke-dasharray="1 5"/>
        <use href="#ny-art-scroll" x="-4" y="210"/><use href="#ny-art-scroll" transform="translate(376 239) scale(-1.2 1.2)"/>
        <use href="#ny-art-scroll" x="273" y="354"/>
        <use href="#ny-art-star" x="105" y="238"/><use href="#ny-art-star" x="231" y="216"/>
        <use href="#ny-art-star" x="53" y="326"/><use href="#ny-art-star" x="317" y="317"/>
        <path d="M-5 421L52 370L86 387L121 371L206 411L280 360L313 379L365 347V483H-5Z" fill="#9b0c1c" stroke="#faad5d"/>
        <path d="M-5 421L52 370L35 416L86 387L121 371L95 426L206 411L280 360L242 424L313 379L365 347V483H-5Z" fill="#e44221"/>

        <!-- A red-crowned crane in flight, inlaid over the setting sun. -->
        <g stroke-linejoin="round" stroke-linecap="round">
          <path d="M141 354L56 401L27 410M149 358L75 398L47 407" fill="none" stroke="#53202b" stroke-width="3"/>
          <path d="M172 341Q178 292 222 255L214 272L230 261L217 283L232 276Q213 308 219 333Z" fill="url(#ny-art-ivory)" stroke="#f2ae60"/>
          <path d="M164 350Q144 339 82 364L109 365L87 377L154 360Z" fill="#442034" stroke="#fcb567"/>
          <path d="M111 363Q135 349 153 336L194 336C229 335 224 286 264 282L273 288C237 289 244 346 197 357Q166 366 111 363Z" fill="url(#ny-art-ivory)"/>
          <path d="M194 353C239 331 226 288 266 285L275 288Q255 290 246 311C234 339 224 354 194 353" fill="#411c2c"/>
          <path d="M269 285L310 273L271 290Z" fill="#592337"/>
          <path d="M251 285Q263 275 271 284Z" fill="#db1817"/><circle cx="266" cy="285" r="1.65" fill="#401021"/>
          <path d="M185 345C160 349 103 347 64 316L87 321Q59 306 48 284L74 299Q48 277 44 247Q69 278 112 286Z" fill="#432035" stroke="#ffc367"/>
          <path d="M58 274Q81 303 125 318M73 302Q91 319 135 329M86 322L140 338" fill="none" stroke="#d78850"/>
          <path d="M199 342Q195 321 167 304C142 288 85 289 45 237Q53 275 105 302L76 291Q91 309 128 319L99 315Q118 332 154 333L127 334Q167 349 199 342" fill="url(#ny-art-ivory)"/>
          <path d="M76 270Q95 289 137 304M103 301L155 319M124 319L160 328M145 333L176 336" fill="none" stroke="#d6894c"/>
        </g>
        <path d="M-2 402Q103 384 225 457Q305 492 366 463V490H-2Z" fill="#ad1023" stroke="url(#ny-art-gold)" stroke-width="3"/>
        <path d="M-5 448C137 514 231 356 369 389V490H-5Z" fill="#870921" stroke="url(#ny-art-gold)" stroke-width="2"/>
        <path d="M-5 462C139 522 241 357 369 403M-5 469C149 533 239 363 369 410M87 481C229 463 277 374 369 423M146 481C239 458 311 397 367 438" fill="none" stroke="url(#ny-art-gold)"/>
        <use href="#ny-art-flower" transform="translate(58 424) rotate(18) scale(.88)"/>
        <use href="#ny-art-flower" transform="translate(87 437) rotate(-8) scale(.46)"/>
        <use href="#ny-art-flower" transform="translate(284 429) rotate(25) scale(.72)"/>
        <g class="nyp-flap">
          <use href="#ny-art-lid" y="9" fill="#8d031d" opacity=".48"/>
          <use href="#ny-art-lid" fill="url(#ny-art-flap)" stroke="url(#ny-art-gold)" stroke-width="4"/>
          <use href="#ny-art-lid" y="-9" fill="none" stroke="#ffcf82"/>
          <path d="M12 98V25Q12 12 25 12H335Q348 12 348 25V98M12 39H31V22H22V31H39V12M348 39H329V22H338V31H321V12" stroke="url(#ny-art-gold)" fill="none"/>
          <use href="#ny-art-flower" transform="translate(180 65) scale(1.45)"/>
          <use href="#ny-art-scroll" transform="translate(56 72)"/><use href="#ny-art-scroll" transform="translate(304 72) scale(-1 1)"/>
          <use href="#ny-art-star" x="48" y="66"/><use href="#ny-art-star" x="312" y="66"/>
        </g>
      </g>
      <rect x="1.5" y="1.5" width="357" height="477" rx="26" fill="none" stroke="url(#ny-art-gold)" stroke-width="2.5"/>
    </svg>`;

  const template = english => `
    <section class="nyp-page" aria-label="${english ? 'New Year gift' : '元旦红包'}" data-phase="loading" lang="${english ? 'en' : 'zh-CN'}">
      <button type="button" class="nyp-back" data-action="back"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M12 4 6 10l6 6"/></svg>${english ? 'Back' : '返回'}</button>
      ${sky}
      <div class="nyp-halo" aria-hidden="true"></div>
      <div class="nyp-content">
        <h1 class="nyp-heading">2027<span aria-hidden="true">✦</span>${english ? 'New Year gift' : '元旦红包'}</h1>
        <div class="nyp-packet">
          ${packet}
          <div class="nyp-slip" role="status" hidden><span>${english ? 'Credited' : '已到账'}</span><strong class="nyp-credit"></strong></div>
          <div class="nyp-seal">
            <svg class="nyp-mark" aria-hidden="true" viewBox="0 0 48 52"><path d="M28 2 6 30h15l-3 20 24-30H27l5-18Z"/></svg>
            <button type="button" class="nyp-open" disabled hidden></button>
            <span class="nyp-status" role="status"></span>
          </div>
        </div>
        <div class="nyp-readout" hidden>
          <span class="nyp-caption"></span>
          <time class="nyp-clock"></time>
          <span class="nyp-total" hidden></span>
        </div>
      </div>
    </section>`;
  const labels = {
    preparing: ['准备中', 'Soon'], checking: ['确认中', 'Checking'], pending: ['到账中', 'Pending'],
    unavailable: ['暂不可领', 'Not ready'], inactive: ['未开放', 'Not open'],
    exhausted: ['已领完', 'All taken'], closed: ['已结束', 'Ended'],
  };
  const phases = ['waiting', 'preparing', 'login', 'open', 'pending', 'paid', 'unavailable', 'closed'];

  function mount(el, {fetchState, fetchTotal = fetchState, isCurrent = () => true, claim, login, english = false}) {
    mounts.get(el)?.dispose();
    const doc = el.ownerDocument;
    const host = doc.defaultView;
    el.innerHTML = template(english).replaceAll('ny-art-', `nyp${++instance}-`);
    const find = name => el.querySelector('.nyp-' + name);
    const page = find('page'), open = find('open'), status = find('status');
    const slip = find('slip'), credit = find('credit'), readout = find('readout');
    const caption = find('caption'), clock = find('clock'), total = find('total');
    let phase = 'loading', issued = 0, anchor = 0, accepted = false;
    let revision = 0, disposed = false, posting = false, poll, tick;
    const now = () => issued + Math.max(0, Math.floor(host.performance.now() - anchor));

    function show(next, amount = '') {
      phase = next;
      page.dataset.phase = phase;
      const action = phase === 'open' || phase === 'login';
      const signIn = english ? 'Sign in' : '登录';
      open.disabled = open.hidden = !action;
      open.textContent = action ? (phase === 'login' ? signIn : english ? 'Open' : '拆') : '';
      open.setAttribute('aria-label', phase === 'login' ? signIn : english ? 'Open gift' : '拆红包');
      status.textContent = labels[phase]?.[english ? 1 : 0] || '';
      credit.textContent = amount;
      slip.hidden = phase !== 'paid';
      clock.hidden = phase !== 'waiting';
      if (clock.hidden) clock.textContent = '';
      syncReadout();
    }
    function syncReadout() {
      total.hidden = ['loading', 'waiting', 'preparing', 'inactive'].includes(phase) || !total.textContent;
      readout.hidden = clock.hidden && total.hidden;
      caption.textContent = total.hidden ? '' : english ? 'Total credited' : '已领出';
    }

    function updateClock() {
      const ms = now();
      if (ms >= midnight) {
        show('preparing');
        refresh();
        return;
      }
      const [day, time] = beijing(ms, english);
      caption.textContent = day;
      clock.dateTime = new Date(ms).toISOString();
      clock.textContent = time;
      tick = host.setTimeout(updateClock, 1000 - ms % 1000);
    }

    function stopTimers() {
      host.clearTimeout(poll);
      host.clearTimeout(tick);
    }
    function expire() {
      ++revision;
      stopTimers();
      show('closed');
    }
    function showClosed() {
      show('closed');
      const ms = now();
      if (ms >= midnight && ms < close) {
        status.textContent = labels.exhausted[english ? 1 : 0];
        // Reservations may exhaust the supply early. Change only the label
        // at midnight, with no further reads or opportunities to submit.
        tick = host.setTimeout(expire, close - ms);
      }
    }
    function schedule(delay) {
      if (!doc.hidden) poll = host.setTimeout(() => refresh(), delay);
    }

    // Once credited, only the public counter changes. A missing or invalid
    // counter is not evidence that this member's receipt has changed.
    function scheduleTotal() {
      if (now() + pollMs < close) schedule(pollMs);
    }
    function validSnapshot(state) {
      const ms = state?.server_time_ms;
      return Number.isSafeInteger(ms) && ms > 0 && ms <= 8640000000000000 &&
        ms >= issued && phases.includes(state.phase);
    }

    // The latest read may supersede an older poll but never a click in flight.
    // Only a confirmed receipt locks subsequent open snapshots. If a request
    // never arrived, a fresh read can restore the button, not replay the write.
    async function refresh(submit = false) {
      if (disposed || doc.hidden || posting) return;
      if (!isCurrent()) return show('loading');
      const totalsOnly = phase === 'paid';
      if (totalsOnly && now() >= close) return;
      const current = ++revision;
      host.clearTimeout(poll);
      posting = submit;
      let state, inactive = false;
      try {
        const read = totalsOnly ? fetchTotal : fetchState;
        state = await (submit ? claim() : read());
      } catch (error) {
        inactive = error?.status === 404;
      } finally {
        if (submit) posting = false;
      }
      if (disposed) return;
      if (revision !== current) {
        if (submit) refresh();
        return;
      }
      if (!isCurrent()) return show('loading');
      if (totalsOnly) {
        if (inactive) return;
        if (validSnapshot(state)) {
          total.textContent = flash(state.total_cents) || total.textContent;
          syncReadout();
          // All packets may be reserved while other receipts are still settling.
          if (state.server_time_ms >= close) return;
          issued = Math.max(now(), state.server_time_ms);
          anchor = host.performance.now();
        }
        return scheduleTotal();
      }
      if (inactive) {
        stopTimers();
        total.textContent = '';
        show('inactive');
        return;
      }
      if (!validSnapshot(state) || (submit && state.phase === 'open')) {
        if (!['waiting', 'pending', 'checking'].includes(phase)) show('unavailable');
        return schedule(submit ? 0 : pollMs);
      }
      host.clearTimeout(tick);
      const ms = state.server_time_ms;
      // A retry may have started yesterday. Do not reset an elapsed deadline
      // from the older clock, but still accept pending or confirmed receipts.
      const ended = ms >= close || now() >= close;
      issued = ms;
      anchor = host.performance.now();
      if (!ended && ms < midnight && state.phase !== 'closed') {
        show('waiting');
        updateClock();
        if (midnight - ms > 65000) schedule(60000);
        return;
      }
      let next = state.phase;
      if (next === 'waiting') next = 'preparing';
      if (next === 'pending' || next === 'paid') accepted = true;
      if (next === 'open' && accepted) next = 'pending';
      if (next === 'login' && typeof login !== 'function') next = 'unavailable';
      // Never infer a total from a claim or expose an unconfirmed amount.
      total.textContent = flash(state.total_cents) || total.textContent;
      if (ended && !['pending', 'paid'].includes(next)) return expire();
      if (next === 'paid') {
        const amount = flash(state.amount_cents);
        if (amount && state.amount_cents > 0) {
          show('paid', amount);
          return scheduleTotal();
        }
        next = 'pending';
      }
      if (next === 'closed') return showClosed();
      show(next);
      if (next !== 'pending') tick = host.setTimeout(expire, close - ms);
      schedule(pollMs);
    }

    async function activate() {
      if (disposed || doc.hidden || open.disabled) return;
      if (now() >= close) return expire();
      stopTimers();
      if (phase === 'login') {
        const current = ++revision;
        open.disabled = true;
        try { await login(); } catch { /* Return to the current session state. */ }
        if (!disposed && revision === current) refresh();
      } else if (phase === 'open' && !accepted) {
        show('checking');
        refresh(true);
      }
    }

    function visibility() {
      stopTimers();
      if (phase === 'closed') {
        if (!doc.hidden) showClosed();
        return;
      }
      // Revalidate even a paid view after switching tabs. An account may have
      // changed, or the monotonic clock may have paused while the device slept.
      ++revision;
      if (doc.hidden) {
        if (!['pending', 'checking'].includes(phase)) show('loading');
      } else refresh();
    }
    function dispose() {
      if (disposed) return;
      disposed = true;
      stopTimers();
      doc.removeEventListener('visibilitychange', visibility);
      open.removeEventListener('click', activate);
      page.remove();
      mounts.delete(el);
    }
    const view = {dispose};
    mounts.set(el, view);
    doc.addEventListener('visibilitychange', visibility);
    open.addEventListener('click', activate);
    refresh();
    return view;
  }
  return {mount};
});
