'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const { page, mount, publicPost, mergePages, searchPosts, weekly, collections, codeReview, digest, forumSearch } = require('../src/knowledge-v2.js');
const t = zh => zh;
const postsFrom = pages => mergePages(pages.map(rows => rows.map(publicPost).filter(Boolean)));
const now = Date.parse('2026-12-26T04:30:00Z');
const row = (id, title, extra = {}) => ({ id, title, show: 1, status: 1, created_at: now / 1000, tags: [], ...extra });
const sample = postsFrom([[
  row('a12', 'Python SDK 限流', { tags: [{ display_name: 'Python' }, { slug_name: 'sdk' }], description: '服务器返回 429。建议检查并发设置。', answer_count: 3 }),
  row('b34', 'Python 客户端鉴权', { description: '设置环境变量后恢复正常。', tags: [{ display_name: 'Python' }], answer_count: 0 }),
  row('c56', '流式响应中断', { tags: [{ slug_name: 'streaming' }], description: '先看反向代理的缓冲设置。' }),
  row('d78', '图片生成与成本', { description: '模型选择影响成本。', created_at: 0 }),
]]);

test('plain browser script exports only the agreed synchronous entry points', () => {
  const window = {};
  vm.runInNewContext(fs.readFileSync(require.resolve('../src/knowledge-v2.js'), 'utf8'), { window });
  assert.deepEqual(Object.keys(window.MetarKnowledgeV2), ['page', 'mount']);
  assert.equal(typeof window.MetarKnowledgeV2.page({}), 'string');
  assert.equal(typeof mount(null), 'function');
});

test('bilingual page has usable guides and three original blog destinations before network reads', () => {
  const articles = [{ id: 'home', href: '/docs/', title: 'News & blog' }, { id: 'guides', href: '/docs/start/', category: 'Setup' },
    { id: 'reviews', href: '/docs/reviews/', category: 'Benchmarks' }];
  const en = page({ english: true, articles, askPath: '/questions/add', query: new URLSearchParams('q=private-query') });
  assert.match(en, /News &amp; blog/);
  assert.ok(en.indexOf('/docs/start/') < en.indexOf('data-kv-query'));
  for (const article of articles) assert.ok(en.includes(`href="${article.href}"`));
  assert.match(en, /href="\/questions\/add"/);
  assert.match(en, /JSON validation/);
  assert.doesNotMatch(en, /private-query|[\u3400-\u9fff]/);
  const zh = page({ articles: [{ id: 'home', title: '<fake>', href: '//outside.invalid' }] });
  assert.match(zh, /&lt;fake&gt;/);
  assert.match(zh, /如何比较两次模型评测/);
  assert.doesNotMatch(zh, /outside.invalid|<fake>/);
  for (const part of ['/blog/', '/blog/reviews/', '/blog/guides/']) assert.ok(zh.includes(`href="${part}"`));
});

test('public Answer rows: filter hidden, pending, removed, malformed and unsafe IDs; dedup without precision loss', () => {
  const id = '900719925474099312345';
  const rows = [row(id, 'closed', { status: 2 }), row('AA1', '公開'), null, row(9007199254740992, 'unsafe'),
    row('add', 'route'), row('bad/path', 'path'), row('abc', 'hide', { show: 2 }), row('def', 'deleted', { status: 10 }),
    row('ghi', 'pending', { status: 11 }), row('jkl', 'private', { is_private: true }), row('mno', 'unlisted', { show: null })];
  assert.deepEqual(postsFrom([rows, [row(id, 'dupe')]]).map(p => [p.id, p.title]), [[id, 'closed'], ['AA1', '公開']]);
  assert.equal(publicPost(row(12, 'Title', { description: 'password = example-only', tags: [null] })).description, '');
  assert.equal(publicPost(row(13, 'contact user@example.invalid')), null);
});

test('natural language matching uses multilingual equivalents with real fields, not unrelated popular fallbacks', () => {
  for (const question of ['Python 调用接口出现 429 怎么办？', '为什么总是被限流', 'How to fix rate limits?', 'too many requests']) {
    const hits = searchPosts(sample, question);
    assert.deepEqual(hits.map(result => result.post.id), ['a12']);
    assert.ok(hits[0].evidence.some(item => item.term === '限流' && item.field === 0));
  }
  assert.equal(searchPosts(sample, 'Why does the stream stop?')[0].post.id, 'c56');
  assert.equal(searchPosts(sample, '流式输出中途断开')[0].post.id, 'c56');
  assert.equal(searchPosts(sample, '401 unauthorized')[0].post.id, 'b34');
  assert.equal(searchPosts(sample, '缓冲设置')[0].evidence[0].field, 2);
  for (const question of ['海底隧道', 'Python 503', '???', '怎么办', '']) assert.deepEqual(searchPosts(sample, question), []);
});

