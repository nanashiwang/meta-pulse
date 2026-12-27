import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { readingProgress, readingMark, resumeOffset, resumePost } from './reading-progress.js';
test('long body starts at zero and reaches completion at the body end',()=>{
 assert.equal(readingProgress(180,2180,800,64),0);
 assert.equal(readingProgress(64,2064,800,64),0);
 assert.equal(readingProgress(-568,1432,800,64),0.5);
 assert.equal(readingProgress(-1200,800,800,64),1);
 assert.equal(readingProgress(-3000,-1000,800,64),1);
});
test('short visible body is complete; invalid and offscreen body is not',()=>{
 assert.equal(readingProgress(100,300,800,64),1);
 assert.equal(readingProgress(900,1100,800,64),0);
 for(const args of [[0,0,800,64],[NaN,100,800,64],[0,100,0,64],[0,100,60,64]])assert.equal(readingProgress(...args),0);
});
test('image growth and viewport change recompute without assuming document height',()=>{
 assert.equal(readingProgress(-1200,800,800,64),1);
 assert.ok(readingProgress(-1200,1800,800,64)<1);
 assert.equal(readingProgress(20,500,600,60),1);
});

test('only untargeted post routes can offer resume; answer/comment/fragment and editors keep navigation priority',()=>{
  const post = path => resumePost(new URL(path,'https://example.invalid'));
  assert.equal(post('/questions/9007199254740993123'),'9007199254740993123');
  assert.equal(post('/questions/Q2r/'),'Q2r');
  for (const path of ['/questions/0','/questions/ask','/questions/add','/questions/edit','/questions/linked',
    '/questions/42/7','/questions/42/a7','/questions/42?commentId=1','/questions/42?answer_id=2',
    '/questions/42#answer-7','/questions/42#section','/questions/42%2F9','/posts/42/edit','/latest']) {
    assert.equal(post(path),'',path);
  }
});

test('bookmark payload is strictly one exact ID and an integer percentage',()=>{
  const data = {id:'9007199254740993123',percent:39};
  assert.deepEqual(readingMark(JSON.stringify(data)),data);
  for (const x of [null,{},[],{...data,title:'not stored'},{...data,id:'0'},{...data,id:'a/b'},
    {...data,id:91234}, ...[0,100,-1,1.2,'60',null,101].map(percent=>({...data,percent}))]) {
    assert.equal(readingMark(JSON.stringify(x)),null);
  }
  assert.equal(readingMark('broken'),null);
});

test('resume uses live geometry after image growth or a viewport change without including answers',()=>{
  for (const [top,bottom,vh,inset] of [[120,1600,667,52],[280,6290,900,64],[-500,3000,844,72]]) {
    for (const percent of [1,35,50,99]) {
      const dy = resumeOffset(top,bottom,vh,inset,percent);
      assert.ok(Math.abs(readingProgress(top-dy,bottom-dy,vh,inset)-percent/100)<1e-10);
    }
  }
  for (const args of [[10,40,667,52,40],[10,1600,0,50,25],[20,1100,670,52,100],[NaN,1300,650,40,90]]) {
    assert.equal(resumeOffset(...args),null);
  }
});

