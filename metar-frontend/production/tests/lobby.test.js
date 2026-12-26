const test = require('node:test');
const assert = require('node:assert/strict');
const {postLabel, bodyHTML, avatarUser} = require('../src/lobby.js');
const {questionHref} = require('../src/router.js');
const esc = s => s.replaceAll('&', '&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;');

test('post shares keep long string IDs, normalize whitespace and use native links',()=>{
  const id='9007199254740993111';
  const post=postLabel(id,'  交接\n   <模板> ');
  assert.equal(post,'↗ 交接 <模板> /questions/'+id);
  assert.equal(bodyHTML('A & B\n'+post,esc,questionHref),
    `A &amp; B<a class="lobby-post" href="/questions/${id}">↗ 交接 &lt;模板&gt;</a>`);
  assert.equal(postLabel('','Title'),'');
  assert.equal(postLabel('23','   '),'');
  assert.equal(postLabel('two words','Title'),'');
  const note='See https://example.com/questions/9';
  assert.equal(bodyHTML(note,esc,questionHref),note);
});

test('lobby avatars accept Answer paths and serialized objects without changing the sender',()=>{
  const sender={avatar:JSON.stringify({type:'custom',custom:'/upload/a.jpg'}),username:'member'};
  assert.equal(avatarUser(sender).avatar.custom,'/upload/a.jpg');
  assert.equal(typeof sender.avatar,'string');
  for (const value of ['/upload/a.jpg','{bad-json','']) assert.equal(avatarUser({avatar:value}).avatar,value);
});
