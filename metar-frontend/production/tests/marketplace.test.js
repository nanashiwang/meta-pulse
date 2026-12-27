const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const {webcrypto}=require('node:crypto');
function setup(language='zh_CN') {
 const records=new Map();
 const window={sessionStorage:{getItem:k=>records.get(k)||null,setItem:(k,v)=>records.set(k,v),removeItem:k=>records.delete(k)},crypto:webcrypto,MetarI18n:{getLanguage:()=>language}};
 vm.runInNewContext(fs.readFileSync(require.resolve('../src/marketplace.js'),'utf8'),{window,URL,URLSearchParams});
 return {api:window.MetarMarketplace,records,window};
}
const item=()=>({id:'1',title:'Prompt <script>alert(1)</script>',author:{username:'alice',display_name:'<img src=x>'},entry:{kind:'project',question_id:'10010000000000108',summary:'A prompt workspace',use_case:'development',github_url:'https://github.com/example/project',demo_url:'https://demo.example.com/app',pricing:'free',access_note:'Author pays for AI',data_note:'No saved inputs',relation:'self'},status:'published',has_published:true,embed_allowed:true,demo_status:'available',answer_count:0});
const page=items=>({items,count:items.length,page:1,page_size:24});
test('unconfirmed submissions keep the original request and key across reloads and isolate actors',async()=>{
 const {api,records}=setup(),calls=[];
 const adapter={request:async(path,opt)=>{if(opt){calls.push({path,headers:opt.headers,body:opt.body});throw Error('lost response');}return page([]);}};
 const v=new api.View(adapter,adapter);await v.page('/marketplace/mine',{id:'2'},new URLSearchParams());
 const command={op:'submit',entry:{question_id:'10010000000000108'}};
 await assert.rejects(v.command(command));const saved=JSON.parse([...records.values()][0]);
 const reload=new api.View(adapter,adapter);const html=await reload.page('/marketplace/mine',{id:'2'},new URLSearchParams());
 assert.equal(reload.pending.key,saved.key);assert.match(html,/重试原操作/);await assert.rejects(reload.retry());
 assert.equal(calls[0].headers['Idempotency-Key'],calls[1].headers['Idempotency-Key']);assert.equal(calls[0].body,calls[1].body);
 await assert.rejects(reload.command({op:'archive',id:'1'}),/pending/);assert.equal(calls.length,2);
 const other=new api.View(adapter,adapter);await other.page('/marketplace/mine',{id:'3'},new URLSearchParams());assert.equal(other.pending,null);
});
test('confirmed mutation clears its receipt before any refresh and never sends again on read failure',async()=>{
 const {api,records}=setup();let posts=0;
 const adapter={request:async(path,opt)=>{if(opt){posts++;return item();}throw Error('read failed');}};
 const v=new api.View(adapter,adapter);v.storageKey='actor-2';
 await v.command({op:'submit'});assert.equal(v.pending,null);assert.equal(records.size,0);
 await assert.rejects(v.mine());await assert.rejects(v.retry(),/missing operation/);assert.equal(posts,1);
});
test('admin reviews use the Answer admin namespace and restore the same request key',async()=>{
 const {api}=setup(),calls=[];const normal={request:async()=>page([])},admin={request:async(path,opt)=>{calls.push({path,opt});if(opt)return item();return page([]);}};
 const v=new api.View(normal,admin);await v.page('/admin/marketplace',{id:'1'},new URLSearchParams());
 await v.command({op:'review',id:'1',version:2,decision:'publish'},true);
 assert.equal(calls.at(-1).path,'/metar/marketplace/admin/command');assert.equal(calls.at(-1).opt.headers['X-Metar-Request'],'1');
});
test('public cards and detail escape authored text and preserve GitHub, demo and native discussion routes',async()=>{
 const {api}=setup(),i=item();const adapter={request:async()=>({item:i,projects:[]})};
 const v=new api.View(adapter,adapter);const html=await v.page('/marketplace/item/1',null,new URLSearchParams());
 assert.match(html,/&lt;script&gt;/);assert.doesNotMatch(html,/<script>/);assert.match(html,/questions\/10010000000000108/);assert.match(html,/https:\/\/github.com\/example\/project/);assert.match(html,/data-market-run/);assert.doesNotMatch(html,/<iframe/);
 i.demo_status='unavailable';const disabled=await v.page('/marketplace/item/1',null,new URLSearchParams());assert.doesNotMatch(disabled,/data-market-run/);assert.match(disabled,/演示暂不可用/);
 assert.equal(api.safeURL('javascript:alert(1)'), '');assert.equal(api.safeURL('https://evil.example.com/?key=secret'), '');
});
test('storage failures do not block public browsing and prevent unrecoverable writes',async()=>{
 const {api,window}=setup();window.sessionStorage.getItem=()=>{throw Error('blocked')};let posts=0;
 const adapter={request:async(path,opt)=>{if(opt)posts++;return page([]);}};
 const v=new api.View(adapter,adapter);const html=await v.page('/marketplace',{id:'2'},new URLSearchParams());assert.match(html,/Vibe Coding/);
 await assert.rejects(v.command({op:'submit'}),error=>error.code==='storage_unavailable');assert.equal(posts,0);
});
test('an account change cannot send the previous account’s pending command',async()=>{
 const {api}=setup();let token='old',posts=0;const adapter={token:()=>token,request:async(path,opt)=>{if(opt)posts++;return page([]);}};
 const v=new api.View(adapter,adapter);await v.page('/marketplace/mine',{id:'2'},new URLSearchParams());token='new';
 await assert.rejects(v.command({op:'submit'}),e=>e.status===401);assert.equal(posts,0);
});
test('private marketplace routes are noindex and item routes support refresh handoff',()=>{
 const routes=require('../src/route-policy.js'),seo=require('../src/seo.js');
 assert.ok(routes.owns('/marketplace/item/12'));assert.ok(routes.owns('/admin/marketplace'));assert.ok(!routes.owns('/marketplace/unknown'));
 for(const path of ['/marketplace/mine','/marketplace/publish','/admin/marketplace'])assert.match(seo.policy(path).robots,/noindex/);
});

