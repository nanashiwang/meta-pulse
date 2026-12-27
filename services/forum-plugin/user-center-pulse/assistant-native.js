/* Read-only helpers for Answer 1.7.1. No session, prompt, draft, telemetry or remote model client. */
const plain = value => typeof value === 'string' ? value.replace(/\s+/g, ' ').trim() : '';
const clip = (value, length) => {
  const chars = Array.from(value);
  return chars.length > length ? chars.slice(0, length).join('') + '…' : value;
};
const translate = english => (zh, en) => english ? en : zh;
const fold = value => value.normalize('NFKC').toLowerCase();
const safeID = id => (typeof id === 'string' || Number.isSafeInteger(id)) && /^[a-z0-9]{1,40}$/i.test(id) && !/^(?:0|add|ask|edit|linked)$/i.test(id);
const secret = /(?:\b(?:sk|ghp|github_pat|xox[baprs])[-_][\w-]{10,}|\bAKIA[A-Z0-9]{16}\b|\beyJ[\w-]+\.[\w-]+\.[\w-]+|\bbearer\s+\S{6,}|-----BEGIN [\w ]*PRIVATE KEY-----|(?:api[-_ ]?key|(?:access[-_ ]?|auth[-_ ]?)?token|password|passwd|secret|cookie|authorization|密码|密钥|令牌)["']?\s*[:=]\s*["']?[^\s"']{4,}|:\/\/[^\s\/:@]+:[^\s\/@]+@)/i;
const contact = /(?:[\w.+-]{1,64}@[\w.-]{1,255}\.[a-z]{2,}|\b1[3-9]\d{9}\b|\b[1-9]\d{5}(?:19|20)\d{9}[\dX]\b)/i;
const sensitive = value => secret.test(value) || contact.test(value);

export function privacyWarnings(source, english) {
  const t = translate(english), warnings = [];
  if (secret.test(source)) warnings.push(t('可能包含密钥、密码或登录凭据。请删除或替换后再发布。', 'Possible key, password or session credential. Remove or replace it before posting.'));
  if (contact.test(source)) warnings.push(t('可能包含邮箱、手机号或证件号。请先隐去个人信息。', 'Possible email, phone or ID number. Redact personal details before posting.'));
  return warnings;
}

// Only quote complete source fragments. Each item keeps its paragraph for navigation.
export function excerpts(blocks, limit = 3) {
  const candidates = [], seen = new Set();
  for (const [index, raw] of blocks.entries()) {
    const body = plain(raw);
    if (!body || sensitive(body) || /^https?:\/\/\S+$/i.test(body)) continue;
    const sentences = body.match(/[^。！？!?]+[。！？!?]?/g) || [];
    let position = 0;
    for (const sentence of sentences.flatMap(line => line.split(/(?<=\.)\s+(?=[A-Z0-9])/))) {
      const value = plain(sentence);
      if (value.length < 9 || seen.has(value)) continue;
      seen.add(value);
      let weight = position++ === 0 ? 2 : 0;
      if (/结论|关键|建议|注意|原因|解决|首先|最后|结果|总结|步骤|because|solution|important|result|recommend|first|finally|instead|therefore/i.test(value)) weight += 4;
      if (/\d|必须|避免|不要|需要|should|must|avoid/i.test(value)) weight += 2;
      if (value.length > 220) weight--;
      candidates.push({ index, text: clip(value, 172), weight });
      if (candidates.length >= 400) break;
    }
    if (candidates.length >= 400) break;
  }
  const first = candidates.shift();
  const priority = candidates.sort((a, b) => b.weight - a.weight);
  const points = [], paragraphs = new Set([first?.index]);
  for (const item of priority) {
    if (paragraphs.has(item.index)) continue;
    points.push(item); paragraphs.add(item.index);
    if (points.length === limit) break;
  }
  if (points.length < limit) for (const item of priority) {
    if (!points.includes(item)) points.push(item);
    if (points.length === limit) break;
  }
  return { first, points: points.sort((a, b) => a.index - b.index) };
}

