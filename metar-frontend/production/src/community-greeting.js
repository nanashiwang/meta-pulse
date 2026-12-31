// The page owns presentation only. The shell supplies the current member's
// event actions; neither visiting a link nor refreshing status can participate.
(() => {
  'use strict';
  const start = Date.parse('2027-01-01T00:00:00+08:00');
  const end = Date.parse('2027-01-08T00:00:00+08:00');
  const template = `
<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0" aria-hidden="true" style="position:absolute"><defs>
<symbol id="sparkle" viewBox="0 0 24 24"><path d="M12 0C13.7 9 15.6 10.3 23 12 15.6 13.7 13.7 15 12 24 10.3 15 8.4 13.7 1 12 8.4 10.3 10.3 9 12 0Z" fill="currentColor"/></symbol>
<symbol id="check" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="currentColor"/><path d="m7.5 12 3 3L17 8.7" stroke="#fffef4" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" fill="none"/></symbol>
<symbol id="link" viewBox="0 0 24 24"><g fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 15 6-6m-7 3L6 14a4.3 4.3 0 0 0 6.1 6.1l3.8-3.8a4.3 4.3 0 0 0 .5-5.4M16 12l2-2a4.3 4.3 0 0 0-6.1-6.1L8.1 7.7a4.3 4.3 0 0 0-.5 5.4"/></g></symbol>
<symbol id="arrow" viewBox="0 0 24 24"><path fill="none" d="M3 12H20M13 5l7 7-7 7" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></symbol>
<symbol id="loading" viewBox="0 0 24 24"><path d="M21 12a9 9 0 1 1-9-9" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round"/></symbol>
<symbol id="info" viewBox="0 0 24 24"><g fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.45" stroke-width="2.2"/></g></symbol>
</defs></svg>
<div class="wrap" data-scene="loading" id="view">
<img alt="" aria-hidden="true" class="ridges" data-art="greeting-2027-hills.webp">
<svg class="star a5" viewBox="0 0 24 24" aria-hidden="true"><use href="#sparkle"/></svg><svg class="star a6" viewBox="0 0 24 24" aria-hidden="true"><use href="#sparkle"/></svg>
<header class="top">
<a href="/latest" class="brand" aria-label="METAR 社区"><svg viewBox="0 0 105 101" aria-hidden="true"><g stroke="currentColor" stroke-width="3.55" fill="none" stroke-linejoin="round" stroke-linecap="round">
    <path d="M4 4H31L53 37 75 4H101 M4 13V97 M17 97V20H30L53 54 76 20H89V86 M17 97H30V43L53 77 76 43V97H101V13"/>
    <g fill="currentColor" stroke="none"><circle cx="4" cy="13" r="3.7"/><circle cx="101" cy="4" r="3.7"/><circle cx="89" cy="86" r="3.7"/><circle cx="38" cy="55" r="3.7"/></g></g></svg>METAR <em>社区</em></a>
<button id="rules" class="rules" type="button" aria-haspopup="dialog"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4" y="3" width="16" height="18" rx="3"/><path d="M8 8H16M8 12H16M8 16H13"/></svg>活动说明</button>
</header>
<main class="scene">
<section class="story" aria-labelledby="title">
<div class="year"><span class="line"></span><span><span class="num">2027</span><b>·</b>元旦</span><span class="line"></span></div>
<h1 class="headline" id="title"><span id="titleText">新年见面礼</span><span class="chop"><span>全</span><span>员</span></span></h1>
<div class="gift"><span class="value">20.27</span><span class="unit">闪</span></div>
<div class="status" role="status" aria-live="polite" aria-atomic="true"><svg aria-hidden="true" viewBox="0 0 24 24"><use id="stateIcon" href="#info"/></svg><span id="hint">正在查看领取状态</span></div>
<button id="mainButton" class="primary" type="button" disabled><span id="action">请稍候</span><svg aria-hidden="true" viewBox="0 0 24 24"><use id="buttonIcon" href="#arrow"/></svg></button>
<div class="caption" id="period"><svg width="16" height="16" aria-hidden="true" viewBox="0 0 24 24" stroke="currentColor" stroke-linejoin="round" stroke-linecap="round" stroke-width="1.75" fill="none"><rect x="3.2" y="5" width="17.6" height="16" rx="3"/><path d="M7.5 3v4M16.5 3v4M3.5 10.5h17M7.5 14.5h2M12 14.5h2M7.5 17.5h2"/></svg><span>2027 年 1 月 1 日至 1 月 7 日（北京时间）</span></div>
<p class="caption" id="footnote">每个账号一份&nbsp;&nbsp;·&nbsp;&nbsp;名额不限</p>

</section>
<div class="art" aria-hidden="true"><div class="float">
<img class="packet shut" alt="" data-art="greeting-2027-packet.webp"><img class="packet open" alt="" data-art="greeting-2027-opened.webp">
<svg class="star bright a1" viewBox="0 0 24 24"><use href="#sparkle"/></svg><svg class="star a2" viewBox="0 0 24 24"><use href="#sparkle"/></svg><svg class="star a3" viewBox="0 0 24 24"><use href="#sparkle"/></svg><svg class="star bright a4" viewBox="0 0 24 24"><use href="#sparkle"/></svg>
</div></div>
</main>
<div class="footer" aria-hidden="true"></div>
</div>
<dialog id="panel" aria-labelledby="panelTitle"><button type="button" id="close" class="close" aria-label="关闭"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M5 5l14 14M5 19L19 5"/></svg></button><h2 id="panelTitle">活动说明</h2><div id="content"></div><button type="button" id="ok" class="ok">知道了</button></dialog>`;

  function mount(root, {english, isCurrent, fetchState, claim, login, bind, assetURL}) {
    const tr = (cn, en) => english ? en : cn;
    const states = {
      loading: [tr('正在查看领取状态', 'Checking your status'), tr('请稍候', 'Please wait')],
      waiting: [tr('1 月 1 日零点开放领取', 'Starts Jan 1 at midnight (Beijing)'), tr('活动尚未开始', 'Not open yet')],
      closed: [tr('本次红包领取时间已过', 'This event has ended'), tr('活动已结束', 'Closed')],
      login: [tr('所有论坛用户都能参加', 'All community members are welcome'), tr('登录论坛领红包', 'Sign in to claim'), 'info', login],
      unbound: [tr('现在绑定元衡 API 账号也能领', 'Link your YuanHeng API account to participate'), tr('去绑定元衡 API', 'Link account'), 'link', bind],
      open: [tr('已绑定元衡 API 账号', 'YuanHeng API account linked'), tr('领取新年红包', 'Claim my gift'), 'check', () => read(true)],
      sending: [tr('正在确认领取状态', 'Confirming your request'), tr('请稍候', 'Please wait'), 'loading'],
      pending: [tr('领取已受理，请勿重复提交', 'Your request is being processed'), tr('等待到账', 'Processing'), 'loading'],
      paid: [tr('已存入你绑定的元衡 API 账号', 'Credited to your linked account'), tr('已领取', 'Claimed'), 'check'],
      unavailable: [tr('暂时无法确认领取状态', 'Status temporarily unavailable'), tr('重新查看', 'Check again'), 'info', () => read()],
      unknown: [tr('暂未确认结果，无需重复领取', 'Confirmation pending. No need to claim again.'), tr('查看领取结果', 'Check status'), 'info', () => read()],
    };
    const shadow = root.attachShadow({mode: 'open'});
    const css = document.createElement('link');
    css.rel = 'stylesheet';
    css.href = assetURL('community-greeting.css');
    const shell = document.createElement('div');
    shell.hidden = true;
    shell.innerHTML = template;
    shadow.append(css, shell);
    const $ = id => shadow.getElementById(id);
    const button = $('mainButton');
    const panel = $('panel');
    for (const image of shadow.querySelectorAll('[data-art]')) image.src = assetURL(image.dataset.art);
    const rules = [
      [tr('什么时候可以领？', 'When is it available?'), tr('2027 年 1 月 1 日至 1 月 7 日（北京时间），含首尾两天。', 'January 1 through 7, 2027, inclusive (Beijing time).')],
      [tr('谁可以领？', 'Who can participate?'), tr('全体论坛用户。登录论坛并绑定元衡 API 账号即可参加，活动期间新绑定也可以。', 'All forum members with a linked YuanHeng API account, including new links during the event.')],
      [tr('每个账号能领多少？', 'How much can I claim?'), tr('每个论坛账号可领一份 20.27 闪红包，人数和发放总额均不设上限。红包发到绑定的元衡 API 账号。', 'One gift of 20.27 闪 per forum account. No limit on participants or the total amount. Credited to your linked account.')],
      [tr('领过其他红包也可以吗？', 'What about other gifts?'), tr('可以。这份全员新年见面礼和其他活动互不影响。', 'You can claim this gift independently of other events.')],
    ];
    if (english) {
      shadow.querySelector('.brand em').textContent = 'Community';
      shadow.querySelector('.brand').setAttribute('aria-label', 'METAR Community');
      shadow.querySelector('.year span:nth-child(2)').textContent = 'NEW YEAR 2027';
      shadow.querySelector('.chop').hidden = true;
      $('period').querySelector('span').textContent = 'Jan 1–7, 2027 · Beijing time';
      $('close').setAttribute('aria-label', 'Close');
      $('rules').lastChild.textContent = 'Details';
      $('panelTitle').textContent = 'Event details';
      $('ok').textContent = 'Got it';
      $('view').lang = 'en';
    }
    for (const [question, answer] of rules) {
      const title = document.createElement('h3'), text = document.createElement('p');
      title.textContent = question; text.textContent = answer;
      $('content').append(title, text);
    }
    const notice = document.createElement('p');
    notice.textContent = tr('活动解释权归元衡论坛所有，禁止刷号领取。', 'YuanHeng Forum reserves the right to interpret the event rules. Using multiple accounts to claim extra gifts is prohibited.');
    $('content').append(notice);
    $('rules').onclick = () => panel.showModal();
    $('ok').onclick = $('close').onclick = () => panel.close();
    let timer, busy = false, disposed = false, phase = 'loading', expires = 0, retries = 0;
    const current = () => !disposed && isCurrent();
    function show(key) {
      phase = key;
      const [hint, action, icon = 'info', handler] = states[key];
      $('view').dataset.scene = key;
      $('titleText').textContent = key === 'paid' ? tr('红包已到账', 'Gift received') : key === 'pending' ? tr('红包发放中', 'On its way') : tr('新年见面礼', 'New Year gift');
      $('hint').textContent = hint;
      $('action').textContent = action;
      $('stateIcon').setAttribute('href', '#' + icon);
      $('buttonIcon').setAttribute('href', '#' + (handler ? 'arrow' : icon));
      button.disabled = !handler;
      $('footnote').textContent = key === 'paid' ? tr('新岁启封，万事胜意', 'Happy New Year!') : key === 'pending' ? tr('稍后可回到本页查看结果', 'You may return here to check later') : tr('每个账号一份  ·  名额不限', 'One per account · No participant limit');
    }
    const retry = delay => { clearTimeout(timer); timer = setTimeout(() => read(), Math.max(100, delay)); };
    function render(data) {
      const now = data?.server_time_ms, key = data?.phase;
      if (!Number.isSafeInteger(now) || now < 1 || !['waiting','closed','login','unbound','open','pending','paid','unavailable'].includes(key)) throw new Error();
      if (key === 'paid' && data.amount_cents !== 2027) throw new Error();
      if (now < start && key !== 'waiting') throw new Error();
      if (key === 'waiting' && now >= start) throw new Error();
      if (now >= end && key !== 'pending' && key !== 'paid') { show('closed'); return; }
      expires = performance.now() + (end - now);
      show(key);
      if (key === 'pending') retry(Math.min(12000, 2000 * ++retries));
      else if (key === 'waiting') retry(Math.min(2147483647, start - now + 40));
      else if (['login','unbound','open'].includes(key)) retry(Math.min(2147483647, end - now + 40));
    }
    async function read(submit = false) {
      if (busy || !current() || document.hidden) return;
      clearTimeout(timer);
      busy = true;
      const uncertain = submit || ['pending', 'unknown'].includes(phase);
      if (submit) show('sending');
      try {
        const result = await (submit ? claim() : fetchState());
        if (!current() || document.hidden) return;
        render(result);
      } catch {
        if (!current() || document.hidden) return;
        show(uncertain ? 'unknown' : 'unavailable');
        // Only read after uncertain delivery. A timeout never causes a resubmit.
        if (uncertain && retries++ < 4) retry(1800);
      } finally { busy = false; }
    }
    button.onclick = () => {
      if (!current() || busy || document.hidden) return;
      if (phase === 'open' && performance.now() >= expires) { read(); return; }
      states[phase][3]?.();
    };
    function visible() {
      clearTimeout(timer);
      if (document.hidden) { if (panel.open) panel.close(); show('loading'); }
      else if (current()) read();
    }
    css.onload = () => { shell.hidden = false; };
    css.onerror = () => { if (current()) shadow.replaceChildren(tr('页面加载失败，请刷新重试。', 'Could not load the page. Reload to retry.')); };
    document.addEventListener('visibilitychange', visible);
    show('loading');
    read();
    return { dispose() {
      disposed = true;
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', visible);
      if (panel.open) panel.close();
      shadow.replaceChildren();
    }};
  }
  window.MetarCommunityGreeting = {mount};
})();
