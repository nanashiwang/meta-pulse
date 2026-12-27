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
    [320,568,true,true,false], [375,667,false,false,false], [375,667,true,true,false],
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
        reads:window.reads,
      };
    });
    assert.equal(stats.width,width); assert.ok(stats.header<=width);
    assert.equal(stats.lineCount,1); assert.ok(stats.visibleSearch);
    assert.equal(stats.desktopRail,width>900);
    if (width<=900) assert.equal(stats.reads,0);
    if (guest) assert.equal(stats.share,0);
    if (width<=580) {
      assert.equal(stats.barItems,5); assert.ok(stats.bar>=55); assert.equal(stats.ask,0);
      assert.ok(stats.total >= (height>=844 ? 2 : 1), `${width}x${height}: ${stats.total} complete posts`);
    } else assert.ok(stats.ask>0);
  });
});

chromiumTest('all 13 menu entries are reachable above the bottom bar, including after opening chat',async check=>{
  for (const width of [320,375,390]) await check({width,height:width===320?568:667,english:width===320},async page=>{
    const menu = page.locator('.discussion-more:not(.home-following)');
    for (const expanded of [false,true]) {
      if (expanded) await page.click('[data-lobby-action=fold]');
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
      if (mode==='rich') await page.click('.home-density-toggle');
      const stats=await page.evaluate(()=>{
        const rect=s=>document.querySelector(s).getBoundingClientRect();
        return {overflow:document.documentElement.scrollWidth>innerWidth,
          overlap:rect('.lobby-share').right>rect('.discussion-view-count').left,
          bottom:rect('.discussion-row').bottom,bar:rect('.mobile-bottom').top};
      });
      assert.equal(stats.overflow,false); assert.equal(stats.overlap,false); assert.ok(stats.bottom<stats.bar);
    }
    await page.getByRole('searchbox').click();
    await page.keyboard.type('note');
    assert.equal(await page.getByRole('searchbox').inputValue(),'note');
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
    assert.equal(await toggle.getAttribute('aria-pressed'),'true');
    await page.evaluate(()=>{unmount();unmount()});
    assert.equal(await page.locator('.home-density,.home-cover,.home-orders,.home-mobile-route').count(),0);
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
