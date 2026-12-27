'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const { combine, destination, alertable } = require('../src/notices');

test('inbox destinations use validated post, answer and comment IDs, not user-provided URLs', () => {
  const item = {
    notification_kind: 'notification.action.reply_to_you',
    object_info: {
      object_type: 'comment',
      object_map: { question: 'A5u', answer: '10020000000000002', comment: '10030000000000003' },
    },
  };
  assert.equal(destination(item), '/questions/A5u/10020000000000002?commentId=10030000000000003');
  assert.equal(alertable(item), true);
  assert.equal(alertable({ ...item, is_read: true }), false);
  item.object_info.object_map.question = '//other.invalid';
  assert.equal(destination(item), '/me/notifications');
  assert.equal(
    destination({ chat: true, question_id: 'q8', seq: 52 }),
    '/questions/q8?chatMessage=52',
  );
  assert.equal(alertable({ chat: true, kind: 'share' }), false);
  assert.equal(alertable({ chat: true, kind: 'watch' }), false);
  assert.equal(alertable({ chat: true, kind: 'mention' }), true);
});

test('likes combine only on the same object; retain the full set of unread IDs', () => {
  const item = {
    notification_kind: 'notification.action.up_voted_question',
    object_info: { object_type: 'question', object_id: 'q1' },
  };
  const rows = combine([
    { ...item, id: '1', is_read: true },
    { ...item, id: '2', is_read: false },
    { ...item, id: '3', object_info: { ...item.object_info, object_id: 'q2' } },
  ]);
  assert.equal(rows.length, 2);
  assert.deepEqual(
    rows[0].entries.map((it) => it.id),
    ['1', '2'],
  );
  assert.equal(rows[0].is_read, false);
  assert.equal(alertable(rows[0]), false);
});

