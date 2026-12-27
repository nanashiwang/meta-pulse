// Offline browser contract. Run with METAR_PLAYWRIGHT pointing at a local
// Playwright package. All HTTP requests are fulfilled or blocked in memory.
'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const read=name=>fs.readFileSync(path.resolve(__dirname,'../src',name),'utf8');
const png=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=','base64');
const styles=['../../src/styles.css','../../shared/theme-tokens.css','styles.css','lobby.css','../../../services/forum-plugin/user-center-pulse/back-button.css','marketplace-v2.css'].map(read).join('\n');

test('marketplace desktop/mobile, dual language and color modes; offline real DOM controls',async t=>{
 const {chromium}=require(process.env.METAR_PLAYWRIGHT);
 const browser=await chromium.launch({headless:true});t.after(()=>browser.close());
 const page=await browser.newPage();page.setDefaultTimeout(3500);
 const errors=[],writes=[];page.on('pageerror',e=>errors.push(e.message));
 await page.exposeFunction('recordWrite',body=>writes.push(body));
 await page.route('**/*',route=>{
   const u=new URL(route.request().url());
   if(u.hostname==='example.invalid' && u.pathname.startsWith('/uploads/post/'))return route.fulfill({body:png,contentType:'image/png'});
   if(['example.invalid','demo.example.com'].includes(u.hostname) && route.request().isNavigationRequest())return route.fulfill({contentType:'text/html',body:'<!doctype html><meta charset="utf-8"><main id="main" class="page"><div class="page-inner" id="view"></div></main>'});
   errors.push('unexpected request: '+u.origin);return route.abort();
 });
 async function start(){
   await page.goto('https://example.invalid/marketplace');
   await page.addStyleTag({content:styles});
   await page.addScriptTag({content:read('marketplace.js')});
   await page.evaluate(()=>{
     const entry={kind:'project',question_id:'12',work_type:'visual',topic:'art',summary:'A small illustration collection',use_case:'content',cover_url:'/uploads/post/art.jpg',demo_url:'https://demo.example.com/app',access_note:'No login',data_note:'No data stored',pricing:'free',relation:'self',rights:'original',content_confirmed:true,release_version:'1.0',changelog:'Published series',discussion_id:'13',embed_requested:true};
     const item={id:'9',author:{username:'alice',display_name:'Alice'},title:'Collection • '+ 'x'.repeat(94),entry,version:3,status:'published',has_published:true,demo_status:'available',embed_allowed:true};
     const pending={...item,status:'pending_review',live_entry:entry,entry:{...entry,release_version:'2.0',changelog:'Updated',embed_requested:false}};
     const answer={token:()=> 'offline',listPersonalQuestions:async()=>({list:[{id:'12',title:'Original'},{id:'13',title:'Discussion'}]}),getQuestion:async ref=>({id:ref,show:1,user_info:{id:'2'}}),
       request:async(url,opt)=>{
         if(url==='/file'){
           const image=await createImageBitmap(opt.body.get('file'));
           if(image.width!==1200 || image.height!==900)throw Error('cover dimensions');image.close();
           return '/uploads/post/fresh.jpg';
         }
         if(opt){await window.recordWrite(JSON.parse(opt.body));return {};}
         if(url.includes('/items/'))return {item,releases:[{version:'1.0',changelog:'v'.repeat(160),published_at:1798200000}],discussion:{id:'13',title:'Linked discussion'},counts:{followers:4,useful:2}};
         if(url.includes('view=activity'))return {can_feedback:true,following:true,feedback:'useful'};
         const items=url.includes('admin')?[pending]:url.includes('mine?id=')?[item]:[item,{...item,id:'10',entry:{...entry,display_mode:'play'}},{...item,id:'11',entry:{...entry,cover_url:''}}];
         return {items,page_size:24,page:1,count:items.length};
       }};
     window.draw=async(url,language='zh_CN',theme='light')=>{
       window.MetarI18n={getLanguage:()=>language};document.documentElement.dataset.theme=theme;
       const {pathname,searchParams}=new URL(url,location.origin),root=document.querySelector('#view');
       history.replaceState(null,'',url);window.v?.dispose();const v=window.v=new window.MetarMarketplace.View(answer,answer);
       root.innerHTML=await v.page(pathname,{id:'2',username:'bob',mail_status:1},searchParams);
       v.mount(root);window.scrollTo(0,0);
       return {overflow:document.documentElement.scrollWidth-innerWidth,offscreen:[...root.querySelectorAll('input,select,textarea,a,button,h1')].filter(el=>el.getBoundingClientRect().right>innerWidth+1).map(el=>el.name||el.textContent.slice(0,30))};
     };
   });
 }
 await start();
 const draw=(...args)=>page.evaluate(args=>window.draw(...args),args);
 const paths=['/marketplace?creator=alice&topic=art','/marketplace?kind=idea','/marketplace/item/9','/marketplace/mine','/marketplace/mine?view=following','/marketplace/publish?id=9&page=99','/admin/marketplace'];
 for(const width of [320,390,768,1440]){
   await page.setViewportSize({width,height:820});
   for(const [lang,theme] of [['zh_CN','light'],['en_US','dark']])for(const url of paths){
     const {overflow,offscreen}=await draw(url,lang,theme);
     assert.ok(overflow<=1 && !offscreen.length,`${width} ${lang} ${url}: ${overflow}px, ${offscreen.join(', ')}`);
   }
 }
 assert.equal(writes.length,0);
 const field=name=>page.locator(`[name="${name}"]`);
 const submit=async(locator,expectedPath)=>{
   const expected=writes.length+1;
   await Promise.all([page.waitForEvent('domcontentloaded'),locator.click()]);
   assert.equal(writes.length,expected);assert.equal(new URL(page.url()).pathname,expectedPath);
   await start();return writes.at(-1);
 };
 await draw('/marketplace/publish?id=9&page=99');
 assert.equal(await field('question').inputValue(),'/questions/12');
 await field('release_version').fill('2.0');await field('changelog').fill('Updated cover');await field('content_confirmed').check();
 await page.locator('[data-cover-file]').setInputFiles({name:'one.png',mimeType:'image/png',buffer:png});
 await page.waitForFunction(()=>document.querySelector('[name=cover_url]').value==='/uploads/post/fresh.jpg');
 const work=await submit(page.locator('button[value=submit]'),'/marketplace/mine');
 assert.equal(work.op,'submit');assert.equal(work.version,3);assert.equal(work.id,'9');assert.equal(work.entry.release_version,'2.0');assert.equal(work.entry.rights,'original');assert.equal(work.entry.discussion_id,'13');assert.equal(work.entry.cover_url,'/uploads/post/fresh.jpg');
 await draw('/marketplace/publish');
 const nativeParams=async()=>new URL(await page.locator('[data-market-template]').getAttribute('href'),page.url()).searchParams;
 assert.equal((await nativeParams()).get('metar_kind'),'project');assert.equal((await nativeParams()).get('metar_draft'),'new');
 await page.locator('select[name=kind]').selectOption('idea');assert.ok(await page.locator('[data-market-project]').isHidden());
 assert.equal((await nativeParams()).get('metar_kind'),'discussion');assert.equal((await nativeParams()).get('metar_draft'),'new');
 await field('question').fill('12');await field('summary').fill('An idea for a tool');
 const idea=await submit(page.locator('button[value=submit]'),'/marketplace/mine');assert.equal(idea.entry.kind,'idea');assert.equal(idea.entry.work_type,undefined);
 await draw('/admin/marketplace','en_US','dark');await field('decision').selectOption('availability');assert.ok(await field('embed_allowed').isChecked());
 await field('decision').selectOption('publish');assert.ok(await field('embed_allowed').isDisabled());assert.ok(await field('review_confirmed').isVisible());
 await field('reason').fill('Checked');await page.locator('[data-market-review] button[type=submit]').click();assert.equal(writes.length,2);
 await field('review_confirmed').check();const review=await submit(page.locator('[data-market-review] button[type=submit]'),'/admin/marketplace');
 assert.equal(review.op,'review');assert.equal(review.decision,'publish');assert.ok(review.review_confirmed);assert.equal(review.embed_allowed,false);
 await page.setViewportSize({width:390,height:844});await draw('/marketplace/item/9');
 assert.equal(await page.locator('iframe').count(),0);await page.locator('[data-market-run]').click();
 assert.equal(await page.locator('iframe').getAttribute('sandbox'),'allow-scripts allow-forms');await page.locator('[data-market-stop]').click();assert.equal(await page.locator('iframe').count(),0);
 const follow=await submit(page.locator('[data-market-follow]'),'/marketplace/item/9');assert.deepEqual(follow,{op:'unfollow',id:'9'});
 await draw('/marketplace/item/9');const feedback=await submit(page.locator('[data-market-feedback=""]'),'/marketplace/item/9');assert.deepEqual(feedback,{op:'feedback',feedback:'',id:'9'});
 await draw('/marketplace?creator=alice&topic=art&page=2');await field('work_type').selectOption('visual');
 await Promise.all([page.waitForURL(/work_type=visual/),page.locator('[data-market-filter] button').click()]);
 const p=new URL(page.url()).searchParams;assert.equal(p.get('creator'),'alice');assert.equal(p.get('topic'),'art');assert.ok(!p.has('page'));
 assert.deepEqual(errors,[]);
});

