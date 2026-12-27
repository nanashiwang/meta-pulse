const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const {webcrypto} = require('node:crypto');
function setup(){
 const records=new Map();
 const sessionStorage={getItem:k=>records.get(k)||null,setItem:(k,v)=>records.set(k,v),removeItem:k=>records.delete(k)};
 const window={sessionStorage,MetarI18n:{getLanguage:()=> 'zh_CN',locale:()=> 'zh-CN'},MetarAdapters:{isCommunityAdministrator:()=> false}};
 const context=vm.createContext({window,crypto:webcrypto,URLSearchParams,Date});
 for(const file of ['limited-gifts','member-pages'])vm.runInContext(fs.readFileSync(require.resolve('../src/'+file+'.js'),'utf8'),context);
 return {View:window.MetarMemberPages.View,records};
}
test('unconfirmed event commands keep the original key across a page reload',async()=>{
 const {View,records}=setup(),posts=[];
 const api={request:async(path,opt)=>{if(opt){posts.push(JSON.parse(opt.body));throw Error('response lost')}return {items:[],more:false}}};
 const a=new View(api,api);await a.page('/events',{id:'2'},new URLSearchParams());
 await assert.rejects(a.command({op:'join',event:{id:'7'}},false));
 const saved=JSON.parse([...records.values()][0]);
 const b=new View(api,api);const html=await b.page('/events',{id:'2'},new URLSearchParams());
 assert.equal(b.pending.key,saved.key);assert.ok(html.includes('重试原操作'));
 const other=new View(api,api);await other.page('/events',{id:'3'},new URLSearchParams());assert.equal(other.pending,null);
 await assert.rejects(b.command({op:'join',event:{id:'8'}},false),/pending/);assert.equal(posts.length,1);
});
test('a confirmed event mutation is not repeated when only the list refresh fails',async()=>{
 const {View,records}=setup();let posts=0;
 const api={request:async()=>{posts++;return {id:'7',version:1}}};
 const view=new View(api,api);view.pendingKey='user-1';view.refresh=async()=>{throw Error('offline')};
 await assert.rejects(view.command({op:'create',event:{title:'one'}},true),/refresh_required/);
 assert.equal(view.pending,null);assert.equal(records.size,0);assert.equal(view.needsRefresh,true);
 await assert.rejects(view.command({op:'create',event:{title:'one'}},true),/refresh_required/);assert.equal(posts,1);
});
test('activity markup escapes authored content and does not expose the admin roster to members',async()=>{
 const {View}=setup();const api={request:async()=>({items:[{id:'7',title:'<img src=x>',body:'<script>alert(1)</script>',location:'<b>online</b>',starts_at:Date.now()/1000+3600,ends_at:Date.now()/1000+7200,deadline:Date.now()/1000+3000,capacity:1,registered_count:1,status:'published',joined:false}],more:false})};
 const view=new View(api,api),html=await view.page('/events',{id:'2'},new URLSearchParams());
 assert.ok(html.includes('&lt;script&gt;'));assert.ok(!html.includes('<script>'));assert.ok(html.includes('名额已满'));assert.ok(!html.includes('data-member="roster"'));
});

test('gift history is in the admin activity list, separate from the creation form',async()=>{
 const {View}=setup(),api={request:async()=>({items:[],more:false})};const view=new View(api,api);
 const html=await view.page('/admin/events',{id:'2'},new URLSearchParams());
 assert.match(html, /data-gifts>.*?<form[\s\S]*?<\/form>\s*<\/details><div[^>]*class="lg-round-control"[\s\S]*?<\/section>[\s\S]*?class="stack mt16"><section[^>]*data-gift-history>/);
 assert.doesNotMatch(html,/暂无近期报名活动/);
 const member=await view.page('/events',{id:'2'},new URLSearchParams());assert.doesNotMatch(member,/data-gift-history/);assert.match(member,/暂时没有已发布的活动/);
});

const topicKeys=['build','art','play','automation','learning','research'];
function freeEvent(body,overrides={}){
 const now=Math.floor(Date.now()/1000);
 return {id:'7',title:'A free meetup',body,location:'Online',starts_at:now+3600,ends_at:now+7200,deadline:now+1800,capacity:10,registered_count:1,status:'published',version:4,...overrides};
}

