'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { cards, change, mount } = require('../src/spotlight');

test('only intentional picks, ordered, unique and capped at three; no Number conversion',()=>{
  const big='18446744073709551615';
  let ids=[];
  for (const id of [big,'9','9','3','2']) ids=change(ids,'add',id);
  assert.deepEqual(ids,[big,'9','3']);
  const up=change(ids,'up','9');
  assert.deepEqual(up,['9',big,'3']);
  assert.deepEqual(change(up,'down','9'),ids);
  assert.deepEqual(change(up,'remove',big),['9','3']);
  assert.equal(change(ids,'down','3'),ids);
  assert.equal(change(ids,'up',big),ids);
  for (const id of [null,0,'01','-2','1x','18446744073709551616','../','']) assert.deepEqual(change([],'add',id),[]);
});

test('catalog card fields are allowlisted; covers are local Answer images only',()=>{
  const rows=cards([{id:'1',title:'First',cover:'/uploads/post/old.jpg'},
    {id:'1',title:'Second',art:'farm',cover:'/uploads/post/valid.webp',demo_url:'https://elsewhere.test/'},
    {id:'3',title:'<img onerror=bad>',art:'__proto__',cover:'https://elsewhere.test/tracker.png'},
    {id:'4',title:'  '},{id:'1/other',title:'Invalid'}]);
  assert.deepEqual(rows,[{id:'1',title:'Second',art:'farm',cover:'/uploads/post/valid.webp'},
    {id:'3',title:'<img onerror=bad>',art:'game',cover:''}]);
  for (const cover of ['/games/unknown','/uploads/post/../a.png','//host/a.png','/uploads/post/test.svg','/uploads/post/file.png?x=1']) {
    assert.equal(cards([{id:'5',title:'Title',cover}])[0].cover,'');
  }
  assert.deepEqual(cards(null),[]);
  assert.doesNotThrow(mount(null));
  assert.doesNotThrow(mount({querySelector:()=>null},{answer:{request(){throw Error('no request expected')}}}));
});