test('play cover launches only from available approved public metadata',()=>{const {api}=setup();const i=item();Object.assign(i.entry,{display_mode:'play',cover_url:'https://metarhub.com/games/token-farm/token-farm-4x3.jpg',demo_url:'https://metarhub.com/games/token-farm/'});assert.match(api.card(i),/market-game-face/);assert.ok(api.card(i).includes('href="'+i.entry.demo_url+'"'));i.demo_status='unavailable';assert.ok(!api.card(i).includes('href="'+i.entry.demo_url+'"'));assert.ok(api.card(i).includes('暂不可玩'));assert.ok(!api.card(i,true).includes('market-game-face'));delete i.entry.display_mode;assert.ok(!api.card(i).includes('market-game-face'))});
for(const [game,demo,legacy,cover] of [
 ['Token Farm','https://metarhub.com/games/token-farm/','/uploads/post/5VW7QZSN5z7.jpg','https://metarhub.com/games/token-farm/token-farm-4x3.jpg'],
 ['Token Duobao','https://duobao.xiaolihh.top/','/uploads/post/5X5TF8eXJew.jpg','/games/token-duobao/assets/forum-cover.webp'],
]) test(`published ${game} card replaces only its broken legacy upload`,async()=>{
 const {api}=setup(),i=item();
 Object.assign(i.entry,{display_mode:'play',cover_url:legacy,demo_url:demo});
 const adapter={request:async()=>page([i])};
 const html=await new api.View(adapter,adapter).page('/marketplace',null,new URLSearchParams());
 assert.ok(html.includes('src="'+cover+'"'));
 assert.ok(!html.includes(legacy));
 assert.ok(html.includes('href="'+demo+'"'));
 assert.equal(api.uploadedCover(cover,'https://metarhub.com'),'');
 assert.equal(i.entry.cover_url,legacy);
 i.demo_status='unavailable';
 assert.ok(api.card(i).includes('src="'+cover+'"'));
 assert.ok(!api.card(i).includes('href="'+demo+'"'));
 assert.ok(!api.card(i,true).includes(cover));
 i.status='pending_review';
 assert.ok(!api.card(i).includes(cover));
 i.status='published';
 i.has_published=false;
 assert.ok(!api.card(i).includes(cover));
 i.has_published=true;
 i.entry.cover_url='/uploads/post/replacement.jpg';
 assert.ok(api.card(i).includes('src="/uploads/post/replacement.jpg"'));
 i.entry.cover_url=legacy;
 i.entry.demo_url='https://example.com/game/';
 assert.ok(api.card(i).includes('src="'+legacy+'"'));
});

