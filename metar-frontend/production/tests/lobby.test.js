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

test('mobile starts compact and stores choices independently of desktop and other accounts', () => {
  const {foldPreference} = require('../src/lobby');
  const values = new Map([['metar.lobby.fold.7','0']]);
  const host = {localStorage:{getItem:k=>values.get(k), setItem:(k,v)=>values.set(k,v)}};
  const room = foldPreference('7',host);
  assert.equal(room.read(false),false);
  assert.equal(room.read(true),true);
  room.write(true,false); room.write(false,true);
  assert.equal(foldPreference('7',host).read(true),false);
  assert.equal(foldPreference('7',host).read(false),true);
  assert.equal(foldPreference('8',host).read(true),true);
  assert.equal(foldPreference('8',host).read(false),false);
  assert.deepEqual([...values.values()].sort(), ['0','1']);
});

test('blocked storage still remembers the current account’s in-document choice', () => {
  const {foldPreference} = require('../src/lobby');
  const host = {get localStorage(){throw Error('disabled')}};
  foldPreference('12',host).write(true,false);
  assert.equal(foldPreference('12',host).read(true),false);
  assert.equal(foldPreference('13',host).read(true),true);
});

test('idle rooms ease polling only after consecutive empty responses; engaged readers keep normal cadence',()=>{
  const {pollDelay} = require('../src/lobby');
  assert.deepEqual([0,3,4,7,8,90].map(empty=>pollDelay(empty,false)),[3000,3000,6000,6000,12000,12000]);
  assert.equal(pollDelay(90,true),3000);
});
