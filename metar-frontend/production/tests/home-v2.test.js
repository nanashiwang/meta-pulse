'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const {mount,preferredMode,saveMode} = require('../src/home-v2');

test('compact mobile and rich desktop defaults yield to explicit, validated choices', () => {
  const store = new Map();
  const host = {localStorage:{getItem:k=>store.get(k),setItem:(k,v)=>store.set(k,v)}};
  assert.equal(preferredMode(host,true),'compact');
  assert.equal(preferredMode(host,false),'rich');
  saveMode(host,'rich'); saveMode(host,'invalid');
  assert.equal(preferredMode(host,true),'rich');
  assert.deepEqual([...store.values()],['rich']);
  const blocked = {get localStorage(){throw Error('disabled')}};
  saveMode(blocked,'compact');
  assert.equal(preferredMode(blocked,false),'compact');
  assert.doesNotThrow(mount(null));
  assert.doesNotThrow(mount({querySelector:()=>null}));
});

// Optional renderer checks use the local browser installation only. CI's Node-only
// unit suite has no production dependency on a browser or third-party DOM package.
const modulePath = process.env.METAR_PLAYWRIGHT;
const chromiumTest = (name, run) => test(name,{skip:!modulePath && 'Set METAR_PLAYWRIGHT to an installed Playwright module'},async()=>{
  const {chromium} = require(modulePath);
  const {fixture} = require('./home-v2.browser.js');
  const browser = await chromium.launch({args:['--disable-background-networking']});
  try {
    await run(async (options,check) => {
      const {page,errors} = await fixture(browser,options);
      try { await check(page); assert.deepEqual(errors,[]); }
      finally { await page.close(); }
    });
  } finally { await browser.close(); }
});

chromiumTest('real templates: handset first paint, desktop rail, theme, bottom bar, no overflow',async check=>{
  for (const [width,height,english,dark,guest] of [
    [320,568,true,true,false], [360,667,true,false,false], [375,667,false,false,false], [375,667,true,true,false],
    [390,844,false,true,false], [390,844,true,false,true], [580,720,false,false,true],
    [768,950,true,false,false], [901,768,true,true,false], [1280,800,false,false,false], [1440,900,true,false,false],
  ]) await check({width,height,english,dark,guest},async page=>{
    const stats = await page.evaluate(()=>{
      const rect = sel=>document.querySelector(sel)?.getBoundingClientRect();
      const bottom = rect('.mobile-bottom').top || innerHeight;
      const rows = [...document.querySelectorAll('.discussion-row')];
      return {
        width:document.documentElement.scrollWidth,
        total:rows.filter(row=>row.getBoundingClientRect().bottom<=bottom).length,
        bar:rect('.mobile-bottom').height,barItems:document.querySelectorAll('.mobile-bottom a').length,
        lineCount:new Set([...document.querySelectorAll('.tag-shortcuts-track a')].map(el=>el.offsetTop)).size,
        ask:rect('.discussion-toolbar>.btn').height,
        header:rect('.header-actions').right,
        desktopRail:rect('[data-lobby]').left > rect('.community-feed').right,
        visibleSearch:rect('.searchbox input').width > 0,
        share:rect('[data-lobby-share]').height,
        shortcuts:rect('.home-benefits').height,
        reads:window.reads,
      };
    });
    assert.equal(stats.width,width); assert.ok(stats.header<=width);
    assert.equal(stats.lineCount,1); assert.ok(stats.visibleSearch);
    assert.equal(stats.desktopRail,width>900);
    assert.equal(stats.shortcuts>0,width<=900);
    if (width<=900) assert.equal(stats.reads,0);
    if (guest) assert.equal(stats.share,0);
    if (width<=580) {
      assert.equal(stats.barItems,5); assert.ok(stats.bar>=55); assert.equal(stats.ask,0);
      assert.ok(stats.total >= (height>=844 ? 4 : height>=667 ? 2 : 1), `${width}x${height}: ${stats.total} complete posts`);
    } else assert.ok(stats.ask>0);
  });
});