test('free event topic links are strict first-line metadata, not content, registration or admin controls',async()=>{
 const {View}=setup();
 const show=async(body,overrides={})=>{
   const api={request:async(_,opt)=>{assert.equal(opt,undefined);return {items:[freeEvent(body,overrides)],more:false};}};
   return new View(api,api).page('/events',null,new URLSearchParams('event=7'));
 };
 for(const key of topicKeys){
   const html=await show(`[metar-marketplace-topic:${key}]\r\nHello <b>event</b>`);
   assert.ok(html.includes(`href="/marketplace?topic=${key}"`));assert.match(html,/不代表自动报名或获奖/);
   assert.match(html,/Hello &lt;b&gt;event&lt;\/b&gt;/);assert.match(html,/data-event-target/);
   assert.doesNotMatch(html,/metar-marketplace-topic|name="market_topic"|data-member="join"/);
 }
 for(const body of ['Old event','Soon\n[metar-marketplace-topic:art]\nText','[metar-marketplace-topic:future]\nText','[metar-marketplace-topic:constructor]\nText','[metar-marketplace-topic:art] with suffix\nText']){
   const html=await show(body);assert.ok(html.includes(body));assert.doesNotMatch(html,/\/marketplace\?topic=/);
 }
 const cancelled=await show('[metar-marketplace-topic:art]\nCancelled',{status:'cancelled'});
 assert.doesNotMatch(cancelled,/\/marketplace\?topic=|metar-marketplace-topic/);
});

test('free event create, edit, unlink and reset preserve existing wire format and UTF-8 limits',async()=>{
 const window={MetarI18n:{getLanguage:()=> 'en_US',locale:()=> 'en-US'},MetarAdapters:{isCommunityAdministrator:()=>true}};
 class Fields {constructor(form){this.f=form.elements;}get(k){return this.f[k].value;}}
 vm.runInNewContext(fs.readFileSync(require.resolve('../src/member-pages.js'),'utf8'),{window,Date,TextEncoder,FormData:Fields});
 const api={request:async()=>({items:[freeEvent('[metar-marketplace-topic:art]\nA\nB'),freeEvent('Previous',{id:'8'})],more:false})};
 const v=new window.MetarMemberPages.View(api,api),writes=[];
 const html=await v.page('/admin/events',{id:'1'},new URLSearchParams());
 const choices=html.match(/<select[^>]+name="market_topic"[^>]*>([\s\S]*?)<\/select>/)[1];
 assert.deepEqual([...choices.matchAll(/value="(\w*)"/g)].map(m=>m[1]),['',...topicKeys]);
 assert.match(html,/View collection/);assert.match(html,/does not register/);
 const handlers={},elements={};
 for(const key of ['id','version','title','body','market_topic','capacity','deadline','starts_at','ends_at','location'])elements[key]={value:'',addEventListener:(n,fn)=>handlers[key+n]=fn,setCustomValidity(s){this.error=s;},reportValidity(){this.reported=true;}};
 const form={elements,addEventListener:(n,fn)=>handlers[n]=fn,scrollIntoView(){}};
 const editor={querySelector:()=>form};v.mount({querySelector:sel=>sel==='[data-event-editor]'?editor:sel==='[data-event-form]'?form:null});
 v.command=async(c,admin)=>{assert.ok(admin);writes.push(c);};
 const submit=()=>handlers.submit({preventDefault(){}});
 await v.action('edit','7');assert.equal(elements.market_topic.value,'art');assert.equal(elements.body.value,'A\nB');
 for(const key of topicKeys){
   elements.market_topic.value=key;submit();const {event,op}=writes.at(-1);
   assert.equal(op,'edit');assert.equal(event.version,4);assert.equal(event.id,'7');assert.equal(event.body,`[metar-marketplace-topic:${key}]\nA\nB`);
   assert.deepEqual(Object.keys(event).sort(),['body','capacity','deadline','ends_at','id','location','starts_at','title','version']);
 }
 elements.market_topic.value='';submit();assert.equal(writes.at(-1).event.body,'A\nB');
 await v.action('edit','8');assert.equal(elements.market_topic.value,'');assert.equal(elements.body.value,'Previous');
 handlers.reset();assert.equal(elements.id.value,'');assert.equal(elements.version.value,'0');
 const count=writes.length;
 elements.market_topic.value='art';
 for(const text of ['   ','[metar-marketplace-topic:play]\nDuplicate','画'.repeat(4000)]){
   elements.body.value=text;handlers.bodyinput();submit();assert.ok(elements.body.error);assert.equal(writes.length,count);
 }
 elements.market_topic.value='';handlers.market_topicchange();submit();assert.equal(writes.at(-1).op,'create');assert.equal(writes.at(-1).event.body.length,4000);
});

