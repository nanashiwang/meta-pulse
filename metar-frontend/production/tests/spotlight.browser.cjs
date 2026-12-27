// Offline: run node --test tests/spotlight.browser.cjs with Playwright and a local Chromium.
'use strict';
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_PACKAGE || 'playwright');
const read = (file) => fs.readFileSync(path.resolve(__dirname,file),'utf8');
const css=['../../src/styles.css','../../shared/theme-tokens.css','../src/styles.css','../src/creators.css','../src/showcase.css','../src/spotlight.css'].map(read).join('\n');
const code=['showcase','spotlight','creators'].map(name=>read('../src/'+name+'.js')).join('\n;\n');
let browser;
before(async()=>{browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH || undefined});});
after(async()=>browser?.close());
async function fixture(t,{width=375,english=false,dark=true,publicView=false,empty=false,missing=false}={}) {
  const p=await browser.newPage({viewport:{width,height:820},serviceWorkers:'block'});
  const errors=[];
  t.after(async()=>{await p.close();assert.deepEqual(errors,[]);});
  p.setDefaultTimeout(4500);
  p.on('pageerror',error=>errors.push(error.message));
  await p.route('**/*',r=>{
    const u=new URL(r.request().url());
    if(u.origin==='https://forum.test' && r.request().isNavigationRequest())return r.fulfill({contentType:'text/html',body:'<!doctype html><meta charset="utf-8"><main id="view"></main>'});
    if(u.origin==='https://forum.test' && u.pathname==='/uploads/post/game.png')return r.fulfill({status:404,body:''});
    errors.push('unexpected network request');return r.abort();
  });
  await p.goto('https://forum.test/');await p.addStyleTag({content:css});await p.addScriptTag({content:code});
  await p.evaluate(({english,dark,publicView,empty,missing})=>{
    document.documentElement.dataset.theme=dark?'dark':'light';
    const user={id:'21',username:'amy',mail_status:1,status:'normal'};
    const card={...user,display_name:'Amy',background:'forest',signature:'Still here',version:4,level:2,followers:3,featured:[],columns:[],options:[],badges:[],badge_mode:'auto',milestones:{posts:1}};
    window.fixtureState={session:'a',version:0,ids:empty?[]:['19','42'],reads:[],writes:[],failure:0,hidden:[],missing};
    const state=fixtureState;
    const options=[{id:'19',title:'Token 农场',art:'farm'},{id:'42',title:'Token 夺宝',art:'treasure'},
     {id:'18446744073709551615',title:'<img onerror=bad> '+ 'A'.repeat(180),cover:'https://tracker.invalid/secret'},
     {id:'7',title:'Another',cover:'/uploads/post/game.png'},{id:'8',title:'Next page'}];
    const answer={token:()=>state.session,async request(raw,opts){
      const u=new URL(raw,location.origin),part=u.pathname.split('/').at(-1);
      if(!u.pathname.startsWith('/metar/spotlight/')){
        if (opts && u.pathname==='/metar/creators/command' && JSON.parse(opts.body).op==='profile') {
          card.signature=JSON.parse(opts.body).signature;
          card.version++;
          return {ok:true};
        }
        if (opts) throw Error('unexpected unrelated write');
        if (part==='studio' && state.holdCard) await new Promise(resolve=>{state.releaseCard=resolve;});
        if (part==='studio' && state.failCard) throw {status:403};
        if(u.pathname.startsWith('/metar/creators/'))return ['studio','profile'].includes(part)?card:{items:[]};
        return {items:[],titles:[],badges:[]};
      }
      if(opts){
        state.writes.push(opts);
        if (state.failure) {const status=state.failure;state.failure=0;throw {status};}
        const body=JSON.parse(opts.body);
        state.ids=body.ids;
        return {ok:true,version:++state.version};
      }
      state.reads.push(part);
      if(state.missing)throw {status:503};
      if(state.wait) await new Promise(resolve=>{state.release=resolve;});
      if(part==='games')return u.searchParams.get('page')==='2'?{items:options.slice(4)}:{items:options.slice(0,4),next:2};
      const username=part==='studio'?'amy':u.searchParams.get('creator');
      const items=state.ids.filter(id=>!state.hidden.includes(id)).map(id=>options.find(item=>item.id===id));
      return part==='profile'?{items,username}:{items,username,ids:state.ids,version:state.version};
    }};
    window.render=(route)=>{
      window.cancel?.();
      const node=document.getElementById('view');const cfg={answer,user:route.includes('creator=')?null:user,english,query:new URLSearchParams(route)};
      node.innerHTML=MetarCreators.page(cfg);
      const a=MetarSpotlight.mount(node,cfg),b=MetarShowcase.mount(node,cfg),c=MetarCreators.mount(node,cfg);
      window.cancel=()=>{a();b();c()};
    };
    render(publicView?'creator=amy':'studio=profile');
    window.signal=()=>{const n=document.querySelector('[data-creators]');n.dispatchEvent(new CustomEvent('metar:creator-ready',{bubbles:true,detail:{view:n.dataset.view,username:n.dataset.username}}));};
  },{english,dark,publicView,empty,missing});
  await p.waitForSelector('[data-creators][data-username] .cr-hero');
  return p;
}
const shelf='[data-player-spotlight]';
const ids=page=>page.locator(`${shelf} .sp-games a`).evaluateAll(nodes=>nodes.map(a=>a.pathname.split('/').at(-1)));
const action=(page,op,id)=>page.locator(`[data-sp="${op}"]${id?`[data-game="${id}"]`:''}`).click();
const noOverflow=async page=>assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);

