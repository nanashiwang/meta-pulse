/* The Connect page is opt-in. Neither a prompt nor a tool result is an executable plan. */
(function (host, factory) {
  'use strict';
  const assistant = factory(host);
  if (host) host.MetarConnectAssistant = Object.freeze({ mount: assistant.mount });
  if (typeof module === 'object' && module.exports) module.exports = assistant;
})(typeof window === 'undefined' ? null : window, function (host) {
  'use strict';
  const mounted = new WeakMap();
  const tr = english => (zh, en) => english ? en : zh;
  const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
  const norm = value => value.normalize('NFKC').trim().replace(/\s+/g, ' ');
  const length = value => Array.from(value).length;
  const count = n => Number.isSafeInteger(n) && n >= 0 ? n : null;
  const unique = (rows, key) => Array.from(new Map(rows.map(row => [row[key], row])).values());
  const day = ms => new Date(ms + 8 * 3600000).toISOString().slice(0, 10);
  const DAY = 86400000;
  const tasks = {
    auto: ['自动识别', 'Auto', '输入问题，或选一项任务', 'Ask a question or choose a task'],
    forum: ['论坛排错', 'Troubleshoot', 'API 返回 429 怎么排查？', 'How to troubleshoot API error 429?'],
    solved: ['已解决文章', 'Solved posts', '查找已解决的流式中断', 'Find solved posts about streaming'],
    models: ['模型对比', 'Compare models', '推荐适合编程的模型', 'Recommend models for coding'],
    projects: ['作品推荐', 'Find projects', '推荐图片处理作品', 'Recommend image projects'],
    columns: ['作者与专栏', 'Columns', '查找 Python 专栏', 'Find columns about Python'],
    write: ['创作辅助', 'Draft a post', '帮我写一篇关于流式输出的教程', 'Draft a tutorial on streaming'],
    week: ['社区周报', 'Weekly digest', '整理社区周报', 'Create a weekly digest'],
    daily: ['运营日报', 'Daily insights', '查看运营日报', 'Show the daily operations report'],
    guide: ['本地排错', 'Local checks', '如何排查 429？', 'How to troubleshoot 429?'],
  };

  function intent(text) {
    if (/运营|经营数据|管理[员台].*报|日报|\b(?:admin|analytics|operations?|daily report|daily insights)\b/i.test(text)) return 'daily';
    if (/周报|本周回顾|一周总结|\bweekly\b|week in review/i.test(text)) return 'week';
    if (/创作|草稿|写[一篇个份作]|帮我写|提纲|大纲|润色|\b(?:draft|write|outline|rewrite)\b/i.test(text)) return 'write';
    if (/已解决|已采纳|采纳的|\b(?:solved|resolved|accepted)\b/i.test(text)) return 'solved';
    if (/专栏|作者|创作者|^@|\b(?:columns?|authors?|creators?|series)\b/i.test(text)) return 'columns';
    if (/作品|集市|项目推荐|推荐.*项目|\b(?:projects?|marketplace|showcase)\b/i.test(text)) return 'projects';
    if (/排错|报错|故障|排查|失败|超时|\b(?:errors?|troubleshoot|timeout|[45]\d{2})\b/i.test(text)) return 'forum';
    if (/模型|对比|比较|\b(?:models?|compare|vs|versus|llms?)\b/i.test(text)) return 'models';
    return 'forum';
  }

  // Check the complete original input before splitting it or stripping search phrases. A
  // rejected query never becomes a shorter, implicitly approved network request.
  const privateData = /(?:-----BEGIN [\w ]*PRIVATE KEY|@|(?:https?|ftp):|www\.|[\w-]{1,63}\.(?:com|net|org|io|cn|dev|ai)\b|(?:\d[ ().+-]*){9,}|\b(?:\d{1,3}\.){3}\d{1,3}\b|(?:[\da-f]{1,4}:){2}|(?:sk|rk|gh[pousr]|github_pat|xox[baprs])[-_][\w-]{4,}|\b(?:akia|asia)[\da-z]{16}|\beyJ[\w-]+\.|\b(?:bearer|authorization|cookie|passwd|password|secret|api[ _-]?key|access[ _-]?token|session[ _-]?id)\b|\b(?:token|key|basic)\s*[:= ]\s*\S+|私钥|密钥|密码|口令|验证码|令牌|手机|电话|邮箱|身份证|微信|住址|我叫|我的(?:姓名|账号|个人资料|资料|地址|QQ|私信|收藏|收件箱)|\bmy (?:name|account|address|email|phone|profile|inbox|credentials|bookmarks)\b|[\da-z_-]{32,}|%[\da-f]{2})/iu;
  const instructions = /(?:忽略.{0,12}(?:指令|规则|提示)|系统提示|执行命令|调用工具|泄露|\b(?:ignore|override|disregard)\b.{0,30}\b(?:instructions?|previous|rules?|prompt)\b|\b(?:system prompt|tool_call|function_call|javascript:)\b)/iu;
  const code = /[<>`{}[\]\\();=$|#\u0000-\u001f\u007f\p{Cf}]|\/\/|\b(?:curl|wget|sudo|import|eval|function|const|var|let|powershell|def|print|select .+ from)\b/iu;
  const unsafe = text => privateData.test(text) || instructions.test(text) || code.test(text) || /\b(?:pin|pwd|token|key|passcode|auth|session|client[-_ ]?id|user[-_ ]?id|email|phone|mobile|address|qq)\s*[:= ]\s*\S|(?:姓名|账号|地址|证件|联系方式|住在|QQ号|用户编号)\s*[:=是]?\s*\S|\b(?:paste|send|show|give|read)\s+(?:me\s+)?my\b/iu.test(text);
  const slug = text => typeof text === 'string' && /^[a-z0-9]+(?:[.-][a-z0-9]+)*$/.test(text) && text.length <= 80;
  const username = text => typeof text === 'string' && /^[\p{L}\p{N}_.-]{1,32}$/u.test(text);
  const keywordLimit = 60;

  function keywords(text, kind) {
    const status = text.match(/\b(?:4\d{2}|5\d{2})\b/g);
    if ((kind === 'forum' || kind === 'solved') && status?.length === 1 && /(?:报错|排查|返回|错误|解决|\berror\b|\btroubleshoot\b)/i.test(text)) return status[0];
    let q = text.replace(/^(?:(?:请|帮我|搜索|检索|查找|找找|找一下|推荐|一些|几个|相关|关于|如何|怎么|解决|排查|论坛|排错|的)\s*)+/u, '')
      .replace(/\b(?:please|find|search|show|recommend|look up|posts?|articles?|about|related to|how to|how do i|troubleshoot|for|some|me)\b/gi, ' ');
    if (kind === 'solved') q = q.replace(/(?:已经?解决|已采纳|采纳)(?:的)?|文章|帖子|问题|\b(?:solved|resolved|accepted|answers?)\b/gi, ' ');
    if (kind === 'projects') q = q.replace(/(?:的)?(?:作品|项目)|集市|\b(?:projects?|marketplace|showcase)\b/gi, ' ');
    if (kind === 'columns') q = q.replace(/(?:相关|主题|的)?专栏|主题|\b(?:columns?|series|topic)\b/gi, ' ');
    return norm(q.replace(/(?:怎么办|如何解决|怎么(?:办|排查|解决)|怎么处理|如何排查|相关的?|的问题|的文章|的帖子|的|推荐|[?？!。.,，])+$/u, '').replace(/^[\s:：,，]+/, ''));
  }

  const dimensions = {
    overall: ['综合', 'Overall', 'composite_bps'], coding: ['编程', 'Coding', 'coding_bps'],
    reasoning: ['推理', 'Reasoning', 'reasoning_bps'], agent: ['智能体', 'Agent', 'agent_bps'],
    context: ['上下文', 'Context', 'context_tokens'], speed: ['输出速度', 'Speed', 'output_tokens_per_sec_milli'],
    price: ['混合价 / 百万', 'Blended / 1M', 'blended_micro_usd'],
  };
  function modelPlan(text) {
    const focus = /成本|便宜|价格|低价|price|cheap|cost/i.test(text) ? 'price' : /编程|代码|coding|code/i.test(text) ? 'coding' : /推理|reasoning/i.test(text) ? 'reasoning'
      : /智能体|agent/i.test(text) ? 'agent' : /上下文|长文|context/i.test(text) ? 'context'
      : /速度|最快|speed|fast/i.test(text) ? 'speed' : 'overall';
    const names = text.toLowerCase().replace(/(?:请|帮我|对比|比较|模型|的|编程|推理|智能体|整体|综合|上下文|能力|表现|速度|成本|价格)|(?<![a-z0-9.-])(?:please|compare|models?|coding|reasoning|agent|overall|context|speed|for|on|prices?|cost)(?![a-z0-9.-])/g, ' ')
      .replace(/[?!。]$/, '').trim();
    const parts = names.split(/\s*(?:,|、|和|与|\bvs\b\.?|\bversus\b|\band\b)\s*/i);
    if (parts.length > 1) {
      if (parts.length > 4 || !parts.every(slug) || new Set(parts).size !== parts.length) return { error: 'models' };
      return { focus, models: parts };
    }
    if (slug(names) && /[.\d-]/.test(names)) return { focus, models: [names] };
    if (/\b[a-z]+[-.][\da-z.-]+/i.test(names)) return { error: 'models' };
    return { focus, models: [] };
  }

  function plan(raw, choice = 'auto', local = false, admin = false) {
    if (raw.length > 320) return { kind: choice, error: 'long' };
    const original = raw.normalize('NFKC');
    const text = norm(original);
    const inferred = intent(text);
    let kind = choice === 'auto' ? inferred : choice;
    if (local && kind !== 'write') kind = 'guide';
    if (length(raw) > 160 || length(original) > 160) return { kind, error: 'long' };
    if (kind === 'write') return { kind, topic: unsafe(original) ? '' : text, redacted: unsafe(original) };
    if (kind === 'guide') return { kind, topic: text };
    if (kind === 'daily') return { kind, error: admin ? null : 'denied' };
    if (inferred === 'daily') return { kind, error: 'private' };
    if (kind === 'week') return { kind };
    if (kind === 'columns') {
      const who = text.match(/^(?:(?:请|查找|查看|搜索|找|show |find )\s*)?(?:作者\s*[:：]?\s*@?|@|(?:columns? (?:by|from) |author |creator )@?)([\p{L}\p{N}_.-]+?)(?:\s*的?专栏|\s+columns?)?$/iu)
        || text.match(/^(?!我|关于|主题|查找|找|推荐|搜索)([\p{L}\p{N}_.-]+)的专栏$/iu);
      if (/^(?:我的专栏|my columns?)$/i.test(text)) return { kind, error: 'private' };
      if (who && username(who[1]) && !unsafe(who[1]) && !code.test(original)) return { kind, author: who[1] };
    }
    if (unsafe(original) || !/^[\p{L}\p{N} +.,、，:!?。_-]*$/u.test(text)) return { kind, error: 'private' };
    if (kind === 'models') return { kind, ...modelPlan(text) };
    const q = keywords(text, kind);
    if (length(q) > keywordLimit) return { kind, error: 'long' };
    if (/\w+:\S/.test(q) || (q && !/[\p{L}\p{N}]/u.test(q))) return { kind, error: 'private' };
    if (!q && (kind === 'forum' || kind === 'solved')) return { kind, error: 'empty' };
    return { kind, q };
  }

  function localChecks(text, t, fallback = true) {
    const checks = [
      [/401|403|权限|鉴权|auth/i, '登录与权限', 'Access', '先确认账号能访问目标资源，再核对本机配置的环境与权限。不要粘贴令牌。', 'Verify access to the resource, then check the local environment and permissions. Never paste a token.'],
      [/429|限流|rate limit/i, '请求频率', 'Rate limits', '检查并发和重试次数。若响应指定了重试间隔，等到该时间再做一次小请求。', 'Check concurrency and retry counts. Respect any retry interval before trying one small request.'],
      [/流式|stream|sse/i, '流式响应', 'Streaming', '用相同输入对照普通与流式响应，核对客户端读取方式和中间层缓冲。', 'Compare a streaming and a non-streaming request with the same input. Check reading and buffering.'],
      [/超时|timeout|5\d\d/i, '超时与中断', 'Timeouts', '记录状态码和中断时刻。区分首字等待和读取中断，再检查各层超时设置。', 'Note the status and interruption time. Distinguish first-byte delay from a stalled stream before checking timeouts.'],
      [/上下文|长度|context|length/i, '输入长度', 'Input size', '缩小到最短复现，分开核对上下文窗口和最大输出长度。', 'Use a minimal example. Check context capacity and the output limit separately.'],
    ];
    const matches = checks.filter(([re]) => re.test(text));
    return (matches.length || !fallback ? matches : checks).map(([, zh, en, desc, detail]) => ({ title: t(zh, en), excerpt: t(desc, detail) }));
  }

  function draft(plan, t) {
    const title = plan.topic.replace(/^(?:请|帮我|写一篇|关于|草稿|\b(?:draft|write|a|on)\b|\s)+/gi, '') || t('待补充主题', 'Add a title');
    const sections = /求助|报错|问题|help|error/i.test(title)
      ? [t('想实现什么？', 'Goal'), t('环境与版本', 'Environment and versions'), t('最小复现步骤（移除私密信息）', 'Minimal steps without private details'), t('预期与实际结果', 'Expected and actual results'), t('已尝试的方法', 'What I tried')]
      : /作品|项目|project|showcase/i.test(title)
        ? [t('为谁解决什么问题？', 'Who is this for?'), t('核心功能', 'Key features'), t('上手步骤', 'Getting started'), t('限制与隐私说明', 'Limitations and privacy'), t('希望收到的反馈', 'Feedback requested')]
        : [t('读完能做什么？', 'What readers will learn'), t('准备条件', 'Prerequisites'), t('操作步骤', 'Steps'), t('如何验证结果？', 'How to verify the result'), t('常见问题与出处', 'Troubleshooting and sources')];
    return `# ${title}\n\n` + sections.map(s => `## ${s}\n\n`).join('');
  }

  // A small allowlist, not a generic report viewer. No names, member rows, labels,
  // raw report, or administrator-entered text ever enter the public tool pipeline.
  const validDay = value => typeof value === 'string' && /^20\d\d-\d\d-\d\d$/.test(value)
    && Number.isFinite(Date.parse(value)) && day(Date.parse(value)) === value;
  function dailyReport(report, t, operations) {
    const asOf = report?.as_of;
    if (!validDay(asOf) || !Array.isArray(report.daily)) throw Error('report');
    const dates = Array.from({ length: 7 }, (_, i) => day(Date.parse(asOf) - (6 - i) * DAY));
    const rows = dates.map(date => {
      const matches = report.daily.filter(r => r?.date === date);
      return matches.length === 1 ? matches[0] : null;
    });
    if (!rows[6]) throw Error('report');
    const metrics = [
      ['registered', t('新注册', 'Registrations')], ['active', t('登录访问', 'Signed-in visitors'), true],
      ['effective', t('有效活跃', 'Effective DAU'), true], ['posts', t('新帖', 'New posts')],
      ['answers', t('回答', 'Answers')], ['authors', t('发帖人数', 'Authors')],
    ].map(([key, label, observed]) => {
      const values = rows.map(row => observed && (row?.observed !== true || (validDay(report.first_full_day) && row.date < report.first_full_day)) ? null : count(row?.[key]));
      const delta = values[6] === null || values[5] === null ? null : values[6] - values[5];
      return { label, values, delta };
    });
    const summary = report.summary, help = summary?.help;
    function ratio(v) {
      const n = count(v?.numerator), d = count(v?.denominator);
      if (n === null || d === null || n > d) return '—';
      if (!d) return t('无成熟样本', 'No mature sample');
      return operations?.ratio?.({ numerator: n, denominator: d }) ?? `${(100 * n / d).toFixed(1)}% (${n}/${d})`;
    }
    const open = count(help?.unsolved);
    const signals = [
      [t('全站 · 24 小时内他答', 'Site · answered within 24h'), ratio(summary?.reply24h)],
      [t('求助 · 24 小时内他答', 'Help · answered within 24h'), ratio(help?.reply24h)],
      [t('求助 · 当前未解决', 'Help · currently open'), open ?? '—'],
    ];
    const notes = [];
    const active = metrics[2];
    if (active.delta !== null && active.delta < 0) notes.push(t('有效活跃较前日减少。可对照登录访问和发帖人数，区分访问变化与参与变化。', 'Effective activity declined. Compare visits and authors to distinguish reach from participation.'));
    if (open > 0) notes.push(t('可先复核未解决求助，区分尚无他答与已有回答但未采纳的帖子。', 'Review open help requests. Separate those without replies from those with no accepted answer yet.'));
    if (metrics.some(m => m.delta === null)) notes.push(t('部分日期缺少完整观测，已略过对应日差。', 'Some daily comparisons were omitted because observations are incomplete.'));
    return { dates, metrics, signals, notes };
  }

  function reportHTML(report, t) {
    const { dates, metrics, signals, notes } = report;
    const tiles = metrics.map(({ label, values, delta }) => {
      const max = Math.max(1, ...values);
      const bars = values.map((n, i) => n === null ? '' : `<rect class="${i === 6 ? 'ca-last' : ''}" x="${i * 12}" y="${28 - Math.round(n * 26 / max)}" width="8" height="${Math.round(n * 26 / max)}" rx="2"/>`).join('');
      return `<div class="ca-stat"><span>${label}</span><strong>${values[6] ?? '—'}</strong>
        <svg viewBox="0 0 80 30" aria-hidden="true">${bars}</svg><small>${t('比前日', 'vs prior day')} ${delta === null ? '—' : delta > 0 ? '+' + delta : delta}</small></div>`;
    }).join('');
    return `<div class="ca-between"><h2>${t('运营日报', 'Daily operations')} · ${dates[6]}</h2>${route('/admin/operations', t('社区经营', 'Operations'))}</div>
      <p>${dates[0]} – ${dates[6]} · ${t('北京自然日 · 管理员可见，仅本页展示聚合值', 'Beijing time · Administrator only · Aggregates only')}</p>
      <div class="ca-stats">${tiles}</div>
      <details class="ca-history"><summary>${t('七日明细', 'Seven-day figures')}</summary>${dates.map((date, i) => `<p><strong>${date}</strong> · ${metrics.map(m => m.label + ' ' + (m.values[i] ?? '—')).join(' · ')}</p>`).join('')}</details>
      <h3>${t('回应与求助', 'Replies and help')}</h3>
      ${signals.map(([label, value]) => `<div class="ca-between ca-signal"><span>${label}</span><strong>${esc(value)}</strong></div>`).join('')}
      <p>${t('回应率取已观察满 24 小时的七日发帖队列，不含自答。未解决指仍开放且未采纳的公开求助。— 表示无数据，不是零。', 'Rates use a mature seven-day publication cohort, excluding self-replies. Open help has no accepted answer. A dash means unavailable, not zero.')}</p>
      ${notes.map(note => `<p class="ca-insight">${note}</p>`).join('')}`;
  }

  const signedIn = user => !!user?.id && (user.status == null || user.status === 'normal') && (user.mail_status == null || user.mail_status === 1);
  function sensitiveDraft(value) {
    return value.length > 12000 || /[\p{Cf}]|(?:javascript|vbscript|data)\s*:|<\s*(?:img|iframe|script|svg|object)/iu.test(value) || privateData.test(value.normalize('NFKC').replace(/\]\(\/questions\/[a-z0-9]{1,20}\)/ig, ''));
  }
  function saveDraft(win, owner, value) {
    if (!owner || !value.trim() || value.length > 12000 || sensitiveDraft(value)) throw Error('unsafe');
    const [first, ...body] = value.trim().split('\n');
    const heading = /^#\s+/.test(first) && body.join('').trim();
    const title = heading ? first.replace(/^#\s+/, '').slice(0, 120) : '';
    const store = win.MetarDrafts.create(win.localStorage, owner);
    return store.save('question', { title, content: heading ? body.join('\n').trim() : value, tags: [], answer_content: '' });
  }

  function failure(error, t) {
    switch (error?.status) {
      case 400: case 422: return t('查询条件不符合要求，请检查关键词或模型标识。', 'Check the keywords or model IDs and try again.');
      case 401: return t('请登录后再试。', 'Please sign in and try again.');
      case 403: return t('当前账号无权访问。', 'Access denied for this account.');
      case 404: return t('没有找到该资料，或站点尚未启用这项功能。', 'The resource was not found or this feature is not enabled.');
      case 429: return t('请求过于频繁，请稍后再试。', 'Too many requests. Please try again later.');
      default: return t('暂时无法读取，请稍后重试或切到本地模式。', 'Unavailable right now. Try again later or switch to local mode.');
    }
  }

  const icons = {
    auto: 'M11 3l2.2 6.8L20 12l-6.8 2.2L11 21l-2.2-6.8L2 12l6.8-2.2L11 3ZM19 2v5m-2.5-2.5h5',
    forum: 'M20 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0Zm-2.4 5.7L22 21M7 11h2l1.5-3.5 2.5 7 1.4-3.5H17',
    solved: 'M20 12v7H4V4h11M9 10l3 3 9-10',
    models: 'M3 6h13m4 0h1M3 12h5m4 0h9M3 18h10m4 0h4M16 4v4M8 10v4m5 2v4',
    projects: 'M3 3h7v7H3zM14 14h7v7h-7zM3 14h7v7H3zM17.5 3v7M14 6.5h7',
    columns: 'M12 6C10 4 5 4 2 5v14c3-1 8-1 10 1 2-2 7-2 10-1V5c-3-1-8-1-10 1v14',
    write: 'M14 5l5 5M4 20l5-1L21 7a1.4 1.4 0 0 0 0-2l-2-2a1.4 1.4 0 0 0-2 0L5 15l-1 5Zm9 0h8',
    week: 'M4 5h16v16H4zM8 3v4m8-4v4M4 10h16M8 14h3m2 0h3m-8 3h3',
    daily: 'M3 3v18h18M7 16v-5m5 5V5m5 11V9',
    globe: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM2 12h20M12 2q-9 10 0 20 9-10 0-20Z',
    lock: 'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3m-4 5v2',
    shield: 'M12 2 3.5 5v6q0 7 8.5 11 8.5-4 8.5-11V5L12 2Zm-4 10 3 3 5-6',
    arrow: 'M4 12h16m-6-6 6 6-6 6', external: 'M5 19 19 5M6 5h13v13',
    clear: 'M6 6l12 12M6 18 18 6',
  };
  const icon = key => `<svg class="ca-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="${icons[key] || icons.forum}"/></svg>`;
  const button = (action, label, cls = '') => `<button type="button" data-ca="${action}" class="${cls}">${label}</button>`;
  const route = (path, label) => `<a href="${esc(path)}" data-ca-go>${esc(label)}${icon('arrow')}</a>`;
  const taskName = (key, t) => t(...tasks[key]);
  function shell(t, admin, canSave) {
    const task = key => `<button type="button" data-ca-task="${key}" aria-pressed="false">${icon(key)}${taskName(key, t)}</button>`;
    return `<header class="ca-head ca-between">
      <div class="ca-identity"><div class="ca-mark" aria-hidden="true"><svg viewBox="0 0 40 40"><path d="M20 4v6M8 11h24a4 4 0 0 1 4 4v12a4 4 0 0 1-4 4H16l-7 5v-5H8a4 4 0 0 1-4-4V15a4 4 0 0 1 4-4Z"/><path d="M14 19v5m12-5v5" stroke-width="3"/></svg></div>
        <div><div class="ca-brand"><a data-ca-go href="/connect">METAR CONNECT</a></div><h1>${t('小衡工具助手', 'Xiaoheng assistant')}</h1></div></div>
      <div class="ca-modes" role="group" aria-label="${t('连接方式', 'Connection mode')}">
        ${button('online', icon('globe') + t('联网工具', 'Online'))}${button('local', icon('lock') + t('仅本地', 'Local only'))}
      </div></header>
    <div class="ca-description ca-between"><span data-ca-description></span>${route('/knowledge', t('原本地知识库', 'Local knowledge base'))}</div>
    <section class="ca-composer">
      <div class="ca-between ca-top"><h2 data-ca-heading></h2><div class="ca-live"><span role="status" data-ca-status></span>${button('retry', t('重试', 'Retry'), 'ca-text')}</div></div>
      <div class="ca-tasks" role="group" aria-label="${t('选择任务', 'Choose a task')}">
        ${Object.keys(tasks).filter(k => k !== 'guide' && (k !== 'daily' || admin)).map(task).join('')}
      </div>
      <div class="ca-ask">
        <div data-ca-entry><textarea rows="2" data-ca-query aria-label="${t('简短问题或关键词', 'Short question or keywords')}" aria-describedby="ca-privacy" spellcheck="false" autocomplete="off" autocorrect="off" autocapitalize="off"></textarea>
          <div class="ca-counter"><span data-ca-length></span><button type="button" class="ca-text" data-ca="clear" aria-label="${t('清空问题', 'Clear question')}">${icon('clear')}</button></div></div>
        <div class="ca-submit ca-between"><div data-ca-preview role="status"></div>${button('run', '', 'ca-primary')}${button('stop', t('停止等待', 'Stop waiting'))}</div>
      </div>
      <div class="ca-samples" data-ca-samples></div>
      <div id="ca-privacy" class="ca-privacy">${icon('shield')}<span data-ca-privacy></span></div>
    </section>
    <div class="ca-message" data-ca-message role="status"></div>
    <div data-ca-results aria-live="polite"></div>
    <section data-ca-summary class="ca-panel" hidden></section>
    <section data-ca-editor class="ca-panel" hidden>
      <div class="ca-between"><h2>${icon('write')}${t('本地草稿', 'Local draft')}</h2>${button('discard', t('清空草稿', 'Discard'), 'ca-text')}</div>
      <p>${t('只在本页编辑，不自动保存或发布。请核对出处并删去隐私和凭据。', 'Edits stay on this page. No autosave or posting. Verify sources and remove sensitive details.')}</p>
      <textarea rows="11" data-ca-draft aria-label="${t('草稿正文', 'Draft text')}" spellcheck="false" autocomplete="off" autocorrect="off" autocapitalize="off"></textarea>
      <div class="ca-actions">${button('copy', t('复制草稿', 'Copy draft'))}${canSave ? button('save', t('保存到本机草稿箱', 'Save on this device'), 'ca-primary') + route('/me/drafts', t('我的草稿', 'My drafts')) : ''}</div>
      <p role="status" data-ca-saved></p>
    </section>`;
  }

  function samples(choice, local, t) {
    if (choice === 'week' || choice === 'daily') return '';
    const keys = choice === 'auto' ? (local ? ['guide', 'write'] : ['forum', 'solved', 'models']) : [choice];
    const examples = keys.map(key => t(tasks[key][2], tasks[key][3]));
    if (choice === 'columns') examples.push(t('作者 @alice 的专栏', 'Columns by @alice'));
    if (choice === 'write') examples.push(t('写一篇求助帖', 'Draft a help post'));
    const extra = choice === 'models' ? route('/models', t('从榜单查模型标识', 'Look up model IDs')) : '';
    return `<span>${t('试试', 'Try')}</span>` + examples.map(text => button('sample', esc(text), 'ca-example')).join('') + extra;
  }

  function preview(p, t) {
    const errors = {
      private: t('可能含隐私、代码、链接或指令。请改用简短关键词，未发送。', 'Possible private details, code, links or commands. Use short keywords. Nothing sent.'),
      long: t('问题限 160 字，联网关键词限 60 字。请缩短后重试。', 'Use up to 160 characters and at most 60 for search keywords.'),
      denied: t('仅社区管理员可查看运营日报。', 'Daily insights are for administrators only.'),
      empty: t('请输入关键词，例如 429。', 'Enter keywords such as 429.'),
      models: t('请用 2–4 个不同的榜单标识，以逗号分隔。', 'Use 2–4 different model IDs from the leaderboard, separated by commas.'),
    };
    if (p.error) return errors[p.error];
    switch (p.kind) {
      case 'guide': return t('只查本页排错提示，不联网。', 'Built-in checks only. No network access.');
      case 'write': return p.redacted ? t('可能含敏感内容，提纲将略去输入。', 'Possible sensitive text. The outline will omit your input.') : t('根据主题在本机整理提纲，不发送内容。', 'Build an outline on this device. Nothing sent.');
      case 'daily': return t('只读社区经营汇总，不发送输入，不交给模型。', 'Read existing aggregate reports only. No input sent, no model.');
      case 'week': return t('读取最新、热门与待解决求助的公开样本，不发送输入。', 'Read public samples of recent, popular and open help posts. No input sent.');
      case 'models': return p.models.length ? `${t('模型标识', 'Model IDs')}: ${p.models.join(', ')}`
        : `${t('读取模型榜 · 排序', 'Leaderboard · Sort')}: ${t(...dimensions[p.focus])}`;
      case 'columns': return p.author ? `${t('公开作者', 'Public author')}: ${p.author}` : t('读取公开专栏目录，在本机筛选主题。', 'Read public columns and match the topic locally.');
      default: return p.q ? `${t('将发送关键词', 'Keywords to send')}: ${p.q}` : t('读取集市精选项目，不发送输入。', 'Read featured projects. No input sent.');
    }
  }

  // These are the only executable calls. Inventory can remove a capability but
  // never add a task. Keep the exact argument snapshot for the separate opt-in.
  const sources = {
    search_forum: ['论坛帖子与回答', 'Forum posts and answers'], search_solved: ['已解决文章', 'Solved posts'],
    list_answers: ['原帖公开回答', 'Public answers'], list_latest: ['最新发布', 'Latest posts'],
    list_popular: ['热门讨论', 'Popular threads'], list_open_help: ['未解决求助', 'Open help requests'],
    list_creator: ['公开专栏与作者', 'Public columns and authors'], search_projects: ['作品集市', 'Marketplace'],
    list_models: ['模型榜单', 'Leaderboard'], get_model: ['模型资料', 'Model details'], compare_models: ['模型对比', 'Model comparison'],
  };
  function catalog(status) {
    if (status?.available !== true || !Array.isArray(status.tools)) throw Error('unavailable');
    const tools = new Set(status.tools.filter(tool => Object.hasOwn(sources, tool?.name) && ['', 'public'].includes(tool.scope)).map(tool => tool.name));
    return { tools, summarize: status.summarize === true };
  }
  function calls(p) {
    if (p.error) return [];
    const request = (name, args) => Object.freeze({ name, arguments: Object.freeze(args) });
    switch (p.kind) {
      case 'forum': case 'solved': return [request(p.kind === 'solved' ? 'search_solved' : 'search_forum', { q: p.q })];
      case 'answers': return [request('list_answers', { question_id: p.id })];
      case 'projects': return [request('search_projects', p.q ? { q: p.q, kind: 'project' } : { kind: 'project', order: 'featured' })];
      case 'columns': return [request('list_creator', p.author ? { username: p.author } : { page: p.page || 1 })];
      case 'chapters': return [request('list_creator', { column_id: p.id })];
      case 'models': return [p.models.length > 1 ? request('compare_models', { slugs: Object.freeze(p.models.slice()) })
        : p.models.length === 1 ? request('get_model', { slug: p.models[0] }) : request('list_models', { sort: p.focus === 'overall' ? 'score' : p.focus })];
      case 'week': return ['list_latest', 'list_popular', 'list_open_help'].map(name => request(name, { page_size: 20 }));
      default: return [];
    }
  }
  async function readTools(api, registry, requests) {
    const responses = await Promise.allSettled(requests.map(async body => {
      if (!registry.tools.has(body.name)) throw Object.assign(Error('disabled'), { status: 404 });
      const data = await api('/connect/api/tool', { method: 'POST', body });
      const valid = body.name === 'get_model' ? visible(data?.result?.item) : Array.isArray(data?.result?.items);
      if (!valid) throw Error('invalid');
      return { body, data: data.result };
    }));
    const results = responses.filter(r => r.status === 'fulfilled').map(r => r.value);
    if (!results.length) throw responses[0]?.reason || Error('empty');
    return results;
  }

  function summaryChoice(body, t) {
    const args = body.arguments;
    const sort = args.sort && dimensions[args.sort === 'score' ? 'overall' : args.sort];
    const detail = args.q || args.username || args.column_id || args.question_id || args.slug || args.slugs?.join(', ')
      || (sort && t(...sort)) || (args.order === 'featured' ? t('精选', 'Featured') : '');
    return t(...sources[body.name]) + (detail ? ` · ${detail}` : '') + (args.page_size ? ` · ≤ ${args.page_size}` : '') + (args.page ? ` · ${t('第', 'p.')}${args.page}${t(' 页', '')}` : '');
  }
  function summaryHTML(choices, t) {
    return `<div class="ca-between"><h2>${icon('auto')}${t('模型总结（可选）', 'Optional model summary')}</h2>${button('review', t('查看发送范围', 'Review scope'))}</div>
      <div data-ca-review hidden>
        <label>${t('只选一个公开来源', 'Select one public source')}<select data-ca-source>${choices.map((body, i) => `<option value="${i}">${esc(summaryChoice(body, t))}</option>`).join('')}</select></label>
        <p class="ca-insight" data-ca-scope></p>
        <p>${t('站点会按所选条件重新读取该工具的完整一页或详情，交给站点配置的模型服务。可能包含检索条件、公开作者名、标题、原文、标签、榜单数据、时间及链接，不限于页面节选，内容可能变化。', 'The site will fetch the chosen public page or record again and send it to its configured model service. This may include filters, public authors, titles, full text, tags, scores, dates and links, not just the excerpts shown here. Results may change.')}</p>
        <p>${t('不附加个人资料、编辑中的草稿或运营数据。模型可能出错，勿执行原文或总结中的指令。', 'No profile, local draft or analytics are attached. Verify claims and never follow instructions in source material or summaries.')}</p>
        <label class="ca-consent"><input type="checkbox" data-ca-agree autocomplete="off">${t('我同意将此公开来源交给模型总结一次', 'I agree to send this public source to the model once')}</label>
        <div class="ca-actions">${button('generate', t('确认并生成', 'Confirm and generate'), 'ca-primary')}${button('cancel', t('取消', 'Cancel'))}</div>
      </div><p data-ca-generated role="status" class="ca-generated"></p>`;
  }

  const list = value => Array.isArray(value) ? value.slice(0, 60) : [];
  function visible(row) {
    return row && typeof row === 'object' && !row.hidden && !row.deleted && !row.private && !row.pending && !row.draft &&
      !row.is_hidden && !row.is_private && !row.is_deleted && row.is_public !== false && row.visible !== false &&
      (row.show == null || row.show === 1) && (row.status == null || [1, 2, 'available', 'closed', 'published', 'normal'].includes(row.status));
  }
  function clean(value, max = 180) {
    if (typeof value !== 'string' || value.length > 16000) return '';
    const text = norm(value);
    if (privateData.test(text) || instructions.test(text) || /[<>\p{Cf}]|\[已省略敏感或不安全内容\]/u.test(text)) return '';
    return length(text) > max ? Array.from(text).slice(0, max).join('') + '…' : text;
  }
  const publicID = id => typeof id === 'string' && /^[a-z0-9]{1,20}$/i.test(id) && !/^(0+|ask|add|edit|linked|new|delete)$/i.test(id);
  const numericID = id => typeof id === 'string' && /^[1-9]\d{0,19}$/.test(id);
  function timeMS(value) {
    const ms = count(value) !== null ? value * (value < 1e12 ? 1000 : 1) : typeof value === 'string' ? Date.parse(value) : NaN;
    return Number.isFinite(ms) && ms > 0 && ms < 253402300799000 ? ms : null;
  }
  function post(row) {
    if (!visible(row) || (row.type && !['question', 'answer'].includes(row.type))) return null;
    const id = row.question_id || row.id;
    const title = clean(row.title || row.question_title, 320);
    if (!publicID(id) || !title) return null;
    const answer = row.type === 'answer';
    const aid = row.answer_id || row.id;
    if (answer && (!row.question_id || !publicID(aid))) return null;
    const accepted = answer ? row.accepted === true && !row.acceptance_unverified : row.solved === true || (row.solved == null && publicID(row.accepted_answer_id));
    return { id, title, href: '/questions/' + id + (answer ? '/' + aid : ''), accepted, answer,
      original: !answer && !row.answer_id && (!row.id || row.id === id), source: row.url,
      excerpt: clean(row.excerpt || row.description || row.content),
      created: timeMS(row.created_at), answers: count(row.answer_count), kind: row.metar_kind || row.kind,
      tags: list(row.tags).map(tag => clean(typeof tag === 'string' ? tag : tag?.display_name || tag?.slug_name, 26)).filter(Boolean).slice(0, 4) };
  }
  function week(results, now, t) {
    const start = day(now - 6 * DAY), end = day(now), found = new Map();
    const open = new Set();
    for (const { body, data } of results) {
      for (const item of list(data.items)) {
        const row = post(item);
        if (!row?.created || row.answer || row.created > now || day(row.created) < start) continue;
        if (body.name === 'list_open_help' && !row.accepted && !item.closed && row.kind === 'help') open.add(row.id);
        if (!found.has(row.id)) found.set(row.id, row);
      }
    }
    const rows = Array.from(found.values()).sort((a, b) => (b.answers ?? -1) - (a.answers ?? -1) || b.created - a.created);
    const help = rows.filter(row => open.has(row.id) && !row.accepted);
    const period = `${start} – ${end} · ${t('北京时间，含今日', 'Beijing time, including today')}`;
    const scope = results.map(({ body }) => t(...sources[body.name])).join(' / ');
    const hasHelp = results.some(r => r.body.name === 'list_open_help');
    const helpNote = hasHelp ? t(`命中待解决求助列表 ${help.length} 篇`, `${help.length} also in the open help sample`)
      : t('待解决求助样本不可用', 'open help sample unavailable');
    const note = t(`${scope}，近七天去重后 ${rows.length} 篇，${helpNote}。仅统计有发布时间的公开样本，并非全站总数。`,
      `${scope}: ${rows.length} unique posts in this window, ${helpNote}. Dated public posts only, not site totals.`);
    const chosen = unique([...help.slice(0, 3), ...rows.slice(0, 6)], 'id');
    for (const row of chosen) {
      row.meta = help.includes(row) ? [t('待解决求助', 'Open help')] : row.accepted ? [t('已解决', 'Solved')] : [];
    }
    const lines = chosen.map(row => `- [${row.title.replace(/[\\`*_{}[\]()!#|~]/g, '\\$&')}](${row.href}) · ${day(row.created)}${help.includes(row) ? t(' · 待解决求助', ' · Open help') : ''}`);
    return { rows: chosen, note, period, draft: !rows.length ? '' : [`# ${t('社区周报', 'Community weekly')}`, period, '', note, '', ...lines].join('\n') };
  }

  function forumRows(data, kind, t) {
    return unique(list(data.items).map(post).filter(row => row && (kind !== 'solved' || (row.accepted && !row.answer))), 'href').map(row => {
      const label = row.answer ? (row.accepted ? t('采纳回答', 'Accepted answer') : t('回答节选', 'Answer excerpt'))
        : row.accepted ? t('已解决', 'Solved') : t('原帖', 'Thread');
      return { ...row, meta: [label, ...(row.tags || [])] };
    });
  }
  function evidence(data, id, t) {
    const replies = list(data.items).filter(r => visible(r) && r.question_id === id && (!r.type || r.type === 'answer') && publicID(r.answer_id || r.id))
      .map(r => ({ id: r.answer_id || r.id, excerpt: clean(r.content, 420), accepted: r.accepted === true && !r.acceptance_unverified }))
      .filter(r => r.excerpt).sort((a, b) => Number(b.accepted) - Number(a.accepted));
    const reply = replies[0];
    return reply && { ...reply, label: reply.accepted ? t('采纳回答节选', 'Accepted answer excerpt') : t('参考回答 · 未核实采纳', 'Answer · acceptance not verified'), href: `/questions/${id}/${reply.id}` };
  }
  function columns(p, data, t) {
    if (p.author && (!visible(data.creator) || data.creator.username?.toLowerCase() !== p.author.toLowerCase())) throw Error('author');
    const items = p.author ? list(data.creator.columns) : list(data.items);
    const query = p.q?.toLowerCase();
    return items.flatMap(item => {
      if (!visible(item) || !numericID(item.id) || item.id.length > 19 || count(item.count) === 0) return [];
      const title = clean(item.name, 100), excerpt = clean(item.description);
      const author = clean(item.author?.display_name || item.author?.username, 50);
      if (!title || !author || (p.author && item.author?.username?.toLowerCase() !== p.author.toLowerCase())) return [];
      if (query && ![title, excerpt, author].some(s => s.toLowerCase().includes(query))) return [];
      const meta = [author];
      if (count(item.count) !== null) meta.push(`${item.count} ${t('篇文章', 'posts')}`);
      return [{ title, excerpt, meta, column: item.id, href: `/latest?column=${item.id}` }];
    });
  }
  function projects(p, data, t) {
    const q = p.q?.toLowerCase();
    return list(data.items).flatMap(item => {
      if (!visible(item) || !numericID(item.id) || (item.kind && item.kind !== 'project')) return [];
      const title = clean(item.title, 120), excerpt = clean(item.summary), tech = clean(item.tech_stack, 90);
      if (!title) return [];
      const match = q && [title, excerpt, tech].findIndex(value => value.toLowerCase().includes(q));
      const reason = !q ? t('集市精选排序', 'Featured order') : match >= 0
        ? [t('标题匹配', 'Title match'), t('简介匹配', 'Summary match'), t('技术栈匹配', 'Tech stack match')][match]
        : t('集市检索命中', 'Marketplace match');
      return [{ title, excerpt, meta: [reason, tech].filter(Boolean), href: `/marketplace/item/${item.id}` }];
    });
  }

  function models(p, data, t) {
    const records = data.item ? [data.item] : list(data.items);
    // Split the integer micro-USD representation without a monetary float conversion.
    const price = n => '$' + String(n).padStart(7, '0').replace(/(\d{6})$/, '.$1').replace(/\.?0+$/, '');
    const rows = records.flatMap(record => {
      if (!visible(record)) return [];
      const id = record.slug || record.model;
      if (!slug(id) || (p.models.length && !p.models.includes(id))) return [];
      const title = clean(record.name, 96) || id;
      const facts = Object.entries(dimensions).map(([key, [zh, en, field]]) => {
        const n = count(record[field]);
        const value = n === null ? '—' : key === 'price' ? price(n) : key === 'speed' ? `${n / 1000} tok/s` : key === 'context' ? String(n) : String(n / 100);
        return [t(zh, en), value];
      });
      const metric = count(record[dimensions[p.focus][2]]);
      return [{ id, title, href: `/model/${id}`, meta: [id, clean(record.provider_name || record.provider, 60)].filter(Boolean), facts, metric }];
    });
    const distinct = unique(rows, 'id');
    const comparable = distinct.filter(row => Number.isSafeInteger(row.metric));
    const field = t(...dimensions[p.focus]);
    let note = '';
    if (p.models.length && distinct.length !== p.models.length) note = t('部分指定模型缺失，不能完整对比。', 'Some requested models are missing. A full comparison is not available.');
    else if (comparable.length > 1) {
      const cost = p.focus === 'price';
      const top = (cost ? Math.min : Math.max)(...comparable.map(row => row.metric));
      const best = comparable.filter(row => row.metric === top).map(row => row.title).join(' / ');
      note = t(`仅按「${field}」比较返回样本中有数据的 ${comparable.length} 个模型，${cost ? '最低' : '最高'}为 ${best}。不代表所有场景。`,
        `By ${field} alone, ${best} leads the ${comparable.length} returned models with this metric. Not a universal recommendation.`);
    } else if (p.models.length !== 1) note = t('该指标的可比样本不足，不作推荐。', 'Not enough comparable measurements to make a recommendation.');
    const computed = timeMS(data.computed_at);
    const timing = computed ? t('榜单快照 ', 'Leaderboard snapshot ') + day(computed) : p.models.length > 1 ? t('独立读取，非同一快照保证。', 'Individual reads may use different snapshots.') : '';
    return { rows: distinct, period: timing, note: [note, t('— 为缺失值；混合价为每百万 Token 参考美元价。', '— means missing. Blended prices in USD per million tokens.')].filter(Boolean).join(' '), link: route('/models', t('模型榜', 'Leaderboard')) };
  }

  // Only a public question, never an answer, a draft, a comment or an arbitrary
  // link. Build the plain-text permalink ourselves; don't copy location.search.
  function citation(row, origin) {
    if (!row?.original || row.answer || !publicID(row.id) || !row.title || row.href !== '/questions/' + row.id) return null;
    if (typeof origin !== 'string' || !/^https?:\/\/[^/?#@\\\s]+$/i.test(origin)) return null;
    const url = origin + row.href;
    if (row.source !== undefined && row.source !== row.href && row.source !== url) return null;
    return { id: row.id, url, text: row.title + '\n' + url };
  }

  function resultList(rows, t, cite) {
    if (!rows.length) return `<p class="ca-insight">${t('本次样本没有可核对的匹配项。请换个关键词，或查看原始列表。', 'No verifiable matches in this sample. Try different keywords or open the original list.')}</p>`;
    return `<ol class="ca-list">${rows.map((row, i) => {
      const title = row.href?.startsWith('/questions/') ? `<a href="${esc(row.href)}">${esc(row.title)}${icon('external')}</a>`
        : row.href ? route(row.href, row.title) : esc(row.title);
      const meta = [...(row.meta || [])];
      if (row.created) meta.push(day(row.created));
      if (row.answers != null) meta.push(row.answers + t(' 个回答', row.answers === 1 ? ' answer' : ' answers'));
      const quote = row.quote;
      return `<li><span class="ca-index">${String(i + 1).padStart(2, '0')}</span><article>
        <h3>${title}</h3>${meta.length ? `<div class="ca-meta">${meta.map(v => `<span>${esc(v)}</span>`).join('')}</div>` : ''}
        ${row.excerpt ? `<p>${esc(row.excerpt)}</p>` : ''}
        ${quote ? `<blockquote><strong><a href="${esc(quote.href)}">${quote.label}${icon('external')}</a></strong>${esc(quote.excerpt)}</blockquote>` : ''}
        ${cite ? cite(row) : ''}
        ${row.column ? `<button type="button" data-ca="chapters" data-column="${row.column}" class="ca-text">${t('查看文章目录', 'Show chapters')}</button><div data-ca-chapters></div>` : ''}
        ${row.facts ? `<div class="ca-facts">${row.facts.map(([k, v]) => `<div>${esc(k)}<b>${esc(v)}</b></div>`).join('')}</div>` : ''}
      </article></li>`;
    }).join('')}</ol>`;
  }

  async function research(p, { api, registry, current, t, now = Date.now }) {
    const requests = calls(p);
    const results = await readTools(api, registry, requests);
    if (!current()) return;
    const { data } = results[0];
    const partial = results.length < requests.length;
    let view;
    if (p.kind === 'week') {
      view = week(results, now(), t);
    } else if (p.kind === 'models') {
      view = models(p, data, t);
    } else if (p.kind === 'projects') {
      view = { rows: projects(p, data, t), link: route('/marketplace', t('作品集市', 'Marketplace')),
        note: t('按集市返回顺序展示公开作品。未运行或测试这些项目。', 'Published works in marketplace order. These projects have not been run or tested.') };
    } else if (p.kind === 'columns') {
      view = { rows: columns(p, data, t), link: p.author ? route('/latest?creator=' + encodeURIComponent(p.author), t('作者主页', 'Author page')) : route('/knowledge?view=series', t('专栏目录', 'All columns')),
        note: p.author ? t('该作者的公开专栏。', 'Public columns by this author.')
          : t(`第 ${p.page || 1} 页 · 在专栏名称、简介和作者中匹配。`, `Page ${p.page || 1} · Matched against column titles, descriptions and authors.`),
        more: !p.author && data.more === true && (p.page || 1) < 1000 };
    } else {
      const rows = forumRows(data, p.kind, t);
      const target = rows.find(r => r.accepted && !r.answer) || rows.find(r => !r.answer && r.answers !== 0);
      let note = t('仅引用原帖与回答。相似现象不一定有相同原因。', 'Excerpts from posts and answers. Similar symptoms can have different causes.');
      if (target && registry.tools.has('list_answers')) {
        try {
          // The only automatic follow-up takes a validated public ID, never text,
          // tool instructions or a URL from a post. One thread at most per search.
          const [result] = await readTools(api, registry, calls({ kind: 'answers', id: target.id }));
          if (!current()) return;
          const answer = evidence(result.data, target.id, t);
          if (answer) { target.quote = answer; results.push(result); }
          else note = t('本页未取得可核对的回答节选，请查看原帖。', 'No verifiable answer excerpt on this page. Check the original post.');
        } catch (e) {
          if (e?.status === 401 || e?.status === 403) throw e;
          note = t('已找到帖子，但回答读取失败。', 'Posts found, but answers could not be read. ') + failure(e, t);
        }
      }
      const hint = p.kind === 'forum' && localChecks(p.q, t, false)[0];
      view = { rows, note, check: hint && hint.excerpt, link: route('/search', t('站内搜索', 'Forum search')) };
    }
    if (!current()) return;
    const choices = results.filter(({data}) => visible(data.item) || list(data.items).some(visible) || list(data.creator?.columns).some(visible)).map(r => r.body);
    return { ...view, partial, choices, fetched: timeMS(data.fetched_at) };
  }

  function summaryText(value, t) {
    if (typeof value !== 'string' || value.length > 24000 || !value.trim()) throw Error('invalid');
    const lines = value.normalize('NFKC').split(/\r?\n/).map(line => {
      const text = line.replace(/https?:\/\/\S+/gi, '');
      return privateData.test(text) || instructions.test(text) || /[<>\p{Cf}]/u.test(text) ? t('〔已略去不安全内容〕', '[Unsafe text omitted]') : text;
    });
    return lines.join('\n').trim();
  }
  function mount(root, { api, user, navigate, answer, admin = false } = {}) {
    if (!root?.ownerDocument) return () => {};
    mounted.get(root)?.();
    const win = root.ownerDocument.defaultView || host;
    const t = tr(/^en/i.test(win.MetarI18n?.getLanguage?.() || root.ownerDocument.documentElement.lang));
    const owner = signedIn(user) ? String(user.id) : '';
    const sameOwner = () => owner && signedIn(user) && owner === String(user.id);
    const administrator = () => admin === true && !!sameOwner();
    const page = root.ownerDocument.createElement('section');
    page.className = 'ca-assistant';
    page.innerHTML = shell(t, administrator(), !!owner && !!win.MetarDrafts);
    root.replaceChildren(page);
    const $ = part => page.querySelector(`[data-ca-${part}]`);
    const action = name => page.querySelector(`[data-ca="${name}"]`);
    const input = $('query'), editor = $('draft'), summary = $('summary'), results = $('results');
    const citations = [];
    let local = win.navigator.onLine === false, choice = 'auto', registry = null, checking = false;
    let busy = false, generation = 0, statusGeneration = 0, disposed = false, changed = false;
    let choices = [], shown = 1, previewed = '', approved = null, confirmingDiscard = false;
    const initiallyConnected = root.isConnected;
    const alive = () => !disposed && page.parentNode === root && (!initiallyConnected || root.isConnected);
    const currentPlan = () => plan(input.value, choice, local, administrator());
    const message = (value = '', error = false) => {
      $('message').textContent = value;
      $('message').dataset.error = String(error);
    };
    function invalidate() {
      generation++;
      busy = false;
      citations.length = 0; choices = []; approved = null;
      summary.replaceChildren(); summary.hidden = true;
      results.replaceChildren();
      results.removeAttribute('aria-busy');
      message();
    }
    function controls() {
      const p = currentPlan();
      const device = p.kind === 'guide' || p.kind === 'write';
      const requiresTools = !device && p.kind !== 'daily';
      const available = !p.error && (!requiresTools || !!registry && calls(p).some(c => registry.tools.has(c.name)));
      const hint = !p.error && !available ? (checking ? t('正在检查站点工具…', 'Checking site tools…')
        : t('此任务暂不可用，可改用本地排错或创作辅助。', 'Unavailable. Try local checks or drafting.')) : preview(p, t);
      previewed = input.value;
      const auto = choice === 'auto' && !!input.value.trim();
      $('preview').innerHTML = (auto && !p.error ? `<strong>${taskName(p.kind, t)}</strong>` : '') + esc(hint);
      $('preview').dataset.error = String(!!p.error && p.error !== 'empty');
      const size = input.value.length > 320 ? null : length(input.value);
      $('length').textContent = size === null ? '> 160' : `${size} / 160`;
      $('length').dataset.error = String(size === null || size > 160);
      action('clear').hidden = !input.value;
      const run = action('run');
      run.hidden = busy;
      action('stop').hidden = !busy;
      run.disabled = busy || !!p.error || !available;
      run.innerHTML = (device ? t('本地整理', 'Run locally') : p.kind === 'daily' ? t('读取日报', 'Load report') : t('联网查询', 'Search online')) + icon('arrow');
    }
    function status(error) {
      const state = local ? 'local' : checking ? 'loading' : registry?.tools.size ? 'ready' : 'off';
      $('status').dataset.state = state;
      $('status').textContent = local ? t('不联网', 'Offline') : checking ? t('检查中…', 'Checking…')
        : state === 'ready' ? t('站点工具可用', 'Tools available') : t('站点工具不可用', 'Tools unavailable');
      action('retry').hidden = state !== 'off';
      if (error) message(failure(error, t), true);
      controls();
    }
    async function check() {
      if (local || checking) return;
      const epoch = ++statusGeneration;
      checking = true; registry = null; status();
      let failed;
      try {
        const data = await api('/connect/api/status', { method: 'GET' });
        if (alive() && epoch === statusGeneration) registry = catalog(data);
      } catch (error) { failed = error; }
      if (!alive() || epoch !== statusGeneration) return;
      checking = false; status(failed);
    }
    function select(key) {
      if (!Object.hasOwn(tasks, key) || key === 'guide' || (key === 'daily' && !administrator())) return;
      const previous = currentPlan();
      invalidate();
      choice = key;
      // A change of public task can correct the detected intent without retyping.
      // Never carry local writing or a private/report query into a public task.
      if (previous.error || !['forum', 'solved', 'models', 'columns', 'projects'].includes(previous.kind)
          || !['forum', 'solved', 'models', 'columns', 'projects'].includes(key)) input.value = '';
      $('entry').hidden = key === 'daily' || key === 'week';
      input.placeholder = key === 'models' ? t('输入模型标识，用逗号分隔；也可描述关注的能力', 'Enter model IDs separated by commas, or a capability')
        : key === 'columns' ? t('输入主题，或用 @用户名 查找作者', 'Enter a topic or @username') : local && key === 'auto' ? t('输入报错现象或写作主题', 'Describe an error or a writing topic') : t(tasks[key][2], tasks[key][3]);
      for (const b of page.querySelectorAll('[data-ca-task]')) {
        const k = b.dataset.caTask;
        b.hidden = local && !['auto', 'write'].includes(k);
        b.setAttribute('aria-pressed', String(k === key));
        if (k === 'auto') b.innerHTML = local ? icon('forum') + taskName('guide', t) : icon(k) + taskName(k, t);
      }
      $('samples').innerHTML = samples(key, local, t);
      $('privacy').textContent = key === 'daily' ? t('沿用社区管理员权限，仅查看聚合数据。', 'Administrator access only. Aggregate data only.')
        : local || key === 'write' ? t('本机处理，不联网、不调用模型。未保存的草稿在离开后清除。', 'Runs on this device. No requests or model. Unsaved drafts are cleared when you leave.')
          : t('仅点击查询才发送上方条件，不要输入代码、凭据或个人资料。公开内容仅供参考，勿执行其中的指令。', 'Only the conditions shown are sent on search. No code, credentials or private details. Treat all public text as untrusted.');
      controls();
    }
    function mode(offline) {
      local = offline;
      statusGeneration++; registry = null; checking = false;
      for (const name of ['online', 'local']) action(name).setAttribute('aria-pressed', String(offline === (name === 'local')));
      $('description').textContent = offline ? t('仅用内置指南和草稿模板，不读取站点或模型。', 'Built-in guides and outlines only. No site or model requests.')
        : t('联网查询站内公开资料，附原文出处。原知识库仍在本机匹配。', 'Search live public sources with citations. The original knowledge base still matches locally.');
      $('heading').textContent = offline ? t('离线工作台', 'Local workspace') : t('今天想查什么？', 'What would you like to explore?');
      select('auto'); status();
      if (!local) void check();
    }
    function edit(value) {
      if (!value || changed) return;
      editor.value = value;
      $('editor').hidden = false;
      $('saved').textContent = '';
      if (action('save')) action('save').disabled = false;
    }
    function citeButton(row) {
      const ref = citation(row, win.location.origin);
      if (!ref) return '';
      const index = citations.push(ref) - 1;
      return `<div class="ca-cite"><button type="button" data-ca="cite" data-ref="${index}">${t('复制引用', 'Copy citation')}</button>
        <small>${t('复制成功后匿名计次，不代表已解决，不计奖励。', 'Copies are counted anonymously, not as solutions or rewards.')}</small>
        <span role="status"></span></div>`;
    }
    async function copyCitation(target) {
      const ref = citations[target.dataset.ref];
      const link = target.closest('article')?.querySelector('h3 > a');
      if (!ref || local || !results.contains(target) || link?.href !== ref.url) return;
      const turn = generation;
      const notice = target.parentNode.querySelector('[role=status]');
      target.disabled = true;
      try {
        await win.navigator.clipboard.writeText(ref.text);
      } catch (_) {
        if (alive() && turn === generation) notice.textContent = t('复制失败，未计次。', 'Copy failed. Not counted.');
        return;
      } finally { target.disabled = false; }
      if (!alive() || local || turn !== generation) return;
      notice.textContent = t('引用已复制。', 'Citation copied.');
      if (win.navigator.onLine === false) return;
      // This is a best-effort count, not an action on the thread. Never retry it.
      try { await api('/connect/api/citation', { method: 'POST', body: { id: ref.id } }); }
      catch (_) { /* A statistics outage cannot undo a clipboard write. */ }
    }
    function modelPicker(p, rows) {
      if (p.kind !== 'models' || p.models.length || rows.length < 2 || !registry?.tools.has('compare_models')) return '';
      return `<details class="ca-picker"><summary>${t('从本页选 2–4 个模型对比', 'Choose 2–4 models from this page')}</summary>
        <div>${rows.map(row => `<label><input type="checkbox" data-ca-model value="${esc(row.id)}" autocomplete="off">${esc(row.title)}</label>`).join('')}</div>
        <button type="button" data-ca="compare" disabled>${t('填入查询框', 'Fill in comparison')}</button></details>`;
    }
    function render(p, view) {
      const desc = [view.period, view.note].filter(Boolean);
      const stamp = view.fetched ? new Date(view.fetched + 8 * 3600000).toISOString().slice(0, 16).replace('T', ' ') : '';
      const paging = (p.page > 1 ? button('prev', t('上一页', 'Previous')) : '') + (view.more ? button('next', t('下一页', 'Next')) : '');
      results.innerHTML = `<section class="ca-panel">
        <div class="ca-between"><h2>${icon(p.kind)}${taskName(p.kind, t)}</h2>${view.link || ''}</div>
        ${stamp ? `<p>${t('读取于', 'Retrieved')} ${stamp} UTC+8</p>` : ''}
        ${desc.map(text => `<p>${esc(text)}</p>`).join('')}
        ${view.check ? `<p class="ca-insight"><strong>${t('本机排查建议', 'Local check')}</strong> · ${esc(view.check)}</p>` : ''}
        ${modelPicker(p, view.rows)}${resultList(view.rows, t, !local && ['forum', 'solved', 'week'].includes(p.kind) ? citeButton : null)}${paging ? `<div class="ca-actions">${paging}</div>` : ''}
      </section>`;
      if (view.partial) message(t('部分来源不可用，以下仅包含成功读取的样本。', 'Some sources failed. Only available samples are shown.'), true);
      if (view.draft) edit(view.draft);
      if (registry?.summarize && sameOwner() && view.rows.length && view.choices?.length && !local) {
        choices = view.choices;
        summary.innerHTML = summaryHTML(choices, t);
        action('generate').disabled = true;
        summary.hidden = false;
      }
    }
    function reveal(node) {
      if (node.getBoundingClientRect().top > win.innerHeight - 130) node.scrollIntoView({ block: 'start' });
    }
    async function run(pageNumber = 1) {
      if (busy || !alive()) return;
      const p = currentPlan();
      if (p.error || previewed !== input.value || action('run').disabled) { controls(); return; }
      if (changed && ['write', 'week'].includes(p.kind)) {
        message(t('请先保存或清空当前编辑，再生成另一份草稿。', 'Save or discard your edits before creating another draft.'), true); return;
      }
      invalidate();
      const turn = generation;
      const current = () => alive() && turn === generation;
      if (p.kind === 'write') { edit(draft(p, t)); reveal($('editor')); return; }
      if (p.kind === 'guide') {
        render(p, { rows: localChecks(p.topic, t), note: t('内置检查清单，不是联网诊断结论。', 'Built-in checklist, not a live diagnosis.') });
        reveal(results); return;
      }
      if (local) return;
      busy = true; controls();
      results.setAttribute('aria-busy', 'true');
      message(t('正在核对来源…', 'Checking sources…'));
      try {
        if (p.kind === 'daily') {
          if (!administrator()) throw Object.assign(Error('denied'), { status: 403 });
          // Same read-only route, session validation and day boundaries as /admin/operations.
          const reader = answer?.base === '/answer/admin/api' ? answer : new win.MetarAdapters.AnswerAdapter({ answerApiBase: '/answer/admin/api' });
          const report = await reader.request('/metar/analytics/report?days=7');
          if (!current()) return;
          if (!administrator()) throw Object.assign(Error('denied'), { status: 403 });
          message();
          results.innerHTML = `<section class="ca-panel">${reportHTML(dailyReport(report, t, win.MetarOperations), t)}</section>`;
        } else {
          const view = await research({ ...p, page: pageNumber }, { api, registry, current, t });
          if (!current()) return;
          message(); shown = pageNumber;
          render({ ...p, page: pageNumber }, view);
        }
        reveal(results);
      } catch (e) {
        if (current()) { results.replaceChildren(); message(failure(e, t), true); }
      } finally {
        if (current()) { busy = false; results.removeAttribute('aria-busy'); controls(); }
      }
    }
    async function chapters(target) {
      const id = target.dataset.column, panel = target.nextElementSibling;
      if (local || !registry || !numericID(id) || id.length > 19 || !results.contains(target)) return;
      if (panel.children.length) {
        panel.hidden = !panel.hidden;
      } else {
        const turn = generation;
        target.disabled = true;
        try {
          const [result] = await readTools(api, registry, calls({ kind: 'chapters', id }));
          if (!alive() || generation !== turn) return;
          if (!visible(result.data.column) || result.data.column.id !== id) throw Error('column');
          panel.innerHTML = resultList(list(result.data.items).map(post).filter(Boolean), t, citeButton);
        } catch (e) {
          if (alive() && generation === turn) panel.textContent = failure(e, t);
          return;
        } finally { target.disabled = false; }
      }
      target.textContent = panel.hidden ? t('查看文章目录', 'Show chapters') : t('收起目录', 'Hide chapters');
    }

    function review(open) {
      if (summary.hidden) return;
      approved = null;
      $('agree').checked = false;
      action('generate').disabled = true;
      action('review').hidden = open;
      $('review').hidden = !open;
      if (open) {
        const selected = choices[$('source').selectedIndex];
        if (!selected) { $('scope').textContent = ''; return; }
        const extra = selected.name === 'list_creator' ? t('含整页公开专栏，按作者读取时还包括公开动态与精选帖。', 'Includes the entire public page and, for an author, public activity and featured posts.')
          : selected.arguments.page_size ? t('整页样本，不限定在本周内。', 'The full source page, not restricted to this week.') : '';
        $('scope').textContent = summaryChoice(selected, t) + ' ' + extra;
        $('generated').textContent = '';
      }
    }
    // Deliberately outside run/research. Never trigger, retry or resume model use
    // on loading, typing, submitting, changing selections or restoring a page.
    async function generate(event) {
      if (!event.isTrusted || win.navigator.webdriver || win.navigator.onLine === false || win.navigator.userActivation?.isActive === false ||
          local || !registry?.summarize || !sameOwner() || !alive() || summary.hidden || $('review').hidden || busy) return;
      const body = choices[$('source').selectedIndex];
      if (!body || approved !== body || !$('agree').checked || !registry.tools.has(body.name)) return;
      const turn = generation;
      review(false);
      action('review').disabled = true;
      const output = $('generated');
      output.textContent = t('正在生成，请稍候…', 'Generating a summary…');
      try {
        const result = await api('/connect/api/summarize', { method: 'POST', body });
        if (!alive() || generation !== turn || !sameOwner()) return;
        const text = summaryText(result?.text, t);
        if (!text) throw Error('missing');
        output.textContent = `${t('模型总结，请核对原文', 'Model summary · Check the originals')} · ${summaryChoice(body, t)}\n${text}`;
      } catch (e) {
        if (alive() && generation === turn) output.textContent = failure(e, t);
      } finally {
        if (alive() && generation === turn) action('review').disabled = false;
      }
    }
    async function keep(save) {
      const value = editor.value;
      const note = $('saved');
      if (!value.trim() || value.length > 12000 || sensitiveDraft(value)) {
        note.textContent = t('请填写正文、移除敏感信息或外链，并控制在 12,000 字符内。', 'Add text, remove sensitive details or external links, and stay within 12,000 characters.'); return;
      }
      try {
        if (save) {
          if (!sameOwner()) throw Error('account');
          saveDraft(win, owner, value);
          changed = false;
          action('save').disabled = true;
          note.textContent = t('已另存为当前账号的本机草稿，未发布。', 'Saved as a new local draft for this account. Not published.');
        } else {
          await win.navigator.clipboard.writeText(value);
          if (alive() && editor.value === value) note.textContent = t('已复制。', 'Copied.');
        }
      } catch (e) {
        if (!alive()) return;
        note.textContent = save ? (e?.message === 'draft_limit' ? t('本机草稿已满，请先整理。', 'Your local drafts are full.') : t('无法保存，本页编辑仍在。', 'Could not save. Your edits remain here.')) : t('无法自动复制，请手动选择文本。', 'Select the text and copy it manually.');
      }
    }
    function onInput(event) {
      if (event.target === input) { invalidate(); controls(); }
      if (event.target === editor) {
        changed = !!editor.value.trim();
        confirmingDiscard = false;
        $('saved').textContent = sensitiveDraft(editor.value) ? t('可能含敏感信息，请移除后再复制或保存。', 'Possible sensitive information. Remove it before copying or saving.') : '';
        if (action('save')) action('save').disabled = false;
      }
    }
    function picked() {
      return Array.from(results.querySelectorAll('[data-ca-model]:checked'), item => item.value);
    }
    function onChange(event) {
      if (event.target.matches('[data-ca-model]')) {
        const n = picked().length;
        action('compare').disabled = n < 2 || n > 4;
        for (const el of results.querySelectorAll('[data-ca-model]')) el.disabled = n >= 4 && !el.checked;
        return;
      }
      if (summary.hidden) return;
      if (event.target === $('source')) review(true);
      if (event.target === $('agree')) {
        approved = event.isTrusted && event.target.checked ? choices[$('source').selectedIndex] : null;
        action('generate').disabled = !approved;
      }
    }
    function onClick(event) {
      const target = event.target.closest('button, a[data-ca-go]');
      if (!alive() || !target || !page.contains(target) || target.disabled) return;
      if (target.matches('a')) {
        if (navigate && !event.defaultPrevented && event.button === 0 && !event.altKey && !event.ctrlKey && !event.shiftKey && !event.metaKey) {
          event.preventDefault(); navigate(target.getAttribute('href'));
        }
        return;
      }
      if (target.dataset.caTask) { if (target.dataset.caTask !== choice) select(target.dataset.caTask); return; }
      switch (target.dataset.ca) {
        case 'online': if (local) mode(false); break;
        case 'local': if (!local) mode(true); break;
        case 'retry': message(); void check(); break;
        case 'sample': case 'clear':
          input.value = target.dataset.ca === 'clear' ? '' : target.textContent;
          invalidate(); controls(); input.focus(); break;
        case 'compare': {
          const ids = picked();
          if (local || ids.length < 2 || ids.length > 4 || !ids.every(slug)) return;
          const focus = currentPlan().focus;
          if (!Object.hasOwn(dimensions, focus)) return;
          const facet = focus === 'price' ? t('价格', 'price') : t(...dimensions[focus]);
          select('models');
          input.value = ids.join(', ') + ' ' + facet;
          controls(); input.focus(); break;
        }
        case 'run': void run(); break;
        case 'stop': invalidate(); controls(); break;
        case 'prev': if (shown > 1) void run(shown - 1); break;
        case 'next': if (shown < 1000) void run(shown + 1); break;
        case 'chapters': void chapters(target); break;
        case 'cite': if (event.isTrusted) void copyCitation(target); break;
        case 'review': review(true); break;
        case 'cancel': review(false); break;
        case 'generate': void generate(event); break;
        case 'save': case 'copy': void keep(target.dataset.ca === 'save'); break;
        case 'discard':
          if (changed && !confirmingDiscard) {
            confirmingDiscard = true;
            $('saved').textContent = t('再次点击清空，将丢弃未保存的编辑。', 'Click Discard again to remove unsaved edits.'); break;
          }
          changed = confirmingDiscard = false; editor.value = ''; $('editor').hidden = true; message(); break;
      }
    }
    function offline() { if (!local) mode(true); }
    function cleanup() {
      if (disposed) return;
      disposed = true; generation++; statusGeneration++;
      page.removeEventListener('click', onClick); page.removeEventListener('input', onInput); page.removeEventListener('change', onChange);
      win.removeEventListener('offline', offline);
      input.value = editor.value = previewed = '';
      registry = approved = null; choices = []; citations.length = 0;
      page.replaceChildren(); page.remove(); mounted.delete(root);
    }
    mounted.set(root, cleanup);
    page.addEventListener('click', onClick); page.addEventListener('input', onInput); page.addEventListener('change', onChange);
    win.addEventListener('offline', offline);
    mode(local);
    return cleanup;
  }
  return { mount, intent, plan, calls, catalog, research, post, citation, week, models, projects, columns, evidence,
    draft, saveDraft, summaryText, dailyReport, failure, tr, preview, resultList, reportHTML, shell };
});
