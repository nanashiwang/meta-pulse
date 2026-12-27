// The Answer row is authoritative. Tags, votes and reply counts cannot infer intent.
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.MetarIntents = api;
})(typeof window === 'undefined' ? globalThis : window, function () {
  'use strict';
  const labels = {
    discussion: ['讨论', 'Discussion'],
    help: ['求助', 'Help'],
    tutorial: ['教程', 'Tutorial'],
    resource: ['资源', 'Resource'],
    project: ['项目', 'Project'],
    poll: ['投票', 'Poll'],
  };
  const kinds = Object.freeze(Object.keys(labels));
  const known = (value) => kinds.includes(value);
  const kind = (question) => (known(question?.metar_kind) ? question.metar_kind : '');
  const label = (value, english = false) => (known(value) ? labels[value][english ? 1 : 0] : '');

  function solved(question) {
    const id = question?.accepted_answer_id;
    return typeof id === 'string' ? /^[1-9]\d*$/.test(id) : Number.isSafeInteger(id) && id > 0;
  }

  function thumbnail(question) {
    const path = question?.metar_thumbnail;
    return typeof path === 'string' &&
      /^\/uploads\/post\/[a-z0-9_-]{1,128}\.(?:png|jpe?g|webp|gif|avif)$/i.test(path)
      ? path
      : '';
  }

  // Spread into the listing query without replacing its tag, order or pagination.
  function filter(value, unsolved = false) {
    if (unsolved === true || unsolved === 1 || unsolved === '1')
      return { metar_kind: 'help', unsolved: '1' };
    return known(value) ? { metar_kind: value } : {};
  }
  return Object.freeze({ kinds, kind, label, solved, thumbnail, filter });
});