test('real creator studio: select from multiple pages, cap, reorder, remove and publish only on Save',async t=>{
  const p=await fixture(t,{empty:true,width:320});
  assert.equal(await p.locator('[data-creator-showcase] + [data-player-spotlight]').count(),1);
  assert.equal(await p.locator('[data-creator-showcase] [data-player-spotlight]').count(),0);
  const wall=await p.locator('[data-creator-showcase]').innerHTML();assert.match(wall,/创作里程碑/);
  await action(p,'edit');await noOverflow(p);
  for(const id of ['19','42','18446744073709551615'])await action(p,'add',id);
  assert.equal(await p.locator('[data-sp=add][data-game="7"]').isDisabled(),true);
  assert.equal(await p.locator(`${shelf} img[onerror]`).count(),0);await noOverflow(p);
  await action(p,'up','42');await action(p,'down','19');await action(p,'remove','18446744073709551615');
  await action(p,'next');await action(p,'add','8');await action(p,'prev');
  assert.deepEqual(await ids(p),['42','19','8']);assert.equal(await p.evaluate(()=>fixtureState.writes.length),0);
  await action(p,'save');await p.getByText('展台已保存。').waitFor();
  const writes=await p.evaluate(()=>fixtureState.writes);assert.equal(writes.length,1);
  assert.deepEqual(JSON.parse(writes[0].body),{ids:['42','19','8'],version:0});
  assert.equal(await p.locator('[data-creator-showcase]').innerHTML(),wall);
  await p.evaluate(()=>render('creator=amy'));await p.waitForSelector(`${shelf} a`);
  assert.deepEqual(await ids(p),['42','19','8']);assert.equal(await p.locator(`${shelf} button`).count(),0);
  assert.equal(await p.locator(`${shelf} a[data-router][href="/marketplace/item/42"]`).count(),1);
  await p.evaluate(()=>{fixtureState.hidden=['42','8'];signal()});await p.waitForSelector(`${shelf} a`);assert.deepEqual(await ids(p),['19']);
  await p.evaluate(()=>{fixtureState.hidden=['42','8','19'];signal()});await p.locator(shelf).waitFor({state:'hidden'});
  assert.equal(await p.locator('.cr-hero').isVisible(),true);
});

test('unavailable private picks can be removed, retry uses the original payload, conflicts require reload',async t=>{
  const p=await fixture(t,{english:true,dark:false,width:1140});
  await p.evaluate(()=>{fixtureState.hidden=['42'];signal()});await action(p,'edit');
  await p.getByText('This game is unavailable. Remove it to save.').waitFor();await action(p,'remove','42');
  await p.evaluate(()=>{fixtureState.failure=503});await action(p,'save');await action(p,'retry');
  await p.getByText('Spotlight saved.').waitFor();
  const writes=await p.evaluate(()=>fixtureState.writes);assert.equal(writes.length,2);assert.deepEqual(writes[0],writes[1]);
  assert.match(writes[0].headers['Idempotency-Key'],/^[0-9a-f-]{36}$/);
  await action(p,'edit');await action(p,'remove','19');await p.evaluate(()=>{fixtureState.failure=409});await action(p,'save');
  assert.equal(await p.locator('[data-sp=retry]').count(),0);await action(p,'reload');assert.deepEqual(await ids(p),['19']);
  await action(p,'edit');await action(p,'remove','19');await action(p,'save');await p.getByText('Spotlight saved.').waitFor();
  assert.deepEqual(await p.evaluate(()=>fixtureState.ids),[]);await noOverflow(p);
});

