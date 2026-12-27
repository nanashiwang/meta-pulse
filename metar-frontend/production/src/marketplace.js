/* Reviewed discovery metadata; Answer owns accounts, posts and discussion. */
(function(root) {
  'use strict';
  const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const t = (zh, en) => root.MetarI18n?.getLanguage() === 'en_US' ? en : zh;
  const uid = () => root.crypto.randomUUID();
  const query = values => new URLSearchParams(Object.entries(values || {}).filter(([,v]) => v !== '' && v != null)).toString();
  const safeURL = (value, github = false) => {
    try {
      const u = new URL(value);
      if (u.protocol !== 'https:' || u.username || u.password || u.search || u.hash) return '';
      if (github && (u.hostname !== 'github.com' || !/^\/[\w.-]+\/[\w.-]+$/.test(u.pathname))) return '';
      return u.href;
    } catch (_) { return ''; }
  };
  const link = (path, label, cls = 'btn') => `<a data-router class="${cls}" href="${esc(path)}">${label}</a>`;
  const external = (url, label, github = false) => {
    const href = safeURL(url, github);
    return href ? `<a class="btn" href="${esc(href)}" target="_blank" rel="noopener noreferrer">${label} ↗</a>` : '';
  };
  const postURL = id => /^\d+$/.test(String(id)) ? `/questions/${id}` : '/questions';
  const uses = {productivity:['效率工具','Productivity'],content:['内容创作','Content'],development:['开发工具','Development'],education:['学习教育','Education'],experiment:['趣味实验','Experiments'],other:['其他','Other']};
  const states = {draft:['草稿','Draft'],pending_review:['待审核','In review'],published:['已发布','Published'],changes_requested:['需修改','Changes requested'],archived:['已下架','Archived']};
  const stages = {feedback:['征集反馈','Seeking feedback'],building:['开发中','Building'],launched:['已有作品','Launched'],paused:['暂停','Paused']};
  const prices = {free:['免费','Free'],freemium:['有限免费','Freemium'],paid:['收费','Paid']};
  const workTypes = {
    tool:['编程工具','Developer tools'],visual:['原创视觉','Visual art'],animation:['动画','Animation'],game:['游戏','Games'],
    workflow:['工作流','Workflows'],prompt:['提示词','Prompts'],model_practice:['模型实践','Model practice'],other:['其他','Other'],
  };
  const topics = {
    build:['开发实战','Build & ship'],art:['视觉叙事','Visual storytelling'],play:['互动娱乐','Interactive play'],
    automation:['效率自动化','Automation'],learning:['学习分享','Learn together'],research:['模型实验室','Model lab'],
  };
  const rights = {original:['本人 / 团队原创','Original work'],authorized:['已获授权推荐','Shared with permission']};
  const responses = {useful:['有帮助','Helpful'],suggestion:['想看教程','Tutorial wanted'],issue:['遇到问题','Found an issue']};
  const known = (map,key) => Object.prototype.hasOwnProperty.call(map,key);
  const label = (map,key) => known(map,key) ? t(...map[key]) : '—';
  const typeOf = e => known(workTypes,e.work_type) ? e.work_type : e.display_mode==='play' ? 'game' : 'other';
  const creatorPath = username => `/marketplace?creator=${encodeURIComponent(username)}`;
  const profilePath = username => `/latest?creator=${encodeURIComponent(username)}`;
  const day = stamp => Number(stamp)>0 ? new Date(stamp*1000).toLocaleDateString(t('zh-CN','en-US'),{year:'numeric',month:'short',day:'numeric',timeZone:'Asia/Shanghai'}) : '';
  const hidden = (name,value) => value ? `<input type="hidden" name="${name}" value="${esc(value)}">` : '';
  const liveDemo = item => item.demo_status==='available' && safeURL(item.entry.demo_url);
  const canEmbed = item => item.entry.kind==='project' && item.entry.display_mode!=='play' && item.embed_allowed && liveDemo(item);
  const options = (map, selected, blank = '') => (blank ? `<option value="">${blank}</option>` : '') + Object.entries(map).map(([v,l]) => `<option value="${v}"${v === selected ? ' selected' : ''}>${t(...l)}</option>`).join('');
  const send = (answer, admin, value, key) => answer.request(`/metar/marketplace/${admin ? 'admin/' : ''}command`, {method:'POST', headers:{'Content-Type':'application/json','Idempotency-Key':key,'X-Metar-Request':'1'},body:JSON.stringify(value)});
  const api = {
    list:(a,v) => a.request(`/metar/marketplace/items?${query(v)}`),
    detail:(a,id) => a.request(`/metar/marketplace/items/${encodeURIComponent(id)}`),
    mine:(a,v) => a.request(`/metar/marketplace/mine?${query(v)}`),
    activity:(a,id) => api.mine(a,{view:'activity',id}),
    following:(a,v) => api.mine(a,{...v,view:'following'}),
    adminList:(a,v) => a.request(`/metar/marketplace/admin/items?${query(v)}`),
    command:(a,v,k=uid()) => send(a,false,v,k),
    review:(a,v,k=uid()) => send(a,true,v,k),
  };
  function introductionURL(kind,preset='') {
    const idea=kind==='idea';
    const template=idea ? t('## 为谁解决什么问题\n\n## 希望怎样使用\n\n## 输入与输出示例\n\n## 希望得到的帮助','## Who is it for and what problem does it solve?\n\n## How should it work?\n\n## Input and output examples\n\n## Feedback wanted') : t('## 这个项目做什么\n\n## 如何使用\n\n## 费用、AI 依赖与限制\n\n## 操作示例','## What does this project do?\n\n## How to use it\n\n## Pricing, AI dependencies and limits\n\n## Examples');
    const farmPost=!idea && preset==='token-farm';
    const title=farmPost?"Token 农场 · 星核训练站｜用昨日消费额度，养一间 AI 机房":t(idea?'我的 Vibe Coding 想法':'我的 Vibe Coding 项目',idea?'My Vibe Coding idea':'My Vibe Coding project');
    const body=farmPost?"我做了一个论坛小游戏：从一台空服务器起步，把 GPT、DeepSeek、Gemini、Claude、Kimi、Grok 六个品牌的星种放进机位训练。训练推进时，屏幕上的角色也会变换形态。\n\n**第一次怎么玩？** 用论坛账号登录并绑定元衡账号。每天北京时间 00:01 开始结算前一天已记录的消费额度（quota，不是 token 数）；结算成功后再进农场手动领种，不用守零点。选择待机服务器种下星种，训练完成后收取 Token 币，可以购买或升级机位，最多扩到 64 台。\n\n**机架上的光效是什么意思？** 金光是「满血」，蓝光是「自部署」。两种变异独立判定，极高机如果同时触发，一次收获会从 64 币变成 144 币。去好友机房使用两次降智道具，还可能让对方的角色变成豆包；想安心训练，也可以在播种时买保护。\n\n[进入 Token 农场](https://metarhub.com/games/token-farm/)\n\n游戏免费。「训练」是养成玩法，不会调用在线模型或产生额外推理费用，也不需要填写 API Key。正式进度由服务器保存，结算只用绑定账号的消费汇总，不读取对话内容。\n\n如果你抽到了双变异，欢迎贴张机架截图，让我看看是哪一系先满血自部署了。":template;
    const prefill=new URLSearchParams({prefill:encodeURIComponent(`---\ntitle: ${JSON.stringify(title)}\n---\n${body}`),tags:'vibe-coding',metar_kind:idea?'discussion':'project',metar_draft:'new'});
    return `/questions/ask?${prefill}`;
  }
  const farm={work_type:'game',topic:'play',display_mode:'play',cover_url:'https://metarhub.com/games/token-farm/token-farm-4x3.jpg',demo_url:'https://metarhub.com/games/token-farm/',kind:'project',use_case:'experiment',relation:'self',pricing:'free',summary:'在 64 格机房培养六系 AI 角色，一键训练、收获，观察满血、自部署和豆包变异。',access_note:'免费，需要论坛登录并绑定元衡账号；游戏不调用付费模型。',data_note:'正式机房进度由服务器保存，绑定账号的昨日消费额度用于发种。'};
  const coverSrc=v=>v===farm.cover_url?v:/^\/(?:uploads|upload|answer\/api\/v1\/file)\/[a-zA-Z0-9_/-]+[.](?:png|jpe?g|webp)$/.test(v||'')?v:'';
  // Answer cleans up uploads referenced only by the marketplace. Match the exact
  // published demo and old upload so a newly reviewed cover always takes priority.
  const legacyPlayCovers=[
    {demo:farm.demo_url,upload:'/uploads/post/5VW7QZSN5z7.jpg',src:farm.cover_url},
    {demo:'https://duobao.xiaolihh.top/',upload:'/uploads/post/5X5TF8eXJew.jpg',src:'/games/token-duobao/assets/forum-cover.webp'},
  ];
  function coverMedia(e,title,publicPlay=false){
    const bundled=publicPlay && legacyPlayCovers.find(c=>c.demo===e.demo_url && c.upload===e.cover_url);
    const src=bundled ? bundled.src : coverSrc(e.cover_url);
    return src?`<img loading="lazy" referrerpolicy="no-referrer" src="${esc(src)}" alt="${esc(title)}">`:'';
  }
  // Decode and normalise on-device. Never pass arbitrary URL input to the upload service.
  async function coverJPEG(file) {
    if(!file || !['image/jpeg','image/png','image/webp'].includes(file.type) || file.size<=0 || file.size>8*1024*1024) throw Error(t('请选择不超过 8 MB 的 JPG、PNG 或 WebP 图片。','Select a JPG, PNG or WebP up to 8 MB.'));
    const img=await root.createImageBitmap(file);
    try {
      const w=img.width,h=img.height;
      if(!w||!h||w*h>32000000)throw Error(t('图片尺寸无效或超过 3200 万像素。','Invalid image or larger than 32 megapixels.'));
      const width=Math.min(w,h*4/3),height=width*3/4,canvas=root.document.createElement('canvas');canvas.width=1200;canvas.height=900;
      const ctx=canvas.getContext('2d');ctx.fillStyle='#fff';ctx.fillRect(0,0,1200,900);ctx.drawImage(img,(w-width)/2,(h-height)/2,width,height,0,0,1200,900);
      const blob=await new Promise(resolve=>canvas.toBlob(resolve,'image/jpeg',0.88));if(!blob)throw Error(t('无法生成封面，请换一张图片。','Could not generate cover.'));return blob;
    } finally {img.close();}
  }
  function uploadedCover(value,origin){if(typeof value!=='string'||!value) return '';try{const u=new URL(value,origin);if(u.origin!==origin||u.username||u.password||u.search||u.hash)return '';return coverSrc(u.pathname);}catch(_){return '';}}
  // Free community events are authoritative. Only read their public list,
  // never a personal registration state. See member-pages.js for the writer.
  const eventTopicHeader = /^\[metar-marketplace-topic:([a-z]+)\]\r?\n/;
  function collectionEvent(v, selected, page) {
    if(v?.status!=='published' || typeof v.body!=='string')return null;
    const key=eventTopicHeader.exec(v.body)?.[1];
    if(!known(topics,key) || (selected && key!==selected))return null;
    if(!/^[1-9]\d{0,19}$/.test(v.id) || typeof v.title!=='string' || !v.title.trim())return null;
    const start=v.starts_at,end=v.ends_at;
    if(!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start<=0 || end<=start || end*1000<=Date.now() || end>8640000000000)return null;
    return {key,id:String(v.id),title:v.title,start,end,page};
  }
  function collectionEventsHTML(rows,selected) {
    const format=new Intl.DateTimeFormat(t('zh-CN','en-US'),{dateStyle:'medium',timeStyle:'short'});
    const time=n=>`<time datetime="${new Date(n*1000).toISOString()}">${esc(format.format(n*1000))}</time>`;
    return `<h2>${t('专题活动','Collection events')}</h2>
      <ul>${rows.map(v=>`<li>
        ${selected?'':link('/marketplace?topic='+v.key,esc(label(topics,v.key)),'badge green')}
        ${link(`/events?page=${v.page}&event=${v.id}`,esc(v.title)+' →','textlink')}
        <div>${time(v.start)} – ${time(v.end)}</div></li>`).join('')}</ul>
      <p>${t('时间按本机时区显示。专题展示不代表自动报名或获奖，请到活动页查看规则。','Times are local. Appearing in a collection does not register you or grant an award. See the event for details.')}</p>`;
  }
  function mountCollectionEvents(answer,slot,current) {
    const selected=slot.dataset.marketEvents;
    if(selected && !known(topics,selected))return;
    const limit=selected?3:Object.keys(topics).length;
    const rows=[],ids=new Set(),keys=new Set();
    let stopped=false,expiry;
    const live=()=>!stopped && current() && slot.isConnected;
    const idle=typeof root.requestIdleCallback==='function';
    function render(){
      if(!live())return;
      const now=Date.now(),active=rows.filter(v=>v.end*1000>now);
      if(expiry)root.clearTimeout(expiry);
      slot.innerHTML=active.length?collectionEventsHTML(active,selected):'';
      slot.hidden=!active.length;
      if(active.length){
        const until=Math.min(...active.map(v=>v.end*1000))-now;
        expiry=root.setTimeout(render,Math.min(until,2147483647));
      }
    }
    async function read(){
      // A bounded preview, not a second events directory: up to five public
      // pages, one entry per collection or three for a selected collection.
      for(let page=1;page<=5 && live();page++){
        const data=await answer.request(`/metar/events?page=${page}`);
        if(!live() || !Array.isArray(data?.items) || !data.items.length)return;
        const previous=rows.length;
        for(const v of data.items){
          const event=collectionEvent(v,selected,page);
          if(!event || ids.has(event.id) || (!selected && keys.has(event.key)))continue;
          ids.add(event.id);keys.add(event.key);rows.push(event);
          if(rows.length===limit)break;
        }
        if(rows.length!==previous)render();
        if(data.more!==true || rows.length===limit)return;
      }
    }
    // Do not block page(), show a placeholder, or replace working entries if
    // a later public page fails. Navigation invalidates all late responses.
    const start=()=>{void read().catch(()=>{});};
    const scheduled=idle?root.requestIdleCallback(start,{timeout:1500}):root.setTimeout(start,120);
    return ()=>{
      stopped=true;
      if(idle)root.cancelIdleCallback?.(scheduled);else root.clearTimeout(scheduled);
      if(expiry)root.clearTimeout(expiry);
    };
  }
  function author(item, detail = false) {
    const {username,display_name:name}=item.author || {},e=item.entry;
    const by=esc(name || username || '—');
    const profile=username ? link(profilePath(username),by,'market-author-link') : by;
    const attribution=e.relation==='recommendation'
      ? `${t('原作者：','Original author: ')}${esc(e.original_author)} · ${t('推荐：','Shared by ')}${profile}`
      : `${profile}${username && detail ? ` · ${link(creatorPath(username),t('作者作品','More by this creator'),'textlink')}` : ''}`;
    return `<div class="market-card-author">${attribution}</div>`;
  }
  function flags(item,privateMode=false) {
    const e=item.entry;
    const tags=e.kind==='idea' ? [label(stages,e.idea_stage),label(uses,e.use_case)] :
      [label(workTypes,typeOf(e)),e.topic ? label(topics,e.topic) : label(uses,e.use_case),esc(e.release_version)];
    if(privateMode)tags.push(label(states,item.status));
    return `<div class="market-card-flags">${item.featured?`<span class="badge green">${t('精选','Featured')}</span>`:''}${tags.filter(Boolean).map(text=>`<span class="badge">${text}</span>`).join('')}</div>`;
  }
  function card(item, privateMode=false, following=false) {
    const e=item.entry, work=e.kind==='project', detail=`/marketplace/item/${item.id}`;
    const approved=!privateMode && item.has_published && item.status==='published';
    const play=approved && work && e.display_mode==='play';
    const image=work ? coverMedia(e,item.title,!!play) : '';
    let face='';
    if(play){
      const url=liveDemo(item);
      const media=image+`<span>${url?t('直接游玩 ↗','Play now ↗'):t('暂不可玩','Unavailable')}</span>`;
      face=`<div class="market-game-face">${url?`<a href="${esc(url)}" target="_blank" rel="noopener noreferrer" aria-label="${esc(t('直接游玩：','Play: ')+item.title)}">${media}</a>`:media}</div>`;
    }else if(image && (approved||privateMode)){
      face=`<div class="market-v2-cover">${privateMode?image:link(detail,image,'market-cover-link')}</div>`;
    }
    const title=privateMode&&!item.title ? t('原帖不可用','Original post unavailable') : privateMode&&!item.has_published ? esc(item.title) : link(detail,esc(item.title),'market-title');
    const access=[e.github_url?'GitHub':'',e.demo_url&&!play ? (liveDemo(item)?(canEmbed(item)?t('可站内体验','Try here'):t('在线演示','Demo')):t('演示暂不可用','Demo unavailable')):'',e.pricing?label(prices,e.pricing):''].filter(Boolean).join(' · ');
    return `<article class="card market-card market-v2-card${play?' market-game':''}">${face}
      <div class="market-v2-body">${flags(item,privateMode)}<h2>${title}</h2>
      <p class="market-summary">${esc(e.summary)}</p>
      ${e.tech_stack?`<p class="muted market-stack">${esc(e.tech_stack)}</p>`:''}
      ${privateMode&&item.review_note?`<p class="market-review-note">${esc(item.review_note)}</p>`:''}
      ${author(item)}<div class="market-card-actions">
      ${privateMode?link(`/marketplace/publish?id=${item.id}&page=${item._page||1}`,t('查看 / 维护','View / manage'),'btn small'):
        `<span class="muted">${following?day(item.published_at):work?access:`${Number(item.answer_count)||0} ${t('条回答','answers')}`}</span>
        ${link(detail,play?t('介绍与讨论','Details & discussion'):work?t('查看作品','View work'):t('参与讨论','Discuss'),'textlink')}`}
      </div></div></article>`;
  }
  function feedbackPanel(data,viewer,user) {
    const {item,counts={}}=data;
    const controls=Object.entries(responses).map(([value,text])=>{
      const selected=viewer?.feedback===value;
      const caption=`${t(...text)} <b>${Number(counts[value])||0}</b>`;
      return viewer?.can_feedback?`<button class="btn" type="button" data-market-feedback="${selected?'':value}" aria-pressed="${!!selected}">${caption}</button>`:`<span>${caption}</span>`;
    }).join('');
    return `<section class="card card-pad market-v2-feedback" data-market-interactions>
      <div class="market-v2-row"><h2>${t('作品反馈','Feedback')}</h2><div class="market-main-actions">
        <span class="muted">${Number(counts.followers)||0} ${t('人关注','followers')}</span>
        ${viewer?`<button type="button" class="btn ${viewer.following?'':'primary'}" data-market-follow="${viewer.following?'unfollow':'follow'}" aria-pressed="${!!viewer.following}">${viewer.following?t('已关注 · 取消','Following · Unfollow'):t('关注作品','Follow work')}</button>`:!user?`<a class="btn" href="/users/login">${t('登录后关注或反馈','Sign in to follow or respond')}</a>`:''}
      </div></div><div class="market-v2-responses">${controls}</div>
      ${user&&!viewer?`<p role="status">${t('未能读取互动状态，请确认账号已激活并刷新。','Could not load your activity. Check activation and refresh.')}</p>`:''}
      <p class="muted">${viewer?.can_feedback?t('每人一项，再点可撤回。','Choose one; select again to withdraw. '):''}${t('文字反馈与问题报告请写在原帖，作者可在同一处回复。','Leave detailed feedback or bug reports on the original post.')}</p>
      <a class="textlink" href="${postURL(item.entry.question_id)}">${t('去原帖反馈','Discuss on the original post')} · ${Number(item.answer_count)||0} ${t('条回答','answers')} →</a>
      <p data-market-status role="status"></p></section>`;
  }
  function releasePanel(releases=[]) {
    if(!releases.length)return '';
    return `<section class="card card-pad market-v2-releases"><h2>${t('版本与更新日志','Release history')}</h2>
      <ol>${releases.map((r,index)=>`<li><div class="market-v2-row"><b>${esc(r.version)} ${index?'':`<span class="badge green">${t('当前版本','Current')}</span>`}</b><time>${day(r.published_at)}</time></div><p>${esc(r.changelog)}</p></li>`).join('')}</ol></section>`;
  }
  function rightsText(e){
    return `${e.rights?label(rights,e.rights):t('历史作品，未单独声明','Legacy listing; rights not declared')}${e.rights_note?' · '+esc(e.rights_note):''}`;
  }
  function playPanel(e) {
    return `<section data-market-player hidden class="market-player"><div class="between wrap"><h2>${t('在线体验','Live preview')}</h2><button class="btn" data-market-stop>${t('关闭体验','Close preview')}</button></div>
      <p role="status" data-market-frame-status>${t('正在载入。若无法显示，可使用外站演示。','Loading. If the preview does not work, open the external demo.')}</p><div data-market-frame></div>${external(e.demo_url,t('无法显示？打开外站演示','Preview unavailable? Open demo'))}</section>`;
  }
  function problem(field,zh,en){throw Object.assign(Error(t(zh,en)),{field});}
  function postRef(raw,origin){const text=String(raw||'').trim();if(/^[1-9]\d{0,19}$/.test(text))return text;
    try{const u=new URL(text,origin);const m=u.pathname.match(/^\/questions?\/([A-Za-z0-9]+)(?:\/|$)/);if(u.origin===origin&&!u.username&&!u.password&&m&&m[1]!=='ask')return m[1];}catch(_){}
    problem('question','请选择本人已发布的介绍帖，或粘贴该帖的网址。游戏入口、集市页和帖子标题都不是介绍帖地址。','Select your published introduction or paste its forum post URL, not the game URL or post title.');}
  function checkEntry(e,submit){
    for(const key of Object.keys(e))if(typeof e[key]==='string')e[key]=e[key].trim();
    if(e.display_mode==='play'&&['https://metarhub.com/games/token-farm',farm.demo_url].includes(e.demo_url))e.demo_url=farm.demo_url;
    if(e.demo_url && !(e.display_mode==='play'&&e.demo_url===farm.demo_url)){
      const s=safeURL(e.demo_url);if(!s||/[?#\\]/.test(e.demo_url))problem('demo_url','演示地址须为完整的 HTTPS 首页，不能有登录信息、? 参数或 # 片段。','Use the HTTPS demo homepage without credentials, query or fragment.');
      const u=new URL(s);if(/(^|\.)(metarhub\.com|metar\.uk)$/.test(u.hostname))problem('demo_url','Token 农场请选择「游玩卡」，演示地址填 https://metarhub.com/games/token-farm/ ，不要填封面或介绍帖链接。','For Token Farm select a play card and use the official game homepage.');
      if((u.port&&u.port!=='443')||!u.hostname.includes('.')||/(^|\.)(localhost|local|internal|lan|test|invalid|home\.arpa)$/.test(u.hostname)||/[\[\]:]/.test(u.hostname)||/\.\d+$/.test(u.hostname))problem('demo_url','演示地址必须是公开 HTTPS 域名，不接受 IP、内网或自定义端口。','Provide a public HTTPS hostname.');}
    if(e.github_url&&!safeURL(e.github_url,true))problem('github_url','GitHub 栏请填 https://github.com/作者/仓库；有演示地址可留空。','Enter a GitHub repository URL or leave it blank if you have a demo.');
    if(e.source_idea_id&&!/^[1-9]\d{0,19}$/.test(e.source_idea_id))problem('source_idea_id','来源想法 ID 只填已有集市想法的数字 ID；没有关联请留空。','Use a numeric marketplace idea ID or leave it blank.');
    if(e.work_type){
      if(e.release_version && !/^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,39}$/.test(e.release_version))problem('release_version','版本号请用字母或数字开头，可含 . _ + -，最多 40 字符。','Start with a letter or number. Use letters, numbers, . _ + - (40 characters max).');
      if(submit){
        if(!e.release_version)problem('release_version','请填写公开版本号，例如 1.0。','Add a public version such as 1.0.');
        if(!e.changelog)problem('changelog','请说明本版内容或更新。','Describe this release.');
        if(!e.content_confirmed)problem('content_confirmed','请确认原创或授权及内容声明。','Confirm rights and content compliance.');
        if(e.relation==='recommendation'&&!e.rights_note)problem('rights_note','请填写授权来源和使用范围。','Explain the permission and scope of use.');
      }
    }
    if(!submit)return;
    if(Array.from(e.summary).length<5)problem('summary','一句话说明至少需要 5 个字。','Add a description of at least five characters.');
    if(e.relation==='recommendation'&&!e.original_author)problem('original_author','推荐收录他人作品时需要填写原作者。','Name the original author for a recommendation.');
    if(e.kind==='project'&&!e.demo_url&&(e.display_mode==='play'||(!e.github_url && (!e.work_type||['tool','game'].includes(e.work_type)))))problem('demo_url','游玩卡需要演示地址；编程工具和游戏至少提供演示或 GitHub。','Play cards need a demo. Tools and games require a demo or GitHub repository.');
    if(e.demo_url){if(!e.pricing)problem('pricing','请选择费用，例如「免费」。','Select a pricing option.');if(!e.access_note)problem('access_note','请填写访问与 AI 费用说明，例如是否需要登录、是否额外收费。','Describe login requirements and AI costs.');if(!e.data_note)problem('data_note','请填写输入数据去向，例如保存在哪里、是否发送给第三方。','Describe where user data goes.');}
  }
  async function resolvePost(answer,ref,user,submit){let post;try{post=await answer.getQuestion(ref);}catch(err){if(err.status&&![400,404].includes(err.status))throw err;problem('question','未找到可读取的介绍帖，请先打开帖子确认已经发布。','Could not read that introduction post.');}
    if(!/^[1-9]\d{0,19}$/.test(post?.id||''))problem('question','没有找到该介绍帖的数字 ID，请从「我的帖子」中选择。','Select an introduction from your posts.');
    if(String(post?.user_info?.id)!==String(user.id))problem('question','这篇介绍帖不是当前论坛账号发布的，请选择自己的帖子。','Select a post authored by the signed-in account.');
    if(submit&&Number(post.show)!==1)problem('question','这篇介绍帖尚未公开，请先确认帖子已发布并公开可见。','The introduction must be public.');return String(post.id);}
  const errorText = error => {
    if(error?.field)return error.message;
    if(error?.code === 'storage_unavailable') return t('请允许浏览器站点存储后重试，以便在网络中断时恢复投稿。','Allow site storage before submitting so your request can be recovered after a network failure.');
    if (error?.status === 409 || error?.code === 'conflict') return t('投稿已变更、帖子已收录或版本号重复。更新日志有变时请使用新版本号。','The submission changed, this post is listed, or the version was reused. Use a new version for new notes. Refresh your submissions.');
    if (error?.status === 404) return t('这份作品或帖子已不可用。','This work or post is no longer available.');
    if (error?.status === 400) return t('请检查版本、声明、封面归属、关联帖和链接格式。演示需使用公开 HTTPS 地址，不能包含登录凭证、查询参数或片段。','Check required fields, post ownership and links. Use public HTTPS URLs without credentials, queries or fragments.');
    if (error?.status === 403 || error?.status === 401) return t('当前账号无权操作，请确认登录、邮箱激活及帖子归属。','Check your login, activation, post ownership and permissions.');
    if (error?.status === 429) return t('操作过于频繁，请稍后重试。','Too many requests. Try again shortly.');
    return t('暂时无法确认操作结果。请重试原操作，系统会恢复同一结果。','Unable to confirm the result. Retry the original operation to recover it.');
  };
  function reviewCard(item){
    const e=item.entry,pending=item.status==='pending_review';
    const decisions={};
    if(pending)Object.assign(decisions,{publish:['通过并发布','Approve & publish'],changes:['退回修改','Request changes']});
    if(item.has_published)decisions.availability=['更新线上体验 / 精选状态','Update live demo / featured status'];
    if(item.status!=='archived')decisions.archive=['下架','Archive'];
    return `<form class="card card-pad market-review mt24" data-market-review="${esc(item.id)}">
      <h2>${esc(item.title || t('原帖不可用','Original post unavailable'))} <span class="badge">${label(states,item.status)}</span></h2>
      ${flags(item)}${author(item)}
      <p>${e.display_mode==='play'?t('直接游玩 · 4:3 封面','Playable · 4:3 cover'):t('介绍卡','Introduction')} · ${label(uses,e.use_case)}</p>
      ${e.cover_url?`<div class="market-game-face market-game-preview">${coverMedia(e,item.title)}</div>`:''}
      <p>${esc(e.summary)}</p>
      <div class="market-main-actions">
        <a class="btn" href="${postURL(e.question_id)}" target="_blank" rel="noopener">${t('查看原帖','Read original post')} ↗</a>
        ${e.discussion_id?`<a class="btn" href="${postURL(e.discussion_id)}" target="_blank" rel="noopener">${t('查看关联讨论','Linked discussion')} ↗</a>`:''}
        ${e.source_idea_id?link('/marketplace/item/'+e.source_idea_id,t('来源想法','Source idea')):''}
        ${external(e.github_url,'GitHub',true)}${external(e.demo_url,t('检查演示','Check demo'))}
        ${item.has_published && item.title?link('/marketplace/item/'+item.id,t('对照线上版本','Compare public version')):''}
      </div>
      ${e.kind==='project'?`<dl>
        <dt>${t('原创与授权','Rights')}</dt><dd>${rightsText(e)}</dd>
        <dt>${t('内容声明','Content declaration')}</dt><dd>${e.content_confirmed?t('投稿人已确认','Confirmed by submitter'):t('未确认','Not confirmed')}</dd>
        <dt>${t('版本与更新日志','Release notes')}</dt><dd>${esc(e.release_version || '—')} · ${esc(e.changelog)}</dd>
        <dt>${t('费用与访问','Pricing & access')}</dt><dd>${label(prices,e.pricing)} · ${esc(e.access_note)}</dd>
        <dt>${t('数据去向','Data handling')}</dt><dd>${esc(e.data_note)}</dd>
        <dt>${t('技术栈 / 许可证','Stack / license')}</dt><dd>${esc(e.tech_stack)} / ${esc(e.license)}</dd>
        <dt>${t('申请站内体验','Embed requested')}</dt><dd>${e.embed_requested?t('是','Yes'):t('否','No')}</dd>
      </dl>`:''}
      ${item.live_entry?`<p class="market-review-note">${t('当前线上版本','Current public version')}: ${esc(item.live_entry.release_version || '—')} · ${esc(item.live_entry.summary)} ${external(item.live_entry.demo_url,t('检查线上演示','Check live demo'))}</p>`:''}
      ${item.review_note?`<p class="market-review-note">${esc(item.review_note)}</p>`:''}
      ${Object.keys(decisions).length?`<div class="market-form-grid">
        <label><span>${t('决定','Decision')}</span><select name="decision" required>${options(decisions,'',t('选择操作','Choose action'))}</select></label>
        <label><span>${t('演示状态','Demo status')}</span><select name="demo_status">${options({available:['可用','Available'],unavailable:['不可用','Unavailable']},item.demo_status)}</select></label>
        <label class="market-check"><input type="checkbox" name="embed_allowed" disabled><span>${t('允许站内嵌入（需确认作者许可）','Allow embed (verify author permission)')}</span></label>
        <label class="market-check"><input type="checkbox" name="featured"${item.featured?' checked':''}><span>${t('精选','Featured')}</span></label>
        <label class="market-wide market-check" data-market-confirm hidden><input type="checkbox" name="review_confirmed"><span>${t('已核对原帖、封面、原创或授权、版本与链接，内容符合社区规范。','I reviewed the original post, cover, rights, release and links for compliance with community rules.')}</span></label>
        <label class="market-wide"><span>${t('审核说明（作者可见，至少 2 字）','Review note (visible to author, at least 2 characters)')}</span><textarea name="reason" required minlength="2" maxlength="500"></textarea></label>
      </div><button class="btn primary" type="submit">${t('确认审核决定','Save review decision')}</button><p role="status" data-market-status></p>`:''}
    </form>`;
  }
  function entryFromForm(f){
    const idea=f.get('kind')==='idea', relation=f.get('relation');
    const entry={question_id:f.get('question'),kind:f.get('kind'),summary:f.get('summary'),use_case:f.get('use_case'),relation,
      original_author:relation==='recommendation'?f.get('original_author'):'',idea_stage:idea?f.get('idea_stage'):''};
    if(idea)return entry;
    for(const key of ['work_type','topic','release_version','changelog','discussion_id','source_idea_id','cover_url','demo_url','github_url','tech_stack','license','pricing','access_note','data_note','rights_note'])entry[key]=String(f.get(key)||'').trim();
    entry.content_confirmed=f.has('content_confirmed');
    entry.rights=entry.content_confirmed ? (relation==='self'?'original':'authorized') : '';
    entry.display_mode=f.get('display_mode')==='play'?'play':'';
    entry.embed_requested=!entry.display_mode && f.has('embed_requested');
    return entry;
  }
  async function resolveDiscussion(answer,entry,user,origin){
    if(!entry.discussion_id)return;
    try{
      const ref=postRef(entry.discussion_id,origin);
      entry.discussion_id=await resolvePost(answer,ref,user,true);
      if(entry.discussion_id===entry.question_id)problem('discussion_id','请选择另一篇帖子。','Select a different post.');
    }catch(error){
      if(!error.field)throw error;
      problem('discussion_id','关联讨论必须是本人另一篇公开帖子，或留空。','Choose another public post of yours for the discussion, or leave it blank.');
    }
  }
  class View {
    constructor(answer, admin) { this.answer=answer; this.admin=admin; this.generation=0; }
    dispose() {
      this.stopEvents?.();this.stopEvents=null;
      this.generation++;this.root=null;
    }
    async page(path, user, params) {
      this.dispose(); this.path=path; this.user=user; this.params=params; this.pending=null; this.storageUnavailable=false;
      this.session=this.answer.token?.();
      this.storageKey=user ? `metar-market-pending-v1:${user.id}` : null;
      if (this.storageKey) {
        let raw=null;
        try {raw=root.sessionStorage.getItem(this.storageKey);} catch(_) {this.storageUnavailable=true;}
        if(raw) {
          try {
            const pending=JSON.parse(raw);
            if (!pending || typeof pending.key !== 'string' || !pending.command || typeof pending.admin !== 'boolean') throw Error('invalid saved marketplace request');
            this.pending=pending;
          } catch(_) { this.storageUnavailable=true; }
        }
      }
      if(path === '/marketplace/publish') return this.editor();
      if(path === '/admin/marketplace') return this.queue();
      if(path === '/marketplace/mine') return params.get('view')==='following' ? this.list(true) : this.mine();
      if(path.startsWith('/marketplace/item/')) return this.detail(path.slice('/marketplace/item/'.length));
      return this.list();
    }
    publishLink(kind='') {
      const topic=this.path==='/marketplace' && this.params.get('kind')!=='idea' ? this.params.get('topic') : '';
      const params=query({kind,topic:known(topics,topic)?topic:''});
      return '/marketplace/publish'+(params?'?'+params:'');
    }
    header(title, description = '') {
      return `<div class="page-title market-v2-header"><div><h1>${title}</h1>${description?`<p class="muted">${description}</p>`:''}</div>
        <nav class="market-header-actions" aria-label="${t('集市导航','Marketplace navigation')}">
          ${link('/marketplace',t('逛集市','Explore'))}
          ${link('/marketplace/mine?view=following',t('关注的作品','Following'))}
          ${link('/marketplace/mine',t('我的发布','My submissions'))}
          ${link(this.publishLink(),t('发布作品 / 想法','Share work / idea'),'btn primary')}
        </nav></div>`;
    }
    recovery() { return this.pending ? `<section class="card card-pad market-recovery"><p role="status">${t('有一个操作尚未确认。重试会使用原请求，避免重复操作。','A previous operation is unconfirmed. Retry it to avoid duplicates.')}</p><button class="btn primary" data-market-retry>${t('重试原操作','Retry original operation')}</button></section>` : ''; }
    pager(data) {
      const page=data.page, total=Math.ceil(data.count/data.page_size);
      const url=n => {const p=new URLSearchParams(this.params);p.set('page',n);return `${this.path}?${p}`;};
      return total>1 ? `<nav class="market-pagination" aria-label="${t('分页','Pagination')}">${page>1 ? link(url(page-1),t('上一页','Previous')) : ''}<span>${page} / ${total}</span>${page<total ? link(url(page+1),t('下一页','Next')) : ''}</nav>` : '';
    }
    async list(following=false) {
      const p=this.params, work=following || p.get('kind')!=='idea';
      const values={kind:work?'project':'idea',q:p.get('q') || '',use_case:p.get('use_case') || '',
        order:p.get('order') || (following?'newest':'featured'),page:p.get('page') || 1};
      if(work)for(const field of ['creator','work_type','topic','capability'])values[field]=p.get(field)||'';
      const data=following?await api.following(this.answer,values):await api.list(this.answer,values);
      const reset=following?'/marketplace/mine?view=following':work?'/marketplace':'/marketplace?kind=idea';
      const filterURL=changes=>`${this.path}?${query({...values,view:following?'following':'',page:'',...changes})}`;
      const tab=(url,caption,active)=>`<a data-router class="discussion-tab${active?' active':''}" ${active?'aria-current="page"':''} href="${url}">${caption}</a>`;
      const heading=following?t('关注的作品','Works you follow'):t('作品集市','Marketplace');
      const intro=following?t('按审核上线时间查看你关注的作品，打开详情查看版本变化。','See newly approved updates and open a work for release notes.'):
        t('Vibe Coding · 发现社区创作的工具、影像和实践，或一起实现新想法。','Vibe Coding · Explore community tools, art and experiments or build on an idea.');
      const control=(name,caption,map,blank='')=>`<label><span>${caption}</span><select name="${name}">${options(map,values[name],blank)}</select></label>`;
      return this.header(heading,intro)+this.recovery()+`
        ${following?'':`<nav class="discussion-tabs">${tab('/marketplace?kind=project',t('作品','Works'),work)}${tab('/marketplace?kind=idea',t('想法讨论','Ideas & discussions'),!work)}</nav>`}
        ${values.creator?`<div class="market-v2-creator">${link(profilePath(values.creator),'@'+esc(values.creator),'textlink')} ${t('的作品',' · Works')}
          ${link(filterURL({creator:''}),t('移除作者筛选 ×','Clear creator ×'),'textlink')}</div>`:''}
        ${work?`<nav class="market-v2-topics" aria-label="${t('作品专题','Collections')}">
          ${Object.entries({'':['全部专题','All collections'],...topics}).map(([value,text])=>`<a data-router href="${esc(filterURL({topic:value}))}" ${values.topic===value?'aria-current="page"':''}>${t(...text)}</a>`).join('')}
        </nav>`:''}
        ${work&&!following&&!values.creator?`<section class="market-v2-events" data-market-events="${esc(values.topic)}" hidden></section>`:''}
        <form class="market-filters market-v2-filters" data-market-filter>
          ${hidden('kind',values.kind)}${hidden('view',following?'following':'')}${hidden('topic',values.topic)}${hidden('creator',values.creator)}
          <label><span>${t('搜索','Search')}</span><input type="search" name="q" value="${esc(values.q)}" maxlength="80" placeholder="${t('标题、简介、技术栈…','Title, summary, stack…')}"></label>
          ${work?control('work_type',t('作品类型','Type'),workTypes,t('全部类型','All types')):''}
          ${control('use_case',t('用途','Use case'),uses,t('全部用途','All uses'))}
          ${work?control('capability',t('体验方式','Access'),{demo:['在线演示','Online demo'],github:['GitHub 仓库','GitHub repository']},t('全部方式','All access')):''}
          ${control('order',t('排序','Sort'),{featured:['精选优先','Featured first'],newest:['最新发布','Newest']})}
          <button class="btn primary">${t('筛选','Filter')}</button>
        </form>
        <div class="market-v2-row market-count"><span class="muted">${data.count} ${t('个结果','results')}</span>${link(reset,t('重置筛选','Reset filters'),'textlink')}</div>
        <div class="market-grid">${data.items.map(i=>card(i,false,following)).join('')}</div>
        ${data.items.length?'':`<section class="card card-pad market-empty"><h2>${t('没有匹配的内容','No matching entries')}</h2>
          <p>${following?t('在作品详情关注感兴趣的作品，或调整筛选条件。','Follow a work on its detail page, or change the filters.'):t('换个专题或调整筛选条件，也可以分享你的创作。','Try another collection, adjust your filters or share your work.')}</p>
          ${following?link('/marketplace',t('逛集市','Explore'),'btn primary'):link(this.publishLink(values.kind),t('发布到集市','Share with the marketplace'),'btn primary')}</section>`}
        ${this.pager(data)}`;
    }
    async detail(id) {
      if(!/^[1-9]\d{0,19}$/.test(id))throw Error(t('无效作品编号','Invalid listing ID'));
      const data=await api.detail(this.answer,id), {item,discussion}=data,e=item.entry,work=e.kind==='project';
      this.item=item;
      let viewer=null;
      if(this.user && work){
        try { viewer=await api.activity(this.answer,id); } catch(_) { /* Public reading never depends on a private request. */ }
      }
      const image=work?coverMedia(e,item.title,e.display_mode==='play'):'';
      const embed=canEmbed(item);
      return this.header(esc(item.title),esc(e.summary))+this.recovery()+`
        <section class="card card-pad market-detail market-v2-detail">
        <div class="market-v2-overview${image?' with-cover':''}">
          ${image?`<div class="market-v2-cover">${image}</div>`:''}
          <div>${flags(item)}${author(item,true)}
          <div class="market-main-actions">
            ${embed?`<button class="btn primary" data-market-run>${t('站内体验','Try here')}</button>`:''}
            ${liveDemo(item)?external(e.demo_url,e.display_mode==='play'?t('直接游玩','Play now'):t('打开外站演示','Open demo')):''}
            ${external(e.github_url,t('前往 GitHub','View on GitHub'),true)}
            <a class="btn" href="${postURL(e.question_id)}">${t('查看介绍 · 讨论 · 收藏','Read · Discuss · Bookmark')}</a>
            ${!work?link(`/marketplace/publish?kind=project&source=${item.id}`,t('实现这个想法','Build this idea')):''}
            ${this.user?.username && item.author?.username===this.user.username?link(`/marketplace/publish?id=${item.id}`,t('维护投稿','Manage listing')):''}
          </div>
          ${work?`<dl><dt>${t('用途','Use case')}</dt><dd>${label(uses,e.use_case)}</dd>
            <dt>${t('技术栈 / 工具','Stack / tools')}</dt><dd>${esc(e.tech_stack || '—')}</dd>
            <dt>${t('原创与授权声明','Rights declaration')}</dt><dd>${rightsText(e)}</dd>
            <dt>${t('许可证（投稿者声明）','License (as declared)')}</dt><dd>${esc(e.license || t('未声明；不代表可自由使用','Unspecified; check usage rights'))}</dd></dl>`:''}
          </div>
        </div>
        ${e.demo_url?`<div class="market-disclosure"><h2>${t('体验前了解','Before you try')}</h2><dl>
          <dt>${t('费用','Pricing')}</dt><dd>${label(prices,e.pricing)}</dd>
          <dt>${t('访问与 AI 费用说明','Access & AI costs')}</dt><dd>${esc(e.access_note)}</dd>
          <dt>${t('输入数据去向','Where your data goes')}</dt><dd>${esc(e.data_note)}</dd></dl>
          <p>${t('应用由作者或第三方提供。请先阅读说明，不要提交个人隐私或密钥。','This application is provided by its author or a third party. Do not enter secrets or personal data.')}</p>
          ${!liveDemo(item)?`<p role="status">${t('演示暂不可用，仍可参与讨论。','Demo unavailable. You can still join the discussion.')}</p>`:''}</div>`:''}
        ${embed?playPanel(e):''}</section>
        ${work?`<div class="market-v2-updates">${feedbackPanel(data,viewer,this.user)}${releasePanel(data.releases)}</div>`:''}
        ${discussion?`<section class="card card-pad mt24 market-v2-related"><h2>${t('关联讨论','Related discussion')}</h2><a class="textlink" href="${postURL(discussion.id)}">${esc(discussion.title)} · ${Number(discussion.answer_count)||0} ${t('条回答','answers')} →</a></section>`:''}
        ${data.source?`<section class="card card-pad mt24"><h2>${t('来自这个想法','Inspired by')}</h2>${link(`/marketplace/item/${data.source.id}`,esc(data.source.title),'textlink')}</section>`:''}
        ${data.projects?.length?`<section class="mt24"><h2>${t('这个想法诞生的作品','Projects built from this idea')}</h2><div class="market-grid">${data.projects.map(i=>card(i)).join('')}</div></section>`:''}`;
    }
    async mine() {
      const data=await api.mine(this.answer,{page:this.params.get('page') || 1});this.items=data.items;
      return this.header(t('我的集市发布','My submissions'),t('跟进审核结果、更新项目信息和管理上线状态。','Track reviews and maintain your projects.'))+this.recovery()+`<div class="market-grid">${data.items.map(i=>card({...i,_page:data.page},true)).join('')}</div>${!data.items.length?`<section class="card card-pad">${t('你还没有投稿，先分享一个项目或想法吧。','You have no submissions yet. Share a project or an idea.')}</section>`:''}${this.pager(data)}`;
    }
    async editor() {
      const id=this.params.get('id');let item=null;
      if(id){
        const data=await api.mine(this.answer,{id});
        item=data.items.find(i=>i.id===id);
        if(!item)throw Error(t('未找到这份投稿，请从我的发布进入。','Entry not found. Open it from My submissions.'));
      }
      this.item=item;
      const e=item?.entry || {kind:this.params.get('kind')==='idea'?'idea':'project',use_case:'productivity',relation:'self',idea_stage:'feedback',source_idea_id:this.params.get('source') || ''};
      const topic=this.params.get('topic');
      if(!item && e.kind==='project' && known(topics,topic))e.topic=topic;
      if(!item && this.params.get('preset')==='token-farm')Object.assign(e,farm);
      else if(!item && this.params.get('display')==='play')Object.assign(e,{display_mode:'play',work_type:'game'});
      let posts=[];
      if(!item || e.kind==='project'){
        try {posts=(await this.answer.listPersonalQuestions(this.user.username,{pageSize:50})).list || [];} catch(_) { /* Pasted native URLs work independently of this convenience list. */ }
      }
      const frozen=item?.status==='pending_review';
      const field=(name,zh,en,max=255)=>`<label><span>${t(zh,en)}</span><input name="${name}" value="${esc(e[name])}" maxlength="${max}"></label>`;
      const note=(name,zh,en,max,rows=2)=>`<label class="market-wide"><span>${t(zh,en)}</span><textarea name="${name}" maxlength="${max}" rows="${rows}">${esc(e[name])}</textarea></label>`;
      const pick=(name,zh,en,map,value,blank='')=>`<label><span>${t(zh,en)}</span><select name="${name}">${options(map,value,blank)}</select></label>`;
      const group=(zh,en)=>`<h3 class="market-wide market-v2-group">${t(zh,en)}</h3>`;
      const current=item?.live_entry || (item?.has_published?e:null);
      return this.header(t('发布到作品集市','Share with the marketplace'),t('先发布社区介绍，再补充收录信息。讨论和收藏都留在同一个帖子。','Publish a community introduction, then add listing details. Discussions and bookmarks stay with the original post.'))+this.recovery()+`
        <section class="card card-pad market-publish-intro">
          <h2>${t('1. 准备介绍与讨论帖','1. Prepare your introduction')}</h2>
          <p>${t('原帖按社区规则独立公开。使用模板发帖后回到这里，选择本人帖子或粘贴帖子地址。','The original post follows forum visibility rules. Publish from the template, then select your post or paste its URL here.')}</p>
          <a class="btn" data-market-template href="${esc(introductionURL(e.kind,this.params.get('preset')))}" target="_blank" rel="noopener">${this.params.get('preset')==='token-farm'?t('打开已写好的农场介绍帖','Open prepared Token Farm post'):t('用模板发布介绍帖','Create introduction from template')} ↗</a>
          ${item?`<a class="btn" href="${postURL(e.question_id)}" target="_blank" rel="noopener">${t('打开原帖','Open original post')} ↗</a>`:''}
        </section>
        <form class="card card-pad market-form mt24" data-market-editor>
          <h2>${t('2. 填写收录信息','2. Add listing details')}</h2>
          ${item?`<p class="market-review-note">${label(states,item.status)}${item.review_note?` · ${esc(item.review_note)}`:''}</p>`:''}
          ${current?`<p>${t('更新需重新审核，期间保留已上线版本。','Updates require review. The approved version stays live during review.')} ${link(`/marketplace/item/${id}`,esc(current.release_version || t('查看线上版本','View public listing')),'textlink')}</p>`:''}
          ${frozen?`<p>${t('待审核期间不能编辑；下架会同时撤回已公开的版本。','Submissions under review are read-only. Archiving also removes the public listing.')}</p>`:''}
          <fieldset${frozen?' disabled':''}><div class="market-form-grid">
            <label><span>${t('投稿类型','Listing')}</span><select name="kind"${item?' disabled':''}>${options({project:['作品','Work'],idea:['想法讨论','Idea']},e.kind)}</select>${item?hidden('kind',e.kind):''}</label>
            ${pick('use_case','用途','Use case',uses,e.use_case)}
            <label class="market-wide"><span>${t('介绍帖地址或数字 ID（仅本人帖子）','Your introduction post URL or numeric ID')}</span>
              <input name="question" value="${esc(e.question_id?postURL(e.question_id):this.params.get('question')||'')}" required list="market-own-posts"${item?' readonly':''}>
              <datalist id="market-own-posts">${posts.map(p=>`<option value="/questions/${esc(p.id)}">${esc(p.title)}</option>`).join('')}</datalist>
            </label>
            ${note('summary','一句话说明（提交审核时 5–280 字）','Short description (5–280 characters for review)',280,3)}
            ${pick('relation','作者关系','Attribution',{self:['本人 / 团队作品','My / our work'],recommendation:['推荐收录他人作品','Recommend someone else’s work']},e.relation)}
            ${field('original_author','原作者（推荐收录必填）','Original author (required for recommendations)',120)}
            <div class="market-wide market-form-grid" data-market-project${e.kind==='idea'?' hidden':''}>
              ${group('分类与版本','Classification and release')}
              ${pick('work_type','作品类型','Work type',workTypes,e.work_type || (item?typeOf(e):'tool'))}
              ${pick('topic','作品专题','Collection',topics,e.topic,t('不加入专题','No collection'))}
              ${field('release_version','公开版本号（例：1.0）','Public version (e.g. 1.0)',40)}
              <small class="market-v2-hint">${t('只修正资料时可保留原版本和日志。更改日志请使用新版本号。','Keep both version and notes for metadata-only edits. Use a new version when notes change.')}</small>
              ${note('changelog','本版内容 / 更新日志（提交必填，公开）','Release notes (required for review, public)',1000,4)}
              ${group('封面与演示','Cover and demo')}
              ${pick('display_mode','卡片样式','Card style',{intro:['介绍卡：查看作品详情','Introduction / details'],play:['游玩卡：点击封面直接玩','Cover / play directly']},e.display_mode||'intro')}
              <small class="market-v2-hint">${t('游玩卡需要封面和演示。编程工具、游戏至少提供 GitHub 或演示，其他类型可直接在介绍帖展示。','Play cards need a cover and demo. Tools and games need GitHub or a demo; other works can be shared in the post.')}</small>
              <div class="market-wide" data-cover-fields>
                <label><span>${t('上传作品封面','Upload cover')}</span><input type="file" accept="image/jpeg,image/png,image/webp" data-cover-file aria-describedby="market-cover-help"></label>
                <input type="hidden" name="cover_url" value="${esc(e.cover_url || '')}">
                <small id="market-cover-help">${t('选择 JPG、PNG 或 WebP，最多 8 MB。自动居中裁成 4:3，建议 1200 × 900。','Select a JPG, PNG or WebP up to 8 MB. Cropped to 4:3; 1200 × 900 recommended.')}</small>
                <div class="market-game-face market-game-preview" data-cover-preview${coverSrc(e.cover_url)?'':' hidden'}>${coverMedia(e,t('封面预览','Cover preview'))}</div>
                <button type="button" class="btn small" data-cover-remove${coverSrc(e.cover_url)?'':' hidden'}>${t('移除封面','Remove cover')}</button>
                <p role="status" data-cover-status></p>
              </div>
              ${field('github_url','GitHub 仓库地址','GitHub repository URL',512)}${field('demo_url','HTTPS 演示地址','HTTPS demo URL',512)}
              ${field('tech_stack','技术栈 / 创作工具','Stack / creative tools')}
              ${pick('pricing','费用','Pricing',prices,e.pricing,t('请选择（有演示必填）','Select (required for demos)'))}
              ${note('access_note','访问与 AI 费用：登录要求、是否用 AI、由谁付费（有演示必填）','Access & AI costs: login, AI use and who pays (required for demos)',300)}
              ${note('data_note','输入数据去向：发送给谁、是否保存（有演示必填）','Data: recipients and retention (required for demos)',500)}
              <label class="market-wide market-check"><input type="checkbox" name="embed_requested"${e.embed_requested?' checked':''}><span>${t('我已获得嵌入许可，申请站内体验（需审核）','I have permission to embed this demo and request an on-site preview (subject to review)')}</span></label>
              ${group('讨论与使用授权','Discussion and rights')}
              <label><span>${t('另一个本人公开讨论帖地址或 ID（可选）','Another public discussion of yours (URL or ID, optional)')}</span><input name="discussion_id" list="market-own-posts" value="${esc(e.discussion_id?postURL(e.discussion_id):'')}"></label>
              ${field('source_idea_id','来源想法的集市 ID（可选）','Source idea marketplace ID (optional)',20)}
              ${field('license','许可证（不清楚可留空）','License (leave blank if unknown)',64)}
              <small class="market-v2-hint">${t('未声明许可证不代表允许自由使用。请勿提交私密材料。','An unspecified license does not grant reuse rights. Do not submit private documents.')}</small>
              ${note('rights_note','公开署名、授权来源与使用范围（推荐收录必填）','Public attribution and scope of permission (required for recommendations)',300)}
              <label class="market-wide market-check"><input type="checkbox" name="content_confirmed"${frozen&&e.content_confirmed?' checked':''}><span data-market-declaration>${t('我确认拥有作品和封面的发布权，内容符合社区规范。','I have permission to publish this work and cover, and the content follows community rules.')}</span></label>
            </div>
            <label data-market-idea${e.kind==='idea'?'':' hidden'}><span>${t('想法进度','Idea stage')}</span><select name="idea_stage">${options(stages,e.idea_stage || 'feedback')}</select></label>
          </div>
          <div class="market-main-actions">${!current?`<button class="btn" type="submit" name="op" value="save_draft" formnovalidate>${t('保存草稿','Save draft')}</button>`:''}
            <button class="btn primary" type="submit" name="op" value="submit">${current?t('提交更新审核','Submit update for review'):t('提交审核','Submit for review')}</button></div>
          </fieldset>
          ${item&&item.status!=='archived'?`<button class="btn" type="button" data-market-archive>${t('下架 / 撤回投稿','Archive / withdraw')}</button>`:''}
          <p role="status" data-market-status></p>
        </form>`;
    }
    async queue() {
      const status=this.params.get('status') || 'pending_review';
      const data=await api.adminList(this.admin,{status:status==='all'?'':status,page:this.params.get('page') || 1});this.items=data.items;
      return this.header(t('集市审核','Marketplace review'),t('核对原帖、封面、作者授权、版本内容、费用、数据去向和嵌入许可。','Check the post, cover, rights, release, pricing, data handling and permission to embed.'))+this.recovery()+`
        <section class="card card-pad mt24"><h2>${t('后台添加作品','Add a listing')}</h2>
          <p>${t('新增作品仍需提交审核。','New entries require review.')}</p>
          <div class="market-main-actions">${link('/marketplace/publish',t('添加介绍卡','Add introduction card'))}${link('/marketplace/publish?display=play',t('添加游玩卡','Add playable card'))}${link('/marketplace/publish?preset=token-farm',t('添加 Token 农场（预填）','Add Token Farm preset'),'btn primary')}</div>
        </section>
        <form class="market-filters" data-market-filter><label><span>${t('状态','Status')}</span><select name="status">${options({...states,all:['全部','All']},status)}</select></label><button class="btn">${t('筛选','Filter')}</button></form>
        ${data.items.map(reviewCard).join('')}
        ${!data.items.length?`<section class="card card-pad">${t('当前没有待处理内容。','No entries to review.')}</section>`:''}${this.pager(data)}`;
    }
    async command(command, admin = false) {
      if(this.pending)throw Error('pending');
      if(!this.storageKey || this.storageUnavailable)throw Object.assign(Error('storage unavailable'),{code:'storage_unavailable'});
      if(this.answer.token && this.answer.token()!==this.session)throw Object.assign(Error('session changed'),{status:401});
      this.pending={key:uid(),command,admin};
      // Persist before sending. A failed response replays the same command/key,
      // including after reload or a confirmed mutation followed by a failed read.
      try {root.sessionStorage.setItem(this.storageKey,JSON.stringify(this.pending));}
      catch(_){this.pending=null;throw Object.assign(Error('storage unavailable'),{code:'storage_unavailable'});}
      return this.retry();
    }
    async retry() {
      const p=this.pending;if(!p)throw Error('missing operation');
      if(this.answer.token && this.answer.token() !== this.session)throw Object.assign(Error('session changed'),{status:401});
      try {
        const result=await send(p.admin?this.admin:this.answer,p.admin,p.command,p.key);
        root.sessionStorage.removeItem(this.storageKey);this.pending=null;
        return result;
      } catch(error) {
        if([400,401,403,404,409,429].includes(error.status)) {root.sessionStorage.removeItem(this.storageKey);this.pending=null;}
        throw error;
      }
    }
    mount(container) {
      this.root=container;const generation=this.generation;
      const current=()=>this.root===container && container.isConnected && generation===this.generation;
      this.stopEvents?.();
      const events=container.querySelector('[data-market-events]');
      this.stopEvents=events?mountCollectionEvents(this.answer,events,current):null;
      const reload=()=>this.path === '/marketplace/publish' ? root.location.assign('/marketplace/mine') : root.location.reload();
      const mutations='[data-market-editor] button[type="submit"],[data-market-review] button[type="submit"],[data-market-archive],[data-market-follow],[data-market-feedback]';
      const lockPending=()=>container.querySelectorAll(mutations).forEach(b=>b.disabled=!!this.pending);
      lockPending();
      const run=async(form,action)=>{
        if(this.busy)return;this.busy=true;
        const buttons=[...container.querySelectorAll('button:not(:disabled)')];buttons.forEach(b=>b.disabled=true);
        const status=form.querySelector('[data-market-status]') || container.querySelector('[data-market-status]');
        try {await action();if(current())reload();}
        catch(error){if(current()){if(status)status.textContent=errorText(error);else root.alert(errorText(error));if(error.field){const control=form.elements?.namedItem(error.field);if(control){control.focus();control.setCustomValidity(error.message);control.reportValidity();control.setCustomValidity('');}} }}
        finally {
          this.busy=false;
          if(current()){
            buttons.forEach(b=>b.disabled=false);
            lockPending();
            const retry=container.querySelector('[data-market-retry]');
            if(!this.pending && retry){ (retry.closest('.market-recovery') || retry).remove(); }
            if(this.pending && !retry){
              const button=root.document.createElement('button');
              button.type='button';button.className='btn';button.dataset.marketRetry='';
              button.textContent=t('重试原操作','Retry original operation');
              (status?.parentElement || container).append(button);
              button.onclick=()=>run(container,()=>this.retry());
            }
          }
        }
      };
      container.querySelector('[data-market-retry]')?.addEventListener('click',()=>run(container,()=>this.retry()));
      const panel=container.querySelector('[data-market-interactions]');
      panel?.querySelectorAll('[data-market-follow],[data-market-feedback]').forEach(button=>button.addEventListener('click',()=>{
        const cmd=button.dataset.marketFollow?{op:button.dataset.marketFollow}:{op:'feedback',feedback:button.dataset.marketFeedback};
        run(panel,()=>this.command({...cmd,id:this.item.id}));
      }));
      container.querySelector('[data-market-filter]')?.addEventListener('submit',event=>{event.preventDefault();const p=query(Object.fromEntries(new root.FormData(event.currentTarget)));root.location.assign(`${this.path}?${p}`);});
      const editor=container.querySelector('[data-market-editor]');
      if(editor) {
        const kind=editor.querySelector('select[name="kind"]');
        const mode=editor.elements.display_mode,embed=editor.elements.embed_requested,relation=editor.elements.relation;
        const toggle=()=>{
          const idea=kind.value==='idea',play=!idea&&mode.value==='play';
          embed.disabled=play;
          if(play)embed.checked=false;
          editor.querySelector('[data-market-project]').hidden=idea;
          editor.querySelector('[data-market-idea]').hidden=!idea;
          container.querySelector('[data-market-template]').href=introductionURL(kind.value,this.params.get('preset'));
          editor.querySelector('[data-market-declaration]').textContent=relation.value==='self'
            ?t('我确认这是本人或团队的原创作品，拥有封面及素材发布权，内容符合社区规范。','This is my or my team’s original work. I can publish its cover and materials, and it follows community rules.')
            :t('我已获得原作者授权，署名和授权范围属实，封面及内容符合社区规范。','I have the author’s permission. Attribution and scope are accurate, and the cover and content follow community rules.');
        };
        kind.onchange=toggle;mode.onchange=toggle;
        relation.onchange=()=>{editor.elements.content_confirmed.checked=false;toggle();};toggle();
        const picker=editor.querySelector('[data-cover-file]'),saved=editor.elements.cover_url,preview=editor.querySelector('[data-cover-preview]'),feedback=editor.querySelector('[data-cover-status]'),remove=editor.querySelector('[data-cover-remove]');
        let uploading=false;
        remove.addEventListener('click',()=>{
          if(this.busy || this.pending || uploading)return;
          saved.value='';preview.replaceChildren();preview.hidden=true;remove.hidden=true;feedback.textContent='';
        });
        picker.addEventListener('change',async()=>{
          const file=picker.files?.[0];if(!file||uploading||this.busy||this.pending)return;
          const submitters=[...editor.querySelectorAll('button[type="submit"]')];uploading=true;picker.disabled=true;submitters.forEach(b=>b.disabled=true);
          feedback.textContent=t('正在处理并上传封面…','Preparing and uploading cover…');
          try {
            const blob=await coverJPEG(file);
            if(!current()||!this.session||this.answer.token()!==this.session)throw Error(t('登录状态已改变，请刷新后重试。','Session changed. Reload and retry.'));
            const body=new root.FormData();body.append('source','post');body.append('file',blob,'market-cover.jpg');
            const result=await this.answer.request('/file',{method:'POST',body});const url=uploadedCover(result,root.location.origin);
            if(!url)throw Error(t('未获得可用的论坛封面，请重试。','Upload did not return a usable forum cover.'));
            if(!current()||this.answer.token()!==this.session)return;
            saved.value=url;preview.innerHTML=coverMedia({cover_url:url},t('封面预览','Cover preview'));preview.hidden=false;remove.hidden=false;feedback.textContent=t('封面已上传，提交审核后生效。','Cover uploaded. Submit for review.');
          }catch(error){if(current())feedback.textContent=t('上传失败；原封面不变。','Upload failed; previous cover kept. ')+(error.message||'');}
          finally{uploading=false;if(current()){picker.value='';picker.disabled=false;submitters.forEach(b=>b.disabled=!!this.pending);}}
        });
        editor.addEventListener('submit',event=>{
          event.preventDefault();if(this.pending||uploading)return;
          const f=new root.FormData(editor),idea=f.get('kind')==='idea';
          if(!idea && f.get('display_mode')==='play' && (event.submitter?.value||'submit')==='submit' && !coverSrc(saved.value)){feedback.textContent=t('请先上传游玩封面。','Please upload a cover first.');picker.focus();return;}
          const entry=entryFromForm(f),op=event.submitter?.value||'submit';
          run(editor,async()=>{
            const ref=postRef(entry.question_id,root.location.origin);
            checkEntry(entry,op==='submit');
            const live=this.item?.live_entry || (this.item?.has_published?this.item.entry:null);
            if(op==='submit' && live?.release_version && live.release_version===entry.release_version && live.changelog!==entry.changelog){
              problem('release_version','更新日志有变，请使用新版本号。','Use a new version when changing release notes.');
            }
            entry.question_id=await resolvePost(this.answer,ref,this.user,op==='submit');
            if(!current())return;
            await resolveDiscussion(this.answer,entry,this.user,root.location.origin);
            if(!current())return;
            return this.command({op,id:this.item?.id||'',version:this.item?.version||0,entry});
          });
        });
        editor.querySelector('[data-market-archive]')?.addEventListener('click',()=>{if(root.confirm(t('确认从集市下架？原社区帖子仍保留。','Archive this listing? The original post will remain.')))run(editor,()=>this.command({op:'archive',id:this.item.id,version:this.item.version}));});
      }
      container.querySelectorAll('[data-market-review]').forEach(form=>{
        const item=this.items.find(i=>i.id===form.dataset.marketReview),decision=form.elements.decision;
        if(!decision)return;
        const toggle=()=>{
          const publish=decision.value==='publish',availability=decision.value==='availability';
          const target=availability?(item.live_entry||item.entry):item.entry;
          const confirm=form.elements.review_confirmed,embed=form.elements.embed_allowed;
          form.querySelector('[data-market-confirm]').hidden=!publish;
          confirm.required=publish;confirm.checked=false;
          embed.disabled=!(publish||availability) || !target.embed_requested;
          // Publishing an updated demo requires a fresh, explicit embed grant.
          embed.checked=!embed.disabled && availability && item.embed_allowed;
          form.elements.demo_status.disabled=form.elements.featured.disabled=!(publish||availability);
        };
        decision.addEventListener('change',toggle);toggle();
        form.addEventListener('submit',event=>{
          event.preventDefault();if(this.pending)return;
          const f=new root.FormData(form);
          run(form,()=>this.command({op:'review',id:item.id,version:item.version,decision:f.get('decision'),reason:f.get('reason'),
            review_confirmed:decision.value==='publish' && f.has('review_confirmed'),embed_allowed:f.has('embed_allowed'),demo_status:f.get('demo_status')||'',featured:f.has('featured')},true));
        });
      });
      container.querySelector('[data-market-run]')?.addEventListener('click',async event=>{
        // Fetch the reviewed live entry again at the moment of use. No session
        // token, balance authorization or application key enters the frame URL.
        const button=event.currentTarget;button.disabled=true;
        try {
          const data=await api.detail(this.answer,this.path.split('/').pop()),item=data.item;
          if(!current())return;
          if(!canEmbed(item) || item.entry.demo_url!==this.item.entry.demo_url || item.version!==this.item.version)throw Error('preview unavailable');
          const player=container.querySelector('[data-market-player]'),slot=container.querySelector('[data-market-frame]');
          const frame=root.document.createElement('iframe');frame.title=item.title;frame.setAttribute('sandbox','allow-scripts allow-forms');frame.referrerPolicy='no-referrer';frame.setAttribute('allow',"camera 'none'; microphone 'none'; geolocation 'none'; payment 'none'; clipboard-write 'none'");frame.src=safeURL(item.entry.demo_url);slot.replaceChildren(frame);player.hidden=false;player.scrollIntoView({behavior:'smooth',block:'start'});
          // Cross-origin frame events cannot prove successful execution. Keep
          // the external fallback and neutral loading message visible.
        }catch(_){if(current())root.alert(t('体验暂不可用，请刷新页面或使用外站演示。','Preview unavailable. Refresh or open the external demo.'));}
        finally{if(current())button.disabled=false;}
      });
      container.querySelector('[data-market-stop]')?.addEventListener('click',()=>{container.querySelector('[data-market-frame]').replaceChildren();container.querySelector('[data-market-player]').hidden=true;});
    }
  }
  const exports={...api,View,safeURL,card,uploadedCover,postRef,checkEntry,resolvePost,entryFromForm,resolveDiscussion,creatorPath};
  if(typeof module==='object' && module.exports)module.exports=exports;
  else root.MetarMarketplace=Object.freeze(exports);
})(typeof window==='undefined'?globalThis:window);