chromiumTest('app download is public, the APK is explicit and iOS stays disabled across themes', async check=>{
  for (const [width,guest,english,dark] of [[320,false,true,true],[375,true,false,false],[390,false,false,false],[581,true,true,false],[768,false,true,true],[821,false,true,false],[901,true,true,false],[1025,false,true,false],[1201,true,true,false],[1280,false,true,false],[1440,true,true,false],[1440,false,false,false]]) {
    await check({width,height:width<400?750:920,fullShell:true,guest,english,dark,activities:true},async page=>{
      // Reproduce a wider Linux system font without depending on the host's fallback.
      if (width === 320) await page.addStyleTag({content:'.topbar > .page-back{font-family:monospace;letter-spacing:1px}'});
      const label = english?'Get the app':'客户端下载';
      const checkLogo = async selector => {
        const path = await page.locator(selector).evaluate(async img => {
          await img.decode();
          return new URL(img.currentSrc).pathname;
        });
        assert.equal(path,'/metar-assets/brand-logo.jpg');
      };
      await checkLogo('.topbar .brand-logo');
      const button = page.locator('.client-entry');
      assert.equal(await button.getAttribute('aria-label'),label);
      const clear = () => page.evaluate(()=>{
        const actions = document.querySelector('.header-actions');
        const shortcuts = [...document.querySelectorAll('.newyear-shortcuts > a:not([hidden])')];
        if (shortcuts.length!==2 || shortcuts[0].getBoundingClientRect().right > shortcuts[1].getBoundingClientRect().left) return false;
        const targets = [...shortcuts,actions.querySelector('.client-entry'),actions.querySelector('.header-more summary'),actions.querySelector('.account-avatar,.btn')];
        return document.documentElement.scrollWidth===innerWidth && actions.scrollWidth<=actions.clientWidth+1 && targets.every(el=>{
          const r=el.getBoundingClientRect();
          return r.width>0 && r.height>0 && r.left>=0 && r.right<=innerWidth && el.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2));
        });
      });
      assert.ok(await clear(),`header on home at ${width}px`);
      await button.click();
      const screen=page.locator('.client-page');
      await screen.waitFor();
      await checkLogo('.client-label .brand-logo');
      assert.ok(await clear(),`header on download at ${width}px`);
      assert.ok(await page.getByRole('button',{name:english?'Back to home':'返回主界面'}).isVisible());
      assert.equal(new URL(page.url()).pathname,'/download');
      assert.equal(await button.getAttribute('aria-current'),'page');
      assert.match(await screen.locator('.client-version').innerText(), /v1\.1\.1 .*Build 8 · Android 8\+ · ARM64 · 20\.2 MiB/);
      const android=screen.locator('a.client-android');
      assert.equal(await android.getAttribute('href'),'https://github.com/nanashiwang/meta-pulse/releases/download/android-1.1.1-beta.8/METAR-Community-1.1.1-build8-arm64.apk');
      assert.equal(await android.getAttribute('referrerpolicy'),'no-referrer');
      assert.ok(await screen.getByRole('button',{name:english?'iOS In development':'iOS 待开发中'}).isDisabled());
      assert.equal(await screen.locator('a[href^="https:"]').count(),1);
      assert.equal(await screen.locator('.client-qr').isVisible(),width>720);
      await screen.locator('summary').click();
      assert.equal(await screen.locator('code').textContent(),'3e6a8c47244e348acd9547b10cff30be3f5e9fdad34a8c4a743af56eff4ac933');
      assert.ok(await clear());
      await page.goBack();await page.locator('.home-lobby-row').waitFor();
      await page.locator('details.header-more summary').click();
      await page.locator('.header-more').getByRole('link',{name:label}).click();
      await screen.waitFor();
      await screen.locator('.client-web').click();
      await page.locator('.home-lobby-row').waitFor();
      assert.equal(await page.evaluate(()=>window.writes),0);
    });
  }
});

