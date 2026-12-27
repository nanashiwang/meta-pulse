const {test}=require('node:test'),assert=require('node:assert/strict');const api=require('../src/analytics.js');
const fixture=()=>({as_of:'2026-11-04',started_at:1793800000,summary:{reply24h:{numerator:0,denominator:0}},daily:[],cohorts:[],calendar_years:[2026],conversion:{rate:{numerator:0,denominator:0},median_seconds:3600,p75_seconds:7200,matched:2,registered:5}});
test('mature cohorts pool numerator and denominator, missing remains missing',()=>{assert.equal(api.ratio(null),'—');assert.equal(api.ratio({numerator:0,denominator:0}),'—');assert.equal(api.ratio(api.pooled([{d7:null},{d7:{numerator:1,denominator:2}},{d7:{numerator:1,denominator:8}}],'d7')),'20.0% (2/10)');const html=api.reportHTML(fixture());assert.match(html,/1.0 h \/ 2.0 h/);assert.match(html,/不代表零/);});
test('labels and names are escaped and remain private on role loss',()=>{const v=new api.View({});v.report=fixture();v.members.items=[{id:'2',username:'a"<script>',display_name:'<img src=x onerror=evil()>',registered_at:1,version:0,labels:['"><script>']}];const html=v.membersHTML();assert.doesNotMatch(html,/<script>|<img src=x/);assert.match(html,/&lt;script&gt;/);v.node={innerHTML:''};v.failed({status:403});assert.equal(v.report,null);assert.equal(v.members.items.length,0);assert.match(v.node.innerHTML,/管理员权限/);});
test('uncertain label save retries same payload and key, conflict clears it',async()=>{const calls=[];const v=new api.View({request:async(p,o)=>{calls.push(o);throw {status:calls.length===1?503:409}}});v.members.items=[{id:'2',version:0,labels:[]}];let input='初始';v.node={isConnected:true,querySelector:()=>({value:input,textContent:''})};v.status=()=>{};await v.action('save','2');const key=v.pending.key;input='改变';await v.action('save','2');assert.equal(calls[0].headers['Idempotency-Key'],key);assert.equal(calls[1].headers['Idempotency-Key'],key);assert.equal(calls[1].body,calls[0].body);assert.equal(v.pending,null);});

test('weekly post metrics show real counts, distinguish missing data and avoid a fake zero share',()=>{
  const r=fixture();
  Object.assign(r.summary,{authors7:4,first_authors7:2,repeat_authors7:3,top3_post_share7:{numerator:6,denominator:7}});
  const html=api.reportHTML(r);
  assert.match(html,/首发作者<\/div><strong class="ops-value">2<\/strong>/);
  assert.match(html,/复发帖人数<\/div><strong class="ops-value">3<\/strong>/);
  assert.match(html,/同日也算，可与首发重叠/);
  assert.match(html,/Top 3 供给集中度<\/div><strong class="ops-value">85\.7% \(6\/7\)/);
  Object.assign(r.summary,{first_authors7:0,repeat_authors7:0,top3_post_share7:{numerator:0,denominator:0}});
  const empty=api.reportHTML(r);
  assert.match(empty,/首发作者<\/div><strong class="ops-value">0<\/strong>/);
  assert.match(empty,/Top 3 供给集中度<\/div><strong class="ops-value">—<\/strong>/);
  assert.match(api.reportHTML(fixture()),/复发帖人数<\/div><strong class="ops-value">—<\/strong>/);
});

test('coverage, incomplete collection, window end and missing year are separate states',()=>{
  const r=fixture();
  r.calendar_years=[2026,2027,'<script>'];
  r.first_full_day='2026-11-05';
  r.cohorts=[
    {date:'2026-11-04',registered:1,workdays_known:true,workdays_mature:false,workday_end:'2026-11-13'},
    {date:'2026-12-23',registered:2,workdays_known:true,workdays_mature:true,workday_users:2,workday_active_days:3,workday_distribution:[1,0,0,1,0,0,0,0]},
    {date:'2026-12-31',registered:1,workdays_known:true,workdays_mature:false,workday_end:'2027-01-12'},
    {date:'2027-12-23',registered:4,d7:{numerator:1,denominator:4},workdays_known:false,missing_calendar_year:2028,workdays_mature:false,workday_distribution:[0,0,0,0,0,0,0,0]},
  ];
  const html=api.reportHTML(r);
  assert.match(html,/当前官方日历覆盖： 2026, 2027/);
  assert.match(html,/日历待更新 · 2028<\/td><td>—/);
  assert.match(html,/自然日留存不受影响/);
  assert.match(html,/25\.0% \(1\/4\)<\/td><td>—<\/td><td>日历待更新/);
  assert.match(html,/未完整观察 · 采集开始较晚/);
  assert.match(html,/未完整观察 · 第 7 工作日：2027-01-12/);
  assert.match(html,/1\.50 \/ 1 \(2 人样本\)/);
  assert.match(html,/0: 1 · 1: 0 · 2: 0 · 3: 1/);
  assert.doesNotMatch(html,/<script>|NaN|undefined|2026-11-13|0: 0 · 1: 0/);
  r.cohorts.pop();
  assert.doesNotMatch(api.reportHTML(r),/日历待更新|缺少官方日历/);
});

