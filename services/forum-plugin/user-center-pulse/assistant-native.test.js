import test from 'node:test';
import assert from 'node:assert/strict';
import { excerpts, privacyWarnings, draftCodeTips, suggestTitle, relatedPosts, codeHints, summaryParts } from './assistant-native.js';

test('extracts unique source passages and retains paragraph indices for jumps, omitting sensitive text', () => {
  const blocks = ['简短', '这篇文章说明如何判断流式响应是否完整。', '联系 user@example.invalid 获取记录。',
    '建议先确认最后的结束事件有没有收到。', '结论是先排查网络超时，再检查客户端版本。', '建议先确认最后的结束事件有没有收到。'];
  const { first, points } = excerpts(blocks);
  assert.equal(first.index, 1);
  assert.deepEqual(points.map(point => point.index), [3, 4]);
  for (const quote of [first, ...points]) assert.ok(blocks[quote.index].includes(quote.text));
  assert.deepEqual(excerpts([]).points, []);
});

test('single-paragraph English articles still have distinct supporting sentences', () => {
  const result = excerpts(['This is the original post. First, check each event. Avoid incomplete data. Finally, verify the result.']);
  assert.equal(result.first.text, 'This is the original post.');
  assert.equal(new Set(result.points.map(point => point.text)).size, 3);
});

test('draft suggestions use prose, never quote fenced code, credentials or contact details', () => {
  const title = suggestTitle('大家好，Python 调用超时如何排查？\n```js\nconst msg = "example";\n```');
  assert.equal(title, 'Python 调用超时如何排查');
  assert.equal(suggestTitle('```js\nconsole.log("private fixture");\n```'), '');
  assert.equal(suggestTitle('Some title\nuser@example.invalid'), '');
  assert.equal(suggestTitle('A question\npassword = example-only'), '');
  assert.equal(suggestTitle('### Unable to load module on Linux\n[docs](https://example.invalid)', true), 'Unable to load module on Linux');
});

test('sensitive information is reported by category and never echoed', () => {
  const sample = 'password = example-only\nuser@example.invalid';
  for (const english of [true, false]) {
    const messages = privacyWarnings(sample, english);
    assert.equal(messages.length, 2);
    assert.doesNotMatch(messages.join(' '), /example-only|user@example/);
  }
  assert.equal(privacyWarnings('Check an API key in the console, do not paste it here.').length, 0);
  assert.equal(privacyWarnings('A token: fixture-test-only').length, 1);
  assert.equal(privacyWarnings('-----BEGIN PRIVATE KEY-----').length, 1);
  assert.equal(privacyWarnings('user@company.invalid').length, 1);
});

test('code advice covers Markdown, malformed JSON, language hints and common errors without execution', () => {
  assert.match(draftCodeTips('```json\n{"x":1}\n```', true).join(' '), /Valid JSON/);
  assert.match(draftCodeTips('~~~json\n{"x":1,}\n~~~', true).join(' '), /Not complete JSON/);
  assert.match(draftCodeTips('```\nprint(42)\n```').join(' '), /python/);
  assert.match(draftCodeTips('```python\npass', true).join(' '), /Unclosed/);
  assert.match(draftCodeTips('const value = 10;', true).join(' '), /backticks/);
  assert.match(codeHints('ModuleNotFoundError: example', true).join(' '), /Missing module/);
  assert.match(codeHints('HTTP 429', false).join(' '), /降低请求频率/);
  assert.equal(codeHints('console.log("test");', true, 'js').length, 0);
});

test('similar questions use title and draft terms against only public rows; tags have real support', () => {
  const row = { id: 'big34', title: 'Python 模块载入失败', description: '如何处理 SDK 的版本问题', status: 1, show: 1, tags: [{ display_name: 'Python' }, { slug_name: 'sdk' }] };
  const list = [row, row, { ...row, id: 'pending', status: 11 }, { ...row, id: 'private', show: 2 }, { ...row, id: 'x/y' },
    { ...row, id: 'edit' }, { ...row, id: 'self' }, { ...row, id: 'removed', is_deleted: true }, { ...row, id: 'contact', title: 'Python user@example.invalid' },
    { id: 'X3', title: '模型评测', tags: ['Other'] }];
  const result = relatedPosts(list, 'Python SDK', '我的模块载入失败', 'self');
  assert.deepEqual(result.posts.map(post => post.id), ['big34']);
  assert.deepEqual(result.tags, ['Python', 'sdk']);
  assert.ok(result.posts[0].matches.includes('python'));
  assert.equal(relatedPosts([row], '', 'Python 模块加载失败').posts.length, 1);
  assert.deepEqual(relatedPosts(list, 'Sailing', 'Ocean travel'), { posts: [], tags: [] });
});


test('device key points: segmented input is complete, in order, and does not split surrogate pairs', () => {
  for (const body of ['正文段落。\n第二段。还有更多细节。'.repeat(4), 'A long example. More examples!\n'.repeat(9), 'abc🧪'.repeat(12)]) {
    const segments = summaryParts(body, 14);
    assert.equal(segments.join(''), body);
    assert.ok(segments.length > 1);
    assert.ok(segments.every(part => part.length <= 14 && !/[\uD800-\uDBFF]$/.test(part)));
  }
  assert.throws(() => summaryParts('text', 0), RangeError);
});