chromiumTest('mobile shortcuts open check-in and Pulse without submitting or bypassing sign-in',async check=>{
  for (const width of [320,360,375,390]) for (const guest of [false,true]) {
    const english = width<=360, bound = !guest && !english;
    await check({width,height:width===320?568:667,english,dark:width===320||width===375,guest,bound,fullShell:true},async page=>{
      const nav = page.locator('.home-benefits');
      const checkin = nav.getByRole('link',{name:english?'Check-in':'签到',exact:true});
      const pulse = nav.getByRole('link',{name:'Pulse',exact:true});
      for (const link of [checkin,pulse]) {
        assert.ok(await link.evaluate(a=>{
          const r=a.getBoundingClientRect();
          return r.width>=44 && r.height>=36 && r.left>=0 && r.right<=innerWidth && r.bottom<document.querySelector('.mobile-bottom').getBoundingClientRect().top &&
            a.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2));
        }));
      }
      const chat = page.locator(guest?'.lobby-gate a':'[data-lobby-action=fold]');
      const chatBox = await chat.boundingBox();
      assert.ok(chatBox.x+chatBox.width <= (await nav.boundingBox()).x);
      await page.evaluate(()=>scrollTo(0,40));
      const direct = width===360 || width===390;
      await (direct ? pulse : checkin).click();
      assert.equal(new URL(page.url()).pathname,direct?'/pulse':'/me');
      if (guest) {
        await page.locator('.prod-login-card a.primary').waitFor();
        assert.equal(await page.locator('[data-profile-checkin],[data-community-tasks]').count(),0);
      } else {
        if (!direct) {
          const actions = page.locator('[data-profile-checkin]');
          await actions.locator('button:enabled').waitFor();
          assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
          const shortcut = actions.getByRole('link',{name:'Pulse'});
          assert.ok((await shortcut.boundingBox()).y < 400);
          await shortcut.click();
          assert.equal(new URL(page.url()).pathname,'/pulse');
        }
        const core = page.locator('[data-pulse-core]');
        await core.waitFor();
        assert.ok((await core.boundingBox()).y < 200);
        if (bound) {
          assert.ok(await core.locator('.pc-primary').first().isEnabled());
          await page.locator('[data-task-checkin]:enabled').waitFor({state:'attached'});
        } else {
          assert.ok(await core.locator('.pc-primary').first().isDisabled());
          await page.locator('[data-pulse-bind]').first().waitFor({state:'attached'});
        }
        if (!direct) {
          await page.goBack();
          await page.locator('.profile-pulse').waitFor();
        }
      }
      await page.goBack();
      await nav.waitFor();
      assert.equal(await page.evaluate(()=>scrollY),40);
      assert.equal(await page.evaluate(()=>window.writes),0);
    });
  }
});

chromiumTest('all 13 menu entries are reachable above the bottom bar, including after opening chat',async check=>{
  for (const width of [320,375,390]) await check({width,height:width===320?568:667,english:width===320},async page=>{
    const menu = page.locator('.discussion-more:not(.home-following)');
    for (const expanded of [false,true]) {
      if (expanded) {
        await page.click('[data-lobby-action=fold]');
        const lobby = await page.locator('[data-lobby]').boundingBox();
        const nav = await page.locator('.home-benefits').boundingBox();
        assert.ok(lobby.y+lobby.height <= nav.y && lobby.width === nav.width);
      }
      await menu.locator('summary').click();
      await page.waitForFunction(()=>document.querySelector('.discussion-more[open]')?.style.getPropertyValue('--menu-room'));
      assert.equal(await menu.locator('a').count(),13);
      for (const link of ['/topics','/pulse','/search']) assert.ok(await menu.locator(`a[href="${link}"]`).isVisible());
      const last = menu.locator('a').last();
      for (let i=0;i<13;i++) await page.keyboard.press('Tab');
      assert.equal(await last.evaluate(el=>document.activeElement===el),true);
      const [bounds,item] = await last.evaluate(async el=>{
        await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
        return [el.parentElement,el].map(n=>n.getBoundingClientRect().toJSON());
      });
      assert.ok(bounds.x>=0 && bounds.x+bounds.width<=width);
      assert.ok(bounds.y>=52 && bounds.y+bounds.height<=(await page.locator('.mobile-bottom').boundingBox()).y);
      assert.ok(item.y>=bounds.y && item.y+item.height<=bounds.y+bounds.height);
      await last.press('Escape');
      assert.equal(await menu.evaluate(el=>el.open),false);
      assert.equal(await menu.locator('summary').evaluate(el=>document.activeElement===el),true);
    }
  });
});