test('admin creation preset prepares an editable play submission rather than publishing',async()=>{const {api}=setup();const a={request:async()=>page([]),listPersonalQuestions:async()=>({list:[]})};const v=new api.View(a,a);const admin=await v.page('/admin/marketplace',{id:'4'},new URLSearchParams());assert.match(admin,/后台添加作品/);const editor=await v.page('/marketplace/publish',{id:'4'},new URLSearchParams('preset=token-farm'));assert.ok(editor.includes('value="play" selected'));assert.ok(editor.includes('https://metarhub.com/games/token-farm/token-farm-4x3.jpg'));assert.match(editor,/提交审核/);});

test('play editor selects an image file, retains the farm preset and accepts only forum upload results',async()=>{const {api}=setup();const a={request:async()=>page([]),listPersonalQuestions:async()=>({list:[]})};const html=await new api.View(a,a).page('/marketplace/publish',{id:'1'},new URLSearchParams('preset=token-farm'));assert.match(html,/type="file"[^>]*data-cover-file/);assert.match(html,/type="hidden" name="cover_url"/);assert.match(html,/data-cover-preview><img/);for(const u of ['/uploads/post/abc.jpg','https://metarhub.com/uploads/post/abc.jpg'])assert.equal(api.uploadedCover(u,'https://metarhub.com'),'/uploads/post/abc.jpg');for(const u of [null,'javascript:bad','https://other.com/uploads/post/a.jpg','/admin/file.jpg','/uploads/post/a.jpg?key=x'])assert.equal(api.uploadedCover(u,'https://metarhub.com'),'');});

test('submission gives field errors before mutation and resolves same-site post links',async()=>{const {api}=setup(),origin='https://metarhub.com';for(const ref of ['/question/42','/questions/42/intro?share=1','42'])assert.equal(api.postRef(ref,origin),'42');assert.equal(api.postRef('/questions/D1cX/intro',origin),'D1cX');for(const bad of ['https://elsewhere.com/questions/42',origin+'/games/token-farm/','标题'])assert.throws(()=>api.postRef(bad,origin),e=>e.field==='question');const e={...item().entry,display_mode:'play',demo_url:origin+'/games/token-farm'};api.checkEntry(e,true);assert.equal(e.demo_url,origin+'/games/token-farm/');for(const field of ['pricing','data_note','access_note'])assert.throws(()=>api.checkEntry({...e,[field]:''},true),err=>err.field===field);const answer={getQuestion:async()=>({id:'10010000000004608',show:1,user_info:{id:'42'}})};assert.equal(await api.resolvePost(answer,'D1cX',{id:'42'},true),'10010000000004608');await assert.rejects(api.resolvePost(answer,'D1cX',{id:'43'},true),err=>err.field==='question');});

