// Optional offline browser check: bundle the patched Ask & Detail components and
// the native CodeMirror binding and poll composer. Stub routing, toolbars, preview and I/O.
// Run with METAR_INTENTS_BROWSER=1, a local Chromium and the tooling on NODE_PATH.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const esbuild = require('esbuild');
const { chromium } = require('playwright');
const src = path.resolve(process.argv[2], 'ui/src');
const plugin = path.resolve(__dirname, '../forum-plugin/user-center-pulse');
const inline = (file) => JSON.stringify(file.replace(/\\/g, '/'));
const entry = `
  import { createRoot } from 'react-dom/client';
  import Ask from './pages/Questions/Ask';
  import { storageExpires } from '@fixture';
  import Detail from './pages/Questions/Detail';
  import ${inline(path.join(plugin, 'intent-native.js'))};
  import { installTopicPolls } from ${inline(path.join(plugin, 'topic-polls.js'))};
  import { mountComposerLayout } from ${inline(path.join(plugin, 'composer-layout.js'))};
  const params = new URLSearchParams(location.search);
  window.lang = params.get('lang') || 'zh_CN';
  window.writes = [];
  window.fail = false;
  window.accepted = '0';
  window.actor = params.has('guest') ? {} : { id: '21', username: 'writer', access_token: true, mail_status: 1, status: 'normal' };
  window.kind = params.get('kind') || '';
  window.library = window.MetarDrafts.create(localStorage,'21');
  if(params.has('draft')) window.library.save('question',{title:'Saved draft',content:'my notes',tags:[],answer_content:'',metar_kind:'resource'});
  window.MetarDrafts.install(storageExpires,{storage:localStorage,getUser:()=>window.actor,url:()=>location.href,error:e=>{throw e}});
  window.mode = location.pathname.startsWith('/posts/') ? 'edit' : location.pathname.endsWith('add') ? 'add' : 'detail';
  if (window.mode === 'add' && !params.has('missing')) {
    installTopicPolls({ getUser: () => window.actor, getLanguage: () => window.lang,
      onLanguageChanged: (refresh) => {window.remountPoll = refresh;} });
    // Exercise the real prepare/attach/cleanup flow; only intercept its transport.
    window.fetch = async (_, options) => {
      const {op, question_id, config}=JSON.parse(options.body);
      if (op !== 'create') throw Error('Unexpected poll operation');
      window.attached = {id:question_id,config};
      return {ok:true,json:async()=>({data:{ok:true}})};
    };
  }
  createRoot(document.getElementById('root')).render(window.mode === 'detail' ? <Detail/> : <Ask/>);
  new MutationObserver(()=>mountComposerLayout(document)).observe(document.body,{childList:true,subtree:true});
`;
const fixture = `
  export {default as Editor} from './components/Editor';
  const none=()=>null;
  const empty=()=>({});
  const wrap=({children})=><>{children}</>;
  export const Link=wrap, ImgViewer=wrap, Comment=wrap, CustomSidebar=none, Pagination=none,
    AnswerHead=none, Alert=none, ContentLoader=none, RelatedQuestions=none, InviteToAnswer=none,
    Trans=none, TextArea=none, Modal=none, DRAFT_ANSWER_STORAGE_KEY="_a_da_", LinkedQuestions=none, BaseUserCard=none, UserCard=none, FormatTime=none,
    Actions=none, Tag=none, Icon=none, Operate=none, htmlRender=none, following=none, guard={tryNormalLogged:()=>!!window.actor.id},
    formatCount=String, bgFadeOut=none, usePageTags=none, useRenderHtmlPlugin=none,
    usePromptWithUnload=none, useSkeletonControl=empty, useLocation=empty, useQueryRevisions=empty,
    usePageUsers=()=>({setUsers:none}), useCaptchaPlugin=none, handleFormError=none,
    useSearchParams=()=>[new URLSearchParams(location.search)], useNavigate=()=>none,
    useParams=()=>window.mode==='add'?{}:{qid:'10010000000000001'},
    loggedUserInfoStore=fn=>fn({user:window.actor}), writeSettingStore=fn=>fn({write:{}}),
    toastStore={}, DRAFT_QUESTION_STORAGE_KEY='_a_dq_', storageExpires={get(){},set(){},remove(){}},
    scrollToElementTop=none,scrollToDocTop=none, getTagsBySlugName=async()=>[],queryQuestionByTitle=async()=>[],
    useTranslation=()=>({t:key=>key,i18n:{language:window.lang}}),pathFactory={questionLanding:()=>'/question'},
    TagSelector=()=> <div><div className="tag-selector-wrap"/></div>,
    useRenderPlugin=none, PluginType={}, isDarkTheme=()=>false,
    BlockQuote=none,Bold=none,Code=none,Heading=none,Help=none,Hr=none,Image=none,Indent=none,Italice=none,
    OL=none,Outdent=none,Table=none,UL=none,File=none,minimalSetup=[],languages=[];
  export class SaveDraft {
    save=Object.assign((v)=>{if(v.questionId){window.savedAnswer=v;return;}const {params}=v;window.saved=params;storageExpires.set('_a_dq_',params)},{cancel:none});
    remove(){window.saved=null;storageExpires.remove('_a_dq_');}
  }
  export async function questionDetail(id){return {id,metar_kind:window.kind,accepted_answer_id:window.accepted,
    user_info:{username:'writer'},title:'Native post',content:'Original text',tags:location.search.includes('notice')?[{slug_name:'announcement'}]:[],html:'<p>Original text</p>',status:1};}
  export async function getAnswers({question_id}) {return {list:['10020000000000003','10020000000000004'].map(id=>({
    id,question_id,accepted:window.accepted===id?2:1,html:'<p>Reply</p>',status:1,user_info:{username:'reader'}
  }))};}
  export async function acceptanceAnswer({answer_id}){window.accepted=answer_id;}
  export async function saveQuestion(params){
    window.writes.push(params);
    if(window.fail) throw new Error('fixture rejection');
    return {id:'10010000000000001'};
  }
  export const modifyQuestion=saveQuestion;
  export const saveQuestionWithAnswer=async params=>({question:await saveQuestion(params)});
  export const postAnswer=async params=>{window.writes.push(params);return params};
  none.get=async path=>{
    if (!path.includes('question_id=10010000000000001')) throw Error('Unexpected topic');
    window.topicQueries=(window.topicQueries||0)+1;
    return {cursor:6,topic:{count:4,speakers:2,owner:true},has_more:false,
      messages:[1,2,3,4].map(seq=>({seq,body:'chat line '+seq,created_at:1710000000,sender:{username:seq===1?'writer':'member'}}))};
  };
  export default none;
`;
async function bundle() {
  const modules = (process.env.NODE_PATH || '').split(path.delimiter).filter(Boolean);
  const result = await esbuild.build({
    nodePaths: modules,
    bundle: true,
    write: false,
    jsx: 'automatic',
    stdin: { contents: entry, resolveDir: src, loader: 'tsx' },
    define: { 'process.env.NODE_ENV': '"production"' },
    plugins: [
      {
        name: 'offline-ports',
        setup(build) {
          build.onResolve(
            {
              filter:
                /^(?:codemirror|@codemirror\/language-data|copy-to-clipboard|bootstrap\/js\/dist\/tooltip|\.\.\/PluginRender|\.\/ToolBars|\.\/Viewer)$/,
            },
            (args) => {
              if (!args.importer.includes('node_modules'))
                return { path: 'fixture', namespace: 'offline' };
            },
          );
          build.onResolve({ filter: /^@\/components\/Metar/ }, ({ path: name }) => ({
            path: path.join(src, name.slice(2), 'index.tsx'),
          }));
          build.onResolve(
            {
              filter:
                /^(?:@\/|react-router-dom$|react-i18next$|dayjs$|front-matter$|\.\/components\/SearchQuestion$|\.\/index.scss$|\.\/components$)/,
            },
            (args) => {
              if (args.importer.includes('node_modules')) return;
              return { path: args.path === './components' ? 'detail' : 'fixture', namespace: 'offline' };
            },
          );
          build.onLoad({ filter: /.*/, namespace: 'offline' }, ({ path: name }) => ({
            contents:
              name === 'detail'
                ? `export * from '@fixture';
          export {default as WriteAnswer} from './pages/Questions/Detail/components/WriteAnswer';
          export {default as Answer} from './pages/Questions/Detail/components/Answer';
          export {default as Question} from './pages/Questions/Detail/components/Question';`
                : fixture,
            loader: 'tsx',
            resolveDir: src,
          }));
          build.onResolve({ filter: /^@fixture$/ }, () => ({ path: 'fixture', namespace: 'offline' }));
        },
      },
    ],
  });
  return result.outputFiles[0].text;
}
async function main() {
  const code = await bundle();
  const browser = await chromium.launch({
    headless: true,
    executablePath: process.env.CHROMIUM_PATH || undefined,
  });
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 760 } });
    const errors = [];
    page.on('pageerror', (error) => {
      errors.push(error.message);
      console.error(error.message);
    });
    page.setDefaultTimeout(4000);
    const style = ['topic-polls.css', 'intent-native.css']
      .map((name) => fs.readFileSync(path.join(plugin, name), 'utf8'))
      .join('\n');
    await page.route('**/*', (route) =>
      route.request().resourceType() === 'document'
        ? route.fulfill({
            contentType: 'text/html',
            body: `<!doctype html><style>*{box-sizing:border-box}body{font:16px sans-serif;margin:16px}button,input,textarea,select{max-width:100%}textarea{display:block;width:100%}.answer-item{min-height:400px}${style}</style><main id="root"></main>`,
          })
        : route.abort(),
    );
    const open = async (url) => {
      await page.goto('https://forum.test' + url);
      await page.addScriptTag({ path: path.join(plugin, 'drafts-store.js') });
      await page.addScriptTag({ content: code });
      await page.waitForSelector('form .cm-content,.questionDetailPage h1');
    };
    const selected = () => page.locator('[name=metar_kind]:checked').inputValue();
    const choose = (kind) => page.locator(`[name=metar_kind][value="${kind}"]`).check();
    const submit = () => page.locator('button[type=submit]').click();
    const noOverflow = async () =>
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
    await open('/questions/add?metar_kind=help');
    assert.equal(await selected(), 'help');
    assert.equal(await page.locator('[name=metar_kind]').count(), 6);
    const body = page.locator('.cm-content').first();
    const text = () =>
      body
        .locator('.cm-line')
        .allTextContents()
        .then((lines) => lines.join('\n'));
    await page.locator('#title').fill('Sample post');
    await body.click();
    await page.keyboard.insertText('已输入的内容');
    await page.getByText('追加模板').click();
    await body.getByText('## 我想实现什么').waitFor();
    const content = await text();
    assert.match(content, /^已输入的内容\n\n## /);
    assert.match(content, /复现步骤/);
    await choose('tutorial');
    assert.equal(await text(), content);
    await choose('help');
    await page.evaluate(() => {
      window.fail = true;
    });
    await submit();
    assert.equal(await page.evaluate(() => window.saved.metar_kind), 'help');
    await page.evaluate(() => {
      window.fail = false;
    });
    await page.locator('#radio-answer').check();
    await page.locator('.cm-content').last().click();
    await page.keyboard.insertText('My own answer');
    await submit();
    assert.deepEqual(
      await page.evaluate(() => window.writes.map((w) => [w.metar_kind, w.answer_content || ''])),
      [
        ['help', ''],
        ['help', 'My own answer'],
      ],
    );
    await open('/questions/add?metar_kind=project&lang=en_US');
    await page.setViewportSize({ width: 320, height: 740 });
    assert.equal(await selected(), 'project');
    await page.getByText('Insert template').click();
    await body.getByText('## Demo or repository').waitFor();
    assert.match(await text(), /## Demo or repository/);
    await noOverflow();
    await choose('poll');
    await page.waitForSelector('.metar-poll-composer[open] input[type=text]');
    await submit();
    assert.equal(await page.evaluate(() => window.writes.length), 0);
    const inputs = page.locator('.metar-poll-editor input[type=text]');
    for (const [i, text] of ['Choose one', 'One', 'Two'].entries()) await inputs.nth(i).fill(text);
    await noOverflow();
    await choose('discussion');
    assert.equal(await page.locator('.metar-poll-enable input').isChecked(), false);
    await choose('poll');
    await submit();
    assert.equal(await page.evaluate(() => window.writes[0].metar_kind), 'poll');
    assert.deepEqual(await page.evaluate(() => window.attached.config.options), ['One', 'Two']);
    // Same account, same tab: leave a valid poll unsubmitted, enter via the
    // actual Help link, then resume the original without a poll write or reset.
    await open('/questions/add?metar_kind=poll&metar_draft=new');
    await inputs.first().waitFor();
    await page.locator('#title').fill('Original question');
    await body.click();
    await page.keyboard.insertText('Original body');
    for (const [i, value] of ['Unsubmitted poll', 'One', 'Two'].entries())
      await inputs.nth(i).fill(value);
    const original = await page.evaluate(() => window.library.list()[0]);
    assert.equal(original.poll.enabled, true);
    assert.equal(original.data.content, 'Original body');
    const oldPoll = () => page.evaluate((id) => window.library.read(id), original.id);
    const toggle = page.locator('.metar-poll-enable input');
    const retranslate = async () => {
      await page.evaluate(() => {
        window.lang = 'en_US';
        window.remountPoll();
      });
      await page.waitForFunction(() =>
        document.querySelector('.metar-poll-composer summary')?.textContent.includes('Add a poll'),
      );
    };
    await open('/questions/add?metar_kind=help&metar_draft=new');
    await toggle.waitFor({ state: 'attached' });
    assert.equal(await selected(), 'help');
    assert.equal(await toggle.isChecked(), false);
    assert.equal(await inputs.first().inputValue(), '');
    await retranslate();
    assert.equal(await toggle.isChecked(), false);
    await page.locator('#title').fill('A new help request');
    await body.click();
    await page.keyboard.insertText('Only the new help request');
    await submit();
    assert.deepEqual(await page.evaluate(() => window.writes.map((w) => w.metar_kind)), ['help']);
    assert.equal(await page.evaluate(() => Boolean(window.attached)), false);
    assert.deepEqual(await oldPoll(), original);
    // Explicit poll and manual optional-poll paths start empty, too. Language
    // remounts keep only edits made on this particular new form.
    await open('/questions/add?metar_draft=new&metar_kind=poll');
    await inputs.first().waitFor();
    assert.equal(await inputs.first().inputValue(), '');
    await submit();
    assert.equal(await page.evaluate(() => window.writes.length), 0);
    await choose('help');
    await page.locator('.metar-poll-composer summary').click();
    await toggle.check();
    for (const [i, text] of ['This poll only', 'Left', 'Right'].entries())
      await inputs.nth(i).fill(text);
    await retranslate();
    assert.equal(await inputs.first().inputValue(), 'This poll only');
    await submit();
    assert.equal(await page.evaluate(() => window.attached.config.title), 'This poll only');
    assert.deepEqual(await oldPoll(), original);
    await open('/questions/add');
    await inputs.first().waitFor();
    assert.equal(await inputs.first().inputValue(), 'Unsubmitted poll');
    assert.equal(await selected(), 'poll');
    await open('/questions/add?metar_draft=' + original.id);
    await inputs.first().waitFor();
    assert.equal(await selected(), 'poll');
    assert.equal(await toggle.isChecked(), true);
    assert.equal(await inputs.first().inputValue(), 'Unsubmitted poll');
    assert.deepEqual(await inputs.evaluateAll((nodes) => nodes.slice(1).map((el) => el.value)), [
      'One',
      'Two',
    ]);
    assert.equal((await oldPoll()).id, original.id);
    assert.equal(await text(), 'Original body');
    await submit();
    assert.equal(await page.evaluate(() => window.attached.config.title), 'Unsubmitted poll');
    assert.equal(await oldPoll(), null);
    assert.deepEqual(await page.evaluate(() => window.library.list()), []);
    assert.equal(
      await page.evaluate(() =>
        Object.keys(localStorage).some((k) => k.startsWith('metar-poll-v1:21:draft:')),
      ),
      false,
    );
    // Pre-upgrade account-only polls must be explicitly imported, never
    // associated by guessing that the latest draft is their original post.
    const legacy = {
      enabled: true,
      title: 'Legacy poll',
      options: ['Yesterday', 'Today'],
      max_choices: 1,
      days: 3,
    };
    await page.evaluate(
      (poll) => localStorage.setItem('metar-poll-v1:21:draft', JSON.stringify(poll)),
      legacy,
    );
    await open('/questions/add?metar_draft=new&metar_kind=help');
    await toggle.waitFor({ state: 'attached' });
    assert.equal(await toggle.isChecked(), false);
    await page.locator('#title').fill('Another help request');
    await submit();
    assert.equal(await page.evaluate(() => Boolean(window.attached)), false);
    assert.deepEqual(
      await page.evaluate(() => JSON.parse(localStorage.getItem('metar-poll-v1:21:draft'))),
      legacy,
    );
    await open('/questions/add?metar_draft=new&metar_kind=poll');
    await page.getByText('找回旧投票草稿').click();
    assert.equal(await inputs.first().inputValue(), legacy.title);
    assert.equal(await page.evaluate(() => localStorage.getItem('metar-poll-v1:21:draft')), null);
    const pollOnly = await page.evaluate(() => window.library.list()[0]);
    assert.deepEqual(pollOnly.poll, legacy);
    await choose('help');
    assert.equal(await toggle.isChecked(), false);
    await choose('poll');
    await inputs.first().waitFor();
    assert.equal(await inputs.first().inputValue(), legacy.title);
    assert.equal(await page.evaluate(() => window.library.list()[0].id), pollOnly.id);
    await open('/questions/add?metar_draft=' + pollOnly.id);
    await inputs.first().waitFor();
    assert.equal(await inputs.first().inputValue(), legacy.title);
    await page.locator('#title').fill('Restored legacy poll');
    await submit();
    assert.deepEqual(await page.evaluate(() => window.library.list()), []);
    await open('/questions/add?metar_kind=poll&missing');
    await submit();
    assert.equal(await page.locator('[role=alert]').count(), 1);
    assert.equal(await page.evaluate(() => window.writes.length), 0);
    await open('/questions/add?metar_kind=help&draft');
    assert.equal(await selected(), 'resource');
    await body.getByText('my notes').waitFor();
    assert.equal(await text(), 'my notes');
    await open('/posts/10010000000000001/edit');
    await page.waitForFunction(() => document.querySelector('#title').value === 'Native post');
    assert.equal(await selected(), '');
    await submit();
    assert.equal(await page.evaluate(() => window.writes[0].metar_kind), undefined);
    await open('/posts/10010000000000001/edit?kind=help');
    await page.waitForFunction(() => document.querySelector('[value=help]').checked);
    await choose('resource');
    await submit();
    assert.equal(await page.evaluate(() => window.writes[0].metar_kind), 'resource');
    assert.equal(await page.locator('[name=metar_kind][value=poll]').count(), 0);
    await open('/posts/10010000000000001/edit?kind=poll');
    await page.waitForSelector('[value=poll]:disabled');
    await page.setViewportSize({ width: 1024, height: 800 });
    await open('/questions/10010000000000001?kind=help');
    await page.getByText('待解决').waitFor();
    await page.waitForSelector('.metar-related');
    assert.equal(await page.locator('[data-chat-line]').count(),3);
    await page.getByText('查看全部 4 条聊天').click();
    await page.locator('[data-chat-line="1"] input').check();
    await page.locator('[data-chat-line="4"] input').check();
    await page.getByText('整理为回答').click();
    assert.equal(await page.locator('#related-review').inputValue(),'chat line 1\n\nchat line 4');
    await page.locator('#related-review').fill('Reviewed solution');
    await page.getByText('确认，加入回答草稿').click();
    await page.waitForFunction(()=>window.savedAnswer?.content.includes('Reviewed solution'));
    await page.waitForFunction(()=>document.querySelector('#metar-answer-editor .cm-content')?.innerText.includes('Reviewed solution'));
    assert.equal(await page.evaluate(()=>window.writes.length),0);
    await page.locator('[data-chat-line="2"] input').check();
    await page.getByText('整理为回答').click();
    await page.locator('#related-review').fill('Additional context');
    await page.getByText('确认，加入回答草稿').click();
    await page.waitForFunction(()=>window.savedAnswer?.content.includes('Additional context'));
    assert.match(await page.evaluate(()=>window.savedAnswer.content),/Reviewed solution[\s\S]+Additional context/);
    await page.locator('.answer-item button').first().click();
    await page.getByText('已解决').waitFor();
    const best = page.locator('.metar-intent-status a');
    assert.equal(await best.getAttribute('href'), '#10020000000000003');
    await best.click();
    await page.locator('.answer-item:target').getByText('最佳回答').waitFor();
    await page.locator('.answer-item button').last().click();
    await page.waitForSelector('a[href="#10020000000000004"]');
    await page.locator('.answer-item button').last().click();
    await page.getByText('待解决').waitFor();
    assert.equal(await best.count(), 0);
    await open('/questions/10010000000000001?kind=help&guest&lang=en_US');
    await page.getByText('Unsolved').waitFor();
    assert.equal(await page.evaluate(()=>window.topicQueries || 0),0);
    assert.equal(await page.locator('.answer-item button').count(), 0);
    await open('/questions/10010000000000001?notice&kind=discussion');
    await page.getByText('公告').waitFor();
    await open('/questions/10010000000000001');
    assert.equal(await page.locator('.metar-intent-status').count(), 0);
    assert.deepEqual(errors, []);
    console.log('Native intent browser fixture passed (320, 375 and 1024px).');
  } finally {
    await browser.close();
  }
}
main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