test('English view uses the report data and escapes projected dates',async(t)=>{
  const original=globalThis.MetarI18n;
  globalThis.MetarI18n={getLanguage:()=> 'en_US'};
  t.after(()=>{globalThis.MetarI18n=original;});
  const r=fixture();
  r.cohorts=[{date:'2026-12-23',registered:2,workdays_known:true,workday_end:'<img src=bad>'},
    {date:'2027-12-23',registered:1,workdays_known:false,missing_calendar_year:2028}];
  const view=new api.View({request:async()=>r});
  const html=await view.page();
  for(const label of ['First-time authors','Repeat authors','Top 3 post share','Calendar unavailable · 2028','workday 7: &lt;img src=bad&gt;']){
    assert.ok(html.includes(label),label);
  }
  assert.doesNotMatch(html,/<img src=bad>|日历待更新|首发作者/);
});

test('public help and site-wide metrics retain separate denominators and time to first answer',()=>{
  const r=fixture();
  Object.assign(r.summary,{unanswered:4,reply24h:{numerator:4,denominator:7},first_reply_median_seconds:3600,
    help:{unsolved:5,reply24h:{numerator:2,denominator:4},first_reply_median_seconds:86400}});
  const html=api.reportHTML(r);
  assert.match(html,/全站 · 24 小时获回应率<\/div><strong class="ops-value">57\.1% \(4\/7\)/);
  assert.match(html,/全站 · 尚无他人回答的主题<\/div><strong class="ops-value">4</);
  assert.match(html,/全站 · 首次回应耗时中位数<\/div><strong class="ops-value">1\.0 h/);
  assert.match(html,/求助 · 待解决数<\/div><strong class="ops-value">5</);
  assert.match(html,/求助 · 24 小时他人回答率<\/div><strong class="ops-value">50\.0% \(2\/4\)/);
  assert.match(html,/成熟求助样本：4 篇/);
  assert.match(html,/求助 · 首答中位耗时<\/div><strong class="ops-value">1\.0 d/);
});

test('legacy and uncovered help metrics are unavailable, distinct from zero and no mature sample',()=>{
  const r=fixture();
  r.summary.unanswered=9;
  for(const help of [undefined,null,{}, {unsolved:0,reply24h:null}]){
    r.summary.help=help;
    const html=api.reportHTML(r);
    assert.equal((html.match(/<strong class="ops-value">不可用<\/strong>/g)||[]).length,3);
    assert.match(html,/分类尚未覆盖或统计暂不可用，全站指标不受影响/);
    assert.match(html,/尚无他人回答的主题<\/div><strong class="ops-value">9</);
    assert.doesNotMatch(html,/NaN|undefined|成熟求助样本：0/);
  }
  r.summary.help={unsolved:0,reply24h:{numerator:0,denominator:0},first_reply_median_seconds:null};
  const empty=api.reportHTML(r);
  assert.match(empty,/待解决数<\/div><strong class="ops-value">0</);
  assert.match(empty,/他人回答率<\/div><strong class="ops-value">—</);
  assert.match(empty,/成熟求助样本：0 篇/);
  assert.match(empty,/首答中位耗时<\/div><strong class="ops-value">—</);
  r.summary.help.reply24h.denominator=3;
  assert.match(api.reportHTML(r),/他人回答率<\/div><strong class="ops-value">0\.0% \(0\/3\)/);
});

test('help cards are bilingual and do not infer answers from the unresolved count',t=>{
  const original=globalThis.MetarI18n;
  globalThis.MetarI18n={getLanguage:()=> 'en_US'};
  t.after(()=>{globalThis.MetarI18n=original;});
  const r=fixture();
  assert.match(api.reportHTML(r),/Help · unresolved<\/div><strong class="ops-value">Unavailable</);
  r.summary.help={unsolved:1,reply24h:{numerator:1,denominator:1},first_reply_median_seconds:0};
  const html=api.reportHTML(r);
  assert.match(html,/Help · answered by others within 24 hours<\/div><strong class="ops-value">100\.0% \(1\/1\)/);
  assert.match(html,/Mature requests: 1/);
  assert.match(html,/Help · median time to first answer<\/div><strong class="ops-value">0s</);
  assert.doesNotMatch(html,/待解决数|他人回答率|首答中位耗时/);
});
