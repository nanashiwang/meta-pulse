const test = require('node:test');
const assert = require('node:assert/strict');
const { kinds, kind, label, filter, solved, thumbnail } = require('../src/intents');

test('all six declared types have labels and independent list filters', () => {
  assert.deepEqual(kinds, ['discussion', 'help', 'tutorial', 'resource', 'project', 'poll']);
  for (const k of kinds) {
    assert.equal(kind({ metar_kind: k }), k);
    assert.match(label(k), /^[\u4e00-\u9fff]+$/);
    assert.match(label(k, true), /^[A-Z]/);
    assert.deepEqual(filter(k), { metar_kind: k });
  }
  for (const k of ['', undefined, 'announcement', 'constructor', '__proto__', ['help']]) {
    assert.equal(kind({ metar_kind: k, tags: [{ slug_name: 'help' }], answer_count: 0 }), '');
    assert.equal(label(k), '');
    assert.deepEqual(filter(k), {});
  }
});

test('waiting for help is distinct from zero replies and any kind with an accepted answer', () => {
  assert.deepEqual(filter('help', true), { metar_kind: 'help', unsolved: '1' });
  assert.deepEqual(filter('help', '0'), { metar_kind: 'help' });
  assert.equal(solved({ accepted_answer_id: '10010000000000123', answer_count: 0 }), true);
  assert.equal(solved({ accepted_answer_id: 42 }), true);
  for (const id of [null, '0', 0, -2, '0x3', 'true', 1e20, '00', ' 1', undefined]) {
    assert.equal(solved({ accepted_answer_id: id, answer_count: 3 }), false);
  }
});

test('only native post image paths can become feed thumbnails', () => {
  const image = '/uploads/post/hJ23_ab.jpg';
  assert.equal(thumbnail({ metar_thumbnail: image }), image);
  for (const path of [
    null,
    'https://elsewhere.test' + image,
    '/uploads/post/../a.png',
    image + '?x=1',
    '/uploads/post/icon.svg',
    '/uploads/avatar/user.png',
    '/uploads/post/a%2fb.jpg',
    '//elsewhere.test/p.png',
  ]) {
    assert.equal(thumbnail({ metar_thumbnail: path }), '');
  }
});