test('Token Farm preset prepares an introduction but never posts on opening',async()=>{const {api}=setup();const a={request:async()=>{throw Error('unexpected mutation')},listPersonalQuestions:async()=>({list:[]})};const view=new api.View(a,a);for(const [params,hasFarm] of [['preset=token-farm',true],['kind=idea',false],['',false]]){const html=await view.page('/marketplace/publish',{id:'2'},new URLSearchParams(params));const href=html.match(/data-market-template href="([^"]+)"/)[1].replaceAll('&amp;','&');const url=new URL(href,'https://metarhub.com');assert.equal(url.pathname,'/questions/ask');const body=decodeURIComponent(url.searchParams.get('prefill'));assert.equal(body.includes('星核训练站'),hasFarm);if(hasFarm){assert.match(body,/00:01/);assert.match(body,/进入 Token 农场/);assert.ok(href.length<7800)}}});

test('typed works filter by creator, topic, access and type before paging; ideas drop work filters',async()=>{
 const {api}=setup('en_US'),calls=[];
 const a={request:async path=>{calls.push(new URL(path,'https://example.invalid'));return {...page([item()]),page:2,count:60};}};
 const v=new api.View(a,a),params=new URLSearchParams('q=art&work_type=visual&topic=art&creator=alice&capability=demo&page=2');
 const html=await v.page('/marketplace',null,params);
 assert.equal(calls.length,1);
 for(const [key,val] of params)assert.equal(calls[0].searchParams.get(key),val);
 assert.match(html,/Visual art/);assert.match(html,/Visual storytelling/);assert.match(html,/creator=alice&amp;capability=demo&amp;page=3/);
 assert.match(html,/\/latest\?creator=alice/);assert.match(html,/name="creator" value="alice"/);
 assert.equal(api.creatorPath('蓝 &/x'),'/marketplace?creator=%E8%93%9D%20%26%2Fx');
 params.set('kind','idea');await v.page('/marketplace',null,params);
 for(const key of ['creator','work_type','topic','capability'])assert.ok(!calls[1].searchParams.has(key));
 const following=await v.page('/marketplace/mine',{id:'2'},new URLSearchParams('view=following&topic=art'));
 assert.equal(calls[2].searchParams.get('view'),'following');assert.equal(calls[2].searchParams.get('order'),'newest');
 assert.equal(calls[2].searchParams.get('topic'),'art');assert.match(following,/Works you follow/);assert.doesNotMatch(following,/View \/ manage/);
});

test('public detail includes only reviewed images, text, discussion and totals; no viewer data required',async()=>{
 const {api}=setup(),i=item();
 Object.assign(i.entry,{work_type:'visual',topic:'art',cover_url:'/uploads/post/own.jpg',release_version:'1.0',changelog:'<style>bad</style>',rights:'original',rights_note:'<b>bad</b>'});
 const d={item:i,projects:[],counts:{followers:9,useful:3},discussion:{id:'101',title:'<script>bad</script>',answer_count:4},releases:[{version:'1.0',changelog:i.entry.changelog,published_at:1798200000}]};
 let viewer={following:true,feedback:'useful',can_feedback:true},reads=0;
 const a={request:async path=>{if(path.includes('/mine?')){reads++;if(!viewer)throw Error('private unavailable');return viewer;}return d;}};
 const render=user=>new api.View(a,a).page('/marketplace/item/1',user,new URLSearchParams());
 const html=await render(null);assert.equal(reads,0);
 for(const text of ['原创视觉','视觉叙事','/uploads/post/own.jpg','/marketplace?creator=alice','/latest?creator=alice','/questions/101','9 人关注','版本与更新日志','&lt;style&gt;','&lt;b&gt;'])assert.ok(html.includes(text),text);
 assert.doesNotMatch(html,/<script>|<style>|data-market-feedback=|data-market-follow=/);
 const logged=await render({id:'3'});assert.match(logged,/data-market-follow="unfollow"/);assert.match(logged,/data-market-feedback="" aria-pressed="true"/);
 viewer=null;const degraded=await render({id:'3'});assert.match(degraded,/未能读取互动状态/);assert.match(degraded,/版本与更新日志/);assert.doesNotMatch(degraded,/data-market-follow=/);
 i.entry.relation='recommendation';i.entry.original_author='Author';assert.doesNotMatch(await render(null),/\/marketplace\?creator=alice/);
 i.entry.cover_url='https://example.com/image.png';assert.doesNotMatch(api.card(i),/example.com\/image.png/);
});

test('post-based submissions, rights, link rules, idea switch and related post preflight',async()=>{
 const {api}=setup();
 const fields=new Map(Object.entries({kind:'project',question:'12',relation:'self',summary:'A real example',work_type:'prompt',use_case:'content',release_version:'v1.0',changelog:'First release',content_confirmed:'on',discussion_id:'/questions/13',cover_url:'/uploads/post/own.png',idea_stage:'feedback'}));
 const e=api.entryFromForm(fields);api.checkEntry(e,true);assert.equal(e.rights,'original');assert.equal(e.cover_url,'/uploads/post/own.png');assert.equal(e.display_mode,'');
 const origin='https://example.invalid',a={getQuestion:async id=>({id,user_info:{id:'2'},show:1})};
 await api.resolveDiscussion(a,e,{id:'2'},origin);assert.equal(e.discussion_id,'13');
 for(const id of ['12','https://elsewhere.invalid/questions/13'])await assert.rejects(api.resolveDiscussion(a,{...e,discussion_id:id},{id:'2'},origin),err=>err.field==='discussion_id');
 await assert.rejects(api.resolveDiscussion(a,e,{id:'3'},origin),err=>err.field==='discussion_id');
 for(const work_type of ['visual','animation','workflow','model_practice','other'])api.checkEntry({...e,work_type},true);
 for(const work_type of ['game','tool'])assert.throws(()=>api.checkEntry({...e,work_type},true),err=>err.field==='demo_url');
 for(const field of ['release_version','changelog','content_confirmed'])assert.throws(()=>api.checkEntry({...e,[field]:''},true),err=>err.field===field);
 fields.set('relation','recommendation');fields.set('original_author','someone');
 assert.throws(()=>api.checkEntry(api.entryFromForm(fields),true),err=>err.field==='rights_note');
 fields.set('rights_note','Distribution allowed');const authorized=api.entryFromForm(fields);api.checkEntry(authorized,true);assert.equal(authorized.rights,'authorized');
 fields.set('kind','idea');const idea=api.entryFromForm(fields);api.checkEntry(idea,true);assert.equal(idea.idea_stage,'feedback');
 for(const key of ['cover_url','discussion_id','rights','work_type','topic','release_version','content_confirmed'])assert.ok(!(key in idea));
});

test('editing uses an owner-only lookup by stable id; pending review shows both snapshots and a real decision',async()=>{
 const {api}=setup('en_US'),i=item(),calls=[];
 i.status='pending_review';i.live_entry={...i.entry,release_version:'v1',summary:'Old live'};
 Object.assign(i.entry,{work_type:'visual',topic:'art',discussion_id:'13',release_version:'v2',changelog:'New <script>',rights:'original',content_confirmed:true,cover_url:'/uploads/post/new.jpg'});
 const a={request:async p=>{calls.push(p);return page([i]);},listPersonalQuestions:async()=>({list:[]})};
 const view=new api.View(a,a);const editor=await view.page('/marketplace/publish',{id:'2'},new URLSearchParams('id=1&page=99'));
 assert.match(calls[0],/mine\?id=1$/);assert.match(editor,/<fieldset disabled>/);assert.match(editor,/value="visual" selected/);assert.match(editor,/value="\/questions\/13"/);
 const queue=await view.page('/admin/marketplace',{id:'1'},new URLSearchParams());
 for(const val of ['New &lt;script&gt;','Old live','/uploads/post/new.jpg','/questions/13','name="review_confirmed"','value="publish"','value="availability"','value="archive"','value="changes"']) assert.ok(queue.includes(val),val);
 assert.doesNotMatch(queue,/<script>/);
});

test('follow and feedback reuse per-account durable commands without copying item metadata',async()=>{
 const {api,records}=setup();const writes=[];
 const adapter={request:async(path,opt)=>{if(!opt)return page([]);writes.push(opt);if(writes.length===1)throw Error('lost response');return {};}};
 const v=new api.View(adapter,adapter);await v.page('/marketplace',{id:'2'},new URLSearchParams());
 await assert.rejects(v.command({op:'follow',id:'1'}));const again=new api.View(adapter,adapter);
 assert.match(await again.page('/marketplace/mine',{id:'2'},new URLSearchParams('view=following')),/重试原操作/);
 await again.retry();assert.equal(writes[0].body,writes[1].body);assert.equal(writes[0].headers['Idempotency-Key'],writes[1].headers['Idempotency-Key']);assert.equal(records.size,0);
 await again.command({op:'feedback',id:'1',feedback:'issue'});assert.deepEqual(JSON.parse(writes[2].body),{op:'feedback',id:'1',feedback:'issue'});
});

if(process.env.METAR_PLAYWRIGHT)require('./marketplace.browser.js');

test('native post intent and fresh draft keep the original templates, tags, and previous Answer drafts',async()=>{
 const {api}=setup(),a={listPersonalQuestions:async()=>({list:[]})};
 const disk=new Map();const storage={getItem:k=>disk.get(k)||null,setItem:(k,v)=>disk.set(k,v),removeItem:k=>disk.delete(k),get length(){return disk.size;},key:i=>[...disk.keys()][i]};
 const window={};vm.runInNewContext(fs.readFileSync(require.resolve('../../../services/forum-plugin/user-center-pulse/drafts-store.js'),'utf8'),{window,crypto:webcrypto,URL});
 const user={id:'2',mail_status:1,status:'normal'},lib=window.MetarDrafts.create(storage,user.id);
 const original=lib.save('question',{title:'Original',content:'Keep this draft',tags:[],metar_kind:'help'});
 for(const [query,kind,part] of [['','project','这个项目做什么'],['kind=idea','discussion','希望得到的帮助'],['preset=token-farm','project','星核训练站']]){
  const html=await new api.View(a,a).page('/marketplace/publish',user,new URLSearchParams(query));
  const url=new URL(html.match(/data-market-template href="([^"]+)"/)[1].replaceAll('&amp;','&'),'https://example.invalid');
  const p=url.searchParams;assert.equal(url.pathname,'/questions/ask');assert.equal(p.get('tags'),'vibe-coding');assert.equal(p.get('metar_draft'),'new');assert.equal(p.get('metar_kind'),kind);
  const content=decodeURIComponent(p.get('prefill'));assert.ok(content.startsWith('---\ntitle: '));assert.ok(content.includes(part));
  const adapter={get(){},set(){},remove(){}};
  window.MetarDrafts.install(adapter,{storage,getUser:()=>user,url:()=>url.href,error:e=>{throw e;}});
  assert.equal(adapter.get('_a_dq_'),null);adapter.set('_a_dq_',{title:'New',content,tags:[],metar_kind:kind});
  assert.equal(lib.read(original.id).data.content,'Keep this draft');assert.equal(lib.read(original.id).data.metar_kind,'help');
  assert.equal(lib.list().length,2);adapter.remove('_a_dq_');assert.equal(lib.list().length,1);
 }
});

const meeting=(id,key='art',overrides={})=>{
 const now=Math.floor(Date.now()/1000);
 return {id:String(id),title:`<Event ${id}>`,status:'published',body:`[metar-marketplace-topic:${key}]\r\nNon-preview text`,starts_at:now+60,ends_at:now+7200,...overrides};
};
async function mountEvents(topic,respond,lang='zh_CN'){
 const {api,window}=setup(lang),reads=[],scheduled=[],timers=new Map();
 window.requestIdleCallback=fn=>scheduled.push(fn);window.cancelIdleCallback=()=>{};
 window.setTimeout=(fn,ms)=>{timers.set(fn,ms);return fn;};window.clearTimeout=id=>timers.delete(id);
 const a={request:async(path,opt)=>{
  assert.equal(opt,undefined);
  if(path.includes('/marketplace/items?'))return page([item()]);
  reads.push(path);return respond(reads.length);
 }};
 const v=new api.View(a,a),html=await v.page('/marketplace',{id:'3'},new URLSearchParams({topic}));
 assert.match(html,/data-market-events="[a-z]*" hidden/);assert.match(html,/Prompt &lt;script&gt;/);
 const slot={isConnected:true,hidden:true,dataset:{marketEvents:topic},innerHTML:''};
 const container={isConnected:true,querySelector:sel=>sel==='[data-market-events]'?slot:null,querySelectorAll:()=>[]};
 assert.deepEqual(reads,[]);v.mount(container);assert.deepEqual(reads,[]);assert.equal(scheduled.length,1);
 return {v,html,slot,reads,timers,async start(){scheduled[0]();await new Promise(r=>setImmediate(r));}};
}

test('topic preview lazily reads only public pages, hides invalid states and links to the correct page',async()=>{
 const invalid=[meeting(1,'play'),meeting(2,'art',{status:'cancelled'}),meeting(3,'art',{status:'draft'}),meeting(4,'art',{starts_at:1,ends_at:2}),meeting(5,'art',{body:'Ordinary event'}),meeting(6,'art',{body:'First line\n[metar-marketplace-topic:art]\nText'}),meeting(7,'art',{ends_at:0}),meeting('x')];
 const f=await mountEvents('art',n=>n===1?{items:invalid,more:true}:{items:[meeting(9),meeting(9),meeting(10)],more:false});
 await f.start();assert.deepEqual(f.reads,['/metar/events?page=1','/metar/events?page=2']);
 const h=f.slot.innerHTML;assert.equal(f.slot.hidden,false);assert.equal((h.match(/<time /g)||[]).length,4);
 assert.match(h,/&lt;Event 9&gt;/);assert.match(h,/\/events\?page=2&amp;event=9/);assert.match(h,/不代表自动报名或获奖/);
 assert.doesNotMatch(h,/Non-preview|<Event|data-member|metar-marketplace-topic|Event [1-7]&gt;/);
 assert.equal(f.timers.size,1);f.v.dispose();assert.equal(f.timers.size,0);
});

test('all six public collections agree with the administrator picker, bilingual captions and overview links',async()=>{
 const keys=['build','art','play','automation','learning','research'];
 for(const lang of ['en_US','zh_CN']){
  const f=await mountEvents('',()=>({items:keys.map((k,i)=>meeting(i+1,k)).concat(meeting(9,'constructor'))}),lang);
  await f.start();const window={MetarI18n:{getLanguage:()=>lang},MetarAdapters:{isCommunityAdministrator:()=>true}};
  vm.runInNewContext(fs.readFileSync(require.resolve('../src/member-pages.js'),'utf8'),{window});
  const admin=new window.MetarMemberPages.View({request:async()=>({items:[]})},null);
  const form=await admin.page('/admin/events',{id:'3'},new URLSearchParams());
  const select=form.match(/<select[^>]+name="market_topic"[^>]*>([\s\S]*?)<\/select>/)[1];
  for(const [,key,caption] of select.matchAll(/value="(\w+)">([^<]+)<\/option>/g)){
    assert.ok(f.slot.innerHTML.includes(`/marketplace?topic=${key}">${caption}</a>`));
  }
  assert.equal((f.slot.innerHTML.match(/<li>/g)||[]).length,6);
  assert.ok(f.slot.innerHTML.includes(lang==='en_US'?'does not register':'不代表自动报名'));f.v.dispose();
 }
});

test('event failures, empty results and late responses cannot interfere with the marketplace',async()=>{
 for(const respond of [()=>{throw Error('offline');},()=>({items:[]}),()=>({items:[meeting(1,'play')]}),()=>({items:[null]})]){
  const f=await mountEvents('art',respond);await f.start();assert.ok(f.slot.hidden);assert.equal(f.slot.innerHTML,'');f.v.dispose();
 }
 const bounded=await mountEvents('art',n=>({items:[meeting(n,'play')],more:true}));
 await bounded.start();assert.equal(bounded.reads.length,5);assert.ok(bounded.slot.hidden);bounded.v.dispose();
 const full=await mountEvents('art',()=>({items:[1,2,3,4].map(id=>meeting(id)),more:true}));
 await full.start();assert.equal(full.reads.length,1);assert.equal((full.slot.innerHTML.match(/<li>/g)||[]).length,3);full.v.dispose();
 const paged=await mountEvents('art',n=>{if(n===1)return {items:[meeting(1)],more:true};throw Error('second page offline');});
 await paged.start();assert.ok(!paged.slot.hidden);assert.match(paged.slot.innerHTML,/Event 1/);paged.v.dispose();
 const before=await mountEvents('art',()=>({items:[]}));before.v.dispose();await before.start();assert.equal(before.reads.length,0);
 let finish;const delayed=await mountEvents('art',()=>new Promise(resolve=>{finish=resolve;}));await delayed.start();delayed.v.dispose();finish({items:[meeting(1)],more:true});
 await new Promise(r=>setImmediate(r));assert.equal(delayed.slot.innerHTML,'');assert.equal(delayed.reads.length,1);
 const {api}=setup(),a={request:async()=>page([])};
 for(const [path,q] of [['/marketplace','kind=idea'],['/marketplace','creator=alice'],['/marketplace/mine','view=following']]){
  assert.doesNotMatch(await new api.View(a,a).page(path,{id:'3'},new URLSearchParams(q)),/data-market-events/);
 }
});


test('publishing from a collection suggests it only for a new work, never for an edit or registration',async()=>{
 const {api}=setup(),i=item();i.entry.topic='play';
 const a={request:async(path,opt)=>{assert.equal(opt,undefined);return page(path.includes('/mine?')?[i]:[]);},listPersonalQuestions:async()=>({list:[]})};
 const v=new api.View(a,a),show=(path,q)=>v.page(path,{id:'2'},new URLSearchParams(q));
 const listing=await show('/marketplace','topic=art');assert.ok(listing.includes('href="/marketplace/publish?topic=art"'));assert.ok(listing.includes('href="/marketplace/publish?kind=project&amp;topic=art"'));
 assert.match(await show('/marketplace/publish','topic=art'),/value="art" selected/);
 const edit=await show('/marketplace/publish','id=1&topic=art');assert.match(edit,/value="play" selected/);assert.doesNotMatch(edit,/value="art" selected/);
 assert.doesNotMatch(await show('/marketplace/publish','topic=unknown'),/value="unknown"/);
});