chromiumTest('long titles and counters do not cover sharing or escape the phone screen',async check=>{
  await check({width:375,height:667,english:true,dark:true},async page=>{
    await page.evaluate(()=>{
      const post={...questions[2],title:'Hello '+'long'.repeat(90),tags:[{display_name:'directory'.repeat(10),slug_name:'wiki'}],
        metar_thumbnail:'/uploads/post/example.png',view_count:9999999,answer_count:9999,accepted_answer_id:'892102'};
      document.querySelector('.discussion-list').innerHTML=questionRow(post,true).repeat(4);
    });
    for (const mode of ['compact','rich']) {
      if (mode==='rich') {
        await page.click('.home-density-toggle');
        // A wide cover makes this card taller than the first screen. The
        // interaction row must still be reachable above the fixed bottom bar.
        await page.locator('.lobby-share').first().evaluate(el=>el.scrollIntoView({block:'center'}));
      }
      const stats=await page.evaluate(()=>{
        const rect=s=>document.querySelector(s).getBoundingClientRect();
        return {overflow:document.documentElement.scrollWidth>innerWidth,share:rect('.lobby-share').height,
          overlap:rect('.lobby-share').right>rect('.discussion-view-count').left,
          bottom:rect('.discussion-row').bottom,bar:rect('.mobile-bottom').top};
      });
      assert.equal(stats.overflow,false); assert.equal(stats.overlap,false); assert.ok(stats.share>0); assert.ok(stats.bottom<stats.bar);
    }
    await page.getByRole('searchbox').click();
    await page.keyboard.type('note');
    assert.equal(await page.getByRole('searchbox').inputValue(),'note');
  });
});