test('saving the same owner’s profile retains an independent, unpublished spotlight edit',async t=>{
  const p=await fixture(t,{empty:true});
  await action(p,'edit');await action(p,'add','19');await action(p,'add','42');await action(p,'up','42');
  await p.fill('[name=signature]','New signature');
  await p.evaluate(()=>{fixtureState.holdCard=true;});
  await p.click('[data-cr-form=profile] button[type=submit]');
  await p.waitForFunction(()=>!!fixtureState.releaseCard);
  await p.evaluate(()=>{fixtureState.holdCard=false;fixtureState.releaseCard();});
  await p.waitForSelector('[data-cr-body]:not([aria-busy]) [name=signature]');
  assert.deepEqual(await ids(p),['42','19']);
  assert.equal(await p.locator('[data-sp=save]').isEnabled(),true);
  assert.equal(await p.evaluate(()=>fixtureState.writes.length),0);
  assert.equal(await p.evaluate(()=>fixtureState.reads.filter(v=>v==='studio').length),1);
  await action(p,'save');await p.getByText('展台已保存。').waitFor();
  assert.deepEqual(await p.evaluate(()=>fixtureState.ids),['42','19']);
  await action(p,'edit');await action(p,'remove','19');
  await p.evaluate(()=>render('creator=amy'));await p.waitForSelector(`${shelf} a`);
  assert.deepEqual(await ids(p),['42','19']);
  assert.equal(await p.locator(`${shelf} button`).count(),0);
});

test('an invalidated card or a session change during a refresh clears private picks and ignores late results',async t=>{
  for(const changeSession of [false,true]) {
    const p=await fixture(t,{empty:true});
    await action(p,'edit');await action(p,'add','19');
    await p.evaluate(()=>{fixtureState.holdCard=true;});
    await p.click('[data-cr-form=profile] button[type=submit]');
    await p.waitForFunction(()=>!!fixtureState.releaseCard);
    await p.evaluate(switchUser=>{
      if(switchUser){fixtureState.session='other';window.dispatchEvent(new Event('storage'));}
      else fixtureState.failCard=true;
      fixtureState.holdCard=false;fixtureState.releaseCard();
    },changeSession);
    await p.locator(shelf).waitFor({state:'hidden'});
    assert.equal(await p.locator(`${shelf} a`).count(),0);
    assert.equal(await p.evaluate(()=>fixtureState.writes.length),0);
  }
});

test('guest sees only the public shelf; missing market, route change and session change do not leak stale results',async t=>{
  const p=await fixture(t,{publicView:true,width:375,english:true});
  await p.getByText('Player spotlight').waitFor();await noOverflow(p);
  assert.deepEqual(await p.evaluate(()=>fixtureState.reads),['profile']);
  await p.evaluate(()=>{fixtureState.wait=true;signal()});await p.waitForFunction(()=>fixtureState.release);
  await p.evaluate(()=>{fixtureState.wait=false;render('studio=profile');fixtureState.release()});
  await action(p,'edit');await p.evaluate(()=>{fixtureState.session='b';window.dispatchEvent(new Event('storage'))});
  assert.equal(await p.locator(shelf).count(),0);
  await p.evaluate(()=>{fixtureState.missing=true;render('creator=amy')});await p.waitForSelector('.cr-hero');
  assert.equal(await p.locator(shelf).isVisible(),false);
  await p.evaluate(()=>{fixtureState.missing=false;fixtureState.wait=true;fixtureState.release=null;render('studio=profile')});
  await p.waitForFunction(()=>fixtureState.release);
  await p.evaluate(()=>{cancel();cancel();fixtureState.release()});assert.equal(await p.locator(shelf).count(),0);
  await p.evaluate(()=>render('studio=columns'));await p.waitForSelector('[data-creators][data-view=columns]');assert.equal(await p.locator(shelf).count(),0);
});
