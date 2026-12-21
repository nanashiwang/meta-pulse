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
