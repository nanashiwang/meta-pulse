/* Long-lived economics are immutable once saved; this form creates the next rule snapshot. */
"use strict";
(() => {
  const t = (...args) => window.MetarI18n.t(...args);
  const { formatPulseQuota, formatPulseRatio, formatPulseProbability, pulseRewardStats } = window.MetarAdapters;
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
        })[c],
    );
  const invalid = () =>
    new window.MetarAdapters.AdapterError("invalid period", {
      code: "invalid_period",
    });
  const storageKey = "metar-continuous-rules-pending-v1";
  // Main prize weights sum to 10,000. The 10% EXP roll uses a separate pool.
  const recommendedExpRewards = [
    { key: "exp-basic", reward_type: "community_exp", amount: 1, weight: 50 },
    { key: "exp-middle", reward_type: "community_exp", amount: 4, weight: 30 },
    { key: "exp-high", reward_type: "community_exp", amount: 20, weight: 20 },
  ];
  const recommendedQuotaTiers = [[1, 3300], [2, 550], [5, 100], [10, 35], [50, 15]];
  function recommendedRewards(quotaPerUnit) {
    const unit = Number(quotaPerUnit);
    if (!Number.isSafeInteger(unit) || unit <= 0 || unit % 2 !== 0) return null;
    if (BigInt(unit) * 50n > BigInt(Number.MAX_SAFE_INTEGER)) return null;
    return [
      { key: 'api-half', amount: unit / 2, weight: 6000 },
      ...recommendedQuotaTiers.map(([units, weight]) => ({ key: `api-${units}`, amount: unit * units, weight })),
      ...recommendedExpRewards.map(r => ({...r})),
    ];
  }
  function fixed(value, digits, max = 9007199254740991n) {
    const text = String(value ?? "").trim();
    if (!new RegExp(`^(0|[1-9][0-9]*)(\\.[0-9]{1,${digits}})?$`).test(text))
      throw invalid();
    const [whole, fraction = ""] = text.split(".");
    const result =
      BigInt(whole) * 10n ** BigInt(digits) +
      BigInt(fraction.padEnd(digits, "0"));
    if (result <= 0n || result > max) throw invalid();
    return Number(result);
  }
  function integer(value) {
    if (!/^[1-9][0-9]*$/.test(String(value))) throw invalid();
    const n = BigInt(value);
    if (n > 9007199254740991n) throw invalid();
    return Number(n);
  }
  function format(value, digits) {
    if (!Number.isSafeInteger(value) || value < 0) return "—";
    const text = String(value).padStart(digits + 1, "0");
    return `${text.slice(0, -digits)}.${text.slice(-digits)}`.replace(
      /\.?0+$/,
      "",
    );
  }
  const statusText = (status) =>
    ({
      draft: t("草稿"),
      active: t("已启用"),
      settling: t("结算中"),
      closed: t("已结束"),
    })[status] || status;
  const dateText = (value) => {
    const date = new Date(value);
    return Number.isFinite(date.getTime())
      ? new Intl.DateTimeFormat(window.MetarI18n.locale(), {
          timeZone: "Asia/Shanghai",
          year: "numeric",
          month: "2-digit",
          day: "2-digit",
          hour: "2-digit",
          minute: "2-digit",
          hour12: false,
        }).format(date)
      : "—";
  };
  const errorText = (error) => {
    if (error.code === "period_conflict" || error.status === 409)
      return t(
        "配置已被更新，或重复请求内容发生冲突。请刷新规则列表后核对。",
      );
    if (error.code === "settings_pending")
      return t("暂时无法确认保存结果，请重试原请求。");
    if (error.code === "invalid_period" || error.status === 400)
      return t(
        "请检查有效天数与奖项，并至少配置一个经验奖项。",
      );
    if (error.status === 401 || error.status === 403)
      return t("仅正常且已激活的社区管理员可管理 Pulse 配置。");
    return t("奖励配置暂不可用，请确认服务已升级并完成管理通道配对。");
  };
  function rewardRow(prize = {}) {
    return `<div class="prod-period-prize mt16">
      <label>${t("奖项编号")}<input name="prize_key" required pattern="[a-z0-9](?:[a-z0-9_]|-){0,63}" placeholder="reward-1" value="${esc(prize.key || '')}"></label>
      <label>${t("奖励类型")}<select name="prize_type"><option value="newapi_quota">${t("⚡️ 调用额度")}</option><option value="community_exp" ${prize.reward_type === 'community_exp' ? 'selected' : ''}>${t("社区经验 EXP")}</option></select></label><label>${t("奖励数量（整数）")}<input name="prize_amount" required inputmode="numeric" pattern="[1-9][0-9]*" value="${esc(prize.amount || '')}"></label>
      <label>${t("概率权重")}<input name="prize_weight" required inputmode="numeric" pattern="[1-9][0-9]*" value="${esc(prize.weight || '')}"></label>
      <button type="button" class="btn small" data-action="admin-period-remove">${t("移除奖项")}</button></div>`;
  }
  class View {
    constructor(api) {
      this.api = api;
      this.epoch = 0;
      this.busy = false;
      this.pending = null;
      this.quotaPerUnit = 500000;
    }
    dispose() {
      this.epoch++;
      this.busy = false;
    }
    form() {
      return document.querySelector('form[data-form="admin-period"]');
    }
    persist() {
      try {
        if (this.pending)
          sessionStorage.setItem(storageKey, JSON.stringify(this.pending));
        else sessionStorage.removeItem(storageKey);
      } catch (_) {
        /* In-memory retry still works. */
      }
    }
    restore() {
      try {
        const saved = JSON.parse(sessionStorage.getItem(storageKey) || "null");
        if (saved?.key && saved?.body?.key && saved.body.continuous === true)
          this.pending = saved;
      } catch (_) {
        /* Invalid storage does not authorize a request. */
      }
    }
    async page() {
      this.dispose();
      this.restore();
      const epoch = this.epoch;
      let list;
      try {
        list = await this.api.periods();
      } catch (e) {
        return `<section class="card card-pad mt24"><h2>${t("抽奖奖励规则")}</h2><p class="muted mt16">${esc(errorText(e))}</p><button class="btn mt16" data-action="retry">${t("重新加载")}</button></section>`;
      }
      if (epoch !== this.epoch) return "";
      if (list.current_reward_rule_supported !== true || list.continuous_supported !== true || list.unlimited_quota_supported !== true || list.unlimited_experience_supported !== true) return `<section class="card card-pad mt24"><h2>${t("抽奖奖励规则")}</h2><p class="muted mt16">${t("奖励配置暂不可用，请确认服务已升级并完成管理通道配对。")}</p></section>`;
      const now = Date.parse(list.periods[0]?.queried_at) || Date.now();
      const upcoming = list.periods.some(p => p.status === 'active' && ['draw-bonus-v1-long-term-20270101', 'draw-bonus-v1-long-term-20270101-r2'].includes(p.key) && Date.parse(p.starts_at) > now);
      this.current = list.periods.filter(p => p.status === 'active' && Date.parse(p.starts_at) <= now && Date.parse(p.ends_at) > now).sort((a,b) => Number(Boolean(b.continuous))-Number(Boolean(a.continuous)) || Date.parse(b.starts_at)-Date.parse(a.starts_at) || b.id-a.id)[0];
      const preset = recommendedRewards(this.quotaPerUnit);
      const initialRewards = this.current?.rewards?.length ? this.current.rewards : (preset || recommendedExpRewards);
      return `<section class="card card-pad mt24"><div class="between wrap"><h2>${t("抽奖奖励规则")}</h2><button type="button" class="btn primary" data-action="admin-period-toggle" aria-expanded="${Boolean(this.pending)}" aria-controls="admin-period-editor">${t("设置奖励规则")}</button></div>
        <p class="muted mt16">${t("保存后，普通券使用最新奖池；受保护的旧券保留原奖池。所有券的原有效期不变。")}</p>
        <div class="mt16 prod-status"><div><strong>${this.current ? t("当前长期规则已启用") : t("尚无长期规则")}</strong><p>${this.current ? `${esc(this.current.quota_validity_days)} ${t("天额度资格")}` : t("请设置奖励有效期与奖项。")}</p></div><span class="badge">${t("持续生效")}</span></div>
        ${upcoming ? `<p class="prod-page-note" role="status">${t("长期新券奖池将于北京时间 2027 年 1 月 1 日生效。此前保存的即时规则不会取消这次切换。")}</p>` : ''}
        <form id="admin-period-editor" data-form="admin-period" class="prod-admin-form mt24" ${this.pending ? "" : "hidden"}>
        <fieldset ${this.pending ? "disabled" : ""}><div class="prod-admin-grid">
          <label>${t("额度奖励有效天数")}<input name="quota_validity_days" type="number" min="1" max="3650" step="1" value="${this.current?.quota_validity_days || 30}" required><span class="prod-field-help">${t("从每张券获得时起计算，默认 30 天；到期后仅抽取经验。")}</span></label>
        </div>
        <h3 class="mt24">${t("统一抽奖规则")}</h3><p class="prod-field-help">${t("每次独立抽取，中奖不减少奖项权重，纯按概率发放，不设额度与经验奖池预算。至少设置一个经验奖项。保存不会开启抽奖。")}</p>
        <p class="prod-field-help">${t("实际支出随券量与概率波动，请通过奖项数量和权重控制平均成本。")}</p><div data-period-prizes>${initialRewards.map(rewardRow).join('')}</div><button class="btn mt16" type="button" data-action="admin-period-add">${t("添加奖项")}</button><button class="btn mt16" type="button" data-action="admin-period-preset">${t("载入必得闪推荐方案")}</button><p class="prod-field-help">${t("推荐方案：有效券必得 0.5/1/2/5/10/50 ⚡️，平均 0.90 闪，另有 10% 概率获得经验；到期券仅抽经验。")}</p>
        <p class="prod-field-help mt16">${t("同类奖项按各自权重抽取；有效券的经验奖项是额外奖励，到期券只抽经验。")}</p>
        <button class="btn mt16" type="button" data-action="admin-period-expectation">${t("预览概率与期望")}</button><div class="prod-field-help mt8" data-period-expectation role="status"></div><label class="prod-admin-field mt24">${t("修改原因")}<textarea name="reason" required minlength="3" maxlength="500" rows="2"></textarea></label>
        <label class="prod-check mt16"><input name="confirm" type="checkbox" required> ${t("我已确认更新普通券奖池，不改变受保护的旧券奖池和所有券的有效期。")}</label>
        <button type="submit" class="btn primary mt24">${t("保存统一规则")}</button></fieldset>
        <p class="prod-field-help mt16" data-period-message role="status" aria-live="polite">${this.pending ? esc(t("存在待确认的规则保存请求：{key}。请重试原请求。", { key: this.pending.body.key })) : ""}</p>
        <button class="btn primary mt16" type="button" data-action="admin-period-retry" ${this.pending ? "" : "hidden"}>${t("重试原请求")}</button>
        <button class="btn mt16" type="button" data-action="retry">${t("刷新规则列表")}</button>
        </form><details class="mt24"><summary>${t("各规则发放统计（最近 20 组）")}</summary><p class="muted mt8">${t("新规则不设预算上限，仅记录预留与结算；历史有限预算保留原记录。API 以原始 quota 计，经验以 EXP 计。")}</p>${list.periods.map(p=>`<h3 class="mt16">${esc(p.key)}</h3><p class="muted">${esc(t("查询时间：{time}",{time:p.queried_at ? new Date(p.queried_at).toLocaleString() : '—'}))}</p><div class="prod-pulse-table"><table><thead><tr><th>${t("预算编号")}</th><th>${t("总额")}</th><th>${t("已预留")}</th><th>${t("已结算")}</th><th>${t("可用额")}</th></tr></thead><tbody>${(p.budgets||[]).map(b=>`<tr><td>${esc(b.id)}</td><td>${esc(b.unlimited?t("不限总量"):b.total)}</td><td>${esc(b.reserved)}</td><td>${esc(b.settled)}</td><td>${esc(b.unlimited?t("不限总量"):b.available)}</td></tr>`).join('')}</tbody></table></div>`).join('')}</details></section>`;
    }
    payload(form) {
      const f = new FormData(form);
      if (!f.has("confirm")) throw invalid();
      const key = 'rules-' + window.crypto.randomUUID();
      const quota_validity_days = integer(f.get("quota_validity_days"));
      if (quota_validity_days > 3650) throw invalid();
      const rewards = [...form.querySelectorAll(".prod-period-prize")].map(
        (row) => ({
          ...(row.querySelector('[name="prize_type"]')?.value ===
          "community_exp"
            ? { reward_type: "community_exp" }
            : {}),
          key: row.querySelector('[name="prize_key"]').value.trim(),
          amount: integer(row.querySelector('[name="prize_amount"]').value),
          weight: integer(row.querySelector('[name="prize_weight"]').value),
        }),
      );
      const reason = String(f.get("reason") || "").trim();
      if (
        !rewards.length ||
        rewards.length > 50 ||
        reason.length < 3 ||
        reason.length > 500 ||
        new Set(rewards.map((r) => r.key)).size !== rewards.length ||
        rewards.some(
          (r) =>
            !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(r.key) ||
            r.amount >
              (r.reward_type === "community_exp" ? 1000000 : Number.MAX_SAFE_INTEGER),
        ) ||
        rewards.reduce((sum, r) => sum + BigInt(r.weight), 0n) >
          9007199254740991n
      )
        throw invalid();
      if (!rewards.some(r => r.reward_type === "community_exp")) throw invalid();
      return {
        key,
        experience_budget_unlimited: true,
        ...(rewards.some(r => !r.reward_type) ? {quota_budget_unlimited: true, draw_bonus_experience: true} : {}),
        continuous: true,
        quota_validity_days,
        expected_period_id: this.current?.id || 0,
        multiplier_bps: this.current?.rules?.[0]?.multiplier_bps || 10000, // Historical snapshot compatibility only.
        // Legacy snapshot field: retained for API/history compatibility, not issuance.
        ticket_threshold_milli: this.current?.ticket_threshold_milli || 5000,
        reward_budget: 0,
        rewards,
        reason,
      };
    }
    async submit(form, retry = false) {
      if (this.busy || (this.pending && !retry)) return;
      const epoch = this.epoch;
      const message = form.querySelector("[data-period-message]");
      try {
        if (!retry) {
          this.pending = {
            body: this.payload(form),
            key: window.crypto.randomUUID(),
          };
          this.persist();
        }
        if (!this.pending) return;
        this.busy = true;
        form.querySelector("fieldset").disabled = true;
        form.querySelector('[data-action="admin-period-retry"]').disabled =
          true;
        message.textContent = t("正在保存规则…");
        const result = await this.api.createPeriod(
          this.pending.body,
          this.pending.key,
        );
        this.pending = null;
        this.persist();
        if (epoch !== this.epoch) return;
        message.textContent = t(
          "规则 {key} 已保存。受保护的旧券保留原奖池，原有效期不变。请刷新规则列表查看。",
          { key: result.period_key },
        );
        form.reset();
      } catch (error) {
        if (error.code !== "settings_pending") {
          this.pending = null;
          this.persist();
        }
        if (epoch === this.epoch) message.textContent = errorText(error);
      } finally {
        if (epoch === this.epoch) {
          this.busy = false;
          form.querySelector("fieldset").disabled = Boolean(this.pending);
          const retryButton = form.querySelector(
            '[data-action="admin-period-retry"]',
          );
          retryButton.hidden = !this.pending;
          retryButton.disabled = false;
        }
      }
    }
    action(action, target) {
      const form = this.form();
      if (!form || this.busy) return;
      if (action === "admin-period-toggle") {
        form.hidden = !form.hidden;
        form.oninput = () => { form.querySelector("[data-period-expectation]").textContent = ""; };
        target.setAttribute("aria-expanded", String(!form.hidden));
        return;
      }
      if (this.pending && action !== "admin-period-retry") return;
      if (action === "admin-period-expectation") {
        const node = form.querySelector("[data-period-expectation]");
        try {
          const rows = [...form.querySelectorAll(".prod-period-prize")].map(row => ({amount: integer(row.querySelector('[name="prize_amount"]').value), weight: integer(row.querySelector('[name="prize_weight"]').value), reward_type: row.querySelector('[name="prize_type"]').value}));
          node.innerHTML = rewardPreview(rows, this.quotaPerUnit, rows.some(row => row.reward_type === 'newapi_quota'));
        } catch (_) { node.textContent = t("请先填写所有奖项的有效数量和权重。"); }
        return;
      }
      if (action === "admin-period-preset") {
        const rewards = recommendedRewards(this.quotaPerUnit);
        if (!rewards) {
          form.querySelector("[data-period-expectation]").textContent = t("当前额度换算比例无法精确表示半闪或奖项金额过大，请使用合适的正偶数。");
          return;
        }
        form.querySelector('[data-period-prizes]').innerHTML = rewards.map(rewardRow).join('');
        form.querySelector('[name="reason"]').value = t("采用有效券必得闪、10% 加送经验的推荐方案。");
        form.querySelector("[data-period-expectation]").innerHTML = `<p>${t("已载入奖项；有效期设置保持原值。核对后保存才会生效。")}</p>${rewardPreview(rewards, this.quotaPerUnit, true)}`;
        return;
      }
      if (action === "admin-period-retry") return this.submit(form, true);
      if (this.pending) return;
      if (action === "admin-period-add" || action === "admin-period-remove") form.querySelector("[data-period-expectation]").textContent = "";
      if (
        action === "admin-period-add" &&
        form.querySelectorAll(".prod-period-prize").length < 50
      )
        form
          .querySelector("[data-period-prizes]")
          .insertAdjacentHTML("beforeend", rewardRow());
      if (
        action === "admin-period-remove" &&
        form.querySelectorAll(".prod-period-prize").length > 1
      )
        target.closest(".prod-period-prize")?.remove();
    }
  }
  function quotaExpectation(rows) {
    let numerator = 0n, denominator = 0n;
    if (!rows.length) throw invalid();
    for (const row of rows) {
      const weight = BigInt(integer(row.weight));
      const amount = BigInt(integer(row.amount));
      denominator += weight;
      if (row.type === 'newapi_quota') numerator += amount * weight;
    }
    const scaled = numerator * 10000n / denominator;
    return `${numerator}/${denominator} ≈ ${scaled / 10000n}.${String(scaled % 10000n).padStart(4, '0')}`;
  }
  function rewardPreview(rows, quotaPerUnit, bonusMode = false) {
    const s = pulseRewardStats(rows);
    const validUnit = Number.isSafeInteger(quotaPerUnit) && quotaPerUnit > 0;
    const eligibleQuota = bonusMode ? s.quotaWeight : s.total;
    const eligibleEXP = bonusMode ? s.expWeight * 10n : s.total;
    const quota = formatPulseRatio(s.quotaAmount, eligibleQuota * (validUnit ? BigInt(quotaPerUnit) : 1n)) + (validUnit ? ' ⚡️' : ' quota');
    const amount = r => r.reward_type === 'community_exp' ? r.amount + ' EXP' : formatPulseQuota(r.amount, quotaPerUnit, window.MetarI18n.locale());
    return `<p class="mt16">${esc(t('额度中奖率：{quota} · 经验中奖率：{exp}', {quota:formatPulseProbability(s.quotaWeight,eligibleQuota),exp:formatPulseProbability(s.expWeight,eligibleEXP)}))}</p>
      <div class="prod-pulse-table"><table><thead><tr><th>${t('奖励')}</th><th>${t('有效券概率')}</th><th>${t('到期券概率')}</th></tr></thead><tbody>${rows.map(r=>`<tr><td>${esc(amount(r))}</td><td>${esc(formatPulseProbability(r.weight,r.reward_type === 'community_exp' ? eligibleEXP : eligibleQuota))}</td><td>${r.reward_type === 'community_exp' ? esc(formatPulseProbability(r.weight,s.expWeight)) : '—'}</td></tr>`).join('')}</tbody></table></div>
      <p>${esc(t('有效券每抽期望：{quota}，{exp} EXP。到期券每抽期望：{expired} EXP。', {quota,exp:formatPulseRatio(s.expAmount,eligibleEXP),expired:formatPulseRatio(s.expAmount,s.expWeight)}))}</p>
      <p>${t('期望是大量抽奖的平均值，不是保底，也不保证每周总支出；总成本取决于券量与概率。')}</p>`;
  }
  window.MetarPeriodAdmin = Object.freeze({ View, fixed, format, quotaExpectation, recommendedRewards, rewardPreview });
})();