chromiumTest('rich timeline uses native author, post and comment links and keeps the strip stable on append',async check=>{
  for (const width of [320,390,1280]) await check({width,height:844,dark:width===320},async page=>{
    await page.evaluate(()=>{
      const author={username:'amy',display_name:'阿米 <A>'};
      const now=Math.floor(Date.now()/1000);
      const post={...questions[1],user_info:author,created_at:now-600,description:'前'.repeat(28)+'读到这里 <b>文本</b>',
        comments:{count:5,name:'小禾',text:'很有意思',answer_id:'A2',comment_id:'C1',at:now-30}};
      const list=document.querySelector('.discussion-list');
      list.innerHTML=[post,{...post,id:'3'},
        {id:'4',title:'旧帖',operation_type:'answered',operator:{username:'editor'},participants:[{username:'other'}]},
        {id:'5',title:'旧帖',operation_type:'asked',operator:{username:'lee',display_name:'阿米 <A>'}},
        ...questions.map((q,i)=>({...q,id:String(10+i),user_info:author}))].map(q=>questionRow(q,true)).join('');
    });
    const strip=page.locator('.home-creators');
    const links=()=>strip.locator('a').evaluateAll(nodes=>nodes.map(a=>a.getAttribute('href')));
    const row=page.locator('[data-question-id="2"]');
    if (width<=900) {
      assert.equal(await strip.isVisible(),false);
      assert.equal(await row.locator('.home-byline').isVisible(),false);
      assert.equal(await row.locator('.discussion-excerpt').innerText(),'前'.repeat(28)+'…');
      await page.locator('.home-density-toggle').filter({hasText:'丰富'}).click();
    }
    assert.deepEqual(await links(),['/users/amy','/users/lee']);
    assert.ok(await strip.isVisible());
    assert.equal(await strip.locator('a').first().getAttribute('data-router'),null);
    assert.equal(await strip.locator('b').first().innerText(),'阿米 <A>');
    assert.equal(await row.locator('.home-author').getAttribute('href'),'/users/amy');
    assert.equal(await row.locator('.discussion-title').getAttribute('href'),'/questions/2');
    assert.equal(await row.locator('.discussion-comment-preview').getAttribute('href'),'/questions/2/A2?commentId=C1');
    assert.match(await row.locator('.home-summary').innerText(),/读到这里 <b>文本<\/b>/);
    assert.equal(await page.locator('[data-question-id="4"] .home-author').count(),0);
    const bounds=await row.evaluate(post=>{
      const rect=s=>post.querySelector(s).getBoundingClientRect();
      const boxes=['.home-author .avatar','.home-byline time','h3','.home-summary','.home-cover',
        '.discussion-comment-preview','[data-lobby-share]','.discussion-reply-count','.discussion-comment-count','.discussion-view-count'].map(rect);
      return {visible:boxes.every(b=>b.height>0 && b.left>=0 && b.right<=innerWidth),
        ordered:boxes.slice(2,7).every((b,i)=>b.top>=boxes[i+1].bottom-1),
        wide:boxes[4].width>=.8*post.clientWidth && boxes[4].width>1.9*boxes[4].height};
    });
    assert.deepEqual(bounds,{visible:true,ordered:true,wide:true});
    const stable=await page.evaluate(async()=>{
      const strip=document.querySelector('.home-creators'), first=strip.firstChild;
      const list=document.querySelector('.discussion-list');
      scrollTo(0,600);
      const top=list.getBoundingClientRect().top;
      list.insertAdjacentHTML('beforeend',questionRow({...questions[2],id:'51',user_info:{username:'zoe'}},true));
      await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      return first===strip.firstChild && list.getBoundingClientRect().top===top;
    });
    assert.ok(stable);
    assert.deepEqual(await links(),['/users/amy','/users/lee','/users/zoe']);
    await page.evaluate(()=>document.querySelector('.discussion-list').replaceChildren());
    assert.deepEqual(await links(),[]); assert.equal(await strip.isVisible(),false);
  });
});

chromiumTest('chat shares, draft, keyboard dismissal, account preferences and breakpoint changes',async check=>{
  await check({},async page=>{
    const fold=page.locator('[data-lobby-action=fold]');
    assert.equal(await fold.getAttribute('aria-expanded'),'false');
    await page.locator('[data-lobby-share]').nth(1).click();
    await page.waitForSelector('.lobby-dialog[open] .lobby-attachment');
    await page.fill('.lobby-compose input','not sent');
    await page.keyboard.press('Escape');
    await page.waitForSelector('.lobby-folded');
    assert.equal(await page.evaluate(()=>Object.values(localStorage).join().includes('not sent')),false);
    await fold.click(); await page.waitForSelector('.lobby-message');
    assert.equal(await page.inputValue('.lobby-compose input'),'not sent');
    await page.evaluate(()=>{room.dispose(); window.room=mountRoom()});
    assert.equal(await fold.getAttribute('aria-expanded'),'true');
    assert.equal(await page.inputValue('.lobby-compose input'),'not sent');
    await fold.click();
    await page.setViewportSize({width:1150,height:800}); await page.waitForSelector('[data-lobby-action=fold][aria-expanded=true]');
    await page.setViewportSize({width:375,height:667}); await page.waitForSelector('.lobby-folded');
    await page.evaluate(()=>room.dispose());
    assert.equal(await page.locator('.lobby-panel').count(),0);
  });
});