test('an unconfirmed linked free event replays its exact marker and key across reload',async()=>{
 const {View}=setup(),sent=[];const a={request:async(_,opt)=>{if(opt){sent.push(opt);throw Error('offline');}return {items:[]};}};
 const open=async()=>{const v=new View(a,a);await v.page('/admin/events',{id:'1'},new URLSearchParams());return v;};
 const v=await open();await assert.rejects(v.command({op:'edit',event:freeEvent('[metar-marketplace-topic:art]\nDetails')},true));
 const again=await open();await assert.rejects(again.action('retry'));
 assert.equal(sent.length,2);assert.equal(sent[0].body,sent[1].body);assert.equal(sent[0].headers['Idempotency-Key'],sent[1].headers['Idempotency-Key']);
});

if(process.env.METAR_PLAYWRIGHT)test('offline member form links, edits, unlinks and resets a free event in Chromium',async t=>{
 const {chromium}=require(process.env.METAR_PLAYWRIGHT);
 const browser=await chromium.launch({headless:true});t.after(()=>browser.close());
 const page=await browser.newPage({viewport:{width:390,height:844}});page.setDefaultTimeout(4000);
 const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/*',r=>r.request().isNavigationRequest() && r.request().url()==='https://example.invalid/admin/events' ?
   r.fulfill({contentType:'text/html',body:'<!doctype html><meta charset="utf-8"><main class="page"><div class="page-inner" id="view"></div></main>'}) : r.abort());
 await page.goto('https://example.invalid/admin/events');
 const read=name=>fs.readFileSync(require.resolve('../src/'+name),'utf8');
 await page.addStyleTag({content:['../../src/styles.css','../../shared/theme-tokens.css','styles.css'].map(read).join('\n')});
 await page.addScriptTag({content:read('member-pages.js')});
 await page.evaluate(async()=>{
   window.MetarI18n={getLanguage:()=> 'en_US',locale:()=> 'en-US'};document.documentElement.dataset.theme='dark';
   window.writes=[];const rows=[];
   const api={request:async(_,opt)=>{
     if(!opt)return {items:rows,more:false};
     const c=JSON.parse(opt.body);window.writes.push(c);
     rows[0]={...c.event,id:'7',version:c.event.version+1,status:'published',registered_count:0};return {id:'7'};
   }};
   const view=new window.MetarMemberPages.View(api,api),root=document.querySelector('#view');
   root.innerHTML=await view.page('/admin/events',{id:'1'},new URLSearchParams());view.mount(root);
 });
 const form=page.locator('[data-event-form]'),field=k=>form.locator(`[name="${k}"]`);
 const edit=page.locator('[data-member=edit]'),save=form.locator('button[type=submit]');
 await page.locator('[data-event-editor] summary').click();
 await field('title').fill('Community film night');await field('body').fill('Bring an animation.');
 await field('market_topic').selectOption('art');
 await field('deadline').fill('2099-01-03T11:00');await field('starts_at').fill('2099-01-03T12:00');await field('ends_at').fill('2099-01-03T13:00');
 assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth),0);
 await save.click();await page.waitForSelector('a[href="/marketplace?topic=art"]');
 await edit.click();assert.equal(await field('market_topic').inputValue(),'art');assert.equal(await field('body').inputValue(),'Bring an animation.');
 await field('market_topic').selectOption('play');await save.click();await page.waitForSelector('a[href="/marketplace?topic=play"]');
 await edit.click();await field('market_topic').selectOption('');await save.click();await page.waitForSelector('a[href^="/marketplace?topic="]',{state:'detached'});
 await edit.click();await field('market_topic').selectOption('research');await form.locator('button[type=reset]').click();
 for(const fieldName of ['id','body','market_topic'])assert.equal(await field(fieldName).inputValue(),'');assert.equal(await field('version').inputValue(),'0');
 const writes=await page.evaluate(()=>window.writes);
 assert.deepEqual(writes.map(c=>c.op),['create','edit','edit']);
 assert.deepEqual(writes.map(c=>c.event.body),['[metar-marketplace-topic:art]\nBring an animation.','[metar-marketplace-topic:play]\nBring an animation.','Bring an animation.']);
 assert.deepEqual(errors,[]);
});