function languageOf(code) {
  if (/^\s*[[{]/.test(code)) return 'json';
  if (/^(?:from \S+ import|def |import \w+\s*$|print\()/m.test(code)) return 'python';
  if (/^\s*(?:curl |#!\/bin\/|\$ )/m.test(code)) return 'bash';
  if (/^\s*(?:const |let |function |console\.)/m.test(code)) return 'javascript';
  return 'text';
}

export function codeHints(source, english, language = '') {
  const t = translate(english), hints = [];
  if (!source.trim()) return hints;
  if (language === 'json' || (!language && languageOf(source) === 'json')) {
    try { JSON.parse(source); hints.push(t('JSON 语法有效，未校验字段含义。', 'Valid JSON syntax; fields not validated.')); }
    catch (_) { hints.push(t('不是完整的 JSON。检查双引号、尾逗号和括号。', 'Not complete JSON. Check double quotes, commas and brackets.')); }
  }
  if (/\b429\b|rate.?limit/i.test(source)) hints.push(t('429：记录并发和等待提示，先降低请求频率。', '429: Note concurrency and wait hints. Reduce request rate.'));
  if (/\b401\b|unauthorized/i.test(source)) hints.push(t('401：检查运行环境是否读到凭据，不要公开凭据本身。', '401: Check that credentials were loaded. Never post them.'));
  if (/timeout|timed out|超时/i.test(source)) hints.push(t('超时：区分连接失败、等待首段与读取中断。', 'Timeout: Distinguish connection, first-byte and read timeouts.'));
  if (/ModuleNotFoundError|Cannot find module/i.test(source)) hints.push(t('模块缺失：对照运行环境与安装依赖的环境。', 'Missing module: Compare the runtime and installation environments.'));
  if (/TypeError|ReferenceError/i.test(source)) hints.push(t('从堆栈里自己项目的首个调用点检查变量类型与定义。', 'Check variable types and definitions at the first stack frame in your project.'));
  return hints;
}

export function draftCodeTips(body, english) {
  const t = translate(english), tips = new Set();
  let block = null;
  for (const line of body.split('\n')) {
    const mark = line.match(/^ {0,3}(`{3,}|~{3,})\s*([\w+-]*)\s*$/);
    if (!block && mark) { block = { fence: mark[1], lang: mark[2].toLowerCase(), rows: [] }; continue; }
    if (!block) continue;
    if (mark && !mark[2] && mark[1][0] === block.fence[0] && mark[1].length >= block.fence.length) {
      const code = block.rows.join('\n');
      if (!block.lang) tips.add(t(`在代码块开头标注语言，例如 ${languageOf(code)}。`, `Add a language to the opening fence, e.g. ${languageOf(code)}.`));
      codeHints(code, english, block.lang).forEach(hint => tips.add(hint));
      block = null;
    } else block.rows.push(line);
  }
  if (block) tips.add(t(`代码块未闭合，请另起一行补上 ${block.fence.slice(0, 10)}。`, `Unclosed code block. End it on its own line with ${block.fence.slice(0, 10)}.`));
  if (!/^(?: {0,3})(?:`{3,}|~{3,})/m.test(body)) {
    if (languageOf(body) !== 'text') tips.add(t('用三个反引号包住代码并标注语言，保留缩进。', 'Use triple backticks and a language identifier to preserve indentation.'));
    codeHints(body, english).forEach(hint => tips.add(hint));
  }
  return [...tips].slice(0, 5);
}

export function suggestTitle(body, english) {
  if (sensitive(body)) return '';
  const prose = body.replace(/^(?: {0,3})(`{3,}|~{3,})[\s\S]*?(?:^ {0,3}\1\s*$|$(?![\s\S]))/gm, ' ')
    .replace(/!?\[([^\]]*)\]\([^)]+\)|https?:\/\/\S+|<[^>]*>/gi, '$1');
  const lines = prose.split(/[\n。！？!?]/).map(line => plain(line.replace(/^[\s#>*+-]+|[*_`]/g, '')))
    .filter(line => line.length >= 6 && !/^(?:import |from |const |let |def |\{|\/\/|\$ |curl )/.test(line));
  const main = lines.find(line => /失败|报错|超时|无法|遇到|教程|对比|经验|error|fails?|timeout|\b[45]\d\d\b/i.test(line)) || lines[0];
  if (!main) return '';
  const subject = main.replace(/^(?:请问(?:一下)?|我想问一下|大家好|求助|hello|hi)[\s,，:：]*/i, '');
  if (subject.length < 5) return '';
  return clip(subject, english ? 84 : 46);
}

const fillers = new Set('with from have when this that your which what cannot help how using used the and for why are can was error issue problem api model'.split(' '));
function keywords(source) {
  const words = new Set();
  for (const word of fold(source).match(/[a-z0-9]+(?:[._-][a-z0-9]+)*|[\u3400-\u9fff]+/g) || []) {
    if (/^[a-z0-9]/.test(word)) {
      if (word.length > 1 && word.length < 42 && !fillers.has(word)) words.add(word);
    } else for (const run of word.split(/请问|使用|如何|出现|请求|问题|时候|报错|模型|错误|返回|接口|一直|怎么|为什么|[是我有的了后时在和与吗呢会用]/)) {
      for (let i = 0; i < run.length - 1; i++) words.add(run.slice(i, i + 2));
    }
    if (words.size > 180) break;
  }
  return words;
}

function publicCandidate(row) {
  if (!safeID(row?.id) || !plain(row.title) || row.title.length > 500 || sensitive(row.title) ||
    (row.show !== undefined && ![1, '1', true].includes(row.show)) ||
    (row.status !== undefined && ![1, 2, '1', '2', 'available', 'closed'].includes(row.status)) ||
    row.hidden || row.deleted || row.is_hidden || row.is_deleted || row.is_private || row.is_public === false) return null;
  const tags = (Array.isArray(row.tags) ? row.tags : []).map(tag => plain(tag?.display_name) || plain(tag?.slug_name) || plain(tag))
    .filter(tag => tag && tag.length <= 64 && !sensitive(tag)).slice(0, 10);
  const description = plain(row.description).slice(0, 480);
  return { id: String(row.id), title: plain(row.title), description: sensitive(description) ? '' : description, tags };
}

export function relatedPosts(rows, title, body, currentID = '') {
  const lead = keywords(title), more = keywords(body.slice(0, 1800));
  const hints = [
    ['429', '限流', 'rate limit'], ['401', '鉴权', 'unauthorized'], ['超时', 'timeout', 'timed out'],
    ['流式', 'streaming', 'sse'], ['缓存', 'cache'], ['延迟', 'latency'], ['登录', '登陆', 'login'],
  ];
  const prompt = fold(`${title} ${body.slice(0, 1800)}`);
  if (!lead.size && !more.size) {
    for (const term of ['api', 'model', '模型']) if (prompt.includes(term)) lead.add(term);
  }
  for (const group of hints) if (group.some(term => prompt.includes(term))) {
    for (const term of group) for (const word of keywords(term)) more.add(word);
  }
  const items = [], ids = new Set([String(currentID)]), tagScores = new Map();
  for (const row of rows) {
    const item = publicCandidate(row);
    if (!item || ids.has(item.id)) continue;
    ids.add(item.id);
    let score = 0;
    const terms = new Set();
    for (const [part, weight] of [[item.title, 4], [item.tags.join(' '), 3], [item.description, 1]]) {
      const termsInPart = keywords(part);
      for (const word of ['api', 'model', '模型']) if (lead.has(word) && fold(part).includes(word)) termsInPart.add(word);
      for (const term of termsInPart) {
        if (terms.has(term) || (!lead.has(term) && !more.has(term))) continue;
        score += weight * (lead.has(term) ? 3 : 1) + (/^\d{3}$/.test(term) ? 5 : 0);
        terms.add(term);
      }
    }
    if (score < 3) continue;
    const matches = [...terms].slice(0, 4);
    items.push({ id: item.id, title: item.title, matches, score });
    for (const tag of item.tags) {
      const direct = [...keywords(tag)].some(word => lead.has(word) || more.has(word));
      tagScores.set(tag, (tagScores.get(tag) || 0) + score * (direct ? 3 : 1));
    }
  }
  return { posts: items.sort((a, b) => b.score - a.score).slice(0, 4),
    tags: [...tagScores].sort((a, b) => b[1] - a[1]).slice(0, 4).map(entry => entry[0]) };
}

async function readLists(host, signal) {
  const lists = await Promise.allSettled(['newest', 'hot'].map(async order => {
    const response = await host.fetch(`/answer/api/v1/question/page?page=1&page_size=50&order=${order}`, {
      credentials: 'omit', redirect: 'error', referrerPolicy: 'no-referrer', cache: 'no-store', signal,
      headers: { Accept: 'application/json' },
    });
    if (!response.ok) throw new Error('List unavailable');
    const payload = await response.json();
    if (!Array.isArray(payload?.data?.list)) throw new Error('Invalid list');
    return payload.data.list.slice(0, 50).map(publicCandidate).filter(Boolean);
  }));
  return { rows: lists.flatMap(list => list.status === 'fulfilled' ? list.value : []), failures: lists.filter(list => list.status === 'rejected').length };
}

function make(doc, name, value, className) {
  const el = doc.createElement(name);
  if (value !== undefined) el.textContent = value;
  if (className) el.className = className;
  if (name === 'button') el.type = 'button';
  return el;
}

const skipped = 'script,style,template,svg,button,textarea,select,input,[hidden],[aria-hidden="true"],.d-none,.visually-hidden,.copy-code-button';
function originalText(node) {
  // Read text nodes without serializing, parsing, cloning media or fetching links.
  const chunks = [];
  const pending = [node];
  while (pending.length) {
    const part = pending.pop();
    if (part.nodeType === 3) chunks.push(part.nodeValue);
    if (part.nodeType !== 1 || part.matches(skipped)) continue;
    if (part.tagName === 'BR') chunks.push('\n');
    for (let child = part.lastChild; child; child = child.previousSibling) pending.push(child);
  }
  return chunks.join('');
}
function readArticle(article) {
  const prose = [], headings = [], samples = [];
  let chars = 0;
  for (const node of article.querySelectorAll('h1,h2,h3,h4,h5,h6,p,li,pre,blockquote,dd')) {
    if (node.closest(skipped) || node.parentElement?.closest('pre,li') || (node.tagName === 'BLOCKQUOTE' && node.querySelector('p'))) continue;
    if (node.matches('pre')) {
      const code = node.querySelector('code') || node;
      const language = code.className.match(/(?:lang(?:uage)?-)([\w+-]+)/i)?.[1] || '';
      samples.push({ node, body: originalText(code), language: language.toLowerCase() });
    } else {
      const value = plain(originalText(node));
      if (!value || sensitive(value)) continue;
      if (/^H[1-6]$/.test(node.tagName)) headings.push({ node, text: clip(value, 90) });
      else { prose.push({ node, text: value }); chars += value.length; }
    }
  }
  if (!prose.length && !headings.length && !samples.length) {
    const body = plain(originalText(article));
    if (body && !sensitive(body)) { prose.push({ node: article, text: body }); chars = body.length; }
  }
  return { prose, headings, samples, chars };
}

// Split the eligible prose without dropping paragraph endings or splitting a surrogate pair.
export function summaryParts(source, limit) {
  if (!Number.isSafeInteger(limit) || limit < 2) throw new RangeError('Invalid segment size');
  const parts = [];
  for (let start = 0; start < source.length;) {
    let end = Math.min(start + limit, source.length);
    if (end < source.length) {
      const min = start + Math.floor(limit / 2);
      let boundary = source.lastIndexOf('\n', end - 1);
      if (boundary < min) {
        boundary = end - 1;
        while (boundary >= min && !/[。！？.!?\s]/.test(source[boundary])) boundary--;
      }
      if (boundary >= min) end = boundary + 1;
      else if (end > start + 1 && /[\uD800-\uDBFF]/.test(source[end - 1])) end--;
    }
    parts.push(source.slice(start, end));
    start = end;
  }
  return parts;
}

// This enhancement must never trigger a model download, language fallback or remote inference.
function deviceSummary(reader, article, prose, english) {
  const doc = article.ownerDocument, host = doc.defaultView, t = translate(english);
  const source = prose.map(block => block.text).join('\n');
  if (source.length < 300) return;
  const language = /[\u3400-\u9fff]/.test(source) ? 'zh' : 'en';
  const options = { type: 'key-points', format: 'plain-text', length: 'short',
    expectedInputLanguages: [language], outputLanguage: language };
  const limit = language === 'zh' ? 3000 : 8000;
  const parts = summaryParts(source, limit);
  const control = make(doc, 'button', t('设备端 AI 摘要', 'On-device AI summary'));
  const full = parts.length > 1 ? make(doc, 'button', t('AI 全文要点', 'AI key points · full post')) : null;
  const box = make(doc, 'div', undefined, 'xh-device');
  const status = make(doc, 'p', undefined, 'xh-note');
  const output = make(doc, 'div', undefined, 'xh-generated');
  status.setAttribute('role', 'status'); output.lang = language;
  const actions = make(doc, 'div', undefined, 'xh-device-actions');
  actions.append(control);
  if (full) {
    actions.append(full);
    status.textContent = t(`快速摘要只读前段。全文要点分 ${parts.length} 段处理主帖文字，不含代码、隐藏或疑似敏感段落。`,
      `Quick summary uses the opening. Full post processes ${parts.length} parts, excluding code, hidden or sensitive passages.`);
  }
  box.append(actions, status, output);
  const path = host.location.pathname;
  let closed = false, model = null, controller = null;
  const active = () => !closed && reader.isConnected && article.isConnected && host.location.pathname === path;
  const available = async () => {
    try { return await host.Summarizer?.availability(options) === 'available'; }
    catch (_) { return false; }
  };
  function release() {
    const session = model; model = null;
    try { session?.destroy(); } catch (_) { /* Closed by the browser. */ }
  }
  async function summarize(event) {
    if (!active() || control.disabled) return;
    const entire = event.currentTarget === full;
    const segments = entire ? parts : [parts[0]];
    control.disabled = true;
    if (full) full.disabled = true;
    status.textContent = t('正在本设备上提取要点…', 'Summarizing on this device…');
    try {
      if (!await available() || !active()) throw new Error('Not available');
      controller = new AbortController();
      const { signal } = controller;
      model = await host.Summarizer.create({ ...options, signal });
      if (signal.aborted || !active()) return;
      const results = [];
      for (const [index, section] of segments.entries()) {
        if (segments.length > 1) status.textContent = t(`正在本设备上提取全文要点 · ${index + 1}/${segments.length}`, `On-device key points · ${index + 1}/${segments.length}`);
        const result = await model.summarize(section, { signal });
        if (signal.aborted || !active()) return;
        if (typeof result !== 'string' || !result.trim()) throw new Error('No summary');
        const label = segments.length > 1 ? t(`第 ${index + 1} 段`, `Part ${index + 1}`) + '\n' : '';
        results.push(label + result.trim());
      }
      // Do not present an incomplete set of segments as a full-post summary.
      output.textContent = results.join('\n\n');
      status.textContent = (parts.length > segments.length ? t('仅处理正文前段。', 'First part of the post only. ') : t('主帖文字全文要点。', 'Key points from the full post text. ')) +
        t('设备端 AI 生成，可能有误，请对照下方原文。', 'Generated on device. Check against the excerpts below.');
      control.hidden = true;
      if (full && entire) full.hidden = true;
    } catch (_) {
      if (active()) status.textContent = t('设备端摘要不可用，保留下方原文摘录。', 'On-device summary unavailable. Original excerpts remain below.');
    } finally {
      release(); controller = null;
      if (active()) {
        control.disabled = false;
        if (full) full.disabled = false;
      }
    }
  }
  control.addEventListener('click', summarize);
  full?.addEventListener('click', summarize);
  available().then(ready => {
    if (ready && active()) reader.querySelector('.xh-note').after(box);
  });
  return () => {
    closed = true; control.removeEventListener('click', summarize); full?.removeEventListener('click', summarize);
    controller?.abort(); release(); output.textContent = '';
  };
}

function createReader(article, english) {
  const doc = article.ownerDocument, host = doc.defaultView;
  const t = translate(english), el = (...args) => make(doc, ...args);
  const { prose, headings, samples, chars } = readArticle(article);
  if (chars < 300 && headings.length < 2 && !samples.length) return null;
  const { first, points } = excerpts(prose.map(block => block.text));
  if (!first && !headings.length && !samples.length) return null;
  const reader = el('details', undefined, 'xh-native xh-reader');
  const progress = el('span', '', 'xh-progress');
  progress.setAttribute('aria-hidden', 'true'); // the existing progressbar owns accessible progress
  function updateProgress() {
    const bar = doc.getElementById('metar-reading-progress');
    const value = bar?.getAttribute('aria-valuenow');
    const display = bar && !bar.hidden && value !== null ? `${value}%` : '';
    if (progress.textContent !== display) progress.textContent = display;
  }
  const title = el('summary', t('小衡 · 阅读助手', 'Xiaoheng · Reading guide'));
  title.append(progress);
  reader.append(title, el('p', t('仅摘录本页主帖，不含回答与评论。点击节选或目录回到原文。', 'Extracted from the original post only, not answers or comments. Select a passage or section to jump to it.'), 'xh-note'));
  function jump(item, label) {
    const control = el('button', label, 'xh-jump');
    control.addEventListener('click', () => {
      if (!item.node.isConnected) return;
      const header = Math.max(0, doc.querySelector('#header')?.getBoundingClientRect().bottom || 0);
      if (!item.node.hasAttribute('tabindex')) {
        item.node.setAttribute('tabindex', '-1');
        item.node.addEventListener('blur', () => {
          if (item.node.getAttribute('tabindex') === '-1') item.node.removeAttribute('tabindex');
        }, { once: true });
      }
      item.node.focus({ preventScroll: true });
      host.scrollBy(0, item.node.getBoundingClientRect().top - header - 12);
    });
    return control;
  }
  if (first) {
    reader.append(el('h2', t('提要 · 原文节选', 'Overview · excerpt')), jump(prose[first.index], first.text));
    if (points.length) {
      const list = el('ul');
      for (const point of points) {
        const item = el('li'); item.append(jump(prose[point.index], point.text)); list.append(item);
      }
      reader.append(el('h2', t('重点', 'Key passages')), list);
    }
  }
  // Without Markdown headings, link to evenly spaced passages rather than inventing headings.
  const step = Math.max(1, Math.ceil(prose.length / 6));
  const outline = headings.length ? headings : prose.filter((_, i) => i % step === 0);
  if (outline.length) {
    const nav = el('nav'), name = headings.length ? t('文章目录', 'Contents') : t('段落导航', 'Paragraphs');
    nav.setAttribute('aria-label', name);
    const list = el('ol', undefined, 'xh-outline');
    for (const item of outline) {
      const li = el('li');
      li.append(jump(item, clip(item.text, headings.length ? 90 : 44)));
      list.append(li);
    }
    nav.append(el('h2', name), list); reader.append(nav);
  }
  if (samples.length) {
    reader.append(el('h2', t('代码导读', 'Code guide')), el('p', t('仅本地规则提示，不执行代码。', 'Local hints only. Code is never executed.'), 'xh-note'));
    const list = el('ol', undefined, 'xh-outline');
    for (const sample of samples) {
      const language = sample.language || languageOf(sample.body);
      const lines = sample.body.trimEnd().split('\n').length;
      const li = el('li');
      li.append(jump(sample, `${language} · ${lines} ${t('行', 'lines')}`));
      const warnings = privacyWarnings(sample.body, english);
      const hints = warnings.length ? warnings : codeHints(sample.body, english, language);
      if (hints.length) li.append(el('p', hints.join(' '), 'xh-note'));
      list.append(li);
    }
    const link = el('a', t('打开代码助手', 'Open code helper'));
    link.href = '/knowledge?view=code';
    reader.append(list, link);
  }
  updateProgress();
  const stopAI = deviceSummary(reader, article, prose, english);
  // Request only the same two fixed public lists as the composer. Neither
  // this title nor paragraphs from the current page leave the browser.
  const find = el('button',t('查找相关阅读','Find related reading'));
  const links = el('div',undefined,'xh-related');
  links.setAttribute('role','status');
  let pending, timeout;
  find.addEventListener('click', async () => {
    if (pending || !article.isConnected) return;
    const current = host.location.pathname;
    pending = new AbortController();
    const {signal} = pending;
    timeout = host.setTimeout(()=>pending?.abort(),8000);
    find.disabled = true;
    links.textContent = t('正在匹配公开原帖…','Finding public posts…');
    try {
      const batch = await readLists(host,signal);
      if (!reader.isConnected || host.location.pathname !== current) return;
      const title = doc.querySelector('.questionDetailPage .page-main h1')?.textContent || '';
      const id = current.split('/')[2];
      const {posts} = relatedPosts(batch.rows,title,prose.slice(0,5).map(p=>p.text).join(' '),id);
      links.replaceChildren();
      if (!posts.length) {
        links.textContent = batch.failures ? t('公开列表暂不可用，请重试。','Public lists unavailable. Retry later.') : t('已载入的帖子中暂无相似内容。','No similar posts in the loaded lists.');
        return;
      }
      for (const p of posts) {
        const a = el('a',p.title);
        a.href = '/questions/' + p.id;
        const row = el('p');
        row.append(a,el('span',t('匹配：','Match: ')+p.matches.join(' · '),'xh-match'));
        links.append(row);
      }
    } catch (_) {
      if (reader.isConnected) links.textContent = t('暂时无法加载，请重试。','Unavailable. Retry later.');
    } finally {
      host.clearTimeout(timeout); pending = null; find.disabled = false;
    }
  });
  reader.append(find,links);
  return { node: reader, updateProgress, dispose() {
    pending?.abort(); host.clearTimeout(timeout); stopAI?.(); reader.remove();
  } };

}

function readEditor(wrap, findEditor) {
  const cm = wrap.querySelector('.cm-editor');
  if (cm && findEditor) {
    try {
      const document = findEditor(cm)?.state?.doc;
      if (document) return { value: document.toString(), partial: false };
    } catch (_) { /* Fall back to visible text only, with an explicit warning. */ }
  }
  const area = wrap.querySelector('textarea');
  if (!cm && area) return { value: area.value, partial: false };
  const lines = wrap.querySelectorAll('.cm-content .cm-line');
  return { value: lines.length ? [...lines].map(line => line.textContent).join('\n') : wrap.querySelector('.cm-content')?.textContent || '', partial: true };
}

function createComposer(wrap, questionTitle, currentID, english, findEditor) {
  const doc = wrap.ownerDocument, host = doc.defaultView;
  const t = translate(english), el = (...args) => make(doc, ...args);
  const box = el('section', undefined, 'xh-native xh-composer');
  const warning = el('p', '', 'xh-warning');
  warning.setAttribute('role', 'status');
  const panel = el('details'), controls = el('div', undefined, 'xh-controls');
  const results = el('div', undefined, 'xh-suggestions');
  const note = el('p', t('只在本页检查，不上传草稿、不改写或发布。规则可能漏报，请自行复核。', 'Local checks only. This helper never uploads, edits or publishes drafts. Rules can miss issues; please review.'), 'xh-note');
  panel.append(el('summary', t('小衡 · 写作助手', 'Xiaoheng · Writing guide')), note, results, controls);
  box.append(warning, panel);
  const check = el('button', t('重新检查', 'Check again'));
  const codeLink = el('a', t('代码助手 ↗', 'Code helper ↗'));
  codeLink.href = '/knowledge?view=code'; codeLink.target = '_blank'; codeLink.rel = 'noopener noreferrer';
  controls.append(check, codeLink);
  let batch = null, request = null, timeout = 0, disposed = false;
  async function load() {
    if (!questionTitle || request || disposed) return;
    request = new AbortController();
    const controller = request;
    timeout = host.setTimeout(() => controller.abort(), 8000);
    try { batch = await readLists(host, controller.signal); }
    finally {
      host.clearTimeout(timeout); request = null;
      if (!disposed && wrap.isConnected) refresh();
    }
  }
  function renderRelated(title, body) {
    results.append(el('h2', t('标签与相似问题', 'Tags and related questions')));
    if (!batch || request) {
      results.append(el('p', t('正在读取公开列表…', 'Loading public lists…'), 'xh-note'));
      return;
    }
    if (batch.failures) {
      const retry = el('button', t('重试', 'Retry'));
      retry.addEventListener('click', () => { void load(); refresh(); });
      results.append(el('p', batch.failures === 2 ? t('公开列表暂不可用，无法判断是否有相似问题。', 'Public lists unavailable. Similarity is unknown.') :
        t('部分列表不可用，仅匹配已载入的帖子。', 'Only some public lists loaded.'), 'xh-note'), retry);
      if (batch.failures === 2) return;
    }
    if (!plain(title) && !plain(body)) {
      results.append(el('p', t('先写标题或描述问题，再查看标签和相似原帖。', 'Enter a title or description to see tags and related posts.'), 'xh-note'));
      return;
    }
    const { posts, tags } = relatedPosts(batch.rows, title, body, currentID);
    if (tags.length) {
      results.append(el('p', t('参考原帖标签，请在上方手动选择：', 'Tags used on related posts. Choose manually:')));
      const chips = el('div', undefined, 'xh-tags');
      tags.forEach(tag => chips.append(el('span', tag)));
      results.append(chips);
    }
    if (!posts.length) {
      results.append(el('p', t('已载入的新帖和热门帖中没有相似问题。可补充工具名或错误码。', 'No matches among the loaded new and hot posts. Add a tool name or error code.'), 'xh-note'));
      return;
    }
    results.append(el('p', t('本地匹配公开新帖与热门帖，链接在新标签页打开。', 'Local matches from new and hot public posts. Links open in a new tab.'), 'xh-note'));
    const list = el('ul');
    for (const post of posts) {
      const li = el('li'), link = el('a', post.title);
      link.href = `/questions/${post.id}`; link.target = '_blank'; link.rel = 'noopener noreferrer';
      li.append(link, el('span', `${t('匹配', 'Match')}: ${post.matches.join(' · ')}`, 'xh-match'));
      list.append(li);
    }
    results.append(list);
  }
  function refresh() {
    if (disposed || !wrap.isConnected) return;
    const title = questionTitle?.value || '';
    const { value: body, partial } = readEditor(wrap, findEditor);
    const warnings = privacyWarnings(`${title}\n${body}`, english);
    const message = warnings.join(' ');
    if (warning.textContent !== message) warning.textContent = message;
    warning.hidden = !message;
    if (!panel.open) return;
    results.replaceChildren();
    if (partial) results.append(el('p', t('当前只能检查编辑器可见的部分，其他段落请另行复核。', 'Only visible editor lines are available. Review the rest separately.'), 'xh-note'));
    if (warnings.length) {
      results.append(el('p', t('请先去除敏感信息，再查看建议。', 'Remove sensitive details before requesting suggestions.')));
      return;
    }
    if (questionTitle) {
      const suggestion = suggestTitle(body, english);
      results.append(el('h2', t('标题建议', 'Title suggestion')));
      if (suggestion && suggestion !== plain(title)) results.append(el('p', suggestion, 'xh-title'));
      results.append(el('p', !plain(title) || title.length < 8 ? t('写明使用的工具、操作和具体现象。', 'Name the tool, action and observed symptom.') :
        title.length > 80 ? t('标题较长，可把背景和日志留在正文。', 'Consider moving details and logs into the body.') :
          t('核对标题是否与正文一致，保留关键报错或版本号。', 'Check alignment with the post. Keep key errors or version numbers.'), 'xh-note'));
    }
    const tips = draftCodeTips(body, english);
    if (tips.length || !questionTitle) {
      results.append(el('h2', t('代码与排版', 'Code and formatting')));
      for (const line of tips.length ? tips : [t('引用他人的解决办法时请注明来源；粘贴代码前请移除真实数据。', 'Cite borrowed solutions. Redact real data before sharing code.')]) results.append(el('p', line));
    }
    if (questionTitle) {
      if (!batch && !request) void load();
      renderRelated(title, body);
    }
  }
  panel.addEventListener('toggle', refresh);
  check.addEventListener('click', refresh);
  return { node: box, refresh, dispose() {
    disposed = true;
    request?.abort(); host.clearTimeout(timeout); box.remove();
  } };
}

// The host already owns reading-progress.js. Subscribe to its percentage rather than measuring a second scroll range.
const installations = new WeakMap();
export function installAssistantNative({ getLanguage, onLanguageChanged, findEditor } = {}, host = window) {
  if (installations.has(host)) return installations.get(host);
  const doc = host.document;
  let path = '', english = false, disposed = false, suspended = false, frame = 0, debounce = 0;
  let article = null, reader = null, dirty = false;
  const composers = new Map();
  function clear() {
    reader?.dispose(); reader = article = null;
    composers.forEach(composer => composer.dispose()); composers.clear();
    host.clearTimeout(debounce);
  }
  function refreshSoon() {
    host.clearTimeout(debounce);
    debounce = host.setTimeout(() => composers.forEach(composer => composer.refresh()), 300);
  }
  function input(event) {
    if (event.target.closest?.('.page-main form input#title,.page-main form .md-editor-wrap')) refreshSoon();
  }
  function update() {
    frame = 0;
    if (disposed || suspended) return;
    const nextLanguage = /^en(?:\b|_)/i.test(getLanguage?.() || doc.documentElement.lang);
    if (nextLanguage !== english || path !== host.location.pathname) {
      clear(); english = nextLanguage; path = host.location.pathname;
    }
    const edit = path.match(/^\/posts\/([a-z0-9]+)(?:\/[a-z0-9]+)?\/edit\/?$/i);
    const ask = /^\/questions\/(?:ask|add)\/?$/.test(path);
    const id = path.match(/^\/questions\/([a-z0-9]+)(?:\/|$)/i)?.[1];
    const detail = safeID(id);
    if (!detail && !ask && !edit) return;
    const heading = detail ? doc.querySelector('.questionDetailPage .page-main h1') : null;
    const next = heading?.parentElement?.querySelector('article.fmt') || null;
    if (next !== article || dirty || (reader && !reader.node.isConnected)) {
      const expanded = reader?.node.open && next === article;
      reader?.dispose(); article = next; dirty = false;
      reader = article ? createReader(article, english) : null;
      if (reader) {
        const anchor = article.closest('.img-viewer') || article;
        if (expanded) reader.node.open = true;
        anchor.before(reader.node);
      }
    }
    reader?.updateProgress();
    const current = new Set();
    for (const wrap of doc.querySelectorAll('.page-main form .md-editor-wrap')) {
      if (wrap.closest('article,.modal,.xh-native')) continue;
      const form = wrap.closest('form');
      const title = form.querySelector('.md-editor-wrap') === wrap ? form.querySelector('input#title') : null;
      current.add(wrap);
      const saved = composers.get(wrap);
      if (saved?.node.isConnected && title === saved.title) continue;
      saved?.dispose();
      const composer = createComposer(wrap, title, edit?.[1] || id, english, findEditor);
      composers.set(wrap, { ...composer, title });
      wrap.after(composer.node);
      composer.refresh();
    }
    for (const [wrap, composer] of composers) {
      if (!current.has(wrap)) { composer.dispose(); composers.delete(wrap); }
    }
  }
  function schedule() {
    if (!frame && !disposed && !suspended) frame = host.requestAnimationFrame(update);
  }
  function suspend() {
    suspended = true;
    host.cancelAnimationFrame(frame); frame = 0;
    clear();
  }
  function resume() { suspended = false; schedule(); }
  const observer = new host.MutationObserver(records => {
    if (suspended || disposed) return;
    if (reader && (!article.isConnected || !reader.node.isConnected)) {
      reader.dispose(); reader = article = null;
    }
    let changed = false;
    for (const record of records) {
      const target = record.target.nodeType === 3 ? record.target.parentElement : record.target;
      if (!target || target.closest?.('.xh-native')) continue;
      if (target.id === 'metar-reading-progress') { reader?.updateProgress(); continue; }
      if (record.type === 'attributes' && record.attributeName !== 'lang') {
        if (record.attributeName === 'hidden' && article && (article.contains(target) || target.contains(article))) dirty = changed = true;
        continue;
      }
      if (target.closest?.('.md-editor-wrap')) {
        refreshSoon();
        if (composers.has(target.closest('.md-editor-wrap'))) continue;
      }
      if (article?.contains(target)) dirty = true;
      changed = true;
    }
    if (changed) schedule();
  });
  observer.observe(doc.documentElement, { childList: true, subtree: true, characterData: true, attributes: true,
    attributeFilter: ['lang', 'aria-valuenow', 'hidden'] });
  const unsubscribe = onLanguageChanged?.(schedule);
  doc.addEventListener('input', input, true);
  host.addEventListener('popstate', schedule);
  host.addEventListener('pagehide', suspend);
  host.addEventListener('pageshow', resume);
  function dispose() {
    if (disposed) return;
    disposed = true;
    observer.disconnect(); host.cancelAnimationFrame(frame);
    if (typeof unsubscribe === 'function') unsubscribe();
    doc.removeEventListener('input', input, true);
    host.removeEventListener('popstate', schedule); host.removeEventListener('pageshow', resume);
    host.removeEventListener('pagehide', suspend);
    clear(); installations.delete(host);
  }
  installations.set(host, dispose);
  schedule();
  return dispose;
}