// Optional integration fixture: point PLAYWRIGHT_PACKAGE at an installed module.
// This exercises the real progress line and controls without an HTTP server.
const modulePath = process.env.PLAYWRIGHT_PACKAGE || process.env.METAR_PLAYWRIGHT;
const read = file => readFileSync(new URL(file,import.meta.url),'utf8');
const button = action => `[data-reading-action="${action}"]`;
const bar = '#metar-reading-progress';
const root = '#metar-reading-resume';
const key = 'metar.reading.v1:17';
async function snapshot(page) {
  await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  return page.evaluate(({key,bar,root})=>{
    const group=document.querySelector(root), progress=document.querySelector(bar);
    return {y:scrollY, value:progress?.hidden ? null : Number(progress?.getAttribute('aria-valuenow')),
      data:sessionStorage.getItem(key), entries:sessionStorage.length,overflow:document.documentElement.scrollWidth>innerWidth,
      visible:!!group?.getClientRects().length,actions:[...document.querySelectorAll('[data-reading-action]')]
        .filter(el=>el.getClientRects().length).map(el=>el.dataset.readingAction)};
  },{key,bar,root});
}
function browserTest(name, run) {
  test(name,{skip:!modulePath && 'Set PLAYWRIGHT_PACKAGE for offline browser tests'},async t=>{
    const {chromium}=createRequire(import.meta.url)(modulePath);
    const browser=await chromium.launch({args:['--disable-background-networking']});
    t.after(()=>browser.close());
    const page=await browser.newPage({viewport:{width:320,height:667},isMobile:true,hasTouch:true,serviceWorkers:'block'});
    page.setDefaultTimeout(2500);
    const errors=[];
    page.on('pageerror',err=>errors.push(err.message));
    await page.route('**/*',route=>{
      if (!route.request().isNavigationRequest()) { errors.push('unexpected resource'); return route.abort(); }
      return route.fulfill({contentType:'text/html',body:`<!doctype html><html lang="zh-CN" data-theme="dark"><meta charset="utf-8">
        <meta name="viewport" content="width=device-width,initial-scale=1"><style>
        *{box-sizing:border-box}body{margin:0}#header{position:fixed;inset:0 0 auto;height:52px}h1{height:150px;margin:0}
        article{height:3200px}.btn{border:0;background:transparent}.btn-primary{background:var(--metar-primary)}
        </style><body><header id="header"></header><div class="questionDetailPage"><main class="page-main">
        <div><h1>Private sample title</h1><div class="img-viewer"><article class="fmt">Private sample text</article></div></div>
        <article class="fmt" id="answer-9">Other answer</article></main></div></body></html>`});
    });
    await page.goto('https://example.invalid/questions/Q77');
    await page.addStyleTag({content:read('theme-tokens.css')+'\n'+read('native-shell.css')});
    await page.addScriptTag({type:'module',content:read('reading-progress.js')+`
      window.owner='17'; window.listener=null;
      window.start=()=>{window.stopReader=installReadingProgress(window,{
        getUserId:()=>owner,subscribeUser:fn=>{window.listener=fn;return ()=>{window.listener=null;};}
      });};
      window.restart=()=>{stopReader();start()};
      window.visitPath=(path,back=false)=>{
        history.pushState({},'',path); if(back) dispatchEvent(new PopStateEvent('popstate'));
        dispatchEvent(new Event('resize'));
      };
      window.setOwner=id=>{window.owner=id;window.listener()};
      start();`});
    await page.waitForSelector(bar);
    await run(page);
    assert.deepEqual(errors,[]);
  });
}

browserTest('only an explicit save writes; resume uses new dimensions, and completion clears that post',async page=>{
  assert.equal((await snapshot(page)).visible,false);
  await page.evaluate(()=>scrollTo(0,1250));
  const partial=await snapshot(page);
  assert.ok(partial.value>10 && partial.value<90); assert.equal(partial.entries,0);
  await page.tap(button('save'));
  const saved=await snapshot(page);
  assert.equal(saved.entries,1);
  assert.deepEqual(JSON.parse(saved.data),{id:'Q77',percent:partial.value});
  assert.equal(await page.evaluate(()=>localStorage.length),0);
  await page.evaluate(()=>{scrollTo(0,0);restart()});
  const before=await snapshot(page);
  assert.deepEqual(before.actions,['resume','ignore','clear']); assert.equal(before.y,0); assert.equal(before.overflow,false);
  assert.match(await page.textContent(button('resume')),/继续上次阅读/);
  await page.evaluate(()=>{document.querySelector('article').style.height='4400px';document.documentElement.lang='en-US'});
  await page.setViewportSize({width:1024,height:810});
  assert.equal((await snapshot(page)).y,0);
  assert.match(await page.textContent(button('resume')),/Continue reading/);
  await page.focus(button('resume')); await page.keyboard.press('Enter');
  const resumed=await snapshot(page);
  assert.equal(resumed.value,partial.value);assert.ok(resumed.y>partial.y);
  assert.equal(resumed.data,saved.data);
  await page.evaluate(()=>scrollTo(0,3800));
  const end=await snapshot(page);
  assert.equal(end.value,100);assert.equal(end.entries,0);assert.equal(end.visible,false);
});