// Optional built-shell round trip. Use a disposable build directory; the
// application and stylesheet are the exact fingerprinted production artifacts.
if(process.env.METAR_MARKET_DIST)test('built marketplace ↔ creator profile, native navigation and guest boundary',async t=>{
 const {chromium}=require(process.env.METAR_PLAYWRIGHT);
 const dist=process.env.METAR_MARKET_DIST;
 const browser=await chromium.launch({headless:true});t.after(()=>browser.close());
 const page=await browser.newPage({viewport:{width:390,height:844}});page.setDefaultTimeout(4500);
 const errors=[],catalog=[],eventReads=[];page.on('pageerror',e=>errors.push(e.message));
 const item={id:'9',title:'Designing with light',author:{username:'alice',display_name:'Alice'},version:2,status:'published',has_published:true,
   entry:{question_id:'12',kind:'project',relation:'self',work_type:'visual',use_case:'content',topic:'art',summary:'A published artwork',release_version:'1.0',rights:'original'}};
 await page.route('**/*',route=>{
   const url=new URL(route.request().url()),p=url.pathname;
   if(url.hostname!=='example.invalid')return route.abort();
   if(route.request().isNavigationRequest())return route.fulfill({path:path.join(dist,'index.html'),contentType:'text/html'});
   if(p==='/metar-runtime-config.js')return route.fulfill({path:path.join(dist,'runtime-config.js'),contentType:'text/javascript'});
   if(p.startsWith('/metar-assets/')){
     const file=path.join(dist,'assets',path.basename(p));
     if(!fs.existsSync(file))return route.abort();
     return route.fulfill({path:file});
   }
   if(p.endsWith('/user/info'))return route.fulfill({status:401,json:{data:null}});
   let data={};
   if(p.endsWith('/events')){
     eventReads.push(route.request().method());
     const now=Math.floor(Date.now()/1000);
     data={items:[{id:'17',title:'Design meetup',body:'[metar-marketplace-topic:art]\nDraw together',status:'published',location:'Online',starts_at:now+3600,ends_at:now+7200,deadline:now+1800,capacity:10,registered_count:1}],more:false};
   }
   if(p.endsWith('/marketplace/items')){catalog.push(url.searchParams.get('creator'));data={items:[item],count:1,page_size:24,page:1};}
   if(p.endsWith('/marketplace/items/9'))data={item,projects:[],releases:[{version:'1.0',changelog:'Initial collection',published_at:1798200000}]};
   if(p.endsWith('/creators/profile'))data={...item.author,columns:[],featured:[]};
   return route.fulfill({json:{data}});
 });
 await page.goto('https://example.invalid/marketplace');
 await page.locator('.market-v2-card .market-title').click();
 await page.waitForSelector('.market-v2-releases');
 assert.ok(await page.locator('link[href*="marketplace-v2.css?v="]').count());
 assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth),0);
 await page.locator('.market-card-author a[href="/latest?creator=alice"]').click();
 await page.locator('[data-creators] a[href="/marketplace?creator=alice"]').click();
 await page.waitForSelector('.market-v2-creator');assert.deepEqual(catalog,[null,'alice','alice']);
 await page.locator('.market-header-actions a[href="/marketplace/mine?view=following"]').click();
 await page.waitForSelector('.prod-login-card a[href*="login"]');
 await page.goBack();await page.waitForSelector('.market-v2-creator');
 await page.locator('.market-v2-creator a:last-child').click();
 const box=page.locator('[data-market-events]');await box.waitFor({state:'visible'});
 assert.equal(await box.locator('time').count(),2);
 for(const width of [320,390,768,1440]){
   await page.setViewportSize({width,height:844});
   assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth),0);
 }
 await page.setViewportSize({width:390,height:844});
 await box.locator('a[href^="/events?"]').click();
 await page.waitForSelector('[data-event-target]');
 assert.equal(await page.locator('[data-event-target] .member-preview').innerText(),'Draw together');
 await page.locator('[data-event-target] a[href="/marketplace?topic=art"]').click();
 await page.waitForSelector('[data-market-events=art] time');assert.ok(eventReads.length>=3);assert.ok(eventReads.every(m=>m==='GET'));
 assert.equal(new URL(page.url()).searchParams.get('topic'),'art');
 assert.deepEqual(errors,[]);
});
