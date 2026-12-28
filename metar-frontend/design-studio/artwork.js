'use strict';

// Artwork and original line icons. Source preview and packaged preview share the same renderer.
const artFiles = /* embedded-art */ {};
const image = (name) => artFiles[name] || `art/${name}.svg`;
const shapes = {
  home: '<path d="M3 10 10.4 3.5a2.5 2.5 0 0 1 3.2 0L21 10v8a3 3 0 0 1-3 3h-3.5v-6a2.5 2.5 0 1 0-5 0v6H6a3 3 0 0 1-3-3Z"/>',
  find: '<circle cx="10.7" cy="10.5" r="7.5"/><path d="m16 16 5 5"/>',
  compass: '<circle cx="12" cy="12" r="9.5"/><path d="m16.5 7.5-2.7 6.3-6.3 2.7 2.7-6.3z"/>',
  person: '<circle cx="12" cy="7.3" r="4.1"/><path d="M4 21c0-4.4 2.8-7 8-7s8 2.6 8 7"/>',
  plus: '<path d="M12 4v16M4 12h16"/>',
  pen: '<path d="m15 5 4 4M4 20l4-1 13-13a3 3 0 0 0-4-4L5 15Z"/>',
  chat: '<path d="M2.5 18.2V8A4.5 4.5 0 0 1 7 3.5h6A4.5 4.5 0 0 1 17.5 8v3a4.5 4.5 0 0 1-4.5 4.5H7Z"/><path d="M21.2 9v12l-4.3-2.1H11M7 9.5h.1M10 9.5h.1M13 9.5h.1"/>',
  comment: '<path d="M3.5 16.1A9.5 8.7 0 1 1 10 20l-7.4 1.8z"/>',
  reply: '<path d="M9.5 5 2.6 11.6l6.9 6.3v-4.3c5 0 8.5 1.4 11.7 6.2C21 12 17.5 8.9 9.5 8.9Z"/>',
  heart: '<path d="M12 21S2.4 15 2.4 8.8C2.4 3 9.6 1 12 6.4 14.4 1 21.6 3 21.6 8.8 21.6 15 12 21 12 21Z"/>',
  save: '<path d="M5 5.3A2.3 2.3 0 0 1 7.3 3h9.4A2.3 2.3 0 0 1 19 5.3v16L12 17l-7 4.3Z"/>',
  bell: '<path d="M18.5 9a6.5 6.5 0 0 0-13 0c0 5-2.5 5-2.5 8.5h18C21 14 18.5 14 18.5 9ZM10 21a3 3 0 0 0 4 0"/>',
  list: '<path d="M4 5h16M4 12h16M4 19h16"/>',
  grid: '<rect x="3" y="3" width="18" height="7" rx="1.5"/><rect x="3" y="14" width="18" height="7" rx="1.5"/>',
  check: '<path d="m4 12 5 5L20 6"/>',
  next: '<path d="m9 5 7 7-7 7"/>',
  back: '<path d="M20 12H4m7-7-7 7 7 7"/>',
  return: '<path d="m15 4-8 8 8 8"/>',
  arrow: '<path d="M4 12h16m-7-7 7 7-7 7"/>',
  send: '<path d="M4 12 12 4l8 8M12 5v15"/>',
  book: '<path d="M12 6c-3-2-7-2-10-1v14c3-1 7-1 10 1 3-2 7-2 10-1V5c-3-1-7-1-10 1v14"/>',
  web: '<rect x="2" y="3.5" width="20" height="14" rx="2"/><path d="M12 18v3m-4 0h8"/>',
  mobile: '<rect x="5.5" y="2" width="13" height="20" rx="3"/><path d="M10.5 19h3"/>',
  multi:
    '<rect x="2" y="4" width="11" height="16" rx="2"/><rect x="16" y="4" width="6" height="16" rx="1.5"/>',
  sun: '<circle cx="12" cy="12" r="4.5"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5M17.5 17.5 19 19M5 19l1.5-1.5m11-11L19 5"/>',
  moon: '<path d="M21 14A9.2 9.2 0 0 1 10 3 9.2 9.2 0 1 0 21 14Z"/>',
  reset: '<path d="M3.7 10a8.5 8.5 0 1 1 1 7M3.7 3.5V10H10"/>',
  lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
  bold: '<path stroke-width="2.7" d="M6 3.5h7a4.2 4.2 0 0 1 0 8.4H6Zm0 8.4h9a4.2 4.2 0 0 1 0 8.4H6Z"/>',
  code: '<path d="m7 6-5 6 5 6m10-12 5 6-5 6M14 3l-4 18"/>',
  globe: '<circle cx="12" cy="12" r="9.5"/><ellipse cx="12" cy="12" rx="4" ry="9.5"/><path d="M2.5 12h19"/>',
};
const icon = (name, size = 20) =>
  `<svg class="ic" aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24">${shapes[name]}</svg>`;
function wordmark(skin) {
  const paths = {
    ion: '<path d="M0 26 9 3h6L6.1 26Zm9.6 0 9-23H24l2.4 11.6L34.5 3H41l-5 23h-6.5l2.7-12.3-8.5 12.2h-2L19 13.6 14.9 26Z"/>',
    pop: '<path d="M3 15C3 6 9 1 19 1s17 6 17 14-7 13-15 13c-3 0-5-.4-7-1L6 30l1-7a11 11 0 0 1-4-8Z"/><path stroke="var(--logo-ink)" fill="none" stroke-width="3.1" stroke-linecap="round" d="m13 10-1 3m13-3-1 3m-11 5q5 5 11 0"/>',
    folio:
      '<g transform="translate(16 15)">' +
      Array.from(
        { length: 10 },
        (_, i) => `<path transform="rotate(${i * 36})" d="M-1.5-1.8 -4-14h8L1.5-1.8Z"/>`
      ).join('') +
      '</g>',
  };
  return `<span class="wordmark"><svg viewBox="0 0 ${skin === 'ion' ? 41 : skin === 'pop' ? 39 : 32} 31" aria-hidden="true">${paths[skin]}</svg><span>${skin === 'folio' ? 'METAR' : 'metar'}</span></span>`;
}
function deviceStatus(ios) {
  return `<div class="statusbar" aria-hidden="true"><b>${ios ? '9:41' : '09:41'}</b><span class="lens"></span><svg width="68" height="13" viewBox="0 0 68 13" fill="currentColor"><path d="M1 8h3v4H1zm5-2h3v6H6zm5-2h3v8h-3zm5-3h3v11h-3Z"/><path d="M23 4a12 12 0 0 1 16 0l-1.8 2a9.3 9.3 0 0 0-12.4 0zM26 7a7.6 7.6 0 0 1 10 0l-1.7 2a5.4 5.4 0 0 0-6.6 0zM29 10a3.1 3.1 0 0 1 4 0l-2 2.4Z"/><rect x="44" y="1.6" width="21" height="10" rx="2.6" fill="none" stroke="currentColor" opacity=".6"/><rect x="46" y="3.6" width="17" height="6" rx="1.3"/><path d="M66.6 5h1.4v3h-1.4Z"/></svg></div>`;
}
