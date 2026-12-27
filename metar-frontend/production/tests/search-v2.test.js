'use strict';
const assert = require('node:assert/strict');
const test = require('node:test');
const { page, parse, href, highlight, clear, remember } = require('../src/search-v2.js');
const { searchHref } = require('../src/router.js');
function fixture(total = 64, english = false) {
  const calls = [];
  const answer = {
    search: async (q, options) => {
      calls.push({ q, ...options });
      const start = (options.page - 1) * options.size;
      const list = Array.from({ length: Math.max(0, Math.min(options.size, total - start)) }, (_, i) => ({
        object_type: i === 0 ? 'answer' : 'question',
        object: {
          id: String(9007199254740993n + BigInt(start + i)),
          question_id: '123',
          title: `API <test> ${start + i}`,
          excerpt: 'API & tips',
          created_at: 1,
          user_info: { username: 'tester', display_name: '<author>' },
          tags: [{ display_name: 'R&D', slug_name: 'develop' }],
        },
      }));
      return { count: total, list };
    },
  };
  return {
    calls,
    render: (q) =>
      page({
        answer,
        english,
        query: new URLSearchParams(q),
        time: () => '1h',
        searchHref,
        askPath: '/questions/ask',
      }),
  };
}
test('64 results are all reachable: stable 30 / 30 / 4, no lost precision in answer or post links', async () => {
  const f = fixture();
  for (const [n, rows] of [
    [1, 30],
    [2, 30],
    [3, 4],
  ]) {
    const s = await f.render(`q=API&page=${n}`);
    assert.equal((s.match(/class="result-row"/g) || []).length, rows);
    assert.equal(s.includes('上一页'), n > 1);
    assert.equal(s.includes('下一页'), n < 3);
    assert.match(s, /找到 64 条/);
    assert.ok(s.includes(`/questions/123/${9007199254740993n + BigInt(30 * (n - 1))}`));
    assert.ok(s.includes(`<mark>API</mark> &lt;test&gt; ${30 * (n - 1)}`));
    assert.doesNotMatch(s, /<author>|<test>/);
  }
  assert.deepEqual(
    f.calls.map((c) => c.page),
    [1, 2, 3]
  );
});
test('zero / 30 / 31 / out-of-range pages keep a recovery path and correct counts', async () => {
  for (const n of [0, 30, 31]) {
    const f = fixture(n, true),
      v = await f.render('q=abc');
    assert.equal(v.includes('Next'), n === 31);
    assert.equal(v.includes('Ask a question'), n === 0);
    assert.doesNotMatch(v, /下一页|作者|结果|发布/);
    assert.match(await f.render('q=abc&page=5'), /Previous/);
  }
});
test('sorting, exact filters and keywords round trip; edits reset page, query-only changes do not leak filters', async () => {
  const q = 'q=C%2B%2B+API&author=%40user&tag=cloud-asset&order=score&days=30&scope=solved&page=2';
  const st = parse(new URLSearchParams(q));
  assert.deepEqual(st, {
    q: 'C++ API',
    author: 'user',
    tag: 'cloud-asset',
    order: 'score',
    scope: 'solved',
    days: '30',
    page: 2,
  });
  assert.deepEqual(parse(new URL(href(st), 'https://test.invalid').searchParams), st);
  assert.equal(href(st, { page: 1 }).includes('page='), false);
  const f = fixture();
  const v = await f.render(q);
  assert.deepEqual(f.calls, [{ ...st, size: 30 }]);
  assert.match(v, /order=score&amp;page=3/);
  assert.deepEqual(
    parse(new URLSearchParams('order=toString&scope=__proto__&days=100&page=1.5')),
    parse(new URLSearchParams())
  );
  assert.equal(highlight('a+b [test] <x>', 'a+b [test]'), '<mark>a+b</mark> <mark>[test]</mark> &lt;x&gt;');
});
test('empty/overlong searches avoid requests; nonpersistent history is bounded and clearable', async () => {
  const f = fixture();
  clear();
  for (let i = 0; i < 7; i++) remember('prior' + i);
  const first = await f.render('');
  assert.doesNotMatch(first, /prior1/);
  assert.match(first, /prior6/);
  clear();
  assert.doesNotMatch(await f.render(''), /prior6/);
  assert.match(await f.render('q=' + 'x'.repeat(61)), /role="alert"/);
  assert.equal(f.calls.length, 0);
});
