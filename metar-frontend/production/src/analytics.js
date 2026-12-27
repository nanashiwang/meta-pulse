/* Administrator-only operations view; all values are server projections. */
(function(root,factory){const api=factory(root);if(typeof module==='object'&&module.exports)module.exports=api;else root.MetarOperations=api;})(typeof window==='undefined'?globalThis:window,function(root){
 'use strict';
 const en=()=>root.MetarI18n?.getLanguage()==='en_US';
 const t=(zh,english)=>en()?english:zh;
 const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 const number=v=>v==null?'—':Number(v).toLocaleString(en()?'en-US':'zh-CN');
 const ratio=v=>v&&v.denominator?`${(v.numerator/v.denominator*100).toFixed(1)}% (${number(v.numerator)}/${number(v.denominator)})`:'—';
 const duration=v=>v==null?'—':v<60?`${v}s`:v<3600?`${Math.round(v/60)} min`:v<86400?`${(v/3600).toFixed(1)} h`:`${(v/86400).toFixed(1)} d`;
 function pooled(cohorts,key){return cohorts.reduce((out,c)=>{if(c[key]){out.numerator+=c[key].numerator;out.denominator+=c[key].denominator;}return out;},{numerator:0,denominator:0});}
 function helpStats(h){
  if(h?.unsolved==null||h.reply24h?.denominator==null||h.reply24h.numerator==null)h=null;
  const unavailable=t('不可用','Unavailable');
  const samples=h?number(h.reply24h.denominator):null;
  return [
   [t('求助 · 待解决数','Help · unresolved'),h?number(h.unsolved):unavailable,
    t('当前公开、可回答且未采纳，已有回答也算','Open public requests without an accepted answer, even if someone replied')],
   [t('求助 · 24 小时他人回答率','Help · answered by others within 24 hours'),h?ratio(h.reply24h):unavailable,
    h?t(`成熟求助样本：${samples} 篇，含已解决和已关闭的公开求助`,`Mature requests: ${samples}, including resolved and closed public requests`)
     :t('分类尚未覆盖或统计暂不可用，全站指标不受影响','Classification or help data unavailable. Site-wide metrics are unaffected.')],
   [t('求助 · 首答中位耗时','Help · median time to first answer'),h?duration(h.first_reply_median_seconds):unavailable,
    t('同一批求助中仅统计已有他人有效回答的帖子，含超过 24 小时的首答','Same cohort, first valid answer by someone else, including replies after 24 hours')],
  ];
 }
 function stats(r){const s=r.summary;return [
  [t('注册用户总数','Registered members'),number(s.registered),t('排除管理员和“内部测试”标签','Excludes administrators and Internal test label')],
  [t('近 7 日新增注册','Registrations · 7 days'),number(s.new7),t('完整自然日','Completed calendar days')],
  [t('有效日活 / 周活 / 月活','Effective DAU / WAU / MAU'),[s.effective_dau,s.effective_wau,s.effective_mau].map(number).join(' / '),t('阅读满 30 秒或有效发帖、回答','30s foreground reading or published question / answer')],
  [t('访问日活 / 周活 / 月活','Visiting DAU / WAU / MAU'),[s.dau,s.wau,s.mau].map(number).join(' / '),t('登录成员去重，匿名访客另列','Unique signed-in members; anonymous visitors separate')],
  [t('D7 有效留存','D7 effective retention'),ratio(pooled(r.cohorts,'d7')),t('仅纳入完整观察的注册队列','Only fully observed, mature registration cohorts')],
  [t('近 7 日发帖人数','Authors · 7 days'),number(s.authors7),t('一人多帖只计一人','Each author counted once')],
  [t('近 7 日首发作者','First-time authors · 7 days'),number(s.first_authors7),t('历史首篇有效帖在这 7 天内发布','First currently valid post published in these 7 days')],
  [t('近 7 日复发帖人数','Repeat authors · 7 days'),number(s.repeat_authors7),t('至少发 2 篇有效帖，同日也算，可与首发重叠','At least 2 posts, even on one day; may include first-time authors')],
  [t('近 7 日 Top 3 供给集中度','Top 3 post share · 7 days'),ratio(s.top3_post_share7),t('发帖最多的 3 人合计帖数 / 全部有效帖数；不足 3 人取全部','Posts by up to 3 most prolific authors / all valid posts')],
  [t('近 7 日回答人数','Answerers · 7 days'),number(s.answerers7),t('按有效回答去重','Unique authors of available answers')],
  [t('全站 · 24 小时获回应率','Site-wide · replied within 24 hours'),ratio(s.reply24h),t('采用已观察满 24 小时的发布队列，不计自答','Mature publication cohort; self-answers excluded')],
  [t('全站 · 尚无他人回答的主题','Site-wide · topics awaiting another member’s answer'),number(s.unanswered),t('不含删除或待审核主题','Excludes deleted and pending topics')],
  [t('全站 · 首次回应耗时中位数','Site-wide · median time to first reply'),duration(s.first_reply_median_seconds),t('仅已获回应主题','Among topics with a reply')],
  ...helpStats(s.help),
  [t('近 7 日帖子 / 回答','Questions / answers · 7 days'),`${number(s.posts7)} / ${number(s.answers7)}`,t('公开且当前有效的内容','Currently available public content')],
  [t('当前可用 / 已验证用户','Available / email-verified members'),`${number(s.available)} / ${number(s.activated)}`,t('账号状态不等于行为活跃','Account status is not behavioral activity')],
 ];}
 function workdayCells(c,firstFullDay){
  let value='—',distribution='—';
  if(!c.workdays_known){
   const year=Number.isInteger(c.missing_calendar_year)?` · ${c.missing_calendar_year}`:'';
   value=t('日历待更新','Calendar unavailable')+year;
  }else if(!c.workdays_mature){
   value=t('未完整观察','Incomplete observation');
   if(firstFullDay && c.date<firstFullDay)value+=t(' · 采集开始较晚',' · collection started later');
   else if(c.workday_end)value+=t(' · 第 7 工作日：',' · workday 7: ')+esc(c.workday_end);
  }else if(c.workday_users){
   const mean=(c.workday_active_days/c.workday_users).toFixed(2);
   const active=c.workday_users-c.workday_distribution[0];
   value=`${mean} / ${number(active)} (${number(c.workday_users)}${t(' 人样本',' sampled')})`;
   distribution=c.workday_distribution.map((n,i)=>`${i}: ${number(n)}`).join(' · ');
  }
  return `<td>${value}</td><td>${distribution}</td>`;
 }
 function reportHTML(r){
  const cohort=r.cohorts.filter(c=>c.registered>0);
  const coverage=(r.calendar_years||[]).filter(Number.isInteger).join(', ')||'—';
  const calendarWarning=cohort.some(v=>!v.workdays_known)?t('缺少官方日历的队列暂不计算工作日指标，自然日留存不受影响。','Cohorts missing an official calendar omit workday metrics only. Calendar-day retention is unaffected.'):'';
  const chart=r.daily.map(d=>`<tr><td>${esc(d.date)}</td><td>${number(d.registered)}</td><td>${d.observed?number(d.visitors):'—'}</td><td>${d.observed?number(d.active):'—'}</td><td>${d.observed?number(d.effective):'—'}</td><td>${number(d.posts)} / ${number(d.answers)}</td></tr>`).join('');
  const c=r.conversion;
  return `<p class="prod-page-note">${t('截至','Through')} ${esc(r.as_of)} · Asia/Shanghai · ${t('采集开始','Collection started')} ${esc(new Date(r.started_at*1000).toLocaleString(en()?'en-US':'zh-CN',{timeZone:'Asia/Shanghai'}))}</p><p class="ops-notice">${t('“—”表示尚未积累完整观察窗口或无样本，不代表零。访问和留存从采集开始计算；注册与内容来自 Answer 既有记录。','“—” means incomplete observation or no sample, not zero. Visits and retention start with collection; registrations and content use existing Answer records.')}</p>
  <div class="ops-stats">${stats(r).map(([label,value,note])=>`<div class="card card-pad"><div class="muted">${label}</div><strong class="ops-value">${value}</strong><p class="prod-page-note">${note}</p></div>`).join('')}</div>
  <details class="card card-pad mt16" open><summary>${t('注册转化与耗时','Registration conversion and time')}</summary><dl class="info-pairs mt16"><dt>${t('7 日访客注册转化率','Visitor registration within 7 days')}</dt><dd>${ratio(c.rate)}</dd><dt>${t('注册耗时中位数 / P75','Registration time · median / P75')}</dt><dd>${duration(c.median_seconds)} / ${duration(c.p75_seconds)}</dd><dt>${t('可关联注册 / 同期新增注册','Matched / total registrations in period')}</dt><dd>${number(c.matched)} / ${number(c.registered)}</dd></dl><p class="prod-page-note">${t('转化率按首次观察访客分组，只计算已观察满 7 天的队列；已识别的既有账号排除。耗时仅统计同一浏览器 30 天内可关联的注册者，不跨设备推断。','Conversion uses first-observed visitor cohorts with a complete 7-day window and excludes known existing accounts. Time measures registrations matched within 30 days in the same browser; no cross-device inference.')}</p></details>
  <details class="card card-pad mt16" open><summary>${t('注册留存与前七个法定工作日','Retention and the first seven statutory working days')}</summary><p class="prod-page-note">${t('注册日为 D0；D7 为第 7 个自然日当天有效活跃。工作日从注册次日开始，含调休，当前官方日历覆盖：','Registration is D0; D7 requires effective activity on calendar day 7. Working days start after registration day and include adjusted weekend workdays. Official calendar coverage:')} ${coverage}${t('。','. ')}${calendarWarning}</p><div class="ops-table"><table><thead><tr>${[t('注册日期','Registration date'),t('人数','Members'),'D1','D7','D30',t('前 7 工作日人均活跃天数 / 活跃人数','First 7 workdays · mean active days / active members'),t('活跃天数分布（0–7）','Active-day distribution (0–7)')].map(v=>`<th>${v}</th>`).join('')}</tr></thead><tbody>${cohort.length?cohort.map(v=>`<tr><td>${esc(v.date)}</td><td>${number(v.registered)}</td><td>${ratio(v.d1)}</td><td>${ratio(v.d7)}</td><td>${ratio(v.d30)}</td>${workdayCells(v,r.first_full_day)}</tr>`).join(''):`<tr><td colspan="7">${t('所选范围没有注册队列','No registration cohorts in this period')}</td></tr>`}</tbody></table></div></details>
  <details class="card card-pad mt16"><summary>${t('每日趋势','Daily trends')}</summary><div class="ops-table"><table><thead><tr>${[t('日期','Date'),t('新注册','Registrations'),t('匿名访客','Anonymous visitors'),t('登录访问','Signed-in visits'),t('有效活跃','Effective activity'),t('帖子 / 回答','Questions / answers')].map(v=>`<th>${v}</th>`).join('')}</tr></thead><tbody>${chart}</tbody></table></div></details>
  <details class="card card-pad mt16"><summary>${t('指标口径','Metric definitions')}</summary><p class="prod-page-note">${t('总览的日活截至昨日，周活/月活为最近 7/30 个完整自然日内的去重人数。有效活跃不包含只签到、只抽奖、后台标签页和重复刷新。管理员及带“内部测试”运营标签的成员从经营统计中排除。24 小时回应率取最近已成熟的 7 个发布日，首答耗时只统计已有他人有效回答的主题。求助只认明确标为求助的公开主题，不从标题或标签推测。采纳会减少待解决数，不移出回应率分母。内容审核状态变化会重算内容相关指标。匿名访客、登录成员不能简单相加；浏览器拦截、清理 Cookie 和跨设备会使归因不完整。','DAU ends yesterday; WAU/MAU deduplicate members across 7/30 completed calendar days. Check-in alone, draws alone, hidden pages and reloads are not effective activity. Administrators and members labeled 内部测试 are excluded. Reply coverage uses the latest mature seven publication days, with first-reply time calculated among answered topics. Moderation changes recalculate content metrics. Help metrics use only public posts explicitly marked as requests. Accepting an answer reduces the backlog without removing a request from the response cohort. Anonymous visitors and signed-in members cannot simply be added; blockers, cleared cookies and multiple devices limit attribution.')}</p></details>`;
 }
 class View{
  constructor(api){this.api=api;this.days=30;this.tab='report';this.members={items:[]};this.pageNumber=1;this.search='';this.label='';this.pending=null;this.generation=0;}
  async page(){this.report=await this.api.request('/metar/analytics/report?days='+this.days);return this.html();}
  html(){return `<section data-ops-root><div class="between wrap"><h1 class="member-title">${t('社区经营','Community operations')}</h1><button class="btn small" data-ops="refresh">${t('刷新','Refresh')}</button></div><nav class="flex wrap mt16" aria-label="${t('经营视图','Operations views')}"><button class="btn ${this.tab==='report'?'primary':''}" data-ops="report">${t('经营总览','Overview')}</button><button class="btn ${this.tab==='members'?'primary':''}" data-ops="members">${t('用户与标签','Members and labels')}</button>${this.tab==='report'?`<label>${t('范围','Period')} <select data-ops-days>${[7,30,90].map(n=>`<option value="${n}" ${this.days===n?'selected':''}>${n} ${t('天','days')}</option>`).join('')}</select></label>`:''}</nav><p role="status" class="ops-status" data-ops-status></p><div data-ops-content>${this.tab==='report'?reportHTML(this.report):this.membersHTML()}</div></section>`;}
  membersHTML(){return `<form data-ops-search class="flex wrap"><label>${t('用户名或昵称','Username or display name')}<input name="q" maxlength="50" value="${esc(this.search)}"></label><label>${t('运营标签','Label')}<input name="label" maxlength="32" value="${esc(this.label)}"></label><button class="btn primary">${t('筛选','Filter')}</button></form><p class="prod-page-note">${t('每人最多 12 个标签，逗号分隔。标签仅管理员可见，不改变权限或奖励；“内部测试”会将成员排除出经营统计。保存保留审计记录。','Up to 12 comma-separated labels per member. Labels are administrator-only and do not change permissions or rewards. 内部测试 excludes a member from metrics. Changes are audited.')}</p><div class="ops-table"><table><thead><tr><th>${t('用户','Member')}</th><th>${t('注册日期','Registered')}</th><th>${t('运营标签','Labels')}</th><th>${t('操作','Action')}</th></tr></thead><tbody>${this.members.items.map(u=>`<tr><td><a href="/users/${encodeURIComponent(u.username)}">${esc(u.display_name||u.username)}</a><div class="muted">${esc(u.username)}</div></td><td>${esc(new Date(u.registered_at*1000).toLocaleDateString(en()?'en-US':'zh-CN',{timeZone:'Asia/Shanghai'}))}</td><td><input data-ops-labels="${esc(u.id)}" aria-label="${esc(t('标签：','Labels: ')+(u.display_name||u.username))}" value="${esc(u.labels.join(', '))}" maxlength="420"></td><td><button class="btn small" data-ops="save" data-user="${esc(u.id)}">${t('保存','Save')}</button></td></tr>`).join('')||`<tr><td colspan="4">${t('没有匹配用户','No matching members')}</td></tr>`}</tbody></table></div><div class="flex mt16"><button class="btn small" data-ops="previous" ${this.pageNumber<=1?'disabled':''}>${t('上一页','Previous')}</button><span>${number(this.pageNumber)}</span><button class="btn small" data-ops="next" ${!this.members.more?'disabled':''}>${t('下一页','Next')}</button></div>`;}
  mount(container){this.node=container?.querySelector('[data-ops-root]');if(!this.node)return;const node=this.node;node.onclick=e=>{const b=e.target.closest('[data-ops]');if(b)this.action(b.dataset.ops,b.dataset.user);};node.onchange=e=>{if(e.target.matches('[data-ops-days]')){this.days=Number(e.target.value);this.load();}};node.onsubmit=e=>{if(!e.target.matches('[data-ops-search]'))return;e.preventDefault();const f=new FormData(e.target);this.search=String(f.get('q')||'');this.label=String(f.get('label')||'');this.pageNumber=1;this.load();};}
  status(text){if(this.node?.isConnected)this.node.querySelector('[data-ops-status]').textContent=text;}
  redraw(){if(!this.node?.isConnected)return;const parent=this.node.parentElement;parent.innerHTML=this.html();this.mount(parent);}
  async load(){if(this.pending){this.status(t('请先重试尚未确认的标签保存。','Retry the unconfirmed label change first.'));return;}const node=this.node,id=++this.generation;this.status(t('正在读取…','Loading…'));try{const result=await this.api.request(this.tab==='report'?'/metar/analytics/report?days='+this.days:'/metar/analytics/members?'+new URLSearchParams({page:this.pageNumber,q:this.search,label:this.label}));if(!node?.isConnected||id!==this.generation)return;if(this.tab==='report')this.report=result;else this.members=result;this.redraw();}catch(e){if(node?.isConnected&&id===this.generation)this.failed(e);}}
  failed(e){if(e.status===401||e.status===403){if(this.node)this.node.innerHTML=`<p role="alert">${t('登录已失效或没有管理员权限，请重新登录。','Your session expired or administrator access was revoked. Sign in again.')}</p>`;this.pending=null;this.members={items:[]};this.report=null;return;}this.status(e.status===409?t('标签已被其他管理员修改，请重新读取后核对。','Labels changed. Reload and review before saving.'):t('操作暂时失败。数据未更新，请重试。','The operation failed. Data has not been updated; retry.'));}
  async action(op,user){if(this.busy)return;
   if(op==='save'){
    const member=this.members.items.find(v=>v.id===user);if(!member)return;
    if(this.pending&&this.pending.command.user_id!==user){this.status(t('请先重试上一项保存。','Retry the previous save first.'));return;}
    const labels=this.node.querySelector(`[data-ops-labels="${user}"]`).value.split(/[,，]/).map(v=>v.trim()).filter(Boolean);
    this.pending ||= {key:crypto.randomUUID(),command:{user_id:user,version:member.version,labels}};
    const pending=this.pending,node=this.node;this.busy=true;this.status(t('正在保存…','Saving…'));
    try{const r=await this.api.request('/metar/analytics/labels',{method:'PUT',headers:{'Content-Type':'application/json','Idempotency-Key':pending.key},body:JSON.stringify(pending.command)});if(!node.isConnected)return;member.version=r.version;member.labels=pending.command.labels;this.pending=null;this.redraw();this.status(t('标签已保存。','Labels saved.'));}catch(e){if(!node.isConnected)return;if([400,401,403,409].includes(e.status))this.pending=null;this.failed(e);if(this.pending)this.status(t('保存结果尚未确认；再次点击同一用户的保存将重试原操作。','Save is unconfirmed. Click Save for the same member to retry the original change.'));}finally{this.busy=false;}return;
   }
   if(this.pending){this.status(t('请先重试尚未确认的保存。','Retry the unconfirmed save first.'));return;}
   if(op==='report'||op==='members'){this.tab=op;this.pageNumber=1;}
   if(op==='previous')this.pageNumber=Math.max(1,this.pageNumber-1);if(op==='next')this.pageNumber++;
   await this.load();
  }
 }
 return {View,ratio,pooled,reportHTML};
});
