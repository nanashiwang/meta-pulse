import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { METAR_FAVICON, installNativeFavicon } from './native-favicon.js';

const icon = { rel: 'icon', href: METAR_FAVICON, type: 'image/x-icon' };
const touch = { rel: 'apple-touch-icon', href: METAR_FAVICON.replace('.ico', '.png'), type: 'image/png' };

function fixture(initial = []) {
  let flush, writes = 0;
  const links = [];
  function element(attrs = {}) {
    return {
      attrs: { ...attrs },
      get rel() { return this.attrs.rel; },
      set rel(v) { this.setAttribute('rel', v); },
      getAttribute(k) { return this.attrs[k] ?? null; },
      hasAttribute(k) { return k in this.attrs; },
      setAttribute(k, v) { this.attrs[k] = v; writes++; },
      removeAttribute(k) { delete this.attrs[k]; writes++; },
      remove() { links.splice(links.indexOf(this), 1); writes++; },
    };
  }
  const head = {
    querySelectorAll(selector) {
      assert.equal(selector, 'link[rel]');
      return links.filter(link => link.hasAttribute('rel'));
    },
    append(link) { links.push(link); writes++; },
  };
  for (const attrs of initial) head.append(element(attrs));
  const host = {
    document: { head, createElement: () => element() },
    MutationObserver: class {
      constructor(fn) { assert.equal(flush, undefined); flush = fn; }
      observe(node, options) {
        assert.equal(node, head);
        assert.ok(options.childList && options.subtree && options.attributes);
        for (const attr of ['href', 'rel', 'type', 'media', 'sizes']) assert.ok(options.attributeFilter.includes(attr));
      }
    },
  };
  installNativeFavicon(host);
  return { host, links, element, flush, attrs: () => links.map(l => l.attrs), get writes() { return writes; } };
}

test('native plugin and blog use a new filename derived from the shipped ICO, not a query variant', () => {
  const bytes = readFileSync(new URL('../../../metar-frontend/production/src/favicon.ico', import.meta.url));
  const digest = createHash('sha256').update(bytes).digest('hex').slice(0, 12);
  assert.equal(METAR_FAVICON, `/metar-assets/metar-m-${digest}.ico`);
  const blog = readFileSync(new URL('../../../sites/blog/docs/.vitepress/config.mts', import.meta.url), 'utf8');
  assert.ok(blog.includes(`const favicon = '${METAR_FAVICON}'`));
  assert.ok(blog.includes("rel: 'icon', href: favicon, type: 'image/x-icon'"));
  assert.ok(blog.includes('/metar-assets/native-favicon.js'));
});

test('admin/login start, Helmet replacement, URL edits and repeated installation settle on one M', () => {
  const f = fixture();
  assert.deepEqual(f.attrs(), [icon]);
  f.links.splice(0, 1, f.element({ rel: 'icon', href: '/favicon.ico', type: 'image/png', 'data-rh': 'true' }));
  f.flush();
  const managed = { ...icon, 'data-rh': 'true' };
  assert.deepEqual(f.attrs(), [managed]);
  for (const href of ['/uploads/old.ico', '/metar-assets/favicon.ico?v=92ba9f9d8e35', '/favicon.ico?custom=1',
    'https://other.invalid/custom.png', 'data:image/png;base64,AA', '']) {
    f.links[0].setAttribute('href', href);
    f.flush();
    assert.deepEqual(f.attrs(), [managed]);
  }
  const before = f.writes;
  f.flush(); f.flush(); installNativeFavicon(f.host);
  assert.equal(f.writes, before);
  f.links.splice(0);
  f.flush();
  assert.deepEqual(f.attrs(), [icon]);
});

test('SSR, late square icons and dark masks cannot override M; touch uses the matching PNG', () => {
  const unrelated = [{ rel: 'stylesheet', href: '/theme.css' }, { rel: 'manifest', href: '/manifest.json' },
    { rel: 'canonical', href: '/latest' }, { rel: 'preload', href: '/icons.svg' }];
  const f = fixture([...unrelated,
    { rel: 'SHORTCUT\tICON', href: '/custom.svg', type: 'image/svg+xml', sizes: 'any', media: '(prefers-color-scheme: dark)' },
    { rel: 'icon', sizes: '192x192', href: '/uploads/square.png' },
    { rel: 'apple-touch-icon-precomposed', href: '/other.png', sizes: '192x192' },
  ]);
  assert.deepEqual(f.attrs(), [...unrelated, icon, touch]);
  f.links.push(f.element({ rel: 'icon', href: '/triangle.ico' }), f.element({ rel: 'mask-icon', color: 'black' }),
    f.element({ rel: 'apple-touch-icon', href: '/uploads/new.png' }));
  f.links[unrelated.length].setAttribute('media', 'print');
  f.links[unrelated.length].setAttribute('sizes', '1x1');
  f.flush();
  assert.deepEqual(f.attrs(), [...unrelated, icon, touch]);
  const before = f.writes;
  f.flush();
  assert.equal(f.writes, before);
});
