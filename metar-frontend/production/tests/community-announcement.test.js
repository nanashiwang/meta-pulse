const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const source = fs.readFileSync(require.resolve('../src/app.js'), 'utf8');

function load(name, context) {
  const start = source.indexOf('  ' + (name === 'announcementLink' ? '' : 'async ') + 'function ' + name + '(');
  const end = source.indexOf('\n  }', start) + 4;
  assert.ok(start >= 0);
  return vm.runInNewContext('(' + source.slice(start, end) + ')', context);
}

const pinned = {id:'9', pin:2, title:'<b>维护通知</b>'};
test('home waits for the active identity and leaves guests and stale views out of the room',async()=>{
  for (const mode of ['guest','unactivated','changed','detached','active']) {
    const node={isConnected:true,innerHTML:''};
    let resolve, loads=0, mounted=0, recommendations=0;
    const ctx={document:{querySelector:()=>node},disposeLobby(){},railMediaCleanup:null,
      mountDiscussionRail(){recommendations++;},navigationSequence:1,identitySequence:1,
      answer:{token:()=>mode},identityReady:new Promise(done=>{resolve=done;}),
      refreshTagPanel(){},currentUserState:'ready',currentUser:mode==='guest'?null:{id:'2'},
      isActiveUser:()=>mode!=='unactivated', getLanguage:()=> 'zh_CN', I:()=>'',esc:x=>x,t:x=>x,
      config:{answerLoginPath:'/login'},external:x=>x, avatar(){},profileHref(){},questionHref(){},
      lobbyDraft:{},loadFeatureScript:async()=>{loads++;}, window:{MetarLobby:{mount(){mounted++;}}}};
    const job=load('mountLobby',ctx)();
    if(mode==='changed')ctx.identitySequence++;
    if(mode==='detached')node.isConnected=false;
    resolve(); await job;
    assert.equal(mounted,mode==='active'?1:0);
    assert.equal(loads,mode==='active'?2:0);
    assert.equal(recommendations,['guest','unactivated'].includes(mode)?1:0);
    if (mode==='guest')assert.match(node.innerHTML,/login/);
    if (mode==='unactivated')assert.match(node.innerHTML,/inactive/);
  }
});
function setup(request, node = {hidden:true, isConnected:true, innerHTML:''}) {
  node.hasAttribute ||= () => false;
  const context = {
    navigationSequence:1, session:'guest', document:{querySelector:() => node},
    answer:{listQuestions:request}, taxonomy:{scope:() => context.session},
    questionHref:id => '/questions/' + encodeURIComponent(id), I:() => '', t:x => x,
    esc:x => String(x).replaceAll('<','&lt;').replaceAll('>','&gt;'),
    external:(url, text, cls) => '<a href="' + url + '" class="' + cls + '">' + text + '</a>'
  };
  context.announcementLink = load('announcementLink', context);
  return {node, context, mount:load('mountCommunityAnnouncement', context)};
}

test('the banner on unfiltered tabs never replaces the list snapshot with a cached older pin', async () => {
  let calls = 0;
  const node = {innerHTML:'new',hidden:false,isConnected:true,hasAttribute:name=>name==='data-announcement-from-feed'};
  const {mount} = setup(async () => { calls++; return {list:[pinned]}; }, node);
  await mount();
  assert.equal(calls,0);
  assert.equal(node.innerHTML,'new');
});

test('requests only the first public announcement and links a pinned result to its native post', async () => {
  const calls = [];
  const {node, mount} = setup(async q => { calls.push({...q}); return {list:[pinned]}; });
  await mount();
  assert.deepEqual(calls, [{page:1, pageSize:1, order:'newest', tag:'announcement'}]);
  assert.equal(node.hidden, false);
  assert.match(node.innerHTML, /href="\/questions\/9"/);
  assert.match(node.innerHTML, /&lt;b&gt;维护通知&lt;\/b&gt;/);
  assert.doesNotMatch(node.innerHTML, /<b>/);
});

test('empty, unpinned, malformed and unavailable announcements leave no visible bar', async () => {
  for (const list of [[], [{...pinned,pin:1}], [{...pinned,title:' '}], [{pin:2,title:'no post'}]]) {
    const {node, mount} = setup(async () => ({list}));
    await mount();
    assert.equal(node.hidden, true);
    assert.equal(node.innerHTML, '');
  }
  const {node, mount} = setup(async () => { throw Error('offline'); });
  await mount();
  assert.equal(node.hidden, true);
});

