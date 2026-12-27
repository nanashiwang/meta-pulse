/* Local matching uses fixed public lists. Only an explicit forum search may put a checked query in a URL. */
(function (root, factory) {
  'use strict';
  const api = factory(root?.MetarIntents);
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.MetarKnowledgeV2 = Object.freeze({ page: api.page, mount: api.mount });
})(typeof window === 'undefined' ? null : window, function (intents) {
  'use strict';
  const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
  const text = value => typeof value === 'string' ? value.replace(/\s+/g, ' ').trim() : '';
  const short = (value, limit) => Array.from(value).length > limit ? Array.from(value).slice(0, limit).join('') + '…' : value;
  const tr = english => (zh, en) => english ? en : zh;
  const href = post => `/questions/${post.id}`;
  const lower = value => value.normalize('NFKC').toLowerCase();
  const secret = /(?:\b(?:sk|ghp|github_pat|xox[baprs])[-_][\w-]{10,}|\bAKIA[A-Z0-9]{16}\b|\beyJ[\w-]+\.[\w-]+\.[\w-]+|\bbearer\s+\S{6,}|-----BEGIN [\w ]*PRIVATE KEY-----|(?:api[-_ ]?key|(?:access[-_ ]?|auth[-_ ]?)?token|password|passwd|secret|cookie|authorization|密码|密钥|令牌)["']?\s*[:=]\s*["']?[^\s"']{4,}|:\/\/[^\s\/:@]+:[^\s\/@]+@)/i;
  const contact = /(?:[\w.+-]{1,64}@[\w.-]{1,255}\.[a-z]{2,}|\b1[3-9]\d{9}\b|\b[1-9]\d{5}(?:19|20)\d{9}[\dX]\b)/i;
  const privateText = value => secret.test(value) || contact.test(value);
  const PAGE_SIZE = 50;
  const MAX_PAGES = 5;

  // Check all of the input before building any URL. Never truncate a sensitive tail or reuse an earlier query.
  function forumSearch(value, english) {
    const t = tr(english), q = value.trim();
    if (!q) return { error: t('请输入要在论坛搜索的问题。', 'Enter a question to search the forum.') };
    if (Array.from(q).length > 60) return { error: t('论坛搜索最多 60 个字符。请缩短问题，或继续在本页查找。', 'Forum search accepts up to 60 characters. Shorten the question or search locally.') };
    const checked = lower(q);
    const identifier = /(?:@|https?:\/\/|www\.|%[\da-f]{2}|[\p{Cc}\p{Cf}]|\b(?:\d{1,3}\.){3}\d{1,3}\b|(?:\d[ ().+-]*){9,}|(?:手机|电话|微信|住址|邮箱|身份证|qq号)\s*[:=：是]|\b(?=[a-z0-9_-]*\d)(?=[a-z0-9_-]*[a-z])[a-z0-9_-]{28,}\b)/u;
    const credential = /(?:(?:api[-_ ]?key|token|secret|password|passwd|cookie|authorization|密钥|密码|令牌|验证码|私钥|口令)["']?\s*(?:[:=]|是)|(?:bearer|basic)\s+\S+|(?:sk|ghp|github_pat|xox[baprs])[-_][\w-]{4,}|(?:api[-_ ]?key|password|token|密钥|密码)\s+[a-z0-9_-]{8,})/i;
    if (privateText(checked) || identifier.test(checked) || credential.test(checked)) {
      return { error: t('可能包含隐私信息、凭据或链接，未发送。请先移除再搜索。', 'Possible private information, credentials or links. Nothing sent. Remove them first.') };
    }
    return { url: '/search?' + new URLSearchParams({ q }) };
  }

  function openHelp(row) {
    if (row.metar_kind !== 'help') return false;
    if (intents?.solved) return !intents.solved(row);
    const id = row.accepted_answer_id;
    return !(typeof id === 'string' ? /^[1-9]\d*$/.test(id) : Number.isSafeInteger(id) && id > 0);
  }

  // v1.7.1: show=1 and status=1/2 (available/closed). Older public lists can omit these fields.
  function publicPost(row) {
    if (!row || (row.show !== undefined && ![1, '1', true].includes(row.show)) ||
        (row.status !== undefined && ![1, 2, '1', '2', 'available', 'closed'].includes(row.status)) ||
        row.hidden || row.deleted || row.is_hidden || row.is_deleted || row.is_private || row.is_public === false) return null;
    const rawID = row.id ?? row.question_id;
    if (typeof rawID !== 'string' && !Number.isSafeInteger(rawID)) return null;
    const id = String(rawID);
    const title = text(row.title);
    if (!/^[a-z0-9]{1,40}$/i.test(id) || /^(?:0|ask|add|edit|linked)$/i.test(id) || !title || title.length > 500 || privateText(title)) return null;
    const description = text(row.description).slice(0, 600);
    const tags = [...new Set((Array.isArray(row.tags) ? row.tags : []).map(tag =>
      text(tag?.display_name) || text(tag?.slug_name) || text(tag)).filter(name => name && name.length <= 64 && !privateText(name)))].slice(0, 10);
    const timestamp = Number(row.created_at);
    const ms = timestamp < 1e12 ? timestamp * 1000 : timestamp;
    const count = /^\d+$/.test(String(row.answer_count)) ? Number(row.answer_count) : null;
    return { id, title, tags, description: privateText(description) ? '' : description,
      created: ms > 0 && ms < 8.64e15 - ZONE ? ms : 0, answers: Number.isSafeInteger(count) ? count : null,
      needsHelp: openHelp(row), ai: row.contains_ai_generated === true };
  }

  function mergePages(pages) {
    const ids = new Map();
    for (const page of pages) for (const post of page) {
      if (!ids.has(post.id)) ids.set(post.id, post);
    }
    return [...ids.values()];
  }

  const concepts = [
    ['限流', '频率限制', '请求过多', '请求太多', 'rate limit', 'rate limits', 'rate limiting', 'rate limited', 'too many requests', '429'],
    ['超时', 'timeout', 'timed out', '请求超时', '504'],
    ['认证', '鉴权', '未授权', 'unauthorized', 'authentication', '401'],
    ['无权限', '没有权限', 'forbidden', '403'],
    ['密钥', '秘钥', 'api key', 'api_key', 'apikey'], ['流式', 'streaming', 'stream', 'sse'],
    ['延迟', '响应慢', '速度慢', 'latency', 'slow'], ['断开', '中断', '断流', 'disconnect', 'disconnects', 'connection lost'],
    ['缓存', 'cache', 'caching'], ['花费', '价格', '费用', '成本', '计费', 'cost', 'pricing'],
    ['图像生成', '生成图片', '画图', '生图', '绘图', 'image generation'], ['向量', 'embedding', 'embeddings'],
    ['接入', '配置', 'integration', 'setup', 'configure'], ['注册', 'register', 'sign up'],
    ['登录', '登陆', 'login', 'sign in'], ['绑定', 'binding', 'link account'], ['签到', 'check-in', 'check in'],
  ];
  const stop = new Set('the and for but can could would should why how what when with using use from does have into about there this that are getting get not please help fix error errors issue problem question my me is it an to of in on do at as or you we any'.split(' '));
  const generic = new Set(['api', '模型', '问题', '报错', '错误', '请求', '使用', '接口', '社区', '进行', '调用', '服务', '返回', '出现', 'model', 'request', 'code']);
  const chineseFiller = /请问|一下|有人|知道|怎么(?:办|样)?|如何|为什么|为啥|什么|能不能|可以|有没有|需要|应该|帮忙|解决|遇到|一直|突然|时候|导致|但是|最近|还是|不了|不能|我的|想要|想问|这样|这种|请教|哪里|哪个|[的了啊吗呢呀我在是用和与后时还把会有要就都很总给能该去]/g;
  const latin = /[a-z0-9]+(?:[._+-][a-z0-9]+)*/g;
  function hasTerm(field, term) {
    if (!/^[a-z0-9]/.test(term)) return field.includes(term);
    // A code such as 401 must not match a longer number or a model identifier.
    let offset = field.indexOf(term);
    while (offset >= 0) {
      if (!/[a-z0-9]/.test(field.charAt(offset - 1) + field.charAt(offset + term.length))) return true;
      offset = field.indexOf(term, offset + 1);
    }
    return false;
  }

  function queryTerms(input) {
    const query = lower(input.slice(0, 240));
    const found = concepts.filter(group => group.some(term => hasTerm(query, term)));
    const known = new Set(found.flat());
    const terms = new Set((query.match(latin) || []).filter(term => term.length > 1 && !stop.has(term)));
    for (const run of query.replace(chineseFiller, ' ').match(/[\u3400-\u9fff]{2,}/g) || []) {
      if (run.length <= 8) terms.add(run);
      for (let i = 0; i + 1 < run.length; i++) terms.add(run.slice(i, i + 2));
    }
    const others = [...terms].filter(term => !known.has(term) && !generic.has(term));
    const groups = found.concat(others.map(term => [term]));
    if (!groups.length) for (const term of terms) if (generic.has(term)) groups.push([term]);
    return groups.slice(0, 32);
  }

  function searchPosts(posts, input) {
    const groups = queryTerms(input);
    const codes = lower(input).match(/\b[45]\d\d\b/g) || [];
    const requiredCodes = codes.map(code => concepts.find(words => words.includes(code)) || [code]);
    const results = [];
    for (const post of posts) {
      const fields = [post.title, post.tags.join(' '), post.description].map(lower);
      const evidence = [];
      let score = 0;
      for (const group of groups) {
        for (let i = 0; i < fields.length; i++) {
          const term = group.find(word => hasTerm(fields[i], word));
          if (!term) continue;
          evidence.push({ term, field: i });
          score += [6, 5, 3][i] + (group.length > 1 ? 3 : 0) + Math.min(4, term.length - 2);
          break;
        }
      }
      if (!score || (requiredCodes.length && !requiredCodes.some(group =>
        fields.some(field => group.some(word => hasTerm(field, word)))))) continue;
      // Don't promote a single incidental bigram from a long description.
      if (groups.length > 2 && evidence.length === 1 && score < 8 && !codes.length) continue;
      results.push({ post, evidence, score });
    }
    return results.sort((a, b) => b.score - a.score || b.post.created - a.post.created);
  }

  function topTags(posts, limit) {
    const counts = new Map();
    for (const post of posts) for (const tag of post.tags) counts.set(tag, (counts.get(tag) || 0) + 1);
    return [...counts].sort((a, b) => b[1] - a[1]).slice(0, limit);
  }

  function collections(posts, t) {
    const groups = [{ label: t('全部', 'All'), posts }];
    for (const [label, re] of [
      [t('接入与排错', 'Integration & errors'), /接入|超时|报错|排错|限流|鉴权|api\b|sdk|timeout|\b[45]\d\d\b|error/i],
      [t('编程实践', 'Coding'), /编程|代码|开发|脚本|coding|python|codex|javascript|typescript|github|编译/i],
      [t('模型与评测', 'Models & reviews'), /模型|评测|横评|对比|延迟|推理|model|benchmark|gpt|claude|gemini|deepseek/i],
      [t('图像与视频', 'Images & video'), /图像|画图|生图|视频|绘画|图片|image|video|绘图/i],
      [t('社区使用', 'Community help'), /论坛|签到|账号|登录|发帖|绑定|社区|account|login|community/i],
    ]) {
      const members = posts.filter(post => re.test([post.title, ...post.tags, post.description].join(' ')));
      if (members.length) groups.push({ label, posts: members });
    }
    for (const [tag] of topTags(posts, 4)) groups.push({ label: `#${tag}`, posts: posts.filter(post => post.tags.includes(tag)) });
    return groups;
  }

  const DAY = 86400000, ZONE = 8 * 3600000;
  const date = ms => new Date(ms + ZONE).toISOString().slice(0, 10);
  const md = value => value.replace(/([\\`*_{}\[\]()<>#!|~@&])/g, '\\$1');
  function reportWindow(posts, now) {
    const start = Math.floor((now + ZONE) / DAY) * DAY - ZONE - 6 * DAY;
    const items = posts.filter(post => post.created >= start && post.created <= now)
      .sort((a, b) => (b.answers ?? -1) - (a.answers ?? -1) || b.created - a.created);
    const period = `${date(start)} – ${date(now)} · UTC+8`;
    const help = items.filter(post => post.needsHelp).sort((a, b) => b.created - a.created);
    const zero = items.filter(post => post.answers === 0);
    return { items, period, help, zero };
  }
  function weekly(posts, now, english, origin = '') {
    const t = tr(english);
    const { items, period, help, zero } = reportWindow(posts, now);
    if (!items.length) return { items, period, help, zero, draft: '' };
    const answered = items.filter(post => post.answers > 0);
    const tags = topTags(items, 5).map(([name, count]) => `${md(name)} (${count})`).join(' · ');
    const lines = [`# ${t('社区周报 · 草稿', 'Community weekly · draft')}`, period, '',
      t(`从 ${posts.length} 篇已载入的公开帖子中找到 ${items.length} 篇新帖，其中 ${answered.length} 篇有回答，${zero.length} 篇零回答。另有 ${help.length} 篇明确标为求助且未采纳回答，可能与前两项重叠。仅为样本，不是全站统计。`,
        `Public posts loaded: ${posts.length}. Published in this window: ${items.length}. Answered: ${answered.length}. Zero answers: ${zero.length}. Explicit help requests without an accepted answer: ${help.length} (may overlap). Sample only, not site totals.`)];
    if (tags) lines.push('', `${t('常见标签', 'Frequent tags')}: ${tags}`);
    const base = /^https?:\/\/[a-z0-9.:[\]-]+$/i.test(origin) ? origin : '';
    for (const [label, entries, limit] of [
      [t('求助 · 尚未采纳', 'Help requests · no accepted answer'), help, 5],
      [t('讨论较多', 'Most answered'), answered, 5], [t('零回答', 'Zero answers'), zero, 3],
      [t('其他新帖', 'Other new posts'), items.filter(post => post.answers === null), 3],
    ]) {
      if (!entries.length) continue;
      lines.push('', `## ${label}`);
      for (const post of entries.slice(0, limit)) {
        const count = post.answers === null ? '' : ` · ${post.answers} ${t('个回答', post.answers === 1 ? 'answer' : 'answers')}`;
        lines.push('', `- [${md(post.title)}](${base}${href(post)}) · ${date(post.created)}${count}${post.ai ? t(' · 作者标注含 AI 内容', ' · AI content disclosed') : ''}`);
        if (post.description) lines.push(`  > ${md(short(post.description, 108))}`);
      }
    }
    lines.push('', t('以上为公开原帖节选，按求助状态、回答数和发布时间选取，请核对原文后再分享。', 'Selections by help status, answer count and publication date. Check the public originals before sharing.'));
    return { items, period, help, zero, draft: lines.join('\n') };
  }

  // Validate first. Indent the original lexemes rather than round large IDs or collapse duplicate keys.
  function indentJSON(source) {
    JSON.parse(source);
    let result = '', depth = 0, previous = '';
    const newline = () => '\n' + '  '.repeat(depth);
    for (const token of source.match(/"(?:\\.|[^"\\])*"|[^\s]/g) || []) {
      if (token === '}' || token === ']') {
        depth--;
        if (previous !== '{' && previous !== '[') result += newline();
      } else if (previous === '[' || previous === '{' || previous === ',') result += newline();
      result += token === ':' ? ': ' : token;
      if (token === '[' || token === '{') depth++;
      if (depth > 48) throw new RangeError('depth');
      previous = token;
    }
    return result;
  }

  function codeReview(input, english) {
    const t = tr(english);
    const source = input.trim();
    if (!source) return { tips: [t('请先粘贴脱敏后的片段。', 'Paste a redacted snippet first.')] };
    if (source.length > 20000) return { tips: [t('请缩短到 20,000 字符以内。', 'Use at most 20,000 characters.')] };
    if (privateText(source)) return { tips: [t('发现疑似凭据或联系方式。请先替换为占位符，再整理代码。', 'Possible credentials or contact details. Replace them with placeholders first.')] };
    const fenced = source.match(/^(`{3,}|~{3,})([\w+-]*)[ \t]*\r?\n([\s\S]*?)\r?\n\1$/);
    let code = fenced ? fenced[3] : source;
    const tips = [];
    let language = fenced?.[2]?.toLowerCase() || '';
    if (!language) {
      if (/^\s*[[{]/.test(code)) language = 'json';
      else if (/^(?:from \S+ import|import \w+\s*$|def |print\(|Traceback )/m.test(code)) language = 'python';
      else if (/^(?:const |let |function |import .* from |console\.)/m.test(code)) language = 'javascript';
      else if (/^\s*(?:curl |#!\/bin\/|\$ )/m.test(code)) language = 'bash';
    }
    if (language === 'json') {
      try {
        code = indentJSON(code);
        tips.push(t('JSON 语法有效。已调整缩进，字段值未改写。', 'Valid JSON syntax. Indentation changed; values preserved.'));
      } catch (error) {
        tips.push(error instanceof RangeError ? t('嵌套过深，保留原样。', 'Deep nesting; kept as-is.') :
          t('无法按 JSON 解析，保留原样。检查双引号、尾逗号和括号配对。', 'Not valid JSON. Kept as-is. Check double quotes, trailing commas and brackets.'));
      }
    }
    for (const [pattern, zh, en] of [
      [/\b401\b|unauthorized/i, '401：核对运行环境是否已读取凭据。请勿粘贴密钥或完整请求头。', '401: Check whether the runtime loaded the credential. Do not share keys or request headers.'],
      [/\b429\b|rate.?limit/i, '429：先降低并发，按服务提示等待。重试前确认请求可安全重放。', '429: Reduce concurrency and respect the suggested wait. Only retry replay-safe requests.'],
      [/timeout|timed out|超时/i, '超时：分开记录建立连接、收到首段和读完响应的时间。', 'Timeout: Measure connection, first byte and completion separately.'],
      [/ModuleNotFoundError|Cannot find module/i, '模块缺失：核对实际运行的解释器、工作目录与依赖安装位置。', 'Missing module: Compare the active runtime, working directory and dependency location.'],
      [/TypeError|undefined is not/i, '类型错误：从堆栈中首个属于自己项目的调用点，检查输入类型和空值。', 'Type error: Find the first frame in your project and inspect the input types and null values.'],
    ]) if (pattern.test(code)) tips.push(t(zh, en));
    if (!tips.length) tips.push(t('已整理为 Markdown。提问时附上运行版本、预期结果和实际报错。', 'Formatted for Markdown. Include the runtime version, expected result and actual error.'));
    const fence = '`'.repeat(Math.max(3, ...(code.match(/`+/g) || []).map(run => run.length + 1)));
    return { tips, markdown: `${fence}${language || 'text'}\n${code}\n${fence}` };
  }

  function manuals(t) {
    return [
      [t('请求失败，先查哪一步？', 'Where did a request fail?'),
        t('先分清没有收到响应，还是收到了错误状态。记录出现时间、客户端版本和状态码，去掉请求头及个人信息。', 'Distinguish no response from an error status. Record time, client version and status. Remove headers and personal data.'),
        t('401 先核对环境变量是否加载；429 先减并发并查看等待提示；超时则分别比较连接耗时和首段等待。', 'For 401 check environment loading. For 429 reduce concurrency and check the wait hint. For timeouts separate connection time from time to first byte.'),
        t('涉及写入或扣费时先确认上一次的结果，不要盲目重试。', 'For writes or billable work, check the previous outcome before retrying.')],
      [t('流式输出为什么会中断？', 'Why does a stream stop?'),
        t('区分首段一直没来和中途断开。记录首段时间、最后收到数据的时间和是否收到结束标记。', 'Distinguish a missing first chunk from a midstream stop. Note first and last chunk times and the end marker.'),
        t('网络分块不是消息边界。先拼接未读完的行，再按协议解析完整事件，避免把半段 JSON 当成错误。', 'Network chunks are not message boundaries. Buffer partial lines and parse complete events, not fragments of JSON.'),
        t('若总在固定时长断开，对照客户端和反向代理的读取超时与缓冲设置。', 'If the interval is consistent, compare client and proxy read timeouts and buffering.')],
      [t('如何比较两次模型评测？', 'How to compare model tests'),
        t('固定任务、输入长度、参数和并发，记录模型版本与测试窗口。一次只改变一个条件。', 'Hold task, input length, parameters and concurrency constant. Note versions and test window. Change one condition at a time.'),
        t('把首段延迟与总耗时分开。10 次尝试只成功 8 次，成功率就是 80%，不能只列 8 次成功结果。', 'Separate first-byte latency from total time. Eight successes in ten attempts means 80%, not a table of eight perfect runs.'),
        t('同时报告样本量、异常和失败原因。样本少时不要推断长期稳定性。', 'Include sample size, outliers and failures. Small samples do not establish long-term reliability.')],
      [t('怎样贴出最小复现？', 'How to share a minimal example'),
        t('标题写明环境、操作与现象。例如「Python 读取流式响应时偶发解析失败」。', 'Name the environment, action and symptom. For example: “Python sometimes fails to parse a streaming response”.'),
        t('删除无关逻辑，用虚构值替代凭据和真实输入。保留能复现现象的最短代码。', 'Remove unrelated logic. Replace credentials and real inputs with dummy values. Keep only the shortest reproducer.'),
        t('用三个反引号包住代码，另起一段列出预期、实际和已经尝试的办法。', 'Fence the code with three backticks. List expected behavior, observed behavior and what you tried.')],
    ].map(([title, ...steps]) => `<details><summary>${title}</summary><ol>${steps.map(line => `<li>${line}</li>`).join('')}</ol></details>`).join('');
  }

  function blogLinks(articles, t) {
    const defaults = [['home', t('技术博客', 'Blog'), '/blog/'], ['reviews', t('模型评测', 'Reviews'), '/blog/reviews/'], ['guides', t('接入教程', 'Guides'), '/blog/guides/']];
    return defaults.map(([id, label, fallback], i) => {
      const item = Array.isArray(articles) && (articles.find(article => article?.id === id) || articles[i]);
      const path = typeof item?.href === 'string' && /^\/(?!\/)[a-z0-9_/-]*$/i.test(item.href) ? item.href : fallback;
      return `<a href="${esc(path)}" title="${esc(text(item?.title) || label)}">${esc(text(id === 'home' ? item?.title : item?.category || item?.title) || label)}<span aria-hidden="true">↗</span></a>`;
    }).join('');
  }
  function page({ english = false, articles, askPath } = {}) {
    const ask = /^\/questions\/(?:ask|add)\/?$/.test(askPath) ? askPath : '/questions/ask';
    const t = tr(english);
    const examples = [t('请求总是返回 429 怎么办？', 'Why do I keep getting 429?'), t('流式输出中途断开', 'Streaming disconnects'), t('怎么降低延迟？', 'How can I reduce latency?')];
    return `<section class="kv2" data-knowledge-v2 data-knowledge-root>
      <header class="kv2-head"><h1>${t('知识库', 'Knowledge base')}</h1><nav aria-label="${t('技术博客', 'Technical blog')}">${blogLinks(articles, t)}</nav></header>
      <nav class="kv2-explore" aria-label="${t('发现社区','Explore community')}">
        ${[['/topics',t('类别与标签','Topics')],['/latest?order=help',t('待解决求助','Open help')],['/latest?kind=tutorial',t('教程文章','Guides')],['/marketplace',t('作品集市','Marketplace')],['/events',t('近期活动','Events')],['/latest?order=following',t('关注动态','Following')]].map(([url,caption])=>`<a href="${url}" data-router>${caption}</a>`).join('')}
      </nav>
      <section class="kv2-finder" aria-labelledby="kv2-label">
        <h2 id="kv2-label"><svg aria-hidden="true" viewBox="0 0 24 24"><path d="M3 5h6l3 2 3-2h6v14h-6l-3 2-3-2H3zM12 7v14M6 10h3M6 14h3M15 10h3M15 14h3"/></svg>${t('小衡 · 找相关帖子', 'Xiaoheng · Find related posts')}</h2>
        <form role="search" aria-labelledby="kv2-label" autocomplete="off"><input type="search" data-kv-query aria-label="${t('描述你的问题', 'Describe your problem')}" aria-describedby="kv2-hint kv2-alert" maxlength="240" autocomplete="off" spellcheck="false" placeholder="${t('描述问题、环境或报错', 'Describe a problem or error')}">
          <button type="submit" class="kv2-primary">${t('查找原帖', 'Find posts')}</button>
          <button type="button" data-kv="forum" aria-describedby="kv2-hint">${t('在论坛搜索', 'Search forum')}</button></form>
        <p id="kv2-alert" role="status"></p>
        <div class="kv2-examples">${examples.map(item => `<button type="button" data-kv="example">${item}</button>`).join('')}</div>
        <p id="kv2-hint">${t('回车只在本页匹配公开帖标题、标签与节选，不调用模型。仅点“在论坛搜索”才会把问题写入论坛搜索网址（最多 60 字符，请勿输入隐私信息）。', 'Enter searches loaded public titles, tags and excerpts locally, without a model. Only “Search forum” puts the question in the forum URL (60 characters max). Omit private details.')}</p>
      </section>
      <div class="kv2-layout"><div>
        <div class="kv2-switch" role="group" aria-label="${t('知识库视图', 'Knowledge views')}">
          ${[['browse', t('专题合集', 'Collections')], ['series', t('作者专栏', 'Columns')], ['week', t('社区周报', 'Weekly digest')], ['code', t('代码助手', 'Code helper')]].map(([key, label]) => `<button type="button" data-kv="${key}" aria-pressed="${key === 'browse'}">${label}</button>`).join('')}
        </div>
        <div class="kv2-scope"><span role="status" data-kv-scope></span><button type="button" data-kv="retry" hidden>${t('重试', 'Retry')}</button><button type="button" data-kv="more" hidden>${t('载入更多原帖', 'Load more posts')}</button></div>
        <section data-kv-panel="browse"><div class="kv2-tags" data-kv-tags></div><div data-kv-results></div></section>
        <section data-kv-panel="series" hidden>
          <div class="kv2-links"><h2>${t('公开专栏', 'Public columns')}</h2><a data-router href="/me?studio=columns">${t('管理我的专栏', 'Manage my columns')} →</a></div>
          <div data-kv-library aria-live="polite"></div>
        </section>
        <section data-kv-panel="week" hidden>
          <h2>${t('社区周报草稿', 'Community weekly draft')}</h2><p data-kv-period></p>
          <p>${t('按北京时间近 7 个自然日（含今天）的发帖时间筛选。只在本页编辑，离开即清除，不自动发布。', 'Uses publication dates from the last seven Beijing calendar days, including today. Local edits are lost on leaving. Never auto-posted.')}</p>
          <div class="kv2-actions"><button type="button" data-kv="generate" class="kv2-primary" disabled>${t('生成周报草稿', 'Create draft')}</button><button type="button" data-kv="copy-week" hidden>${t('复制 Markdown', 'Copy Markdown')}</button></div>
          <textarea data-kv-draft aria-label="${t('周报草稿，可编辑', 'Weekly draft, editable')}" rows="15" autocomplete="off" spellcheck="false" hidden></textarea>
          <div data-kv-help></div><div data-kv-week-links></div>
        </section>
        <section data-kv-panel="code" hidden>
          <h2><label for="kv2-code">${t('检查报错与整理代码', 'Check errors and format code')}</label></h2>
          <p id="kv2-code-note">${t('先移除凭据和个人信息。只做本地规则检查、JSON 校验与 Markdown 排版，不执行代码。', 'Remove credentials and personal data first. Local rules, JSON validation and Markdown formatting only. No code execution.')}</p>
          <textarea id="kv2-code" rows="7" dir="ltr" aria-describedby="kv2-code-note" autocomplete="off" spellcheck="false" placeholder="${t('粘贴已脱敏的片段或错误消息', 'Paste a redacted snippet or error message')}"></textarea>
          <div class="kv2-actions"><button type="button" class="kv2-primary" data-kv="review">${t('本地检查', 'Check locally')}</button><button type="button" data-kv="clear-code">${t('清空', 'Clear')}</button></div>
          <div data-kv-advice role="status"></div><textarea data-kv-markdown dir="ltr" aria-label="Markdown" rows="7" readonly spellcheck="false" hidden></textarea>
          <button type="button" data-kv="copy-code" hidden>${t('复制代码块', 'Copy code block')}</button>
        </section>
        <p data-kv-notice role="status"></p>
      </div><aside aria-label="${t('实用手册', 'Field guides')}"><h2>${t('实用手册', 'Field guides')}</h2>${manuals(t)}<div class="kv2-links"><a href="/search">${t('全站搜索', 'Search all posts')}</a><a href="${ask}">${t('向社区提问', 'Ask the community')} →</a></div></aside></div>
    </section>`;
  }

  function digest(found, t) {
    const tags = topTags(found.map(item => item.post), 4).filter(([, count]) => count > 1);
    const highlights = [];
    for (const { post, evidence = [] } of found) {
      const parts = post.description.split(/(?<=[。！？!?])|(?<=\.)\s+/).map(text).filter(line => line.length > 8);
      if (!parts.length) continue;
      const preferred = parts.find(part => evidence.some(({ term }) => hasTerm(lower(part), term))) ||
        parts.find(part => /建议|注意|关键|结论|解决|原因|because|recommend|solution|result/i.test(part)) || parts[0];
      if (highlights.some(item => item.quote === preferred)) continue;
      highlights.push({ post, quote: preferred });
      if (highlights.length === 3) break;
    }
    if (!highlights.length && !tags.length) return '';
    const common = tags.map(([name, count]) => `#${esc(name)} (${count})`).join(' · ');
    return `<details class="kv2-digest"><summary>${t('本组归纳 · 查看原文依据', 'Group summary · inspect sources')}</summary>
      ${common ? `<p>${t('共同标签', 'Shared tags')}: ${common}</p>` : ''}
      ${highlights.map(({ post, quote }) => `<blockquote>${esc(short(quote, 122))}<a href="${href(post)}">${esc(post.title)} ↗</a></blockquote>`).join('')}
    </details>`;
  }

  function postRow({ post, evidence }, t) {
    const fields = [t('标题', 'title'), t('标签', 'tag'), t('节选', 'excerpt')];
    const matches = evidence?.slice(0, 4).map(({ term, field }) => `${fields[field]}: ${esc(term)}`).join(' · ');
    return `<article class="kv2-post">
      <h3><a href="${href(post)}">${esc(post.title)}</a></h3>
      ${matches ? `<div class="kv2-evidence">${t('匹配依据', 'Matched in')} · ${matches}</div>` : ''}
      ${post.description ? `<blockquote>${esc(post.description)}</blockquote>` : ''}
      <div class="kv2-meta"><a href="${href(post)}" aria-label="${t('阅读原帖', 'Read original')}: ${esc(post.title)}">${t('阅读原帖', 'Read original')} ↗</a>
      ${post.created ? `<span>${date(post.created)}</span>` : ''}${post.answers !== null ? `<span>${post.answers} ${t('个回答', post.answers === 1 ? 'answer' : 'answers')}</span>` : ''}
      ${post.ai ? `<span>${t('作者标注含 AI 内容', 'AI content disclosed')}</span>` : ''}${post.tags.slice(0, 3).map(tag => `<span>#${esc(tag)}</span>`).join('')}</div>
    </article>`;
  }

  const mounted = new WeakMap();
  function mount(node, { answer, english = false, query } = {}) {
    const el = node?.matches?.('[data-knowledge-v2]') ? node : node?.querySelector?.('[data-knowledge-v2]');
    if (!el) return () => {};
    mounted.get(el)?.();
    const t = tr(english);
    const host = el.ownerDocument.defaultView;
    const get = selector => el.querySelector(selector);
    const button = action => get(`[data-kv="${action}"]`);
    const form = get('form'), alert = get('#kv2-alert');
    const input = get('[data-kv-query]'), draft = get('[data-kv-draft]'), code = get('#kv2-code');
    const markdown = get('[data-kv-markdown]'), notice = get('[data-kv-notice]');
    const param = key => query?.get?.(key) ?? query?.[key];
    const data = new Map();
    let posts = [], groups = [], failed = [], nextPage = 1;
    let busy = false, disposed = false, end = false, selected = 0, limit = 6;
    let phrase = text(param('q')).slice(0, 240);
    if (privateText(phrase)) phrase = '';
    input.value = phrase;
    draft.hidden = button('copy-week').hidden = true;
    button('generate').textContent = t('生成周报草稿', 'Create draft');
    alert.textContent = '';
    resetCode();

    const library = get('[data-kv-library]');
    let libraryPage = 0, libraryRequest = 0;
    async function showColumns(page) {
      const turn = ++libraryRequest;
      library.setAttribute('aria-busy','true');
      library.textContent = t('正在读取公开专栏…','Loading public columns…');
      const nav = (n,label) => `<button type="button" data-kv="library" data-page="${n}">${label}</button>`;
      try {
        const data = await answer.request('/metar/creators/library?page=' + page);
        if (turn !== libraryRequest || disposed) return;
        if (!Array.isArray(data?.items)) throw Error('Invalid collection');
        const rows = data.items.map(item => {
          const name = item.author?.username;
          if (!/^[1-9]\d*$/.test(item.id) || !name || !Number.isSafeInteger(item.count) || item.count<1) return '';
          return `<article class="kv2-post"><h3><a data-router href="/latest?column=${item.id}">${esc(item.name)}</a></h3>
          ${item.description?`<p>${esc(item.description)}</p>`:''}
          <div class="kv2-meta"><a data-router href="/latest?creator=${encodeURIComponent(name)}">${esc(item.author.display_name||name)}</a><span>${item.count} ${t('篇文章','posts')}</span><span>${esc(item.subscribers)} ${t('人关注','followers')}</span></div></article>`;
        }).join('');
        library.innerHTML = (rows || `<p>${t('暂无可见专栏。','No public columns to show.')}</p>`) +
          `<div class="kv2-actions">${page>1?nav(page-1,t('上一页','Previous')):''}${data.more?nav(page+1,t('下一页','Next')):''}</div>`;
        libraryPage = page;
      } catch (_) {
        if (turn === libraryRequest && !disposed) library.innerHTML = `<p>${t('专栏暂不可用。','Columns temporarily unavailable.')}</p>` + nav(page,t('重试','Retry'));
      } finally {
        if (turn === libraryRequest && !disposed) library.removeAttribute('aria-busy');
      }
    }
    function view(name) {
      el.querySelectorAll('[data-kv-panel]').forEach(panel => { panel.hidden = panel.dataset.kvPanel !== name; });
      el.querySelectorAll('.kv2-switch button').forEach(tab => tab.setAttribute('aria-pressed', String(tab.dataset.kv === name)));
      get('.kv2-scope').hidden = name === 'code' || name === 'series';
      if (name === 'series' && !libraryPage && !library.hasAttribute('aria-busy')) void showColumns(1);
      notice.textContent = '';
    }
    function updateScope() {
      const total = posts.length;
      const scope = t(`公开新帖与热门帖 · 已载入 ${total} 篇`, `New & hot · ${total} public posts loaded`);
      get('[data-kv-scope]').textContent = busy ? t('正在读取公开帖子…', 'Loading public posts…') : failed.length ?
        (data.size ? `${scope} · ${t('部分列表读取失败', 'Partial load failure')}` : t('暂时无法读取公开帖子', 'Public lists unavailable')) : scope;
      button('retry').hidden = busy || !failed.length;
      button('more').hidden = busy || !!failed.length || end || nextPage > MAX_PAGES;
      button('generate').disabled = busy || !reportWindow(posts, Date.now()).items.length;
    }
    function renderPosts() {
      const tags = get('[data-kv-tags]'), results = get('[data-kv-results]');
      const group = groups[selected] || groups[0];
      tags.innerHTML = phrase ? `<button type="button" data-kv="clear">${t('清除检索', 'Clear search')} ×</button>` :
        groups.map((g, i) => `<button type="button" data-kv="group" data-index="${i}" aria-pressed="${i === selected}">${esc(g.label)} <span>${g.posts.length}</span></button>`).join('');
      if (!data.size) {
        results.textContent = busy ? '' : t('列表未载入，无法判断是否匹配。手册和代码助手仍可使用。', 'No lists loaded. Matches are unknown. Guides and the code helper are still available.');
        return;
      }
      const found = phrase ? searchPosts(posts, phrase) : group.posts.map(post => ({ post }));
      const title = phrase ? t(`相关原帖 · ${found.length} 篇`, `Related posts · ${found.length}`) : group.label;
      const note = phrase ? t('依据原帖的标题、标签和列表节选，不代表已验证的答案。', 'Based on original titles, tags and list excerpts, not verified answers.') :
        t('按原帖标签与关键词归类，同一帖子可出现在多个专题。', 'Grouped by tags and keywords. A post may appear in several collections.');
      const empty = phrase ? t('已载入的公开帖子中没有匹配。试试具体报错、工具名，或改用全站搜索。', 'No matches in the loaded posts. Try an error code, a tool name or site search.') :
        t('暂时没有可展示的公开帖子。', 'No public posts to display yet.');
      const overview = !phrase && selected === 0 && found.length > 0;
      results.innerHTML = `<h2${overview ? ' class="kv2-overview"' : ''} tabindex="-1">${esc(found.length ? title : empty)}</h2>${found.length ? `<p>${note}</p>${digest(found, t)}` : `<p><a href="/search">${t('全站搜索', 'Search all posts')} →</a></p>`}` +
        found.slice(0, limit).map(result => postRow(result, t)).join('') +
        (found.length > limit ? `<button type="button" data-kv="expand">${t('显示更多结果', 'Show more results')}</button>` : '');
    }
    function renderWeek() {
      const { items, period, help, zero } = reportWindow(posts, Date.now());
      get('[data-kv-period]').textContent = `${period} · ` + (items.length ? t(`样本中有 ${items.length} 篇新帖 · 零回答 ${zero.length} 篇`, `New posts: ${items.length} · Zero answers: ${zero.length}`) :
        !data.size ? t('暂无可用列表', 'No lists available') : t('样本内没有此期间的新帖', 'No new posts in this sample window'));
      const links = entries => entries.map(post => `<a href="${href(post)}">${date(post.created)} · ${esc(post.title)}</a>`).join('');
      get('[data-kv-help]').innerHTML = items.length ? `<details open><summary>${t('求助 · 尚未采纳', 'Help requests · no accepted answer')} (${help.length})</summary>
        <p>${t('仅含明确标为求助且没有采纳回答的帖子，与回答数量无关。', 'Only posts marked as help requests without an accepted answer, regardless of answer count.')}</p>
        ${help.length ? links(help) : `<p>${t('本期样本没有符合条件的求助帖。', 'No qualifying help requests in this sample.')}</p>`}</details>` : '';
      get('[data-kv-week-links]').innerHTML = items.length ? `<details><summary>${t('核对本期样本', 'Review this week’s sample')} (${items.length})</summary>${links(items)}</details>` : '';
    }
    async function load(requests) {
      if (busy || disposed) return;
      busy = true;
      updateScope();
      const results = await Promise.allSettled(requests.map(async ({ order, page }) => {
        const response = await answer.listQuestions({ order, page, pageSize: PAGE_SIZE });
        if (!Array.isArray(response?.list)) throw new Error('Invalid public list');
        return response.list.slice(0, PAGE_SIZE);
      }));
      if (disposed || el.isConnected === false) return;
      failed = [];
      const active = groups[selected]?.label;
      results.forEach((result, i) => {
        const { order, page } = requests[i];
        if (result.status === 'rejected') { failed.push(requests[i]); return; }
        data.set(`${order}:${page}`, result.value.map(publicPost).filter(Boolean));
        if (order === 'newest') {
          end = result.value.length < PAGE_SIZE;
          nextPage = page + 1;
        }
      });
      posts = mergePages(data.values());
      groups = collections(posts, t);
      selected = Math.max(0, groups.findIndex(group => group.label === active));
      busy = false;
      updateScope(); renderPosts(); renderWeek();
      if (!draft.hidden) notice.textContent = t('当前草稿未被替换。要使用新样本，请重建草稿。', 'The draft was preserved. Rebuild to include the latest sample.');
    }
    function search(value) {
      const next = value.trim().slice(0, 240);
      alert.textContent = '';
      if (privateText(next)) {
        alert.textContent = t('请移除可能的凭据或联系方式后再搜索。', 'Remove possible credentials or contact details before searching.');
        input.focus();
        return;
      }
      phrase = next;
      selected = 0; limit = 6;
      input.value = phrase;
      view('browse'); renderPosts();
      if (phrase) get('[data-kv-results] h2')?.focus();
    }
    async function copy(area) {
      if (!area.value.trim()) return;
      if (privateText(area.value)) {
        notice.textContent = t('请先移除可能的敏感信息。', 'Remove possible sensitive information before copying.');
        return;
      }
      try {
        await host.navigator.clipboard.writeText(area.value);
        if (!disposed) notice.textContent = t('已复制。', 'Copied.');
      } catch (_) {
        if (disposed) return;
        area.focus(); area.select();
        notice.textContent = t('无法直接复制，已选中文本，请手动复制。', 'Copy unavailable. Text selected for manual copying.');
      }
    }
    function resetCode() {
      get('[data-kv-advice]').textContent = '';
      markdown.value = ''; markdown.hidden = button('copy-code').hidden = true;
      notice.textContent = '';
    }
    function click(event) {
      const target = event.target.closest('button[data-kv]');
      if (!target || !el.contains(target)) return;
      const action = target.dataset.kv;
      notice.textContent = alert.textContent = '';
      switch (action) {
        case 'forum': {
          const result = forumSearch(input.value, english);
          if (result.error) { alert.textContent = result.error; input.focus(); }
          else host.location.assign(result.url);
          break;
        }
        case 'example': search(target.textContent); break;
        case 'clear': search(''); input.focus(); break;
        case 'browse':
          phrase = ''; selected = 0; limit = 6; input.value = ''; renderPosts(); view('browse'); break;
        case 'series': view('series'); break;
        case 'library': void showColumns(Number(target.dataset.page)); break;
        case 'week': renderWeek(); updateScope(); view('week'); break;
        case 'code': view('code'); break;
        case 'group':
          selected = Number(target.dataset.index); limit = 6; renderPosts();
          get('[data-kv-tags] [aria-pressed="true"]')?.focus(); break;
        case 'expand': {
          const previous = limit; limit += 6; renderPosts();
          el.querySelectorAll('.kv2-post h3 a')[previous]?.focus(); break;
        }
        case 'retry': void load(failed); break;
        case 'more': void load([{ order: 'newest', page: nextPage }]); break;
        case 'generate': {
          if (!draft.hidden && draft.value && !host.confirm(t('用最新样本重建并覆盖当前草稿？', 'Replace current edits with a new draft?'))) break;
          const report = weekly(posts, Date.now(), english, host.location.origin);
          if (!report.draft) { renderWeek(); updateScope(); break; }
          draft.value = report.draft;
          draft.hidden = button('copy-week').hidden = false;
          button('generate').textContent = t('重建草稿', 'Rebuild draft');
          draft.focus(); draft.setSelectionRange(0, 0); break;
        }
        case 'copy-week': void copy(draft); break;
        case 'clear-code': code.value = ''; resetCode(); code.focus(); break;
        case 'review': {
          const result = codeReview(code.value, english);
          get('[data-kv-advice]').innerHTML = result.tips.map(line => `<p>${esc(line)}</p>`).join('');
          markdown.value = result.markdown || '';
          markdown.hidden = button('copy-code').hidden = !result.markdown; break;
        }
        case 'copy-code': void copy(markdown); break;
      }
    }
    function submit(event) { event.preventDefault(); search(input.value); }
    function cleanup() {
      if (disposed) return;
      disposed = true;
      el.removeEventListener('click', click); form.removeEventListener('submit', submit);
      code.removeEventListener('input', resetCode);
      input.value = draft.value = code.value = markdown.value = '';
      data.clear(); mounted.delete(el);
    }
    mounted.set(el, cleanup);
    el.addEventListener('click', click); form.addEventListener('submit', submit);
    code.addEventListener('input', resetCode);
    view(!phrase && ['week', 'code', 'series'].includes(param('view')) ? param('view') : 'browse');
    void load([{ order: 'newest', page: 1 }, { order: 'hot', page: 1 }]);
    return cleanup;
  }
  return { page, mount, publicPost, mergePages, searchPosts, weekly, collections, codeReview, digest, forumSearch };
});
