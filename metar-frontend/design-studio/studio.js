'use strict';
(() => {
  const $ = (s) => document.querySelector(s);
  const all = (s) => [...document.querySelectorAll(s)];
  const studio = $('#stage');
  const choices = {
    ion: {
      letter: 'A',
      name: '极简科技',
      short: '极简',
      note: '信息密度优先，最新回复直接露出，作品用小图预览。',
      colors: ['#2054f5', '#161b27', '#eef3ff'],
      concept: '斜切 M · 钴蓝',
    },
    pop: {
      letter: 'B',
      name: '年轻社交',
      short: '社交',
      note: '先见到活跃创作者，再看动态、评论和朋友正在聊的话题。',
      colors: ['#fe532f', '#271f31', '#ffde7b'],
      concept: '对话笑脸 · 珊瑚橙',
    },
    folio: {
      letter: 'C',
      name: '精致创作者',
      short: '创作',
      note: '把作品封面和作者放在第一位，给长文和专栏留出阅读空间。',
      colors: ['#126456', '#1b2c28', '#eb6338'],
      concept: '开卷星 · 松石绿',
    },
  };
  const platforms = { web: '电脑网页', android: 'Android', ios: 'iPhone', h5: '手机网页', all: '三端同看' };
  const sections = {
    home: '首页',
    post: '帖子',
    related: '相关聊天',
    messages: '消息',
    discover: '发现',
    compose: '发布',
    me: '我的',
  };
  const self = 0; // The sample account is also the first question's author.
  const people = ['小满', '北岛', '青林', '橙子', '阿澈', '木西'];
  const bios = [
    '独立开发者，喜欢把踩过的坑写成笔记。',
    '做一些不打扰人的小工具。',
    '专注开发效率和 AI 工作流。',
    '插画、阅读，还有不太整齐的书架。',
    '关注模型评测和数据可视化。',
    '工作室里负责测试的小猫。',
  ];
  const posts = [
    {
      who: 0,
      time: '3 分钟前',
      kind: '求助',
      tag: '开发实践',
      title: '新开对话，怎么让 AI 接着上次的工作？',
      summary: '每次都要重新讲一遍项目背景。大家怎么让新对话知道，哪些事已经做完了？',
      body: '最近在做一个长期项目。换个窗口，昨天跑过哪些测试、改了哪些文件，就又得解释一遍。我试过复制整段对话，结果连已经放弃的思路也带了过去。',
      likes: 38,
      reply: [1, '我只留一份交接笔记，写三件事就够了。'],
      answers: [
        '在项目里放一份交接笔记，只写当前目标、验证过的结果、下一步。新开对话时先让它读这份文件。',
        '我会再列出修改过的文件名。接手时可以直接找到相关代码，不必翻全部历史。',
        '我用版本记录保留修改细节，只在笔记里记录还没解决的决定。',
      ],
      comments: [
        '能分享一个最小的笔记模板吗？',
        '我也遇到过，尤其是跨周末的项目。',
        '不用复制整段对话这个思路很好。',
      ],
      chat: [
        [0, '有办法让新窗口记住上次的工作吗？'],
        [2, '我在项目目录里留一份交接笔记。'],
        [0, '里面需要写到多细？'],
        [1, '三件事：当前目标、验证过的结果、下一步。'],
        [2, '下次开始前，让它先读一下这份笔记。'],
        [0, '试了一下，这次确实能接上了！'],
      ],
    },
    {
      who: 1,
      time: '12 分钟前',
      kind: '项目',
      tag: '开源作品',
      title: '我把写作工具，做成了一座离线图书馆',
      summary: '花了几个周末，把散落在硬盘里的 Markdown 文件做成了一个能离线搜索的笔记应用。',
      body: '我想找回几年前写下的一句话，却不记得它的标题。于是我试着把笔记留在原来的文件夹里，在本机建一个能随时查阅的索引。没有网络也能用，也不用迁移旧文件。',
      likes: 126,
      reply: [3, '通勤路上终于可以安心记笔记了。'],
      answers: [
        '索引和原文都放在本机，打开目录时只需要刷新有变动的文件。',
        '我试过几千篇笔记，离线时也能找到旧文件。',
      ],
      comments: ['会支持平板吗？', '想看看怎么处理双向链接。'],
      chat: [
        [3, '断网还能搜全文吗？'],
        [1, '可以，所有索引都在本机。'],
        [4, '几千篇笔记也能用吗？'],
        [1, '可以，我的目录有三千多篇。'],
      ],
    },
    {
      who: 2,
      time: '28 分钟前',
      kind: '教程',
      tag: '工作流',
      title: '从零搭一个可重复的模型评测工作流',
      summary: '先固定样本和评分规则，再把失败案例单独挑出来，看看平均数漏掉了什么。',
      body: '同一条输入，不同模型给出的回答很难直接比较。我把任务按场景分组，给每组留出一部分未参与调试的样本，最后再做独立复核。',
      likes: 72,
      reply: [4, '想看一下失败案例是怎么分组的。'],
      answers: ['按任务场景和失败原因各标一次，就能交叉筛选。'],
      comments: ['同一批样本按月重跑很有帮助。'],
      chat: [
        [4, '先从哪一类样本开始？'],
        [2, '选自己每周用得最多的三个场景。'],
      ],
    },
    {
      who: 3,
      time: '43 分钟前',
      kind: '讨论',
      tag: '随便聊聊',
      title: '最近让你舍不得关掉的开发工具是什么？',
      summary: '我的是一个只有快捷键的小窗口，随手记下思路，然后回到手头的工作。',
      body: '我试过很多复杂的工作台，最后留下来的却都是能随手打开、用完即走的小工具。',
      likes: 89,
      reply: [5, '我的选择是一个全局剪贴板。'],
      answers: ['一个支持模糊搜索的本地启动器。'],
      comments: [],
      chat: [
        [2, '最喜欢可以用键盘完成的工具。'],
        [3, '我也是，特别是查阅文档。'],
      ],
    },
    {
      who: 4,
      time: '1 小时前',
      kind: '资源',
      tag: '工具箱',
      title: '整理了一份代码审查清单，欢迎补充',
      summary: '从异常处理、空状态到上线前的回退验证，十个容易错过的小地方。',
      body: '每次评审都要确认输入边界、失败恢复和权限范围。把这些问题放在一起，交接给别人也会更容易。',
      likes: 47,
      reply: [2, '可以再加一项无障碍检查。'],
      answers: [],
      comments: ['感谢整理，已收藏。'],
      chat: [
        [2, '可以加一栏键盘操作。'],
        [1, '也别忘了暗色模式。'],
      ],
    },
    {
      who: 5,
      time: '2 小时前',
      kind: '求助',
      tag: '设计交流',
      title: '做了一套暗色主题，正文对比度怎么调更舒服？',
      summary: '试了纯黑和深灰两种底色，想听听大家夜间阅读的感受。',
      body: '主要是技术长文和代码片段，担心纯黑背景看久了有点累。',
      likes: 16,
      reply: [3, '我会让正文和辅助信息再拉开一点。'],
      answers: [],
      comments: [],
      chat: [
        [3, '先试试深灰。'],
        [5, '我再看一下长文效果。'],
      ],
    },
  ];
  const notices = [
    {
      who: 1,
      verb: '在相关聊天中回复了你',
      body: '三件事：当前目标、验证过的结果、下一步。',
      type: 'related',
      idx: 0,
      when: '刚刚',
    },
    {
      who: 3,
      verb: '回复了你的评论',
      body: '通勤路上终于可以安心记笔记了。',
      type: 'comments',
      idx: 1,
      when: '5 分钟前',
    },
    {
      who: 4,
      verb: '在评论里提到了你',
      body: '想看一下失败案例是怎么分组的。',
      type: 'comments',
      idx: 2,
      when: '半小时前',
    },
    {
      who: 2,
      verb: '回答了你的问题',
      body: '我会再列出修改过的文件名。',
      type: 'post',
      idx: 0,
      when: '昨天',
    },
  ];
  const filters = ['推荐', '关注', '最新', '求助', '热门'];
  const hash = new URLSearchParams(location.hash.slice(1));
  const defaultDevice = () => (innerWidth >= 1100 ? 'all' : innerWidth >= 790 ? 'web' : 'ios');
  const state = {
    skin: Object.hasOwn(choices, hash.get('style')) ? hash.get('style') : 'ion',
    platform: Object.hasOwn(platforms, hash.get('device')) ? hash.get('device') : defaultDevice(),
    dark: hash.get('theme') === 'dark',
    compact: hash.get('density') === 'compact',
    route: Object.hasOwn(sections, hash.get('page')) ? hash.get('page') : 'home',
    id: 0,
    tab: 0,
    mail: 'notices',
    query: '',
    author: 1,
  };
  let saved,
    watching,
    read,
    liked,
    following,
    localChat,
    answers,
    draft,
    selected,
    work,
    dmRead,
    threadDraft,
    channel,
    history,
    clock;
  function samples() {
    saved = new Set([2, 4]);
    watching = new Set();
    read = new Set([2, 3]);
    liked = new Set([1]);
    following = new Set([1, 2, 3]);
    localChat = posts.map((p) => p.chat.slice());
    answers = posts.map((p) => p.answers.slice());
    draft = { title: '', body: '', kind: '讨论' };
    selected = new Set();
    work = {};
    dmRead = false;
    threadDraft = {};
    channel = '作品';
    history = [];
  }
  samples();
  const esc = (v) =>
    String(v)
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;')
      .replaceAll('"', '&quot;')
      .replaceAll("'", '&#39;');
  const btn = (action, inner, cls = '', label = '', attrs = '') =>
    `<button type="button" data-action="${action}" class="${cls}" ${label ? `aria-label="${esc(label)}" title="${esc(label)}"` : ''} ${attrs}>${inner}</button>`;
  const toggle = (action, inner, active, cls = '', label = '') =>
    btn(action, inner, `${cls}${active ? ' on' : ''}`, label, `aria-pressed="${!!active}"`);
  const ib = (action, name, label, size = 20, cls = '') => btn(action, icon(name, size), 'ib ' + cls, label);
  const face = (n, sz = 32) =>
    `<img class="face" width="${sz}" height="${sz}" alt="" src="${image('face' + n)}">`;
  const cover = () =>
    `<img alt="离线笔记应用作品封面" class="cover" src="${image({ ion: 'folds', pop: 'desk', folio: 'press' }[state.skin])}">`;
  const dot = (n) => (n ? `<span class="counter">${n}</span>` : '');
  const alerts = () => notices.length - read.size;
  const unread = () => alerts() + Number(!dmRead);
  const related = () => ['post', 'comments', 'related', 'review', 'response'].includes(state.route);
  const navRoute = () =>
    related() ? 'post' : state.route === 'person' ? 'me' : state.route === 'dm' ? 'messages' : state.route;
  const note = (msg) => {
    clearTimeout(clock);
    const el = $('#feedback');
    el.hidden = false;
    el.textContent = msg;
    clock = setTimeout(() => (el.hidden = true), 2100);
  };
  const many = (parts) => parts.join('');
  const roundTitle = (label, action, body) =>
    `<div class="rowline"><h3>${label}</h3>${btn(action, body + icon('next', 15), 'text-link')}</div>`;
  function toolbox() {
    const theme = choices[state.skin];
    $('#controls').innerHTML =
      `<div class="tools-top"><div class="studio-name"><span class="seal"><i></i><i></i><i></i></span><span>METAR <strong>3.0</strong></span><small>设计评审</small></div>
 <nav class="options looks" aria-label="切换视觉方案">${many(Object.entries(choices).map(([key, v]) => toggle('skin:' + key, `<i style="--chip:${v.colors[0]}">${v.letter}</i><span class="long">${v.name}</span><span class="short">${v.short}</span>`, key === state.skin, 'look', v.letter + ' ' + v.name)))}</nav>
 <div class="utility">${ib('reset', 'reset', '恢复示例', 17)}${ib('theme', state.dark ? 'sun' : 'moon', state.dark ? '改为浅色' : '改为深色', 18)}<span class="offline"><i></i>离线样机</span></div></div>
 <div class="tools-sub"><nav class="options device-choices" aria-label="预览设备">${many(Object.entries(platforms).map(([key, name]) => toggle('device:' + key, icon({ web: 'web', android: 'mobile', ios: 'mobile', h5: 'globe', all: 'multi' }[key], 16) + `<span class="long">${name}</span><span class="short">${{ web: '网页', all: '对照', ios: 'iOS', h5: 'H5' }[key] || name}</span>`, key === state.platform, '', name)))}</nav>
 <nav class="options pages" aria-label="跳转页面">${many(Object.entries(sections).map(([key, title]) => toggle('page:' + key, title, state.route === key || (key === 'post' && state.route === 'comments'), 'jump')))}</nav></div>`;
    $('#legend').innerHTML =
      `<div class="palette">${many(theme.colors.map((c) => `<i style="background:${c}"></i>`))}<b>${theme.concept}</b><span>${theme.note}</span></div><span>示例数据 · 仅本页有效，不会发布到社区</span>`;
  }
  function status(d) {
    if (d === 'web') return '';
    if (d === 'h5')
      return `<div class="browserline">${icon('lock', 13)} metarhub.com ${icon('globe', 14)}</div>`;
    return deviceStatus(d === 'ios');
  }
  const labels = { home: '首页', discover: '发现', compose: '发帖', messages: '消息', me: '我的' };
  function bar(d) {
    const nav = navRoute();
    const ios = d === 'ios';
    const bell = `<span class="notifier">${icon('bell', 21)}${dot(unread())}</span>`;
    if (d === 'web')
      return `<div class="webtop"><div class="webgrid">${btn('page:home', wordmark(state.skin), 'brand', 'METAR 首页')}<nav aria-label="社区导航">${many(
        [
          ['home', '社区'],
          ['discover', '发现'],
          ['market', '作品集市'],
          ['lobby', '聊天室'],
        ].map(([key, text]) => toggle('page:' + key, text, key === nav, 'nlink'))
      )}</nav><div class="web-actions">${btn('page:search', icon('find', 17) + '<span>搜索社区</span><kbd>/</kbd>', 'web-search')}${btn('page:messages', bell, 'ib', '消息 ' + unread() + ' 条未读')}${btn('page:compose', icon(state.skin === 'folio' ? 'pen' : 'plus', 17) + (state.skin === 'folio' ? '写作' : '发布'), 'primary create')}${btn('page:me', face(self, 32), 'profile', '我的')}</div></div></div>`;
    if (state.route !== 'home') return '';
    return `<div class="apptop">${btn('page:home', wordmark(state.skin), 'brand', 'METAR 首页')}<div>${ib('page:search', 'find', '搜索帖子', 22)}${btn('page:lobby', icon('chat', 22), 'ib', '公共聊天室')}${ios ? '' : btn('page:messages', bell, 'ib', '消息 ' + unread() + ' 条未读')}</div></div>`;
  }
  function dock(d) {
    if (d === 'web') return '';
    if (['related', 'lobby', 'dm', 'review', 'compose', 'response', 'preview'].includes(state.route))
      return `<div class="safe"></div>`;
    if (related())
      return `<div class="dock post-dock">${btn('response:' + state.id, icon('pen', 17) + '写回答', 'annotate')}${btn('comments:' + state.id, icon('comment', 20) + commentsCount(state.id), '', '评论')}${btn('related:' + state.id, icon('chat', 20) + '聊聊', 'accent', '相关聊天')}${saveBtn(state.id)}</div><div class="safe"></div>`;
    return `<nav class="dock" aria-label="底部导航">${many(
      Object.entries(labels).map(([name, text]) => {
        const ic = { home: 'home', discover: 'compass', compose: 'plus', messages: 'bell', me: 'person' }[
          name
        ];
        const plus = name === 'compose';
        const current = navRoute() === name;
        return btn(
          'page:' + name,
          `<span class="${plus ? 'newpost' : 'notifier'}">${icon(ic, plus ? 25 : 22)}${name === 'messages' ? dot(unread()) : ''}</span>${plus ? '' : `<span>${text}</span>`}`,
          plus ? 'add-action' : current ? 'current' : '',
          text + (name === 'messages' && unread() ? ' ' + unread() + ' 条未读' : ''),
          current ? 'aria-current="page"' : ''
        );
      })
    )}</nav><div class="safe"></div>`;
  }
  const commentsCount = (i) => posts[i].comments.length + 1;
  function saveBtn(i) {
    return toggle(
      'save:' + i,
      icon('save', 18),
      saved.has(i),
      'ib saver',
      saved.has(i) ? '取消收藏' : '收藏此帖'
    );
  }
  function postMeta(i, showKind = true) {
    const p = posts[i];
    return `<div class="meta">${btn('author:' + p.who, face(p.who, 32) + `<b>${people[p.who]}</b>`, 'by')}<span class="time">${p.time}</span>${showKind ? `<span class="category k${i}">${p.tag}</span>` : ''}</div>`;
  }
  function stats(i) {
    const p = posts[i];
    return `<div class="stats">${state.skin === 'pop' ? toggle('like:' + i, icon('heart', 17) + (p.likes + Number(liked.has(i))), liked.has(i), 'like', '喜欢这篇帖子') : ''}
 ${btn('post:' + i, icon('reply', 17) + `<span>${answers[i].length}<em> 回答</em></span>`, 'reply-tally', answers[i].length + ' 个回答')}
 ${btn('comments:' + i, icon('comment', 17) + `<span>${commentsCount(i)}<em> 评论</em></span>`, '', commentsCount(i) + ' 条评论')}
 ${btn('related:' + i, icon('chat', 17) + `<span>聊聊 ${localChat[i].length}</span>`, 'accent', localChat[i].length + ' 条相关聊天')}${saveBtn(i)}</div>`;
  }
  function peek(i) {
    const p = posts[i];
    return btn(
      'comments:' + i,
      `<span><b>${people[p.reply[0]]}</b>${p.reply[1]}</span>`,
      'peek',
      '最新评论：' + p.reply[1]
    );
  }
  function card(i, lead = false) {
    const p = posts[i];
    const s = state.skin;
    const formatted =
      s === 'folio' && lead && i === 1 && !state.compact ? p.title.replace('，', '，<br>') : p.title;
    const title = `<h2>${btn('post:' + i, formatted, 'headline')}</h2>`;
    const desc = `<p class="summary">${p.summary}</p>`;
    const media = i === 1 ? btn('post:1', cover(), 'thumbnail', '阅读作品 · ' + p.title) : '';
    const comment = peek(i);
    if (state.compact)
      return `<article class="story slim">${title}<div class="slimline">${postMeta(i, false)}${stats(i)}</div>${i < 2 ? comment : ''}</article>`;
    if (s === 'folio' && lead && i === 1)
      return `<article class="story feature">${media}<div class="feature-caption"><div class="eyebrow"><i></i>本期作品 <small>· 作品集市</small></div>${title}${desc}${postMeta(i, false)}${stats(i)}</div></article>`;
    if (s === 'pop')
      return `<article class="story social">${postMeta(i)}${title}${desc}${media}${comment}${stats(i)}</article>`;
    return `<article class="story regular">${postMeta(i)}<div class="story-main"><div class="reading">${title}${desc}</div>${media}</div>${comment}${stats(i)}</article>`;
  }
  function selector(names, focus, prefix, cls = '') {
    return `<div class="selector ${cls}">${many(names.map(([id, label]) => toggle(prefix + ':' + id, label, String(focus) === String(id))))}</div>`;
  }
  function feed() {
    const c = state.skin;
    const order = c === 'ion' ? [0, 1, 2, 3, 4, 5] : [1, 0, 2, 3, 4, 5];
    const lists = [
      order,
      order.filter((i) => following.has(posts[i].who)),
      [0, 1, 2, 3, 4, 5],
      [0, 5],
      [1, 3, 2, 4, 0, 5],
    ];
    const stories = lists[state.tab];
    const nav = `<div class="tabs">${selector(
      filters.map((text, i) => [i, text]),
      state.tab,
      'filter',
      'streamtabs'
    )}${ib('compact', state.compact ? 'grid' : 'list', state.compact ? '切换为阅读模式' : '切换为紧凑模式', 18, 'density')}</div>`;
    const strip =
      c === 'pop' && !state.compact && state.tab === 0
        ? `<div class="people-strip">${many([0, 1, 2, 3, 4, 5].map((n) => btn('author:' + n, `<span class="face-ring r${n}">${face(n, 48)}</span>${people[n]}`, 'creator')))}</div>`
        : '';
    const head =
      c === 'folio' && !state.compact && state.tab === 0
        ? `<div class="maghead"><h1>创作精选</h1><span>THE EDIT &nbsp; / &nbsp; 01</span></div>`
        : '';
    return `${nav}${strip}${head}<div class="stories">${many(stories.map((i, k) => card(i, !k && state.tab === 0))) || empty('暂时没有关注的作者，去发现看看。')}</div><div class="tail">已经读完这组示例</div>`;
  }
  function empty(text) {
    return `<div class="empty">${icon('book', 28)}${text}</div>`;
  }
  function header(title, d, after = '') {
    return `<div class="pane-head">${ib('back', d === 'ios' ? 'return' : 'back', '返回', 21)}<h1>${title}</h1><div>${after}</div></div>`;
  }
  function bubble(n, message, time, cls = '') {
    return `<div class="bubble ${cls}">${btn('author:' + n, face(n, 33), '', '查看' + people[n])}<div class="utterance"><div><b>${people[n]}</b><time>${time}</time></div><p>${esc(message)}</p></div></div>`;
  }
  function rail() {
    const i = state.route === 'home' ? 0 : state.id,
      p = posts[i];
    const skin = state.skin;
    const reading = related() && state.route !== 'related';
    const sub = watching.has(i);
    const others = [1, 3, 2, 0, 4].filter((j) => j !== i).slice(0, 3);
    const pick = `<div class="rail-more">${roundTitle(skin === 'folio' ? '编辑选读' : skin === 'pop' ? '热聊榜' : '大家也在读', 'page:discover', '更多')}${many(others.map((n, k) => btn('post:' + n, `<span>0${k + 1}</span><div>${posts[n].title}</div>`, 'ranking')))}</div>`;
    if (state.route === 'related' || state.route === 'lobby' || state.route === 'dm')
      return `<aside>${pick}<div class="side-card">${roundTitle('我的收藏', 'page:me', '全部')}${miniList([...saved].slice(0, 2))}</div></aside>`;
    const lines = localChat[i];
    return `<aside><div class="discussion"><div class="rowline"><h3><i class="live"></i>${reading ? '相关聊天' : skin === 'pop' ? '大家正在聊' : '正在聊'}</h3>${reading ? toggle('watch:' + i, sub ? '已订阅' : '订阅', sub, 'text-link') : btn('page:lobby', '全部聊天 ' + icon('next', 15), 'text-link')}</div>
 ${btn('post:' + i, icon('reply', 15) + `<span>${p.title}</span>`, 'hot-link')}
 ${many(lines.slice(-3).map(([n, m], k) => bubble(n, m, ['5 分钟前', '2 分钟前', '刚刚'][k])))}${btn('related:' + i, '加入讨论 ' + icon('arrow', 16), 'join')}
 </div>${pick}</aside>`;
  }
  function detail(d, comments) {
    const i = state.id,
      p = posts[i],
      rows = comments
        ? [...p.comments.map((t, j) => [(j + 2) % 5, t]), p.reply]
        : answers[i].map((t, j) => [j < p.answers.length ? (j + 1) % 5 : self, t]);
    return `${header('帖子详情', d, d === 'web' ? saveBtn(i) : '')}<article class="detail">
 ${postMeta(i)}<h1>${p.title}</h1>${i === 1 ? cover() : ''}<p>${p.summary}</p><p>${p.body}</p>
 <div class="related-box">${btn('related:' + i, icon('chat', 18) + `<b>相关聊天</b><span>${localChat[i].length} 条 · 成员可见</span>` + icon('next', 16), 'related-link')}${btn('related:' + i, `<span>${esc(localChat[i].at(-1)[1])}</span>`, 'excerpt')}</div>
 ${d === 'web' ? btn('response:' + i, icon('pen', 16) + '写回答', 'primary write') : ''}</article>
 <div class="contributions">${selector(
   [
     ['post', '回答 ' + answers[i].length],
     ['comments', '评论 ' + commentsCount(i)],
   ],
   comments ? 'comments' : 'post',
   'section'
 )}
 ${many(rows.map(([n, m], k) => bubble(n, m, k === rows.length - 1 ? '刚刚' : `${rows.length - k} 分钟前`, 'entry'))) || empty('还没有回答')}
 ${comments ? '' : btn('response:' + i, '写一个回答', 'text-link')}</div>`;
  }
  const dm = [
    [1, '你试过我做的笔记工具了吗？'],
    [self, '我正在试用，离线也能找到旧文件。'],
    [1, '太好了，等你分享使用体验！'],
  ];
  function messages(d) {
    const direct = state.mail === 'direct';
    const feed = notices
      .map((n, j) =>
        btn(
          'notice:' + j,
          `${face(n.who, 43)}<div><div class="notice-heading"><b>${people[n.who]}</b><time>${n.when}</time></div><span>${n.verb}</span><p>${n.body}</p><small>${posts[n.idx].title}</small></div>${read.has(j) ? '' : '<i class="new-dot"></i>'}`,
          'notice'
        )
      )
      .join('');
    return (
      header(
        '消息',
        d,
        (direct ? !dmRead : alerts())
          ? btn('clear', '全部已读', 'text-link', direct ? '会话全部已读' : '通知全部已读')
          : ''
      ) +
      `<div class="mail-page">${selector(
        [
          ['notices', `通知 ${dot(alerts())}`],
          ['direct', `会话 ${dot(Number(!dmRead))}`],
        ],
        state.mail,
        'mail'
      )}${direct ? btn('page:dm', face(1, 44) + `<div><b>北岛</b><p>${esc(dm.at(-1)[1])}</p></div>${dmRead ? '' : '<i class="new-dot"></i>'}`, 'notice') + btn('page:lobby', icon('chat', 34) + '公共聊天室' + icon('next', 17), 'menu-row') : feed}</div>`
    );
  }
  function thread(d) {
    const i = state.id,
      p = posts[i],
      direct = state.route === 'dm',
      lobby = state.route === 'lobby';
    if (lobby)
      return (
        header('公共聊天室', d) +
        `<div class="section lobby"><div class="hint">${icon('lock', 14)} 已激活成员可见</div>${many([0, 1, 3, 4].map((j) => `<div class="lobby-item">${btn('related:' + j, icon('chat', 17) + `<span>${posts[j].title}</span>` + icon('next', 16), 'hot-link')}${bubble(...localChat[j].at(-1), posts[j].time)}</div>`))}</div>`
      );
    const lines = direct ? dm : localChat[i];
    const input = direct ? 'dm' : i;
    const more = direct
      ? ''
      : toggle('watch:' + i, watching.has(i) ? '已订阅' : '订阅', watching.has(i), 'text-link');
    const top = direct
      ? ''
      : `${btn('post:' + i, `<b>原帖</b><span>${p.title}</span>${icon('next', 16)}`, 'thread-title')}<div class="privacy">${icon('lock', 13)} 成员可见 · ${lines.length} 条讨论 ${p.who !== self && !lines.some((l) => l[0] === self) ? '' : btn('review', '整理为回答', 'text-link')}</div>`;
    return `<div class="thread">${header(direct ? '北岛' : '相关聊天', d, more)}${top}<div class="stream">${many(lines.map(([n, m], k) => bubble(n, m, k === lines.length - 1 ? '刚刚' : `${lines.length - 1 - k} 分钟前`, n === self ? 'mine' : '')))}</div>
 <div class="chatbox"><input type="text" maxlength="500" autocomplete="off" data-field="thread" placeholder="${direct ? '发一条消息' : '发到同帖讨论…'}" aria-label="聊天内容" value="${esc(threadDraft[input] || '')}">${ib('send', 'send', '发送模拟消息', 19, 'primary')}</div></div>`;
  }
  function review(d) {
    const i = state.id,
      lines = localChat[i];
    return (
      header('整理为回答', d) +
      `<div class="section"><h3>挑选有用的发言</h3><p class="hint">仅作为写作参考。回答是公开内容，请先征得同意并移除隐私信息。</p>${many(lines.map(([n, m], j) => (posts[i].who === self || n === self ? toggle('pick:' + j, face(n, 30) + `<span><b>${people[n]}</b>${esc(m)}</span><i>${selected.has(j) ? icon('check', 15) : ''}</i>`, selected.has(j), 'pick') : '')))}${btn('summarize', `写入回答草稿（${selected.size}）`, 'primary wide', '', selected.size ? '' : 'disabled')}</div>`
    );
  }
  // Minimal mock editor: preview only the two marks available in the toolbar.
  function inlinePreview(input) {
    return esc(input).replace(/`([^`\n]+)`|\*\*([^*\n]+)\*\*/g, (_, code, strong) =>
      code ? `<code>${code}</code>` : `<strong>${strong}</strong>`
    );
  }
  function writer(d) {
    const i = state.id,
      a = state.route === 'response';
    if (a)
      return (
        header('写回答', d) +
        `<div class="section editor"><h3>${posts[i].title}</h3><textarea rows="9" aria-label="回答正文" data-field="answer" placeholder="分享你的解决方法…" maxlength="3000">${esc(work[i] || '')}</textarea><p class="hint">${icon('lock', 14)} 仅在本页演示。请核对引文，发布前移除隐私信息。</p>${btn('publish-answer', '模拟发布回答', 'primary wide')}</div>`
      );
    if (state.route === 'preview')
      return (
        header('预览', d) +
        `<div class="section detail"><div class="meta">${face(self, 38)}<b>${people[self]}</b>${draft.kind}</div><h1>${esc(draft.title) || '未命名草稿'}</h1><p>${inlinePreview(draft.body) || '尚未填写正文'}</p><p class="hint">演示草稿 · 不会发布到社区</p>${btn('back', '继续编辑', 'primary wide')}</div>`
      );
    return (
      header('写帖子', d, btn('page:preview', '预览', 'text-link')) +
      `<div class="section editor"><div class="format">${many(['讨论', '求助', '教程', '项目', '资源', '投票'].map((k) => toggle('kind:' + k, k, draft.kind === k)))}</div><input aria-label="文章标题" maxlength="120" placeholder="写一个标题" data-field="caption" value="${esc(draft.title)}"><textarea aria-label="帖子正文" maxlength="5000" rows="9" data-field="body" placeholder="分享你的经验、作品或问题…">${esc(draft.body)}</textarea><div class="format-tools">${ib('bold', 'bold', '添加粗体')}${ib('code', 'code', '插入代码')}<span class="hint">本页草稿 · 不会提交</span></div>${btn('page:preview', '预览帖子 ' + icon('arrow', 17), 'primary wide')}</div>`
    );
  }
  function miniList(ids) {
    return (
      many(
        ids.map((i) =>
          btn(
            'post:' + i,
            `<span><b>${posts[i].title}</b><small>${people[posts[i].who]} · ${posts[i].kind} · ${commentsCount(i)} 条评论</small></span>${icon('next', 16)}`,
            'menu-row'
          )
        )
      ) || empty('这里还没有帖子')
    );
  }
  function matches() {
    const term = state.query.trim().toLowerCase();
    return miniList(
      posts.flatMap((p, i) =>
        [p.title, p.summary, p.kind, p.tag, p.body, people[p.who], ...answers[i]]
          .join(' ')
          .toLowerCase()
          .includes(term)
          ? [i]
          : []
      )
    );
  }
  function library(d) {
    const my = state.route === 'me';
    const n = my ? self : state.author;
    if (state.route === 'search')
      return (
        header('搜索', d) +
        `<div class="section"><div class="search-field">${icon('find', 19)}<input type="search" data-field="search" aria-label="搜索内容" maxlength="80" placeholder="搜索帖子、作者和标签" value="${esc(state.query)}"></div><div class="results">${matches()}</div></div>`
      );
    if (my || state.route === 'person')
      return (
        header(my ? '我的' : '创作者主页', d) +
        `<div class="section profile-page"><div class="persona">${face(n, 75)}<h2>${people[n]}</h2><p>${bios[n]}</p>${my ? btn('page:compose', icon('pen', 15) + (draft.title || draft.body ? '继续写作' : '写帖子'), 'primary') : toggle('follow:' + n, following.has(n) ? '已关注' : '+ 关注', following.has(n), 'primary')}</div><h3>${my ? '我的收藏' : '最近创作'}</h3>${miniList(my ? [...saved] : posts.flatMap((p, j) => (p.who === n ? [j] : [])))}${my ? `${btn('page:messages', icon('bell', 18) + '<span>我的消息</span>' + dot(unread()) + icon('next', 16), 'menu-row')}${btn('theme', icon(state.dark ? 'sun' : 'moon', 18) + '<span>' + (state.dark ? '浅色主题' : '深色主题') + '</span>' + icon('next', 16), 'menu-row')}` : ''}</div>`
      );
    const market = state.route === 'market';
    return (
      header(market ? '作品集市' : '发现', d, ib('page:search', 'find', '搜索')) +
      `<div class="section discover">${selector(
        ['作品', '知识库', '创作者'].map((t) => [t, t]),
        channel,
        'channel'
      )}${channel === '作品' ? btn('post:1', cover() + `<h2>${posts[1].title}</h2><p>${posts[1].summary}</p>`, 'featured-work') + miniList([2, 4]) : channel === '知识库' ? miniList([2, 4, 0, 1]) : many(people.map((p, j) => btn('author:' + j, face(j, 40) + `<span><b>${p}</b><small>${bios[j]}</small></span>${icon('next', 15)}`, 'menu-row')))}</div>`
    );
  }
  // All device frames render the same selection; drafts are kept only in this page.
  function content(d) {
    switch (state.route) {
      case 'home':
        return feed();
      case 'post':
      case 'comments':
        return detail(d, state.route === 'comments');
      case 'lobby':
      case 'dm':
      case 'related':
        return thread(d);
      case 'messages':
        return messages(d);
      case 'review':
        return review(d);
      case 'response':
      case 'compose':
      case 'preview':
        return writer(d);
      default:
        return library(d);
    }
  }
  function device(d) {
    const web = d === 'web';
    return `<section class="device ${d} ${web ? 'desktop' : 'palm'}" aria-label="${platforms[d]}样机" data-device="${d}">${status(d)}${bar(d)}<div class="layout"><div class="scroller" data-scroll="${d}">${content(d)}</div>${web ? rail() : ''}</div>${dock(d)}</section>`;
  }
  function render(reset = false) {
    const prev = Object.fromEntries(all('[data-scroll]').map((el) => [el.dataset.scroll, el.scrollTop]));
    document.body.dataset.dark = state.dark ? 'yes' : 'no';
    document.body.dataset.skin = state.skin;
    document.body.dataset.mode = state.platform;
    document.body.dataset.page = state.route;
    toolbox();
    const devices = state.platform === 'all' ? ['web', 'android', 'ios'] : [state.platform];
    studio.innerHTML = devices
      .map(
        (d) =>
          `<div class="frame frame-${d}"><div class="caption">${platforms[d]}</div><div class="viewport">${device(d)}</div></div>`
      )
      .join('');
    fit();
    for (const el of all('[data-scroll]')) {
      if (!reset) el.scrollTop = prev[el.dataset.scroll] || 0;
      if (state.route === 'comments' && reset)
        el.scrollTop = el.querySelector('.contributions').offsetTop - 62;
    }
    for (const el of all('.stream')) el.scrollTop = el.scrollHeight;
  }
  // Scale the actual panes, not screenshots: keyboard and pointer targets stay live.
  function fit() {
    const mode = state.platform;
    if (mode !== 'all') return;
    const room = studio.clientWidth;
    const together = room >= 1060;
    const webW = together ? 1120 : Math.max(1000, Math.min(1240, room - 40));
    const factor = together ? Math.min(1, (room - 88) / (webW + 802)) : Math.min(1, (room - 28) / webW);
    studio.style.setProperty('--wide-size', webW + 'px');
    studio.style.setProperty('--web-zoom', String(factor));
    studio.style.setProperty(
      '--phone-zoom',
      String(together ? factor : Math.min(1, (room - 30) / (room >= 710 ? 824 : 398)))
    );
  }

  function jump(route, id = state.id, remember = true, author = state.author) {
    if (remember && (state.route !== route || state.id !== id || state.author !== author))
      history.push({
        route: state.route,
        id: state.id,
        author: state.author,
        scroll: Object.fromEntries(all('[data-scroll]').map((el) => [el.dataset.scroll, el.scrollTop])),
      });
    if (history.length > 30) history.shift();
    const moved = state.route !== route;
    state.id = id;
    state.route = route;
    state.author = author;
    if (route === 'home') history = [];
    if (route === 'post' || route === 'comments') selected.clear();
    if (route === 'market') channel = '作品';
    if (route === 'dm') dmRead = true;
    if (route === 'related')
      notices.forEach((n, j) => {
        if (n.type === 'related' && n.idx === id) read.add(j);
      });
    if (route === 'review') selected.clear();
    render(true);
    if (moved) for (const pane of all('.scroller')) pane.classList.add('enter');
    if (route === 'search') $('[data-field=search]').focus({ preventScroll: true });
  }
  function goBack() {
    const prev = history.pop();
    if (!prev) {
      jump('home', 0, false);
      return;
    }
    state.author = prev.author;
    jump(prev.route, prev.id, false);
    for (const el of all('[data-scroll]')) el.scrollTop = prev.scroll[el.dataset.scroll] || 0;
  }
  const flip = (s, n) => (s.has(n) ? s.delete(n) : s.add(n));
  const chatKey = () => (state.route === 'dm' ? 'dm' : state.id);
  function act(element) {
    const [op, val] = element.dataset.action.split(':');
    const n = Number(val);
    const i = state.id;
    switch (op) {
      case 'skin':
        state.skin = val;
        render(true);
        return;
      case 'device':
        state.platform = val;
        render(true);
        return;
      case 'theme':
        state.dark = !state.dark;
        break;
      case 'reset':
        samples();
        dm.splice(3);
        Object.assign(state, {
          route: 'home',
          id: 0,
          tab: 0,
          mail: 'notices',
          compact: false,
          query: '',
          author: 1,
        });
        render(true);
        note('已恢复示例');
        return;
      case 'page':
        if (val === 'messages' && state.route !== 'messages')
          state.mail = alerts() || dmRead ? 'notices' : 'direct';
        jump(val, val === 'home' ? 0 : i);
        return;
      case 'filter':
        state.tab = n;
        render(true);
        return;
      case 'compact':
        state.compact = !state.compact;
        render(true);
        return;
      case 'back':
        goBack();
        return;
      case 'author':
        jump(n === self ? 'me' : 'person', i, true, n);
        return;
      case 'follow':
        flip(following, n);
        break;
      case 'like':
        flip(liked, n);
        break;
      case 'save':
        flip(saved, n);
        note(saved.has(n) ? '已加入我的收藏' : '已取消收藏');
        break;
      case 'watch':
        flip(watching, n);
        note(watching.has(n) ? '已订阅这篇讨论' : '已取消订阅');
        break;
      case 'post':
      case 'comments':
      case 'related':
      case 'response':
        jump(op, n);
        return;
      case 'section':
        jump(val, i, false);
        for (const el of all('[data-scroll]')) {
          el.scrollTop = el.querySelector('.contributions').offsetTop - 62;
        }
        return;
      case 'mail':
        state.mail = val;
        break;
      case 'notice':
        read.add(n);
        jump(notices[n].type, notices[n].idx);
        return;
      case 'clear':
        if (state.mail === 'direct') {
          dmRead = true;
          note('会话已读，保留未读通知');
        } else {
          notices.forEach((_, j) => read.add(j));
          note('通知已读，保留未读会话');
        }
        break;
      case 'channel':
        channel = val;
        break;
      case 'kind':
        draft.kind = val;
        break;
      case 'review':
        jump('review');
        return;
      case 'pick':
        flip(selected, n);
        break;
      case 'summarize': {
        const lines = [...selected].sort((a, b) => a - b).map((j) => localChat[i][j][1]);
        if (!lines.length) return;
        const next = [work[i], ...lines].filter(Boolean).join('\n\n');
        if (next.length > 3000) {
          note('草稿过长，请少选几条');
          return;
        }
        work[i] = next;
        selected.clear();

        jump('response', i, false);
        note('已追加到本页草稿，未发布');
        return;
      }
      case 'publish-answer': {
        const text = work[i]?.trim();
        if (!text) {
          note('请先写下回答');
          return;
        }
        answers[i].push(text);
        work[i] = '';
        jump('post', i, false);
        note('仅在样机内添加了回答');
        for (const el of all('[data-scroll]')) el.scrollTop = el.scrollHeight;
        return;
      }
      case 'send': {
        const key = chatKey(),
          msg = threadDraft[key]?.trim();
        if (!msg) {
          note('请先输入内容');
          return;
        }
        (key === 'dm' ? dm : localChat[i]).push([self, msg]);
        threadDraft[key] = '';
        break;
      }
      case 'bold':
      case 'code': {
        const box = element.closest('.editor').querySelector('textarea');
        const mark = op === 'bold' ? '**' : '`';
        const selection = box.value.slice(box.selectionStart, box.selectionEnd) || '文字';
        if (
          box.value.length - (box.selectionEnd - box.selectionStart) + selection.length + mark.length * 2 >
          box.maxLength
        ) {
          note('正文已达长度上限');
          return;
        }
        box.setRangeText(mark + selection + mark, box.selectionStart, box.selectionEnd, 'end');
        box.dispatchEvent(new Event('input', { bubbles: true }));
        box.focus();
        return;
      }
    }
    render();
  }
  document.addEventListener('click', (event) => {
    const el = event.target.closest('button[data-action]');
    if (!el || el.disabled) return;
    const deviceScope = el.closest('.device')?.dataset.device;
    const name = el.dataset.action;
    act(el);
    if (event.detail === 0) {
      const scope = deviceScope ? document.querySelector(`[data-device="${deviceScope}"]`) : $('#controls');
      const candidate = scope?.querySelector(`[data-action="${name}"]`);
      (candidate || scope?.querySelector('[data-action=back]'))?.focus({ preventScroll: true });
    }
  });
  document.addEventListener('input', (e) => {
    const field = e.target.dataset.field;
    if (!field) return;
    const value = e.target.value;
    if (field === 'caption') draft.title = value;
    if (field === 'body') draft.body = value;
    if (field === 'answer') work[state.id] = value;
    if (field === 'thread') threadDraft[chatKey()] = value;
    if (field === 'search') {
      state.query = value;
      for (const list of all('.results')) list.innerHTML = matches();
    }
    for (const input of all(`[data-field="${field}"]`)) if (input !== e.target) input.value = value;
  });
  document.addEventListener('keydown', (e) => {
    if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'Enter' && e.target.dataset.field === 'thread') {
      e.preventDefault();
      const d = e.target.closest('.device').dataset.device;
      act(e.target.nextElementSibling);
      $(`[data-device="${d}"] [data-field=thread]`)?.focus({ preventScroll: true });
      return;
    }
    if (e.key === 'Escape' && state.route !== 'home') {
      goBack();
      return;
    }
    if (e.target.matches('input,textarea')) return;
    if (e.key === '/') {
      e.preventDefault();
      jump('search');
    }
  });
  window.addEventListener('resize', fit);
  jump(state.route, 0, false);
})();