test('late notices cannot update a detached view or a later route or session', async () => {
  for (const invalidate of [h => h.node.isConnected = false, h => h.context.navigationSequence++, h => h.context.session = 'member']) {
    let resolve;
    const h = setup(() => new Promise(done => { resolve = done; }));
    const job = h.mount();
    invalidate(h);
    resolve({list:[pinned]});
    await job;
    assert.equal(h.node.hidden, true);
    assert.equal(h.node.innerHTML, '');
  }
});

test('renders one awards link before the feed and mounts notices on the unfiltered stream including legacy page links', async () => {
  let query = new URLSearchParams();
  const requests = [];
  const items = [];
  const questionsPage = load('questionsPage', {
    announcementLink:setup().context.announcementLink,
    window:{MetarDiscussionStream:require('../src/discussion-stream.js')}, discussionList:()=>'<div class="discussion-list"></div>',
    navigationSequence:1, refreshTagPanel:()=>{}, loadTagDirectory:async () => {}, route:() => ({query}), questionOrders:() => ({active:'active',newest:'newest',unanswered:'unanswered'}),
    answer:{listQuestions:async args => {requests.push(args);return {list:items,count:items.length};}}, taxonomy:{scope:() => 'guest',askURL:() => '/questions/ask'},
    navigationCatalogScope:'', config:{answerAskPath:'/questions/ask'}, t:x => x, esc:x => x, I:() => '',
    pageTitle:() => '', footer:() => '', external:() => '', empty:() => '', currentUser:null, tagPanelOpen:false,
    followedRailMarkup:() => '', tagPanelMarkup:() => '',
    link:(url,text,cls) => '<a href="' + url + '" class="' + (cls || '') + '">' + text + '</a>'
  });
  const home = await questionsPage();
  const filtered = await questionsPage('develop');
  query = new URLSearchParams('page=2');
  const paginated = await questionsPage();
  assert.ok(home.indexOf('data-tag-shortcuts') < home.indexOf('data-community-announcement'));
  assert.ok(home.indexOf('data-community-announcement hidden') < home.indexOf('class="community-layout"'));
  for (const page of [home,filtered,paginated]) {
    assert.equal((page.match(/href="\/awards"/g) || []).length, 1);
    assert.ok(page.indexOf('class="community-award"') < page.indexOf('class="community-feed"'));
    assert.ok(page.indexOf('class="community-award"') < page.indexOf('data-rail-disclosure'));
  }
  assert.doesNotMatch(filtered, /data-community-announcement/);
  assert.doesNotMatch(filtered, /data-lobby|data-home-ad|order=featured/);
  assert.match(home, /data-home-ad="side"[\s\S]*?<section data-lobby/);
  assert.match(home, /\/latest\?order=featured/);
  query = new URLSearchParams('order=featured');
  const featured = await questionsPage();
  assert.match(featured, /data-order="score" data-tag="feeds"/);
  assert.match(featured, /data-lobby-home/);
  await questionsPage('develop');
  assert.deepEqual(requests.slice(-2).map(o=>[o.order,o.tag,o.pageSize]),[['score','feeds',50],['active','develop',50]]);
  assert.doesNotMatch(featured, /data-announcement-from-feed/);
  items.push({...pinned,tags:[{slug_name:'feedback'},{slug_name:'announcement'}]},
    {id:'8',pin:1,title:'Previous notice',tags:[{slug_name:'announcement'}]},
    {id:'7',pin:2,title:'Other pinned topic',tags:[{slug_name:'feedback'}]});
  for (const order of ['active','newest']) {
    query = new URLSearchParams({order});
    const page = await questionsPage();
    assert.match(page,/data-announcement-from-feed><a href="\/questions\/9"/);
    assert.match(page,/&lt;b&gt;维护通知&lt;\/b&gt;/);
  }
  items[0].pin=1;
  assert.match(await questionsPage(), /data-community-announcement hidden data-announcement-from-feed/);
  assert.match(paginated, /data-community-announcement/);
  for (const html of [home,filtered,paginated]) assert.doesNotMatch(html, /prod-pager/);
});