browserTest('ignore does not delete; account switches, logout, stale clicks and clear are isolated',async page=>{
  await page.evaluate(key=>{sessionStorage.setItem(key,JSON.stringify({id:'Q77',percent:42}));restart()},key);
  await page.click(button('ignore'));
  const ignored=await snapshot(page);
  assert.equal(ignored.visible,false);assert.equal(ignored.entries,1);assert.equal(ignored.y,0);
  await page.evaluate(()=>{restart()});await snapshot(page);
  await page.evaluate(()=>{const stale=document.querySelector('[data-reading-action=resume]');setOwner('18');stale.click()});
  const next=await snapshot(page);
  assert.equal(next.y,0);assert.equal(next.visible,false);assert.equal(next.entries,1);
  await page.evaluate(()=>{scrollTo(0,950)});await snapshot(page);
  await page.click(button('save'));assert.equal((await snapshot(page)).entries,2);
  await page.evaluate(()=>setOwner(null));assert.equal((await snapshot(page)).visible,false);
  await page.evaluate(()=>{scrollTo(0,0);setOwner('17')});await snapshot(page);
  assert.match(await page.textContent(button('resume')),/42%/);
  await page.tap(button('clear'));
  const cleared=await snapshot(page);
  assert.equal(cleared.entries,1);assert.equal(cleared.data,null);assert.equal(cleared.y,0);
});

browserTest('deep links and history restoration never jump or consume a mark; short and detached pages clean up',async page=>{
  await page.evaluate(key=>{sessionStorage.setItem(key,JSON.stringify({id:'Q77',percent:42}));restart()},key);
  for(const path of ['/questions/Q77/9','/questions/Q77?commentId=2','/questions/Q77#answer-9']) {
    await page.evaluate(path=>{visitPath(path);scrollTo(0,3400)},path);
    const deep=await snapshot(page);
    assert.equal(deep.y,3400);assert.equal(deep.entries,1);assert.equal(deep.visible,false);assert.equal(deep.value,100);
  }
  await page.evaluate(()=>{scrollTo(0,0);visitPath('/questions/Q77',true)});
  assert.equal((await snapshot(page)).visible,false);
  await page.evaluate(()=>scrollTo(0,2700));
  assert.equal((await snapshot(page)).entries,1);
  await page.evaluate(()=>{scrollTo(0,820);dispatchEvent(new PageTransitionEvent('pagehide',{persisted:true}));
    dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))});
  const restored=await snapshot(page);
  assert.equal(restored.y,820);assert.ok(!restored.actions.includes('resume'));assert.equal(restored.entries,1);
  await page.evaluate(()=>{document.querySelector('article').style.height='100px';scrollTo(0,0)});
  const short=await snapshot(page);assert.equal(short.visible,false);assert.equal(short.value,100);assert.equal(short.entries,1);
  await page.evaluate(()=>{visitPath('/latest');document.querySelector('.questionDetailPage').remove()});
  const away=await snapshot(page); assert.equal(away.value,null);assert.equal(away.visible,false);
  await page.evaluate(()=>{stopReader();stopReader()});
  assert.equal(await page.locator(`${bar},${root}`).count(),0);assert.equal(await page.evaluate(()=>listener),null);
});

browserTest('late route and account callbacks cannot overwrite a different post, and missing identity is read-only',async page=>{
  await page.evaluate(()=>scrollTo(0,950));
  await page.waitForSelector(button('save'));
  await page.evaluate(()=>{
    const stale=document.querySelector('[data-reading-action=save]');
    visitPath('/questions/Q88');stale.click();
  });
  const pending=await snapshot(page);assert.equal(pending.entries,0);assert.equal(pending.visible,false);
  await page.evaluate(()=>{const body=document.querySelector('article');body.replaceWith(body.cloneNode(true))});
  await page.click(button('save'));
  const data=await snapshot(page);assert.equal(JSON.parse(data.data).id,'Q88');
  await page.evaluate(()=>{
    const body=document.querySelector('article');visitPath('/questions/Q77');body.replaceWith(body.cloneNode(true));
  });
  await snapshot(page);await page.evaluate(()=>scrollTo(0,2800));
  assert.equal((await snapshot(page)).data,data.data);
  await page.evaluate(()=>{scrollTo(0,1200);setOwner('0')});
  assert.equal((await snapshot(page)).visible,false);
  await page.evaluate(()=>setOwner('guest'));assert.equal((await snapshot(page)).visible,false);
});

browserTest('storage failures do not break the original line or write elsewhere',async page=>{
  await page.evaluate(()=>{
    Object.defineProperty(window,'sessionStorage',{get(){throw Error('disabled')},configurable:true});
    restart();scrollTo(0,1200);
  });
  await page.click(button('save'));
  await page.waitForFunction(()=>document.querySelector('#metar-reading-resume [role=status]')?.textContent.includes('无法'));
  assert.equal(await page.evaluate(()=>localStorage.length),0);
  assert.equal(await page.locator(bar).isVisible(),true);
  await page.click(button('hide'));await page.waitForSelector(root,{state:'hidden'});
});
