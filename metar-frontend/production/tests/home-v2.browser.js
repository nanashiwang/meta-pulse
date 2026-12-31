// Offline Chromium fixture. Set METAR_PLAYWRIGHT to the installed Playwright module
// and run node --test tests/home-v2.test.js. No HTTP server or live forum needed.
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const file = name => path.resolve(__dirname, '../src', name);
const read = name => fs.readFileSync(file(name), 'utf8');
const styles = ['../../src/styles.css','../../shared/theme-tokens.css','styles.css','lobby.css','home-v2.css',
  '../../../services/forum-plugin/user-center-pulse/back-button.css'].map(read).join('\n');
const shell = read('app.js');
function template(name) {
  const start = shell.search(new RegExp(`^  (?:async )?function ${name}\\(`,'m'));
  if (start < 0) throw Error('Missing shell template: ' + name);
  return shell.slice(start, shell.indexOf('\n  }', start) + 4);
}

async function fixture(browser, {width = 375, height = 667, english = false, dark = false, tag = '', guest = false, ads = true, fullShell = false, bound = false, activities = false} = {}) {
  const page = await browser.newPage({viewport:{width,height}, isMobile:width<=580, hasTouch:width<=580, serviceWorkers:'block'});
  page.setDefaultTimeout(3000);
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  // Deliver all assets from memory, abort anything unexpected.
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.hostname === 'example.invalid') {
      if (route.request().isNavigationRequest()) return route.fulfill({contentType:'text/html',body:'<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><body>'});
      if (['/metar-assets/community-android.webp','/metar-assets/community-download-qr.png'].includes(url.pathname)) {
        return route.fulfill({path:file('images/'+path.basename(url.pathname))});
      }
      if (fullShell && url.pathname === '/metar-assets/pulse-core.css') return route.fulfill({path:file('pulse-core.css')});
      if (fullShell && url.pathname === '/metar-assets/pulse-gift-hero.webp') return route.fulfill({path:file('images/pulse-gift-hero.webp')});
      if (url.pathname === '/metar-assets/brand-logo.jpg') return route.fulfill({path:file('images/brand-logo.jpg')});
      if (url.pathname === '/uploads/post/example.png') return route.fulfill({contentType:'image/png',
        body:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=','base64')});
    }
    errors.push('Unexpected request: ' + url.origin); return route.abort();
  });
  await page.goto('https://example.invalid/latest');
  await page.addStyleTag({content:styles});
  for (const name of ['i18n','route-policy','router','avatars','taxonomy','intents','discussion-stream','home-v2','tag-shortcuts','lobby']) {
    await page.addScriptTag({content:read(name + '.js')});
  }
  if (fullShell) {
    // Keep the real app router, account navigation, guards and destination mounts.
    await page.evaluate(template=>{
      document.body.innerHTML = `<div id="app"></div><div id="toast-root"></div><template id="metar-loading-template">${template}</template>`;
    },read('loading-view.html'));
    for (const name of ['theme','sidebar','loading','adapters','chat','home-ads','pulse-core','pulse-feed']) {
      await page.addScriptTag({content:read(name+'.js')});
    }
    await page.evaluate(({english,dark,guest,bound,activities})=>{
      MetarI18n.setLanguage(english?'en_US':'zh_CN');
      MetarTheme.installTheme(window).select(dark?'dark':'light');
      window.__metarSearchSuggestions = true;
      window.MetarGrowthPresentation = {};
      window.MetarGrowth = {View:class {async compact(){return '';}}};
      const user = guest ? null : {id:'7',username:'Lin',mail_status:1};
      const list = Array.from({length:12},(_,i)=>({id:String(i+1),title:`Community post ${i+1}`,user_info:{username:'Lin'}}));
      window.writes = 0;
      Object.assign(MetarAdapters.AnswerAdapter.prototype,{
        getCurrentUser:async()=>user, listQuestions:async()=>({list,count:list.length}),
        getProfile:async()=>user, listPersonalQuestions:async()=>({list:[]}),
        getBindingState:async()=>({status:bound?'bound':'unbound'}),
        request:async(name,options)=>{
          if (activities && /newyear(?:-community)?-public$/.test(name) && options?.anonymous) {
            return {phase:'login',server_time_ms:Date.parse('2027-01-01T10:00:00+08:00')};
          }
          if (options?.method && options.method!=='GET') window.writes++;
          return {list:[],count:0,checkin_amount:1};
        },
      });
      Object.assign(MetarAdapters.PulseAdapter.prototype,{
        summary:async()=>({}), rewards:async()=>({rewards:[]}),
        rules:async()=>({selection_version:3,enabled:true,ticket_count:1,period:{continuous:true}}),
        act:async()=>{window.writes++;},
        request:async(_,options)=>{
          if (options?.method && options.method!=='GET') window.writes++;
          return {likes:0,comments:0,received:0,earned:0,delivered:0,checked_in:false};
        },
      });
    },{english,dark,guest,bound,activities});
    await page.addScriptTag({content:shell});
    await page.waitForSelector(guest?'.lobby-gate a':'.lobby-panel');
    return {page,errors};
  }
  // Use the actual first-batch, native post, toolbar, header and bottom-nav markup.
  await page.addScriptTag({content:`
    ${shell.slice(shell.indexOf('  const ICONS ='),shell.indexOf('  function safeExternalUrl'))}
    ${shell.slice(shell.indexOf('  const link = (path,'),shell.indexOf('  const { questionHref,'))}
    ${shell.slice(shell.indexOf('  const { questionHref,'),shell.indexOf('  function tagName('))}
    ${['questionRow','discussionList','tagName','questionsPage','announcementLink','topbar','languageControl','toolsMenu','accountMenu','mobileBottom'].map(template).join('\n')}
    const {t,getLanguage,locale} = MetarI18n, avatar = MetarAvatars.markup;
    ${shell.match(/^  const questionOrders = .+$/m)[0]}
    const config = {siteName:'METAR',answerAskPath:'/questions/ask',answerLoginPath:'/login',answerRegisterPath:'/register'};
    const route = () => ({path:'/latest',query:new URLSearchParams()}), isHomePath=()=>true, TOOLS=[];
    const routeMatchesNavigation = (path,query,url) => path === url, isCommunityAdministrator=()=>false;
    const currentUserState = 'ready', currentUser = ${guest ? 'null' : "{id:'7',username:'Lin',mail_status:1}"};
    const taxonomy = {...MetarTaxonomy,scope:()=>''}, tagDirectory=null, navigationCatalogScope=null, tagPanelOpen=false;
    const navigationSequence=1, refreshTagPanel=()=>{};
    const followedRailMarkup=()=>'',tagPanelMarkup=()=>'',footer=()=>'',loadTagDirectory=async()=>{};
    const questions=[
      ['discussion','社区讨论与站务安排：本周有哪些新变化？'], ['project','分享一个用来整理本地 Markdown 笔记的作品'],
      ['tutorial','教程：如何从零开始搭建自己的工作流'],['help','如何让编辑器识别图片？'], ['resource','开发者常用工具清单'],
      ['poll','你最常用哪个编辑器？'],['discussion','分享一下最近的阅读心得']
    ].map(([metar_kind,title],i) => ({id:String(1+i),title,metar_kind,pin:i===0?2:0,answer_count:23,view_count:1250,
      tags:[{slug_name:i===0?'announcement':'wiki',display_name:i===0?'社区公告':'教程共建'}],
      metar_thumbnail:i===1?'/uploads/post/example.png':'',description:'本篇整理了使用过程中遇到的问题与解决方法，欢迎留言一起交流。',
      user_info:{username:'Lin'},participants:['Yue','Alex','June','Hao'].map(username=>({username})),contains_ai_generated:i===2}));
    const answer={listQuestions:async()=>({list:questions,count:questions.length})};
  `});
  await page.evaluate(async ({english,dark,tag,guest,ads}) => {
    MetarI18n.setLanguage(english ? 'en_US' : 'zh_CN');
    document.documentElement.lang = locale();
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.documentElement.className = 'community-wide';
    document.body.innerHTML = topbar() + '<main class="page"><div class="page-inner" id="view">' + await questionsPage(tag) + '</div></main>' + mobileBottom();
    const view = document.getElementById('view');
    window.unmount = MetarHomeV2.mount(view,{english});
    const catalog = {categories:taxonomy.categories,tags:taxonomy.tags};
    window.removeTags = await MetarTagShortcuts.mount(view.querySelector('[data-tag-shortcuts]'),{
      catalog:async()=>catalog,allTags:async()=>catalog.tags,owner:'7',selected:tag,english});
    if (ads) for (const ad of view.querySelectorAll('[data-home-ad]')) {
      ad.hidden = false;
      ad.innerHTML = '<a href="/latest"><img alt="" /></a><button aria-label="Close">×</button>';
    }
    view.querySelector('[data-rail-disclosure]').open = innerWidth > 900;
    window.reads = 0;
    const node = view.querySelector('[data-lobby]');
    if (node && !guest) {
      const draft = {};
      const chat = {Client:class {
        async get(op,params) { window.reads++; return {room:{kind:'lobby'},topic:params?.question_id?{title:'Example',count:1,speakers:1}:undefined,cursor:1,speakers:3,messages:[{seq:1,created_at:1,sender:{id:'1',username:'Lin'},body:'周末好！'}]}; }
      },mergeMessages:(_,rows)=>rows};
      window.mountRoom = () => MetarLobby.mount(node,{chat,api:{},user:'7',draft,current:()=>true,english,avatar,esc,profileHref,questionHref,icon:I,recommendations(){}});
      window.room = mountRoom();
      view.addEventListener('click',e=>{
        const button=e.target.closest('[data-lobby-share]');
        if (button) window.room.share('2','Example');
      });
    } else if (node) node.innerHTML = `<div class="lobby-gate">${I('chat')}<strong>${t('公共聊天室')}</strong>${external(config.answerLoginPath,t('登录后参与聊天'),'textlink')}</div>`;
  },{english,dark,tag,guest,ads});
  await page.evaluate(()=>document.fonts.ready.then(()=>new Promise(resolve => requestAnimationFrame(()=>requestAnimationFrame(resolve)))));
  return {page,errors};
}
module.exports = {fixture};
