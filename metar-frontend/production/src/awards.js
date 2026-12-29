(function (root) {
  "use strict";
  const esc = (v) =>
    String(v ?? "").replace(
      /[&<>"']/g,
      (c) =>
        ({
          "&": "&amp;",
          "<": "&lt;",
          ">": "&gt;",
          '"': "&quot;",
          "'": "&#39;",
        })[c]
    );
  const t = (zh, en) => (root.MetarI18n?.getLanguage() === "en_US" ? en : zh);
  function currentWeek(now = new Date()) {
    const local = new Date(now.getTime() + 8 * 3600000);
    local.setUTCHours(0, 0, 0, 0);
    local.setUTCDate(local.getUTCDate() - ((local.getUTCDay() + 6) % 7));
    return local.toISOString().slice(0, 10);
  }
  const label = (kind) =>
    kind === "post" ? t("优秀帖子奖", "Excellent posts") : t("优秀回应奖", "Helpful responses");
  const questionURL = (row) =>
    "/questions/" + esc(row.question_id) + (row.answer_id && row.answer_id !== "0" ? "/" + esc(row.answer_id) : "");
  const readyToPay = (state) => !state || state === "ready" || state === "manual_pending";
  const paidLabel = (state, status) => {
    if (state === "settled") return t("已到账", "Credited");
    if (state === "manual_paid") return t("已手动发放", "Manually delivered");
    if (state === "queued") return t("待到账", "Awaiting credit");
    if (status === "revoked") return t("已撤销", "Revoked");
    if (status === "review_required") return t("待复核", "Awaiting review");
    return t("待发放", "Awaiting distribution");
  };
  const errors = {
    award_recipient_unbound: [
      "获奖账号尚未绑定 API，绑定后可重新发放。",
      "The recipient must link their API account before the reward can be sent.",
    ],
    award_refresh_failed: ["暂时无法刷新到账状态，请稍后重试。", "The delivery status could not be refreshed."],
    forbidden: [
      "需要管理员权限。本人奖励请由其他管理员办理。",
      "Admin access required. Ask another admin to handle your own reward.",
    ],
    conflict: ["记录已变化，请刷新后重新审核。", "Records changed. Refresh before reviewing."],
    review_not_ready: [
      "尚未到审核时间，或所属月份仍有周奖未公布。",
      "Review is not open yet, or a required weekly selection is unpublished.",
    ],
    period_closed: ["本期已公布，不能再改动候选。", "This period is already published."],
    nomination_limit: ["本期名额已满，不能继续新增获奖人。", "The award limit has been reached."],
    not_found: ["内容不可见、采纳已取消或候选已失效，请刷新。", "Content or eligibility is no longer available."],
    invalid_request: ["操作信息有误，请检查后重试。", "Check the operation details and try again."],
    reason_required: ["请填写撤销理由。", "Enter a revocation reason."],
    criteria_required: [
      "入选或保留奖项，请至少勾选一项审核条件。",
      "Select at least one criterion to approve or retain an award.",
    ],
    addition_closed: [
      "补充审核已结束，或该月评选已开始。请返回原名单。",
      "Supplement closed or monthly review already started. Return to the original list.",
    ],
    original_decision: [
      "原公布结果已锁定，不能通过补审改写。",
      "Original decisions are locked and cannot be edited here.",
    ],
    review_incomplete: [
      "还有候选未处理，请刷新或同步候选后逐篇审核。",
      "Unresolved nominees remain. Refresh or sync before reviewing.",
    ],
    author_already_selected: ["同一作者已有作品入选，请先处理原作品。", "This author already has a selected work."],
    own_response: [
      "本人回答请由其他管理员审核和公布。",
      "Another administrator must review and publish your own response.",
    ],
    preview_changed: [
      "名单已变化或缺少核对结果，请刷新并重新核对。",
      "The list changed or wasn't checked. Refresh and preview again.",
    ],
    review_changed: [
      "内容或资格已变化，请刷新后重新审核标记的作品。",
      "Content or eligibility changed. Refresh and review flagged entries.",
    ],
    draft_pending: ["尚有未保存的草稿，请先保存或放弃修改。", "Save or discard your drafts first."],
    working: ["正在处理上一项，请等待确认。", "Wait for the previous action to finish."],
    storage_unavailable: ["无法保存操作凭据，请允许标签页存储后重试。", "Allow session storage before submitting."],
    saved_refresh_failed: [
      "操作已保存，但名单刷新失败。请刷新页面查看结果。",
      "Saved, but the list could not reload. Refresh to see the result.",
    ],
    pending: ["还有一次操作未确认，请先重试原操作。", "Retry the previous unconfirmed operation first."],
  };
  class View {
    constructor(api, admin) {
      this.api = api;
      this.adminAPI = admin;
      this.generation = 0;
      this.busy = false;
      this.drafts = new Map();
      this.failures = new Map();
      this.beforeLeave = (e) => {
        if (this.busy || (this.storageWarning && this.drafts.size)) {
          e.preventDefault();
          e.returnValue = "";
        }
      };
    }
    dispose() {
      root.removeEventListener?.("beforeunload", this.beforeLeave);
      this.generation++;
      this.root = null;
    }
    async page(path, user, query) {
      this.dispose();
      this.path = path;
      this.user = user;
      this.admin = path === "/admin/awards";
      this.mine = !this.admin && query.get("view") === "submissions";
      this.archive = !this.admin && !this.mine && !query.get("key");
      this.period = {
        type: query.get("type") === "month" ? "month" : this.archive && !query.get("type") ? "" : "week",
        key: query.get("key") || (this.mine ? currentWeek() : ""),
        kind: query.get("kind") === "response" ? "response" : this.archive && !query.get("kind") ? "" : "post",
      };
      if (this.period.type === "month") this.period.key = this.period.key.slice(0, 7);
      const page = Number(query.get("page") || 1);
      this.pageNo = Number.isInteger(page) && page >= 1 && page <= 10000 ? page : 1;
      this.addition =
        this.admin &&
        query.get("addition") === "1" &&
        this.period.type === "week" &&
        this.period.kind === "post" &&
        !!this.period.key;
      this.additionClosed = false;
      this.failures.clear();
      this.focusID = query.get("focus");
      this.reviewFilter = ["all", "pending", "selected", "rejected", "draft"].includes(query.get("filter"))
        ? query.get("filter")
        : "all";
      this.preview = null;
      this.refreshRequired = false;
      this.pendingKey = "metar-awards-review-v1:" + user?.id;
      this.pending = null;
      if (this.admin) {
        try {
          this.pending = JSON.parse(root.sessionStorage.getItem(this.pendingKey) || "null");
        } catch (_) {}
      }
      if (this.mine) {
        this.data = null;
        try {
          this.data = await this.loadSubmissions();
        } catch (error) {
          if (error?.status === 401) throw error;
        }
        return this.submissionHTML();
      }
      try {
        this.data = await this.client().request("/metar/awards?" + this.listQuery());
      } catch (e) {
        if (!this.addition || e?.status !== 409) throw e;
        this.addition = false;
        this.additionClosed = true;
        this.data = await this.client().request("/metar/awards?" + this.listQuery());
      }
      if (this.archive && !Array.isArray(this.data?.periods)) throw Error("invalid_response");
      this.defaultReview = this.admin && !this.period.key;
      if (this.defaultReview) {
        const selected = this.data?.period;
        if (!selected?.key || selected.type !== this.period.type || selected.kind !== this.period.kind)
          throw Error("invalid_response");
        this.period = selected;
      }
      if (this.admin) this.getDrafts();
      return this.html();
    }
    scout() {
      return '<strong>' + t('伯乐奖：','Talent Scout award: ') + '</strong>' + t("推荐的帖子获得周奖后，前 10 位有效推荐者平分 20 闪，每人至少 3 闪，并各获一次「伯乐」勋章。闪由管理员点击发放后到账，同帖月奖不重复发。", "When a recommended post wins a weekly award, the first 10 recommenders share 20 credits (minimum 3 each) and each earn a Talent Scout medal. An administrator sends the credits; the monthly award does not pay again.");
    }
    async loadSubmissions() {
      const rows = await this.api.request('/metar/awards/submissions?' + new URLSearchParams({type:this.period.type,key:this.period.key}));
      if (!Array.isArray(rows)) throw Error("invalid_response");
      return rows;
    }
    submissionHTML() {
      const groups = ['post','response'].map(kind => {
        const rows = this.data?.filter(row => row.kind === kind);
        return '<section class="card card-pad mt16"><h2>' + (kind==='post'?t('优秀帖子奖','Excellent posts'):t('优秀回答奖','Excellent answers')) + '</h2>' +
          (!rows ? '<p class="muted">'+t('记录未能加载','Records unavailable')+'</p>' : rows.length ? rows.map(row => '<div class="between wrap mt8"><a href="/questions/' + esc(row.question_id) + (kind==='post'?'':'/'+esc(row.subject_id)) + '">' + esc(row.title) + (row.excerpt?' · '+esc(row.excerpt):'') + '</a>' +
            (row.can_withdraw ? '<button class="btn" data-award="withdraw" data-week="'+esc(row.week)+'" data-kind="'+kind+'" data-id="'+esc(row.subject_id)+'">'+t('取消提交','Cancel submission')+'</button>' : '<small>'+t('已截止','Closed')+'</small>')+'</div>').join('') : '<p class="muted">'+t('本期暂无提交','No submissions this period')+'</p>') + '</section>';
      });
      return '<section class="card card-pad"><a data-router href="'+esc(this.link())+'">← '+t('返回评选','Back to awards')+'</a><h1>'+t('我的提交','My submissions')+'</h1><p>'+esc(this.period.key)+' · '+t('帖子按点击提交的时间列出，无需等待审核；审核开始前可取消提交。','Posts are listed by submission date, before review. Cancel before review opens.')+'</p><p>'+this.scout()+'</p><p>'+t('优秀回答来自你在自己帖子里采纳的回答。撤销推荐不影响采纳状态。','Answers you accepted on your posts qualify. Withdrawal does not undo acceptance.')+'</p></section><p data-award-error role="status"></p>'+(this.data === null ? '<p role="alert">'+t('暂时无法读取本期提交，请稍后重试。','Could not load submissions. Please try again.')+' <a class="btn" href="'+esc(this.link(1,{view:'submissions'}))+'">'+t('重新加载','Retry')+'</a></p>' : '')+groups.join('');
    }
    client() {
      return this.admin ? this.adminAPI : this.api;
    }
    query(page = this.pageNo, patch = {}) {
      const params = new URLSearchParams({ ...this.period, ...patch, page: String(page) });
      for (const key of ["type", "kind", "key"]) if (!params.get(key)) params.delete(key);
      return params;
    }
    link(page = this.pageNo, patch = {}) {
      return this.path + "?" + this.query(page, patch);
    }
    listQuery(patch = {}) {
      return this.query(this.pageNo, this.addition ? { ...patch, addition: "1" } : patch);
    }
    reviewLink(page, patch = {}) {
      return this.link(page, this.addition ? { ...patch, addition: "1" } : patch);
    }
    editable() {
      return this.data.status === (this.addition ? "supplement" : "open");
    }
    reviewOpen() {
      return this.editable() && Date.now() >= this.data.review_at * 1000;
    }
    reviewRows() {
      return this.data.review?.rows || (this.data.status === "open" ? this.data.items : []);
    }
    criteria() {
      return this.period.kind === "post"
        ? [t("内容有价值", "Valuable content"), t("产生有效讨论", "Meaningful discussion")]
        : [t("回答准确", "Accurate response"), t("提供实际帮助", "Practical help")];
    }
    stateLabel(c, history = false) {
      if (history && c.addition_outcome)
        return c.addition_outcome === "selected"
          ? t("公布时未处理 · 补审入选", "Originally undecided · added")
          : t("公布时未处理 · 补审未入选", "Originally undecided · declined");
      if (c.locked)
        return c.status === "selected" ? t("原入选", "Original winner") : t("原未入选", "Previously declined");
      if (c.needs_review) return t("需重审", "Review again");
      const labels = {
        pending: history ? t("公布时未处理", "Undecided at publication") : t("待审核", "Pending"),
        selected: history ? t("原审入选", "Originally selected") : t("已入选", "Selected"),
        rejected: t("未入选", "Not selected"),
        awarded: t("已获奖", "Awarded"),
        revoked: t("已撤销", "Revoked"),
        review_required: t("需复核月奖资格", "Monthly review needed"),
      };
      return labels[c.status] || c.status;
    }
    reviewerID() {
      return String(this.data.review?.reviewer_id ?? this.user?.id);
    }
    isOwnResponse(c) {
      return this.period.kind === "response" && c.user_id === this.reviewerID();
    }
    sameAuthor(c) {
      return this.reviewRows().find(
        (x) => x.user_id === c.user_id && x.subject_id !== c.subject_id && x.status === "selected"
      );
    }
    getDrafts() {
      this.drafts = new Map();
      this.draftKey = [
        "metar-awards-drafts-v2",
        this.addition ? "addition" : "regular",
        this.user?.id,
        this.period.type,
        this.period.key,
        this.period.kind,
      ].join(":");
      this.storageWarning = false;
      if (!this.user?.id) return;
      try {
        const raw = root.sessionStorage.getItem(this.draftKey);
        if (!raw) return;
        const { time, entries } = JSON.parse(raw);
        if (this.editable() && Array.isArray(entries) && Date.now() - time < 86400000) {
          const valid = new Set(
            this.reviewRows()
              .filter((c) => !c.locked)
              .map((c) => c.subject_id)
          );
          for (const [id, d] of entries) {
            if (
              valid.has(id) &&
              typeof d?.reason === "string" &&
              typeof d.criterion_one === "boolean" &&
              typeof d.criterion_two === "boolean"
            )
              this.drafts.set(id, d);
          }
        }
        this.storeDrafts();
      } catch (_) {
        this.storageWarning = true;
      }
    }
    storeDrafts() {
      if (!this.draftKey || !this.user?.id) return;
      try {
        if (this.drafts.size)
          root.sessionStorage.setItem(this.draftKey, JSON.stringify({ time: Date.now(), entries: [...this.drafts] }));
        else root.sessionStorage.removeItem(this.draftKey);
      } catch (_) {
        this.storageWarning = true;
      }
    }
    values(row) {
      return {
        reason: row.querySelector("[data-reason]").value,
        criterion_one: !!row.querySelector('[data-criterion="one"]')?.checked,
        criterion_two: !!row.querySelector('[data-criterion="two"]')?.checked,
      };
    }
    sameValues(a, b) {
      return (
        (a.reason || "").trim() === (b.reason || "").trim() &&
        !!a.criterion_one === !!b.criterion_one &&
        !!a.criterion_two === !!b.criterion_two
      );
    }
    baseline(c) {
      return JSON.stringify([c.status, c.reason, !!c.criterion_one, !!c.criterion_two, !!c.needs_review]);
    }
    markDraft(row) {
      const id = row.dataset.candidate;
      const c = this.reviewRows().find((x) => x.subject_id === id);
      if (!c || c.locked || !this.editable()) return;
      const current = this.values(row);
      // A change made while the earlier decision is in flight must survive its acknowledgement.
      const pending = this.pending?.command;
      const saving = pending?.subject_id === id && ["select", "reject"].includes(pending.op);
      if (!saving && this.sameValues(current, c)) this.drafts.delete(id);
      else this.drafts.set(id, { ...current, base: this.drafts.get(id)?.base || this.baseline(c) });
      this.storeDrafts();
      this.closePreview();
      this.updateDraftIndicators(row, c);
      if (this.reviewFilter === "draft") this.root.querySelector("[data-review-queue]").innerHTML = this.queueHTML();
    }
    updateDraftIndicators(row, c) {
      if (!c || c.locked) return;
      const id = c.subject_id,
        dirty = this.drafts.has(id);
      const indicator = row.querySelector("[data-draft-label]");
      if (indicator) indicator.textContent = dirty ? t("草稿未保存", "Unsaved draft") : "";
      const discard = row.querySelector('[data-award="discard"]');
      if (discard) discard.hidden = !dirty;
      const count = this.root.querySelector("[data-draft-count]");
      if (count) count.textContent = String(this.drafts.size);
      const warning = this.root.querySelector("[data-storage-warning]");
      if (warning) warning.hidden = !this.storageWarning;
      const marker = this.root.querySelector(`[data-draft-for="${id}"]`);
      if (marker) marker.hidden = !dirty;
      if (!this.busy)
        for (const action of ["select", "reject"]) {
          const btn = row.querySelector(`[data-award="${action}"]`);
          if (btn)
            btn.disabled =
              !this.reviewOpen() ||
              this.isOwnResponse(c) ||
              (!dirty && !c.needs_review && c.status === (action === "select" ? "selected" : "rejected")) ||
              (action === "select" &&
                (!this.data.items.find((item) => item.subject_id === id)?.eligible || !!this.sameAuthor(c)));
        }
    }
    html() {
      if (!this.admin) return this.publicHTML();
      const picker =
        '<details class="card card-pad award-picker mt16"><summary>' +
        t("切换期次与奖项", "Change period or award") +
        " · " +
        esc(this.period.key) +
        " · " +
        label(this.period.kind) +
        "</summary>" +
        this.filterHTML() +
        this.reviewShortcuts() +
        "</details>";
      return (
        this.headerHTML() +
        picker +
        '<section class="award-workspace mt16" data-review-workspace>' +
        this.workspaceHTML() +
        "</section><div data-award-audit></div>"
      );
    }
    workspaceHTML() {
      const d = this.data,
        open = this.editable(),
        board = d.review,
        rows = this.reviewRows();
      const entry =
        d.items.find((c) => c.subject_id === this.focusID) ||
        d.items.find((c) => c.status === "pending") ||
        d.items[0];
      this.focusID = entry?.subject_id;
      const stat = (value, title) => `<div><strong>${esc(value)}</strong><span>${title}</span></div>`;
      const summary = board
        ? `<div class="award-stats">${stat(rows.length, t("候选", "Nominees"))}${stat(board.authors, t("作者", "Authors"))}${stat(board.selected + " / " + d.limit, open ? t("入选人数", "Selected") : t("原审入选", "Originally selected"))}${stat(board.pending, open ? t("待处理", "Unresolved") : t("公布时未处理", "Undecided"))}${stat(board.rejected, t("未入选", "Not selected"))}</div>`
        : "";
      const date = new Date(d.review_at * 1000).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai" });
      const needsSync = this.period.kind === "response" || this.period.type === "month";
      const action = (op, title, disabled = false, style = "") =>
        `<button type="button" class="btn ${style}" data-award="${op}" ${disabled ? "disabled" : ""}>${title}</button>`;
      const supplementLink = board?.can_add
        ? `<a class="btn" data-router href="${esc(this.link(1, { addition: "1" }))}">${t("补充审核", "Review omissions")}</a>`
        : "";
      const supplementNotice = this.addition
        ? `<div class="award-hint">${t("补充审核 · 只处理原名单未审的周帖。原决定锁定，保存不等于公布，月度评选开始后停止追加。", "Supplement · only originally undecided weekly posts. Original decisions are locked. Saving is not publication. Closed once monthly review begins.")} <a data-router href="${esc(this.link(1))}">${t("返回原名单", "Return to published results")}</a></div>`
        : this.additionClosed
          ? `<p class="award-hint">${t(...errors.addition_closed)}</p>`
          : "";
      const controls = open
        ? action("refresh", t("刷新", "Refresh")) +
          (needsSync ? action("sync", t("同步候选", "Sync nominees")) : "") +
          action(
            "preview",
            this.addition ? t("核对补充名单", "Check additions") : t("核对全期名单", "Check full list"),
            !this.reviewOpen() || !board,
            "primary"
          )
        : supplementLink + action("refresh", t("刷新到账状态", "Refresh delivery status"));
      const pending = this.pending?.command;
      const samePeriod =
        pending &&
        (!!pending.addition === this.addition || (pending.addition && d.status === "published")) &&
        ["key", "type", "kind"].every((k) => pending.period?.[k] === this.period[k]);
      const pendingLink = pending?.period
        ? '<a data-router href="' +
          esc(this.link(1, { ...pending.period, ...(pending.addition ? { addition: "1" } : {}) })) +
          '">' +
          t("返回原期次", "Go to original period") +
          "</a>"
        : "";
      const banner = pending
        ? `<p role="status" class="award-hint">${t("有一次操作尚未确认。", "An operation is unconfirmed.")} ${samePeriod ? action("retry", t("重试原操作", "Retry original")) : pendingLink}</p>`
        : "";
      const additions = rows.filter((c) => c.addition_outcome === "selected").length;
      const finished = rows.some((c) => c.addition_outcome);
      const historyInfo = finished
        ? `<p class="muted">${t("补充审核已结束 · 新增入选", "Supplement completed · additional winners")}: ${additions} · ${t("原审统计按首次公布保留。", "Original counts are shown above.")}</p>`
        : !open && this.period.type === "week" && this.period.kind === "post" && board?.pending && !board?.can_add
          ? `<p class="award-hint">${t(...errors.addition_closed)}</p>`
          : "";
      const top = `<section class="card card-pad award-review-summary"><div class="between wrap"><div><h2>${esc(this.period.key)} · ${label(this.period.kind)}</h2><small class="muted">${open ? t("审核开放时间：", "Review opens: ") + esc(date) + " (UTC+8)" : t("已公布 · 原始审核结果与当前获奖状态分开显示", "Published · original decisions and current awards are separate")}</small></div><div class="flex wrap">${action("audit", t("审核记录", "Review history"))}${controls}</div></div>${summary}${supplementNotice}${historyInfo}
        ${open && !this.reviewOpen() ? '<p class="muted">' + t("尚未到审核时间，开放后请刷新。", "Review is not open yet. Refresh when it opens.") + "</p>" : ""}
        ${open && !board ? '<p class="award-hint">' + t("审核服务待更新，暂不能公布。", "Review service upgrade required before publishing.") + "</p>" : ""}
        ${banner}<div data-save-problems>${this.problemHTML()}</div><p data-storage-warning class="award-hint" ${this.storageWarning ? "" : "hidden"}>${t("本标签页无法保存草稿，离开前请确认修改。", "Draft storage unavailable. Review edits before leaving.")}</p>
        <p data-award-error role="status"></p><p data-award-busy role="status"></p></section><div data-award-preview hidden></div>`;
      const cards = d.items.map((c) => this.candidateCard(c, this.reviewOpen(), this.criteria()));
      if (!open)
        return (
          top +
          `<div class="flex wrap"><button class="btn primary" data-award="winners">${t("获奖名单", "Winners")}</button>${board ? action("history", t("全部候选", "All nominees") + " · " + rows.length) : ""}</div>
        <div class="stack" data-current-winners>${cards.join("") || '<p class="card card-pad">' + t("本期没有获奖记录。", "No winners for this period.") + "</p>"}</div><div data-historical hidden>${this.decisionList(rows, true)}</div>`
        );
      const queue = `<section class="card award-queue"><div class="award-queue-heading"><h3>${t("本期候选", "Nominees")}</h3><small>${t("草稿", "Drafts")} <b data-draft-count>${this.drafts.size}</b></small></div>
        <div class="award-filters">${[
          ["all", t("全部", "All")],
          ["pending", t("待处理", "Pending")],
          ["selected", t("已入选", "Selected")],
          ["rejected", t("未入选", "Rejected")],
          ["draft", t("草稿", "Drafts")],
        ]
          .map(
            ([k, name]) =>
              `<button type="button" data-review-filter="${k}" aria-pressed="${k === this.reviewFilter}">${name}</button>`
          )
          .join("")}</div>
        <div class="award-list" data-review-queue>${this.queueHTML()}</div></section>`;
      const empty = t(
        "暂无候选。回应奖和月奖请先同步候选；周帖奖等待提名。",
        "No nominees. Sync responses or monthly awards first; weekly posts require nominations."
      );
      const details = cards
        .map(
          (html, i) =>
            `<div data-review-detail="${esc(d.items[i].subject_id)}" ${this.focusID === d.items[i].subject_id ? "" : "hidden"}>${html}</div>`
        )
        .join("");
      const pageLink = (page, title) =>
        `<a data-router class="btn" href="${esc(this.reviewLink(page))}">${title}</a>`;
      return (
        top +
        `<div class="award-split">${queue}<div class="award-editor">${details || '<p class="card card-pad">' + empty + "</p>"}</div></div>
        <div class="flex wrap">${this.pageNo > 1 ? pageLink(this.pageNo - 1, t("上一页", "Previous")) : ""}${d.more ? pageLink(this.pageNo + 1, t("下一页", "Next")) : ""}</div>`
      );
    }
    problemHTML() {
      return [...this.failures.entries()]
        .map(([id, text]) => {
          const title = this.reviewRows().find((c) => c.subject_id === id)?.title || "#" + id;
          return `<p class="award-hint">${esc(title)} · ${esc(text)}</p>`;
        })
        .join("");
    }
    queueHTML() {
      const rows = this.reviewRows();
      return (
        rows
          .map((c, i) => {
            const id = c.subject_id,
              dirty = this.drafts.has(id),
              status = c.needs_review ? "pending" : c.status;
            if (
              this.reviewFilter !== "all" &&
              !(this.reviewFilter === "draft" ? dirty : this.reviewFilter === status)
            )
              return "";
            const body = `<span class="award-index">${i + 1}</span><span class="award-queue-title">${esc(c.title || "#" + c.question_id)}<small>${esc(c.name || "#" + c.user_id)}<span data-draft-for="${esc(id)}" ${dirty ? "" : "hidden"}> · ${t("未保存", "Unsaved")}</span></small></span><span class="award-state ${esc(status)}">${this.stateLabel(c)}</span>`;
            const page = Math.floor(i / 20) + 1;
            if (page !== this.pageNo)
              return `<a class="award-list-row" data-router href="${esc(this.reviewLink(page, { focus: id, filter: this.reviewFilter }))}">${body}</a>`;
            return `<button type="button" class="award-list-row" data-review-id="${esc(id)}" aria-pressed="${id === this.focusID}">${body}</button>`;
          })
          .join("") || '<p class="muted card-pad">' + t("当前筛选没有候选。", "No matches.") + "</p>"
      );
    }
    decisionList(rows, history) {
      return (
        '<ol class="card card-pad award-decisions">' +
        rows
          .map((c, i) => {
            const checks = this.criteria()
              .filter((_, n) => (n ? c.criterion_two : c.criterion_one))
              .join(" · ");
            const link =
              !history && !c.locked
                ? `<a class="btn small" data-router href="${esc(this.reviewLink(Math.floor(i / 20) + 1, { focus: c.subject_id }))}">${t("去审核", "Review")}</a>`
                : "";
            return `<li><div><a href="${questionURL(c)}" target="_blank" rel="noopener">${i + 1}. ${esc(c.title || "#" + c.question_id)}</a><p>${esc(c.name || "#" + c.user_id)} · <b>${this.stateLabel(c, history)}</b>${checks ? " · " + checks : ""}</p>${c.reason ? '<p class="muted">' + esc(c.reason) + "</p>" : ""}</div>${link}</li>`;
          })
          .join("") +
        (rows.length
          ? ""
          : "<li>" +
            t("本期无候选，请核实是否公布空名单。", "No nominees. Check before publishing an empty list.") +
            "</li>") +
        "</ol>"
      );
    }
    closePreview() {
      this.preview = null;
      const panel = this.root?.querySelector("[data-award-preview]");
      if (panel) {
        panel.hidden = true;
        panel.innerHTML = "";
      }
    }
    async showPreview() {
      if (!this.reviewOpen()) throw Error("review_not_ready");
      if (this.refreshRequired) throw Error("saved_refresh_failed");
      if (this.pending) throw Error("pending");
      const gen = this.generation;
      this.closePreview();
      // Synchronizing is an explicit part of building a response/month preview.
      if (this.period.kind === "response" || this.period.type === "month") {
        if (this.drafts.size) throw Error("draft_pending");
        await this.command({ op: "sync", period: this.period, version: this.data.version });
        if (gen !== this.generation || !this.root) return;
      }
      this.setBusy(true);
      try {
        const fresh = await this.client().request("/metar/awards?" + this.listQuery({ preview: "1" }));
        if (gen !== this.generation || !this.root) return;
        if (fresh.version !== this.data.version || fresh.status !== this.data.status || !fresh.review?.preview)
          throw Error("preview_changed");
        const board = fresh.review;
        this.data = fresh;
        this.redraw();
        const panel = this.root.querySelector("[data-award-preview]");
        const self = board.rows.some((c) => this.isOwnResponse(c) && c.status === "selected");
        const blocked = self || board.pending > 0 || this.drafts.size > 0 || this.failures.size > 0;
        const count = this.addition
          ? board.rows.filter((c) => !c.locked && c.status === "selected" && !c.needs_review).length
          : board.selected;
        this.preview = blocked ? null : { version: fresh.version, proof: board.preview, selected: count };
        panel.hidden = false;
        panel.innerHTML = `<section class="card card-pad award-check"><div class="between wrap"><h3>${this.addition ? t("补充名单核对 · 原决定不变", "Supplement · original results unchanged") : t("全期名单核对", "Check all decisions")} · ${esc(this.period.key)}</h3><button class="btn" data-award="back">${t("返回审核", "Back")}</button></div>
          <p>${t("入选人数", "Selected")}: ${board.selected} / ${fresh.limit} · ${t("待处理", "Pending")}: ${board.pending} · ${t("未保存草稿", "Unsaved drafts")}: ${this.drafts.size}</p>
          ${blocked ? '<p class="award-hint">' + (self ? t(...errors.own_response) : t("暂不能公布，请处理待审、保存失败或未保存的条目。", "Resolve all decisions, errors and drafts before publishing.")) + "</p>" : ""}
          ${this.decisionList(board.rows, false)}<button class="btn primary" data-award="publish" ${blocked ? "disabled" : ""}>${this.addition ? t("确认补充公布 · 新增", "Confirm additional winners") : t("确认公布", "Confirm publication")} · ${count} ${t("人", "winners")}</button></section>`;
        this.bindButtons(panel);
        panel.scrollIntoView?.({ block: "start" });
      } finally {
        this.setBusy(false);
      }
    }
    headerHTML() {
      return (
        `<section class="card card-pad award-overview"><div class="between wrap"><h1>` +
        t("优秀内容评选", "Community content awards") +
        `</h1><nav class="award-header-actions">` +
        (this.admin
          ? '<a data-router href="/awards?' +
            esc(this.query(1)) +
            '">' +
            t("查看获奖名单", "Published awards") +
            "</a>"
          : '<a class="btn primary" data-router href="' +
            esc(this.link(1, { type: "week", key: currentWeek(), view: "submissions" })) +
            '">' +
            t("我的提交", "My submissions") +
            "</a>" +
            (this.user?.role_id === 2
              ? '<a class="btn" data-router href="/admin/awards?' +
                esc(this.query(1, { type: this.period.type || "week", kind: this.period.kind || "post" })) +
                '">' +
                t("管理审核", "Review awards") +
                "</a>"
              : "")) +
        '</nav></div><details class="award-rules"><summary>' +
        t("评选说明与参与规则", "Award rules and details") +
        '</summary><p class="muted">' +
        t(
          "周奖每类最多10人，月奖每类最多5人，不分排名、不强制补位。",
          "Up to 10 weekly and 5 monthly winners per category. No ranking or forced allocation."
        ) +
        `</p><p>` +
        t(
          "周奖 50 闪、月奖 100 闪由管理员点击发放；头衔与勋章在公布入选时获得。",
          "An administrator sends the rewards; titles and medals are granted upon publication."
        ) +
        `</p><p>` +
        this.scout() +
        `</p><p><a href="/awards?view=honors">我的头衔与勋章</a></p><p>` +
        t(
          "在帖子中点击“优秀稿件”提名他人内容，每天最多2次、每周10次；同一帖不能重复提名。按发帖周归属，次周周二 00:00（北京时间）截止提名并开放审核。作者采纳回答后，以服务端首次采纳时间归属优秀回应候选。月度按评选周周一所属月份归类，需等待该月全部周奖公布。",
          "Nominate others’ posts: 2 daily, 10 weekly, once per post. Nominations close and review opens at 00:00 Tuesday of the following week (Beijing time). Responses use first author acceptance. Monthly eligibility follows the month of the week’s Monday and waits for all weekly selections."
        ) +
        `</p></details></section>`
      );
    }
    reviewShortcuts() {
      const dates = this.data.recent;
      if (!Array.isArray(dates) || !dates.length) return "";
      const options = dates.map(key => '<a data-router class="btn small' + (key === this.period.key ? ' primary' : '') + '"' +
        (key === this.period.key ? ' aria-current="page"' : '') + ' href="' + esc(this.link(1,{key})) + '">' + esc(key) + '</a>').join("");
      return '<nav class="award-review-shortcuts card card-pad mt16" aria-label="' + t("近期审核期次", "Recent review periods") + '">' +
        '<strong>' + t("近期审核期次", "Recent review periods") + '</strong>' + options +
        '<a data-router class="btn small" href="' + esc(this.link(1,{key:""})) + '">' + t("推荐审核期次", "Suggested period") + '</a>' +
        (this.defaultReview ? '<small class="muted">' + t("已自动打开推荐期次，可直接切换。", "Opened the suggested period automatically.") + '</small>' : '') + '</nav>';
    }
    filterHTML() {
      return ` <form data-award-period class="card card-pad mt16"><div class="award-filter-fields"><label>` +
        t("周期", "Period") +
        `<select name="type">` +
        (!this.admin ? '<option value=""' + (this.period.type ? "" : " selected") + ">" + t("全部周期", "All cycles") + "</option>" : "") +
        `<option value="week" ` +
        (this.period.type === "week" ? "selected" : "") +
        `>` +
        t("每周", "Weekly") +
        `</option><option value="month" ` +
        (this.period.type === "month" ? "selected" : "") +
        `>` +
        t("每月", "Monthly") +
        `</option></select></label><label>` +
        (this.admin ? t("自选日期（可留空）", "Custom date (optional)") : t("期次（可留空）", "Period (optional)")) +
        `<input name="key" type="` +
        (this.period.type === "month" ? "month" : "date") +
        `" value="` +
        esc(this.period.key) +
        `"></label><label>` +
        t("奖项", "Award") +
        `<select name="kind">` +
        (!this.admin ? '<option value=""' + (this.period.kind ? "" : " selected") + ">" + t("全部奖项", "All awards") + "</option>" : "") +
        `<option value="post" ` +
        (this.period.kind === "post" ? "selected" : "") +
        `>` +
        label("post") +
        `</option><option value="response" ` +
        (this.period.kind === "response" ? "selected" : "") +
        `>` +
        label("response") +
        `</option></select></label><button class="btn primary">` +
        t(this.admin ? "查看" : "筛选", this.admin ? "View" : "Filter") + '</button>' +
        (!this.admin && !this.archive ? '<a class="btn" data-router href="' + esc(this.link(1,{key:""})) + '">' + t("查看全部期次", "All periods") + '</a>' : '') +
        (!this.admin && (this.period.type || this.period.kind || this.period.key) ? '<a class="btn" data-router href="/awards">' + t("清除筛选", "Clear filters") + '</a>' : '') + '</div></form>';
    }
    publicHTML() {
      const groups = this.archive ? this.data.periods.filter(d => d.status === "published") : [this.data];
      const body = groups.length ? groups.map(d => this.publicPeriod(d)).join("") :
        '<p class="card card-pad muted">' + t("暂无已公布的评选期次。", "No award periods have been published.") + '</p>';
      const pageLink = (page, label) => '<a class="btn" data-router href="' + esc(this.link(page)) + '">' + label + '</a>';
      const pagination = (this.pageNo > 1 ? pageLink(this.pageNo - 1,t("上一页","Previous")) : '') +
        (this.data.more && this.pageNo < 10000 ? pageLink(this.pageNo + 1,t("下一页","Next")) : '');
      return this.headerHTML() + this.filterHTML() + '<div class="award-public-periods">' +
        (this.archive ? '<p class="muted award-archive-order">' + t("已公布期次 · 按开始日期从新到旧", "Published periods · Newest start date first") + '</p>' : '') +
        body + (pagination ? '<nav class="award-public-pagination">' + pagination + '</nav>' : '') + '</div>';
    }
    publicPeriod(d) {
      const p = this.archive ? d.period : this.period;
      const heading = esc(p.key) + " · " + label(p.kind);
      let span = '';
      if (p.type === "week") {
        const end = new Date(p.key + "T00:00:00Z");
        if (!Number.isNaN(end.getTime())) {
          end.setUTCDate(end.getUTCDate() + 6);
          span = '<small class="muted">' + esc(p.key) + ' — ' + end.toISOString().slice(0,10) + '</small>';
        }
      }
      const published = d.status === "published";
      const items = published ? d.items : [];
      const body = items.length ? '<div class="award-public-items">' + items.map(c => this.publicWinner(c)).join("") + '</div>' :
        '<p class="muted award-period-empty">' + t(published ? "本期无可展示的获奖内容。" : "本期尚未公布。", published ? "No winners to display for this period." : "This period has not been published.") + '</p>';
      return '<section class="card card-pad award-public-period"><header class="award-period-header"><div><h2>' + heading + '</h2>' + span +
        '</div><div class="award-period-actions"><span class="badge">' + (published ? t("已公布", "Published") : t("尚未公布", "Unpublished")) + '</span>' +
        (this.archive ? '<a data-router class="btn small" href="' + esc(this.link(1,p)) + '">' + t("仅看本期", "View this period") + '</a>' : '') +
        '</div></header>' + body + '</section>';
    }
    publicWinner(c) {
      const sources = c.sources?.length ? '<small class="award-sources">' + t("周奖来源：", "Weekly sources: ") + c.sources.map(row =>
        '<a href="' + questionURL(row) + '" target="_blank" rel="noopener">' + esc(row.week) + '</a>').join(' · ') + '</small>' : '';
      return '<article class="award-public-winner"><div class="award-public-topic"><a class="award-topic" href="' + questionURL(c) +
        '" target="_blank" rel="noopener">' + esc(c.title) + ' ↗</a><div class="award-public-meta"><span>' + esc(c.name || "ID " + c.user_id) + '</span>' +
        (c.reason ? '<span class="award-public-reason">' + esc(c.reason) + '</span>' : '') + '</div>' + sources + '</div>' +
        (c.amount ? '<div class="award-prize"><strong>' + esc(c.amount) + ' ⚡</strong><span>' + paidLabel(c.reward_status,c.status) + '</span></div>' : '') + '</article>';
    }
    mount(node) {
      const form = node.querySelector("[data-award-period]");
      if (this.mine) {
        this.root = node;
        const gen = this.generation;
        node.querySelectorAll('[data-award="withdraw"]').forEach(
          (b) =>
            (b.onclick = async () => {
              if (this.busy || !root.confirm(t("确认撤销这条推荐？", "Withdraw this nomination?"))) return;
              this.busy = true;
              b.disabled = true;
              try {
                b.dataset.requestKey ||= root.crypto.randomUUID();
                await this.api.request("/metar/awards/command", {
                  method: "POST",
                  headers: {
                    "Content-Type": "application/json",
                    "X-Metar-Request": "1",
                    "Idempotency-Key": b.dataset.requestKey,
                  },
                  body: JSON.stringify({
                    op: "withdraw",
                    period: { type: "week", key: b.dataset.week, kind: b.dataset.kind },
                    subject_id: b.dataset.id,
                  }),
                });
                const fresh = await this.loadSubmissions();
                if (gen === this.generation && this.root === node) {
                  this.data = fresh;
                  node.innerHTML = this.submissionHTML();
                  this.mount(node);
                  node.querySelector("[data-award-error]").textContent = t("推荐已撤销。", "Nomination withdrawn.");
                }
              } catch (e) {
                if (gen === this.generation && this.root === node) this.error(e, b);
              } finally {
                this.busy = false;
                b.disabled = false;
              }
            })
        );
        return;
      }
      if (!form) return;
      this.root = node;
      if (this.admin) root.addEventListener?.("beforeunload", this.beforeLeave);
      form.onsubmit = (e) => {
        e.preventDefault();
        const data = new FormData(form);
        const key = data.get("key"),
          type = data.get("type") || (key ? "week" : "");
        const kind = data.get("kind") || (key ? "post" : "");
        const params = new URLSearchParams();
        if (type) params.set("type", type);
        if (kind) params.set("kind", kind);
        if (key) params.set("key", type === "week" ? currentWeek(new Date(key + "T00:00:00+08:00")) : key);
        root.location.assign(this.path + "?" + params);
      };
      form.elements.type.onchange = () => {
        const month = form.elements.type.value === "month";
        form.elements.key.type = month ? "month" : "date";
        form.elements.key.value = "";
      };
      if (this.admin) this.bindWorkspace(node);
    }
    bindButtons(node) {
      const gen = this.generation;
      node.querySelectorAll("[data-award]").forEach((b) => {
        b.onclick = () =>
          this.action(b).catch((e) => {
            if (gen === this.generation && this.root) this.error(e, b.isConnected === false ? null : b);
          });
      });
    }
    bindWorkspace(node) {
      this.bindButtons(node);
      const q = node.querySelector("[data-review-queue]");
      if (!q) return;
      q.onclick = (e) => {
        const id = e.target.closest("[data-review-id]")?.dataset.reviewId;
        if (!id) return;
        this.focusID = id;
        q.querySelectorAll("[data-review-id]").forEach((b) =>
          b.setAttribute("aria-pressed", String(b.dataset.reviewId === id))
        );
        const editor = this.root.querySelector(".award-editor");
        editor.querySelectorAll("[data-review-detail]").forEach((el) => (el.hidden = el.dataset.reviewDetail !== id));
        if (root.matchMedia?.("(max-width: 760px)").matches) editor.scrollIntoView({ block: "start" });
      };
      node.querySelectorAll("[data-review-filter]").forEach(
        (b) =>
          (b.onclick = () => {
            this.reviewFilter = b.dataset.reviewFilter;
            node
              .querySelectorAll("[data-review-filter]")
              .forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
            q.innerHTML = this.queueHTML();
            const first = q.querySelector("[data-review-id]");
            if (first && !q.querySelector('[aria-pressed="true"]')) first.click();
          })
      );
      node.querySelectorAll("[data-candidate]").forEach((row) => {
        row.querySelectorAll("[data-reason],[data-criterion]").forEach((field) => {
          field[field.tagName === "TEXTAREA" ? "oninput" : "onchange"] = () => this.markDraft(row);
        });
      });
      const active = q.querySelector('[aria-pressed="true"]');
      if (active) q.scrollTop = Math.max(0, active.offsetTop - q.offsetTop - q.clientHeight / 2);
    }
    redraw() {
      if (!this.root) return;
      const region = this.root.querySelector("[data-review-workspace]");
      if (!region) {
        this.root.innerHTML = this.html();
        this.mount(this.root);
        return;
      }
      const active = region.ownerDocument.activeElement;
      const editing = active?.matches("[data-reason]")
        ? [active.closest("[data-candidate]").dataset.candidate, active.selectionStart, active.selectionEnd]
        : null;
      this.preview = null;
      region.innerHTML = this.workspaceHTML();
      this.bindWorkspace(region);
      if (editing) {
        const next = region.querySelector(`[data-candidate="${editing[0]}"] [data-reason]`);
        next?.focus({ preventScroll: true });
        next?.setSelectionRange(editing[1], editing[2]);
      }
    }
    setBusy(value) {
      this.busy = value;
      const region = this.root?.querySelector("[data-review-workspace]");
      if (!region) return;
      region.setAttribute("aria-busy", String(value));
      const message = region.querySelector("[data-award-busy]");
      if (message)
        message.textContent = value
          ? t("正在处理，请等待确认。其他候选仍可编辑。", "Working. Other drafts can still be edited.")
          : "";
      region.querySelectorAll("[data-award]").forEach((b) => {
        if (value && !b.disabled) {
          b.disabled = true;
          b.dataset.locked = "1";
        }
        if (!value && b.dataset.locked) {
          b.disabled = false;
          delete b.dataset.locked;
        }
      });
      if (!value && this.editable()) {
        const byID = new Map(this.reviewRows().map((c) => [c.subject_id, c]));
        region
          .querySelectorAll("[data-candidate]")
          .forEach((row) => this.updateDraftIndicators(row, byID.get(row.dataset.candidate)));
      }
    }
    async audit(page = 1) {
      const gen = this.generation;
      const rows = await this.adminAPI.request("/metar/awards/audit?" + this.query(page));
      if (gen !== this.generation || !this.root) return;
      const titles = new Map(this.reviewRows().map((c) => [c.subject_id, c.title || "#" + c.question_id]));
      const titlesByAction = {
        add_select: t("补审入选", "Supplement: selected"),
        add_reject: t("补审未入选", "Supplement: rejected"),
        add_publish: t("补充公布", "Supplement published"),
        add_unchanged: t("补审无变化", "Supplement unchanged"),
        select: t("入选", "Selected"),
        reject: t("不入选", "Rejected"),
        unchanged: t("已保存，无变化", "Already saved"),
        publish: t("公布", "Published"),
        reconfirm: t("复核保留", "Reconfirmed"),
        revoke: t("撤销", "Revoked"),
        sync: t("同步", "Synced"),
        nominate: t("提名", "Nominated"),
        withdraw: t("撤回", "Withdrawn"),
      };
      const panel = this.root.querySelector("[data-award-audit]");
      const link = (number, title) =>
        `<button class="btn small" data-award="audit" data-audit-page="${number}">${title}</button>`;
      panel.innerHTML = `<section class="card card-pad mt16 award-audit"><div class="between wrap"><h3>${t("审核记录", "Review history")} · ${page}</h3><button class="btn small" data-award="hide-audit">${t("收起", "Close")}</button></div>
        <input type="search" data-log-filter placeholder="${t("在本页搜索标题、时间、管理员或结果", "Search this page by title, time, admin or result")}">
        ${
          rows
            .map((r) => {
              const failed = /_fail(ed)?$/.test(r.operation),
                op = r.operation.replace(/_fail(ed)?$/, "");
              const desc = failed && Object.hasOwn(errors, r.reason) ? t(...errors[r.reason]) : r.reason;
              const subject = r.subject_id !== "0" ? titles.get(r.subject_id) || "#" + r.subject_id : "";
              return `<p data-log-row><small>${esc(new Date(r.created_at * 1000).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai" }))} UTC+8 · ID ${esc(r.actor_id)}</small> · <b class="${failed ? "danger" : ""}">${esc(titlesByAction[op] || op)}${failed ? t("失败", " failed") : ""}</b> ${esc(subject)} ${esc(desc)}</p>`;
            })
            .join("") || "<p>" + t("本页暂无记录", "No entries on this page") + "</p>"
        }
        <div class="flex wrap">${page > 1 ? link(page - 1, t("上一页", "Previous")) : ""}${rows.length === 100 ? link(page + 1, t("下一页", "Next")) : ""}</div></section>`;
      this.bindButtons(panel);
      panel.querySelector("[data-log-filter]").oninput = (e) => {
        const search = e.target.value.trim().toLowerCase();
        panel
          .querySelectorAll("[data-log-row]")
          .forEach((row) => (row.hidden = !row.textContent.toLowerCase().includes(search)));
      };
      panel.scrollIntoView?.({ block: "start" });
    }
    candidateCard(c, reviewOpen, criteria) {
      const draft = this.drafts.get(c.subject_id);
      const choice = draft || c;
      const state = this.reviewRows().find((x) => x.subject_id === c.subject_id);
      if (state?.needs_review) c = { ...c, needs_review: true };
      const open = this.editable();
      const canManage = this.admin && ["awarded", "review_required"].includes(c.status);
      const recommenders = this.admin ? this.recommendationList(c) : "";
      const check = (key, text, checked) =>
        '<label><input type="checkbox" data-criterion="' +
        key +
        '" ' +
        (checked ? "checked" : "") +
        "> " +
        text +
        "</label>";
      const checks =
        check("one", criteria[0], open && choice.criterion_one) +
        check("two", criteria[1], open && choice.criterion_two);
      const btn = (op, cls, label, disabled = false) =>
        '<button type="button" class="btn ' +
        cls +
        '" data-award="' +
        op +
        '"' +
        (disabled ? " disabled" : "") +
        ">" +
        label +
        "</button>";
      const note = (placeholder, value = "") =>
        '<textarea rows="2" maxlength="2000" aria-label="' +
        esc(placeholder) +
        '" data-reason placeholder="' +
        esc(placeholder) +
        '">' +
        esc(value) +
        "</textarea>";
      const reason = c.reason ? '<p class="award-reason muted">' + esc(c.reason) + "</p>" : "";
      const sources = c.sources?.length
        ? '<p class="award-sources">' +
          t("月度来源：", "Weekly sources: ") +
          c.sources
            .map(
              (row) => '<a target="_blank" rel="noopener" href="' + questionURL(row) + '">' + esc(row.week) + "</a>"
            )
            .join(" · ") +
          "</p>"
        : "";
      const nominations =
        this.admin && this.period.type === "week" && this.period.kind === "post"
          ? '<small class="muted">' + t("提名：", "Nominations: ") + esc(c.nominations ?? 0) + "</small>"
          : "";
      const prize = c.amount
        ? '<div class="award-prize"><strong>' +
          esc(c.amount) +
          " ⚡</strong><span>" +
          paidLabel(c.reward_status, c.status) +
          "</span>" +
          (canManage &&
          c.user_id !== this.reviewerID() &&
          c.status === "awarded" &&
          c.eligible &&
          readyToPay(c.reward_status)
            ? btn("grant", "primary small", t("发放", "Send reward"))
            : "") +
          "</div>"
        : "";
      const audit =
        this.admin && c.payment_note
          ? '<p class="muted">' +
            t("历史登记 · ", "Manual record · ") +
            esc(new Date(c.paid_at * 1000).toLocaleString()) +
            " · " +
            esc(c.payment_note) +
            "</p>"
          : "";
      let controls = "";
      if (this.admin && open && c.locked) {
        controls =
          '<p class="muted">' +
          t("原审核决定已锁定，不能改判或重复授奖。", "Original decision locked. No changes or duplicate awards.") +
          "</p>";
      } else if (this.admin && open) {
        const duplicate = this.sameAuthor(c),
          self = this.isOwnResponse(c);
        const isPost = this.period.kind === "post";
        const mine = c.user_id === this.reviewerID(),
          recommended = c.recommendations?.some((r) => r.user_id === this.reviewerID());
        const dirty = !!draft;
        const noChange = !dirty && !c.needs_review;
        const selectDisabled =
          !reviewOpen || !c.eligible || !!duplicate || self || (c.status === "selected" && noChange);
        const rejectDisabled = !reviewOpen || self || (c.status === "rejected" && noChange);
        const hint = self
          ? t(...errors.own_response)
          : duplicate
            ? t("同作者已有入选：", "This author is already selected: ") +
              (duplicate.title || "#" + duplicate.question_id) +
              t("。更换代表作请先改判原作品。", " Change the original decision before selecting a replacement.")
            : c.needs_review
              ? t("提交后内容或资格已变化，请重新审核。", "Content or eligibility changed. Review this work again.")
              : isPost && (mine || recommended)
                ? (mine ? t("本人发布", "Your post") : t("本人推荐", "Your nomination")) +
                  t(
                    " · 可以审核和公布，本人奖励由其他管理员办理。",
                    " · Review and publication allowed. Another admin handles your own reward."
                  )
                : "";
        controls =
          (hint ? `<p class="award-hint">${esc(hint)}</p>` : "") +
          '<div class="award-criteria">' +
          checks +
          '</div><small class="muted">' +
          t(
            "入选任选一项即可，也可全选。不入选无需勾选。",
            "Select at least one criterion to approve. Neither is required to reject."
          ) +
          "</small>" +
          note(t("审核理由（选填，入选后公开）", "Optional reason (public if selected)"), draft?.reason ?? c.reason) +
          `<div class="award-buttons">${btn("select", "primary", c.needs_review ? t("重新确认入选", "Reapprove") : c.status === "selected" ? t("保存入选修改", "Save selection") : t("保存入选", "Save selection"), selectDisabled)}${btn("reject", "", t("保存不入选", "Save rejection"), rejectDisabled)}<button type="button" class="btn small" data-award="discard" ${dirty ? "" : "hidden"}>${t("放弃修改", "Discard edits")}</button></div>` +
          `<small class="award-draft" data-draft-label>${dirty ? t("草稿未保存", "Unsaved draft") : ""}</small>` +
          (!reviewOpen ? '<small class="muted">' + t("尚未到审核时间", "Review not open yet") + "</small>" : "");
      } else if (canManage) {
        controls =
          '<details class="award-management"' +
          (c.status === "review_required" ? " open" : "") +
          "><summary>" +
          t("奖项管理", "Manage award") +
          "</summary>" +
          note(
            c.status === "review_required"
              ? t("复核理由选填，撤销时必填", "Optional for review, required for revocation")
              : t("撤销理由（必填）", "Revocation reason (required)")
          ) +
          (c.status === "review_required"
            ? '<div class="award-criteria">' +
              checks +
              "</div><small>" +
              t("保留月奖请至少勾选一项。", "Select at least one to retain the award.") +
              "</small>"
            : "") +
          '<div class="award-buttons">' +
          btn("revoke", "danger small", t("撤销此奖项", "Revoke award")) +
          (c.status === "review_required"
            ? btn("reconfirm", "primary small", t("复核后保留月奖", "Confirm monthly eligibility"))
            : "") +
          "</div></details>";
      }
      const side =
        prize +
        audit +
        controls +
        (canManage && c.user_id === this.reviewerID()
          ? "<small>" + t("本人奖励请由其他管理员办理。", "Ask another admin to handle your own reward.") + "</small>"
          : "");
      return (
        '<article class="card card-pad award-entry' +
        (side ? " award-entry--side" : "") +
        (recommenders && side && !open ? " award-entry--three" : "") +
        '" data-candidate="' +
        esc(c.subject_id) +
        '">' +
        '<div class="award-content"><div class="award-entry-heading"><h3>' +
        esc(c.name || "ID " + c.user_id) +
        '</h3><span class="badge">' +
        esc(this.stateLabel(c)) +
        "</span>" +
        nominations +
        "</div>" +
        '<a class="award-topic" href="' +
        questionURL(c) +
        '" target="_blank" rel="noopener">' +
        esc(c.title) +
        " ↗</a>" +
        reason +
        sources +
        (open ? recommenders : "") +
        "</div>" +
        (!open ? recommenders : "") +
        (side ? '<div class="award-side">' + side + "</div>" : "") +
        (this.admin ? '<p class="award-review-feedback" data-award-feedback role="status"></p>' : "") +
        "</article>"
      );
    }
    recommendationList(c) {
      if (!c.recommendations?.length) return "";
      const published = this.data.status === "published";
      return (
        '<details class="award-recommendations"' +
        (c.recommendations.length <= 3 ? " open" : "") +
        "><summary>" +
        esc(t("推荐名单", "Recommenders")) +
        " · " +
        esc(c.nominations) +
        "</summary><ul>" +
        c.recommendations
          .map((row) => {
            const hasAward = Number.isInteger(row.cents) && row.cents > 0;
            const value = hasAward ? " · " + (row.cents / 100).toFixed(2) + " ⚡️" : "";
            const label = paidLabel(row.reward_status || (row.paid_at ? "manual_paid" : ""), c.status);
            const action =
              published &&
              row.user_id !== this.reviewerID() &&
              hasAward &&
              !row.paid_at &&
              readyToPay(row.reward_status) &&
              c.eligible &&
              c.status === "awarded"
                ? ' <button type="button" class="btn small" data-award="rec_grant" data-recommender="' +
                  esc(row.user_id) +
                  '">' +
                  esc(t("发放", "Send reward")) +
                  "</button>"
                : "";
            return (
              "<li>" +
              esc(row.name) +
              " <small>ID " +
              esc(row.user_id) +
              "</small>" +
              value +
              (published && hasAward ? " · " + label : "") +
              action +
              "</li>"
            );
          })
          .join("") +
        "</ul></details>"
      );
    }
    feedbackTarget(button) {
      return (
        button?.closest("[data-candidate]")?.querySelector("[data-award-feedback]") ||
        this.root?.querySelector("[data-award-error]")
      );
    }
    error(e, button) {
      const target = this.feedbackTarget(button);
      if (!target) return;
      const code = e?.details?.error || (Object.hasOwn(errors, e?.code) ? e.code : e.message);
      target.classList.remove("green");
      target.classList.add("danger");
      target.textContent = Object.hasOwn(errors, code)
        ? t(...errors[code])
        : t("操作未确认，请重试原请求或刷新。", "Operation unconfirmed. Retry the original request or refresh.");
      const id = button?.closest("[data-candidate]")?.dataset?.candidate;
      if (this.admin && this.editable() && id && (e?.status || this.pending || code === "saved_refresh_failed")) {
        this.failures.set(id, target.textContent);
        const panel = this.root?.querySelector("[data-save-problems]");
        if (panel) panel.innerHTML = this.problemHTML();
      }
      if (
        this.pending &&
        this.pending.command.period?.key === this.period.key &&
        this.pending.command.period?.kind === this.period.kind &&
        !this.root.querySelector('[data-award="retry"]')
      ) {
        const b = target.ownerDocument.createElement("button");
        b.type = "button";
        b.className = "btn";
        b.textContent = t("重试原操作", "Retry original");
        b.dataset.award = "retry";
        const gen = this.generation;
        b.onclick = () => {
          if (!this.pending) return;
          this.command(this.pending.command).catch((e) => {
            if (gen === this.generation) this.error(e, button);
          });
        };
        target.append(b);
      }
    }
    async action(b) {
      if (this.busy) throw Error("working");
      const op = b.dataset.award;
      const error = this.root?.querySelector("[data-award-error]");
      if (error && !this.pending) error.textContent = "";
      if (op === "audit") return this.audit(Number(b.dataset.auditPage) || 1);
      if (op === "hide-audit") {
        this.root.querySelector("[data-award-audit]").innerHTML = "";
        return;
      }
      if (op === "history" || op === "winners") {
        const history = op === "history";
        this.root.querySelector("[data-historical]").hidden = !history;
        this.root.querySelector("[data-current-winners]").hidden = history;
        for (const key of ["history", "winners"])
          this.root.querySelector(`[data-award="${key}"]`)?.classList.toggle("primary", op === key);
        return;
      }
      if (op === "back") {
        this.closePreview();
        return;
      }
      if (op === "discard") {
        const id = b.closest("[data-candidate]").dataset.candidate;
        this.drafts.delete(id);
        this.failures.delete(id);
        this.storeDrafts();
        this.redraw();
        return;
      }
      if (op === "preview") return this.showPreview();
      if (op === "retry") {
        if (this.pending) await this.command(this.pending.command);
        return;
      }
      if (op === "refresh") {
        const gen = this.generation;
        this.setBusy(true);
        try {
          const fresh = await this.client().request("/metar/awards?" + this.listQuery());
          if (gen === this.generation && this.root) {
            this.data = fresh;
            this.refreshRequired = false;
            this.failures.clear();
            if (fresh.status === "published") {
              this.drafts.clear();
              this.storeDrafts();
            }
            this.redraw();
          }
        } catch (_) {
          throw Error("award_refresh_failed");
        } finally {
          this.setBusy(false);
        }
        return;
      }
      if (["select", "reject", "publish"].includes(op) && !this.reviewOpen()) throw Error("review_not_ready");
      if (op === "publish") {
        if (this.drafts.size) throw Error("draft_pending");
        if (
          this.failures.size ||
          !this.preview ||
          this.preview.version !== this.data.version ||
          this.data.review?.pending !== 0
        )
          throw Error("preview_changed");
        const count = this.preview.selected;
        if (this.addition) {
          if (
            !root.confirm(
              `${this.period.key} · ${t("补充公布将新增", "This supplement adds")} ${count} ${t("人。请确认已获准补充公示，原奖项保持不变，补充名单一经公布即锁定。", "winners. Confirm approval for this one-time supplement. Original awards remain unchanged.")}`
            )
          )
            return;
        } else if (
          !root.confirm(
            `${this.period.key} · ${label(this.period.kind)}\n${t("确认公布", "Publish")} ${count} ${t("人？公布后不能再修改，头衔与勋章将生效。", "winners? Decisions will be frozen and honors awarded.")}`
          )
        )
          return;
      }
      const item = b.closest("[data-candidate]");
      const cmd = { op, period: this.period, version: this.data.version };
      if (this.addition) cmd.addition = true;
      if (op === "publish") cmd.preview = this.preview.proof;
      if (op === "grant" || op === "rec_grant") {
        if (!item || this.data.status !== "published") return;
        if (
          !root.confirm(
            t(
              "确认这笔奖励此前未通过其他方式发出？点击确定后将进入到账流程，请勿重复转账。",
              "Confirm that this reward has not already been paid. It will enter the delivery queue; do not pay separately."
            )
          )
        )
          return;
        cmd.subject_id = item.dataset.candidate;
        if (op === "rec_grant") cmd.recommender_id = b.dataset.recommender;
      } else if (item) {
        cmd.subject_id = item.dataset.candidate;
        const reason = item.querySelector("[data-reason]");
        cmd.reason = reason.value.trim();
        cmd.criterion_one = !!item.querySelector('[data-criterion="one"]')?.checked;
        cmd.criterion_two = !!item.querySelector('[data-criterion="two"]')?.checked;
        if (op === "revoke" && !cmd.reason) {
          reason.focus();
          throw Error("reason_required");
        }
        if (["select", "reconfirm"].includes(op) && !cmd.criterion_one && !cmd.criterion_two) {
          item.querySelector('[data-criterion="' + (!cmd.criterion_one ? "one" : "two") + '"]')?.focus();
          throw Error("criteria_required");
        }
        if (["select", "reject"].includes(op)) {
          const c = this.reviewRows().find((x) => x.subject_id === cmd.subject_id);
          if (!c) throw Error("not_found");
          if (c.locked) throw Error("original_decision");
          if (this.isOwnResponse(c)) throw Error("own_response");
          if (op === "select" && this.sameAuthor(c)) throw Error("author_already_selected");
          const decision = op === "select" ? "selected" : "rejected";
          if (!c.needs_review && c.status === decision && this.sameValues(c, cmd)) return;
          const d = this.drafts.get(cmd.subject_id);
          if (d && d.base !== this.baseline(c)) {
            if (
              !root.confirm(
                t(
                  "此篇决定已变化，请确认已核对当前结论，仍要提交草稿吗？",
                  "This decision has changed. Submit the draft after comparing the current decision?"
                )
              )
            )
              return;
          } else if (
            c.status !== "pending" &&
            c.status !== decision &&
            !root.confirm(t("确认修改这篇作品的原审核结论？", "Change this decision?"))
          )
            return;
        }
      }
      if (
        op === "revoke" &&
        !root.confirm(
          t(
            "确认撤销？操作会保留审核记录，相关月奖可能需要复核；已提交发放的奖励不会自动撤回。",
            "Revoke this award? The audit trail is retained; related monthly awards may need review. Submitted rewards are not automatically reversed."
          )
        )
      )
        return;
      const feedback = this.feedbackTarget(b);
      if (feedback) feedback.textContent = "";
      await this.command(cmd);
    }
    async command(command) {
      if (this.busy) throw Error("working");
      if (this.refreshRequired) throw Error("saved_refresh_failed");
      if (this.pending && this.pending.command !== command) throw Error("pending");
      this.pending ||= { command, key: root.crypto.randomUUID() };
      try {
        root.sessionStorage.setItem(this.pendingKey, JSON.stringify(this.pending));
      } catch (_) {
        this.pending = null;
        throw Error("storage_unavailable");
      }
      this.setBusy(true);
      const gen = this.generation;
      if (command.op === "publish")
        this.root?.querySelectorAll("[data-reason],[data-criterion]").forEach((field) => (field.disabled = true));
      let confirmed = false;
      try {
        const receipt = await this.adminAPI.request("/metar/awards/command", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-Metar-Request": "1",
            "Idempotency-Key": this.pending.key,
          },
          body: JSON.stringify(this.pending.command),
        });
        confirmed = true;
        this.pending = null;
        root.sessionStorage.removeItem(this.pendingKey);
        if (gen !== this.generation) return;
        const isDecision = ["select", "reject"].includes(command.op);
        if (isDecision) {
          this.reviewFilter = "all";
          this.failures.delete(command.subject_id);
          const draft = this.drafts.get(command.subject_id);
          if (draft && this.sameValues(draft, command)) this.drafts.delete(command.subject_id);
          this.storeDrafts();
        }
        if (command.addition && command.op === "publish") {
          this.addition = false;
          this.pageNo = 1;
          root.history?.replaceState(root.history.state, "", this.link(1));
        }
        const fresh = await this.client().request("/metar/awards?" + this.listQuery());
        if (gen === this.generation && this.root) {
          this.data = fresh;
          if (fresh.status === "published") {
            this.drafts.clear();
            this.storeDrafts();
          }
          if (isDecision) {
            const current = this.reviewRows().find((c) => c.subject_id === command.subject_id);
            const draft = this.drafts.get(command.subject_id);
            if (current && draft && fresh.version === receipt?.version) {
              draft.base = this.baseline(current);
              this.storeDrafts();
            }
          }
          this.redraw();
          if (["reject", "select", "grant", "rec_grant"].includes(command.op)) {
            const candidate = [...this.root.querySelectorAll("[data-candidate]")].find(
              (row) => row.dataset.candidate === command.subject_id
            );
            const target = candidate?.querySelector("[data-award-feedback]") || this.feedbackTarget();
            if (target) {
              target.classList.add("green");
              target.textContent =
                isDecision && receipt?.version !== undefined && receipt.version !== fresh.version
                  ? t(
                      "已保存，此后名单又有变化，请核对当前状态。",
                      "Saved, then updated again. Check the current state."
                    )
                  : receipt?.already
                    ? t("此前已保存，未重复计数。", "Already saved. Not counted again.")
                    : command.op === "reject"
                      ? t("已保存为不入选。", "Rejection saved.")
                      : command.op === "select"
                        ? t("已保存为入选。", "Selection saved.")
                        : t("已提交发放，可刷新查看到账状态。", "Reward submitted. Refresh to check delivery.");
            }
          }
        }
      } catch (e) {
        if (confirmed) {
          this.refreshRequired = true;
          this.closePreview();
          throw Error("saved_refresh_failed");
        }
        if (e?.status >= 400 && e.status < 500) {
          this.pending = null;
          root.sessionStorage.removeItem(this.pendingKey);
          if (command.op === "publish") this.closePreview();
        }
        throw e;
      } finally {
        if (gen === this.generation && command.op === "publish" && !confirmed)
          this.root?.querySelectorAll("[data-reason],[data-criterion]").forEach((field) => (field.disabled = false));
        this.setBusy(false);
      }
    }
  }
  root.MetarAwards = { View, currentWeek, esc };
})(typeof window === "undefined" ? globalThis : window);
