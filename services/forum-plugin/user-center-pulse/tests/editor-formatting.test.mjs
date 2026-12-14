import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EditorState } from '@codemirror/state';
import { parser, GFM } from '@lezer/markdown';
import { formatMarkdown } from '../../../forum/editor-formatting.mjs';

const markdown = parser.configure(GFM);
const bold = { marker: '**', placeholder: '加粗' };
const italic = { marker: '*', placeholder: '斜体' };
const heading = (level = 2) => ({ level, placeholder: '大标题' });
function editor(doc, anchor = 0, head = doc.length) {
  let state = EditorState.create({ doc, selection: { anchor, head } });
  return {
    apply(...formats) {
      for (const format of formats) {
        const spec = formatMarkdown(state, markdown, format);
        if (spec) state = state.update(spec).state;
      }
      return state.doc.toString();
    },
    selection() { return state.sliceDoc(state.selection.main.from, state.selection.main.to); },
  };
}

test('heading and bold work in either order, including a reselected whole line', () => {
  for (let level = 2; level <= 6; level += 1) {
    const prefix = '#'.repeat(level) + ' ';
    const expected = prefix + '**标题**';
    assert.equal(editor('标题').apply(heading(level), bold), expected);
    assert.equal(editor('标题').apply(bold, heading(level)), expected);
    assert.equal(editor(prefix + '标题').apply(bold), expected);
    assert.equal(editor('## **标题**').apply(heading(level)), expected);
  }
});

test('bold and italic can each be removed without losing the other or the heading', () => {
  for (const [first, second] of [[bold, italic], [italic, bold]]) {
    const e = editor('## 标题');
    assert.equal(e.apply(first, second), '## ***标题***');
    assert.equal(e.selection(), '标题');
    assert.equal(e.apply(first), '## ' + second.marker + '标题' + second.marker);
    assert.equal(e.apply(second), '## 标题');
  }
  assert.equal(editor('### ***标题***').apply(bold), '### *标题*');
  assert.equal(editor('## __标题__').apply(italic), '## __*标题*__');
  assert.equal(editor('## **甲** 和 **乙**').apply(italic), '## ***甲** 和 **乙***');
});

test('a heading stays inside quotes and lists, with markers and whitespace outside emphasis', () => {
  for (const prefix of ['> ', '> > ', '* ', '1. ', '> 2. ', '- > ']) {
    const e = editor(prefix + '正文');
    assert.equal(e.apply(heading(), bold), prefix + '## **正文**');
    assert.equal(e.apply(heading(4), italic), prefix + '#### ***正文***');
  }
  assert.equal(editor('  ## 标题  ###  ').apply(bold), '  ## **标题**  ###  ');
  assert.equal(editor('#话题').apply(heading()), '## #话题');
  assert.equal(editor('- [ ] 任务').apply(italic), '- [ ] *任务*');
});

test('only the selected text changes, including reversed selections and emoji', () => {
  const e = editor('## 前 🐾重点 后', 10, 4);
  assert.equal(e.apply(bold), '## 前 **🐾重点** 后');
  assert.equal(e.selection(), '🐾重点');
  assert.equal(e.apply(italic), '## 前 ***🐾重点*** 后');
  assert.equal(editor('前重点后', 1, 3).apply(heading(), bold), '## 前**重点**后');
});

test('multiline formatting skips blank lines and an unselected following line', () => {
  const e = editor('甲\n\n乙\n丙', 0, 5);
  assert.equal(e.apply(heading(), bold), '## **甲**\n\n## **乙**\n丙');
  assert.equal(e.apply(italic), '## ***甲***\n\n## ***乙***\n丙');
  assert.equal(e.apply(bold, italic), '## 甲\n\n## 乙\n丙');
  assert.equal(editor('## 甲\n> 乙\n* 丙').apply(bold), '## **甲**\n> **乙**\n* **丙**');
});

test('placeholder remains selected for replacement and a second format', () => {
  const e = editor('');
  assert.equal(e.apply(heading(), bold), '## **大标题**');
  assert.equal(e.selection(), '大标题');
  assert.equal(editor('').apply(bold, italic), '***加粗***');
  assert.equal(editor('##', 2).apply(bold), '## **加粗**');
});

test('literal code, horizontal rules and link destinations survive formatting', () => {
  const code = '~~~md\n## 标题\n~~~\n\n    ## 代码\n\n---';
  assert.equal(editor(code).apply(heading(), bold, italic), code);
  const link = '[链接](https://example.org)';
  assert.equal(editor('## ' + link).apply(bold), '## **' + link + '**');
  assert.equal(editor(link, 5, 24).apply(bold), link);
  assert.equal(editor('`示例`', 1, 3).apply(bold), '`示例`');
});