test('collections and extractive digest retain source links, skip empty content and escape original text', () => {
  const groups = collections(sample, t);
  assert.equal(groups.find(g => g.label === '#Python').posts.length, 2);
  assert.deepEqual(collections([], t), [{ label: '全部', posts: [] }]);
  const extra = publicPost(row('A6', 'source <a>', { description: '<img src=x> This is a quoted source.' }));
  const html = digest([...sample.slice(0, 2), extra].map(post => ({ post })), t);
  assert.match(html, /#Python \(2\)/);
  assert.match(html, /建议检查并发设置。/);
  assert.match(html, /href="\/questions\/A6"/);
  assert.doesNotMatch(html, /<img|source <a>/);
  assert.equal(digest([], t), '');
});

test('weekly uses publication time in Beijing, includes exact lower bound and today but not future, uses no fabricated counts', () => {
  const start = Date.parse('2026-12-19T16:00:00Z');
  const data = postsFrom([[
    row('old', 'Old but active', { created_at: start - 1, operated_at: now }),
    row('start', 'Start', { created_at: start, answer_count: 0 }), row('unknown', 'Unknown count'),
    row('today', 'Today', { created_at: now, answer_count: 1 }), row('future', 'Tomorrow', { created_at: now + 1 }),
    row('badtime', 'No date', { created_at: 'not-a-number' }),
  ]]);
  const report = weekly(data, now, true, 'https://community.invalid');
  assert.equal(report.period, '2026-12-20 – 2026-12-26 · UTC+8');
  assert.deepEqual(report.items.map(item => item.id), ['today', 'start', 'unknown']);
  assert.match(report.draft, /https:\/\/community.invalid\/questions\/start/);
  assert.match(report.draft, /Sample only/);
  assert.doesNotMatch(report.draft, /Old but active|Tomorrow|No date/);
  assert.equal(weekly([], now).draft, '');
});

test('draft escapes Markdown from posts and never turns original titles into external links or mentions', () => {
  const content = postsFrom([[row('AA22', '](https://sample.invalid) @demo [title]', { description: '> `example`', contains_ai_generated: true })]]);
  const { draft } = weekly(content, now, false, 'javascript:noop');
  assert.ok(draft.includes('\\]\\(https://sample.invalid\\) \\@demo'));
  assert.match(draft, /\(\/questions\/AA22\)/);
  assert.match(draft, /作者标注含 AI 内容/);
  assert.doesNotMatch(draft, /javascript:noop/);
});

test('local code helper preserves exact integers, duplicate JSON keys, literal strings and nested Markdown fences', () => {
  const result = codeReview('{"id":900719925474099312345,"id":1,"text":"a, ] } ```", "empty": []}', true);
  assert.match(result.markdown, /^````json/);
  assert.match(result.markdown, /900719925474099312345/);
  assert.equal(result.markdown.match(/"id"/g).length, 2);
  assert.ok(result.markdown.includes('"a, ] } ```"'));
  assert.ok(result.markdown.includes('"empty": []'));
  assert.match(codeReview('{"n":1,}', true).tips[0], /Not valid JSON/);
  assert.match(codeReview('HTTP 429', true).tips[0], /concurrency/);
  assert.match(codeReview('```python\nprint(1)\n```', true).markdown, /^```python\nprint\(1\)\n```$/);
  assert.equal(codeReview('password = fixture-only').markdown, undefined);
  assert.equal(codeReview('x'.repeat(20001)).markdown, undefined);
});


test('forum navigation is explicit, bounded by code points, encoded and rejects suspected private data', () => {
  const question = 'Python 请求失败 & q=unexpected + #anchor';
  const target = new URL(forumSearch(` ${question} `).url, 'https://forum.invalid');
  assert.equal(target.pathname, '/search');
  assert.deepEqual([...target.searchParams], [['q', question]]);
  assert.equal(target.hash, '');
  assert.ok(forumSearch('测'.repeat(60)).url);
  assert.ok(forumSearch('a'.repeat(60)).url);
  assert.ok(forumSearch('🔧'.repeat(60)).url);
  for (const value of ['  ', '测'.repeat(61), 'A'.repeat(62) + ' user@example.invalid', 'test@example.invalid',
    'password:123', '验证码是1234', 'Bearer example-only', 'Cookie：example', 'mobile 130 0000 0000', 'key user＠example.invalid',
    'http://example.invalid/test', 'token\u200b=example', 'contact 192.0.2.10']) {
    const result = forumSearch(value, true);
    assert.ok(result.error);
    assert.equal(result.url, undefined);
    assert.doesNotMatch(result.error, /example-only|@example|192\.0/);
  }
  assert.match(page(), /type="button" data-kv="forum"[^>]*>在论坛搜索/);
  assert.doesNotMatch(page(), /href="\/search\?q=/);
});

test('weekly distinguishes author-declared, unaccepted help requests from zero answers and unlabeled tutorials', () => {
  const rows = postsFrom([[
    row('a', 'Legacy tutorial: 求助', { answer_count: 0, tags: ['help'] }),
    row('b', 'Tutorial', { metar_kind: 'tutorial', answer_count: 0 }),
    row('c', 'Waiting for help', { metar_kind: 'help', answer_count: 0, accepted_answer_id: '0' }),
    row('d', 'Replies but no accepted solution', { metar_kind: 'help', answer_count: 3, accepted_answer_id: 0 }),
    row('e', 'Accepted', { metar_kind: 'help', answer_count: 5, accepted_answer_id: '90071992547409931234' }),
    row('f', 'Accepted too', { metar_kind: 'help', accepted_answer_id: 4, answer_count: 1 }),
    row('g', 'Other post', { metar_kind: '', answer_count: 0 }),
    row('h', 'Older', { metar_kind: 'help', created_at: now - 8 * 86400000 }),
  ]]);
  const result = weekly(rows, now, false);
  assert.deepEqual(result.help.map(p => p.id).sort(), ['c', 'd']);
  assert.deepEqual(result.zero.map(p => p.id).sort(), ['a', 'b', 'c', 'g']);
  const help = result.draft.split('## 求助')[1].split('##')[0];
  assert.match(help, /questions\/d/);
  assert.doesNotMatch(help, /Legacy|Tutorial|Accepted|Other post/);
  assert.match(result.draft, /4 篇零回答/);
  assert.doesNotMatch(result.draft, /待回答|待解问题/);
  assert.match(weekly(rows, now, true).draft, /Zero answers: 4\. Explicit help requests without an accepted answer: 2/);
});