const modulePath = process.env.METAR_PLAYWRIGHT;
test(
  'post, lobby and notifications: scoped replies, stale polls, preferences, counts and mobile layout',
  { skip: !modulePath },
  async () => {
    const { chromium } = require(modulePath);
    const { fixture } = require('./home-v2.browser');
    const browser = await chromium.launch({ args: ['--disable-background-networking'] });
    try {
      for (const width of [320, 390, 1280]) {
        const { page, errors } = await fixture(browser, {
          width,
          height: 800,
          dark: width === 390,
        });
        await page.addScriptTag({ path: require.resolve('../src/chat.js') });
        await page.addScriptTag({ path: require.resolve('../src/notices.js') });
        await page.evaluate(() => {
          room.dispose();
          const list = document.querySelector('.discussion-list');
          list.innerHTML = questions
            .map((q, i) =>
              questionRow(
                {
                  ...q,
                  answer_count: 0,
                  comments: {
                    count: i ? 5 : 0,
                    comment_id: 'C2',
                    answer_id: 'A3',
                    text: '<b>修改超时时间后正常了</b>',
                    name: '橙子',
                    at: Math.floor(Date.now() / 1000),
                  },
                },
                true,
              ),
            )
            .join('');
          const node = document.querySelector('[data-lobby]');
          const member = { id: '8', username: 'Rin', display_name: '橙子' };
          window.sent = [];
          window.badge = 3;
          window.filterLog = [];
          const api = {
            request: async (raw, opt = {}) => {
              const url = new URL(raw, location.origin),
                params = url.searchParams;
              const id = params.get('question_id');
              if (url.pathname.endsWith('/topics')) return { 2: 15 };
              if (url.pathname.endsWith('/command')) {
                sent.push(JSON.parse(opt.body));
                return { ok: true };
              }
              if (url.pathname.endsWith('/messages')) {
                if (!id && !window.resolveOld)
                  return new Promise((resolve) => {
                    window.resolveOld = () =>
                      resolve({
                        room: { kind: 'lobby' },
                        cursor: 1,
                        messages: [
                          { seq: 1, body: 'stale lobby text', sender: member, created_at: 1 },
                        ],
                      });
                  });
                const data = {
                  room: { kind: 'lobby' },
                  cursor: 3,
                  messages: [
                    {
                      seq: 2,
                      body: id ? '可以修改超时时间' : 'ordinary',
                      sender: member,
                      created_at: 1,
                      question_id: id,
                      question_title: '如何处理超时？',
                    },
                  ],
                };
                if (id)
                  data.topic = {
                    id,
                    title: '如何处理超时？',
                    owner: true,
                    watching: sent.some((s) => s.op === 'watch'),
                    count: 15,
                    speakers: 2,
                  };
                return data;
              }
              if (url.pathname.endsWith('/status')) return { inbox: window.badge };
              if (url.pathname.endsWith('/topic-notices'))
                return {
                  count: 1,
                  items: [
                    {
                      seq: 2,
                      question_id: '2',
                      sender: 'Rin',
                      title: '修改超时',
                      kind: 'mention',
                      created_at: 2,
                    },
                  ],
                };
              if (url.pathname.endsWith('/page')) {
                filterLog.push(params.get('inbox_type'));
                return {
                  list: [
                    {
                      id: '8',
                      notification_kind: 'notification.action.reply_to_you',
                      notification_action: '回复了你',
                      user_info: member,
                      update_time: 3,
                      object_info: {
                        title: '问题',
                        object_type: 'comment',
                        object_map: {
                          question: '2',
                          answer: 'A3',
                          comment: 'C2',
                          comment_preview: '<img>修改设置',
                        },
                      },
                    },
                  ],
                };
              }
              throw Error('unexpected fixture request');
            },
          };
          window.room = MetarLobby.mount(node, {
            chat: MetarChat,
            api,
            user: '7',
            current: () => true,
            draft: {},
            english: false,
            avatar,
            esc,
            profileHref,
            questionHref,
            icon: I,
            recommendations() {},
          });
          window.notices = MetarNotices.mount({
            api,
            user: '7',
            current: () => true,
            english: false,
            esc,
            time,
          });
        });
        const row = page.locator('[data-question-id="2"]');
        assert.equal(
          await row.locator('.discussion-comment-count').getAttribute('href'),
          '/questions/2/A3?commentId=C2',
        );
        assert.equal(await row.locator('.discussion-comment-preview').isVisible(), width > 900);
        assert.equal(await row.locator('.discussion-comment-preview b').count(), 1);
        assert.equal(await row.locator('[data-lobby-count]').textContent(), '15');
        assert.equal(await page.locator('a[href="/latest?order=recent"]').count(), 1);
        assert.equal(
          await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
          true,
        );
        if (width <= 900) await page.locator('[data-lobby-action=fold]').click();
        await page.waitForFunction(() => !!window.resolveOld);
        await row.locator('[data-lobby-share]').click();
        await page.evaluate(() => resolveOld());
        await page.waitForSelector('[data-lobby-seq="2"]');
        assert.equal(await page.getByText('stale lobby text').count(), 0);
        await page.locator('[data-lobby-action=watch]').click();
        await page.waitForSelector('[data-lobby-action=watch][aria-pressed=true]');
        await page.locator('[data-lobby-action=options]').first().click();
        await page.locator('[data-lobby-action=reply]').click();
        await page.locator('.lobby-compose input').pressSequentially('thanks');
        await page.locator('.lobby-compose input').press('Enter');
        await page.waitForFunction(() => sent.length === 2);
        assert.deepEqual(await page.evaluate(() => sent[1]), {
          op: 'send',
          room_id: 'lobby',
          body: '@Rin thanks',
          question_id: '2',
          reply_to: 2,
        });
        await page.locator('[data-lobby-action=all]').click();
        await page.getByText('ordinary').waitFor();
        if (width <= 900) await page.keyboard.press('Escape');
        const bell = page.locator(
          width <= 900 ? '.mobile-bottom a[href="/me/notifications"]' : '.account-notifications',
        );
        assert.equal(await bell.locator('[data-account-unread]').textContent(), '4');
        await bell.click();
        await page.waitForSelector('.notice-panel .notice-row');
        assert.equal(
          await page.locator('.notice-panel .notice-row').first().getAttribute('href'),
          '/questions/2/A3?commentId=C2',
        );
        assert.equal(await page.locator('.notice-quote img').count(), 0);
        await page.locator('[data-notice-filter=chat]').click();
        assert.equal(
          await page.locator('.notice-panel .notice-row').first().getAttribute('href'),
          '/questions/2?chatMessage=2',
        );
        const bounds = await page.locator('.notice-panel').boundingBox();
        assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= width && bounds.y >= 0);
        await page.keyboard.press('Escape');
        await page.evaluate(async () => {
          window.badge = 4;
          await notices.refresh();
        });
        await page.waitForSelector('.notice-toast');
        await bell.click();
        await page.locator('.notice-panel input').uncheck();
        await page.keyboard.press('Escape');
        await page.evaluate(async () => {
          window.badge = 124;
          await notices.refresh();
        });
        assert.equal(await page.locator('.notice-toast').count(), 0);
        assert.equal(await bell.locator('[data-account-unread]').textContent(), '99+');
        await page.evaluate(() => {
          notices.dispose();
          room.dispose();
        });
        assert.deepEqual(errors, []);
        await page.close();
      }
    } finally {
      await browser.close();
    }
  },
);