chromiumTest('rich covers for initial and appended posts, validation failures, cleanup and remount',async check=>{
  await check({width:390,height:844,english:true},async page=>{
    const toggle = page.locator('.home-density-toggle');
    assert.equal(await toggle.getAttribute('aria-pressed'),'false');
    assert.equal(await page.locator('.home-cover').isVisible(),false);
    await toggle.click(); await page.waitForSelector('.home-cover');
    const kinds = await page.locator('.discussion-row').evaluateAll(rows=>rows.map(r=>r.dataset.kind));
    assert.deepEqual(kinds,['announcement','project','tutorial','help','resource','poll','discussion']);
    assert.equal(await page.locator('.discussion-kind').count(),6);
    await page.evaluate(async()=>{
      const node = document.querySelector('[data-discussion-stream]');
      node.dataset.done='false';
      const stream = MetarDiscussionStream.mount(node,{request:async()=>({list:[{...questions[1],id:'51'}],count:51}),
        row:item=>questionRow(item,true), t,current:()=>true});
      await stream.load(); stream.dispose();
      const fake = document.querySelector('[data-question-id="51"]').cloneNode(true);
      fake.querySelector('img').remove(); fake.dataset.questionId='52';fake.dataset.cover='https://example.invalid/untrusted.svg';
      document.querySelector('.discussion-list').append(fake);
    });
    assert.equal(await page.locator('[data-question-id="51"] .home-cover').count(),1);
    assert.equal(await page.locator('[data-question-id="52"][data-cover]').count(),0);
    await page.locator('[data-question-id="51"] .home-cover').dispatchEvent('error');
    assert.equal(await page.locator('[data-question-id="51"] .home-cover').count(),0);
    await page.evaluate(()=>{const prev=unmount;window.unmount=MetarHomeV2.mount(document.getElementById('view'),{english:true});prev()});
    assert.equal(await page.locator('.home-density').count(),1);
    assert.equal(await page.locator('.home-creators .home-creator').count(),1);
    assert.equal(await toggle.getAttribute('aria-pressed'),'true');
    await page.evaluate(()=>{unmount();unmount()});
    assert.equal(await page.locator('.home-density,.home-cover,.home-orders,.home-mobile-route,.home-creators,.home-glyph').count(),0);
    assert.deepEqual(await page.locator('.discussion-tabs > a').evaluateAll(links=>links.map(a=>new URL(a.href).searchParams.get('order'))),['active','newest','recent','help','featured']);
  });
});

chromiumTest('tag browsing, search, customization, and native post context on filtered views',async check=>{
  await check({tag:'wiki'},async page=>{
    assert.equal(await page.locator('.mobile-compose').getAttribute('href'),'/questions/ask?tags=wiki');
    assert.equal(await page.locator('.mobile-compose').getAttribute('data-router'),null);
    await page.click('.tag-shortcuts-all');
    await page.fill('.tag-shortcuts-more input','qa');
    assert.equal(await page.locator('.tag-shortcuts-more .tag-shortcut').count(),1);
    await page.keyboard.press('Escape');
    assert.equal(await page.locator('.tag-shortcuts-all').getAttribute('aria-expanded'),'false');
    await page.click('.tag-shortcuts-edit');
    await page.locator('.tag-shortcuts-chip').first().locator('button').nth(1).click();
    await page.locator('.tag-shortcuts-chip').last().locator('button').last().click();
    await page.fill('.tag-shortcuts-editor input','qa');
    await page.click('.tag-shortcuts-available-tags button');
    await page.click('.tag-shortcuts-actions .primary');
    const links=await page.locator('.tag-shortcuts-track a').evaluateAll(a=>a.map(n=>n.getAttribute('href')));
    assert.equal(links[1],'/topic/wiki?order=active');
    assert.equal(links.at(-1),'/topic/qa?order=active');
    await page.evaluate(()=>unmount());
    assert.equal(await page.locator('.mobile-compose').getAttribute('href'),'/questions/ask');
  });
});
