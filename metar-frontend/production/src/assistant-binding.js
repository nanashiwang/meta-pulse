/* Self-service account permissions only. Keep the server snapshot in this view, never in navigation or storage. */
(function (root) {
  'use strict';
  const path = '/metar/assistant-binding';
  const decimal = value => typeof value === 'string' && /^[1-9][0-9]*$/.test(value);
  const actions = {idle:['begin'], waiting:['cancel'], review:['cancel','approve'], linked:['revoke'], expired:['revoke']};

  function valid(data, owner) {
    if (data?.owner !== owner || typeof data.state !== 'string' || !Object.hasOwn(actions, data.state)) return false;
    if (typeof data.version !== 'string' || !/^[a-f0-9]{64}$/.test(data.version)) return false;
    if (data.state === 'idle') return !data.code && !data.qq && !data.group && !data.check && !data.draw;
    if (!Number.isSafeInteger(data.expires) || data.expires <= 0 || data.expires > 8640000000000) return false;
    if (data.state === 'waiting') return !data.qq && !data.group && !data.check && !data.draw && typeof data.code === 'string' && /^[a-f0-9]{16}$/.test(data.code);
    if (data.code || !decimal(data.qq) || !decimal(data.group)) return false;
    return data.state === 'review' || (typeof data.check === 'boolean' && typeof data.draw === 'boolean');
  }

  const button = (action, label, style = '') => `<button type="button" class="btn ${style}" data-assistant-action="${action}">${label}</button>`;
  const refreshButton = t => button('refresh', t('刷新状态'));

  function content(data, {t, link, esc}, rebind) {
    const {state, expires} = data;
    const expiry = state !== 'idle' ? `<p class="muted">${t('有效期至')} ${esc(new Date(expires * 1000).toLocaleString(root.MetarI18n.locale()))}</p>` : '';
    const cancel = button('cancel', t('取消关联'));
    if (state === 'idle') return `<h3>${t('尚未关联 QQ')}</h3>
      <p>${t('获取编号后，在 QQ 群里联系小衡，再回到这里核对并授权。无需添加好友。')}</p>
      <div class="assistant-actions">${button('begin', rebind ? t('重新绑定') : t('获取关联编号'), 'primary')}${refreshButton(t)}</div>`;
    if (state === 'waiting') return `<h3>${t('等待群内关联')}</h3>
      <p>${t('请本人在 QQ 群里发送「@小衡 /关联 编号」。先用 @ 菜单选中小衡，再粘贴下方指令。纯文字 @ 无效，无需加好友。')}</p>
      <p class="muted">${t('仅限已开放的试行群。不要帮别人发送编号，也不要在群里提供密码或密钥。')}</p>
      <div class="assistant-actions"><code data-assistant-command dir="ltr">/关联 ${esc(data.code)}</code>${button('copy', t('复制指令'))}</div>
      <p>${t('请在 5 分钟内回到本页，刷新状态并核对。编号不代表授权。')}</p>${expiry}
      <div class="assistant-actions">${refreshButton(t)}${cancel}</div>`;

    const identity = `<dl class="info-pairs"><dt>${t('QQ 号')}</dt><dd>${esc(data.qq)}</dd><dt>${t('群号')}</dt><dd>${esc(data.group)}</dd></dl>`;
    if (state === 'review') return `<h3>${t('核对 QQ 和群号')}</h3>${identity}${expiry}
      <p>${t('信息不符请取消。授权时请至少选择一项权限：代签到或代抽奖。')}</p>
      <label><input type="checkbox" autocomplete="off" data-assistant-field="self">${t('我确认这是本人的 QQ 和刚才发送指令的群')}</label>
      <label><input type="checkbox" autocomplete="off" data-assistant-field="check">${t('允许代签到')}</label>
      <label><input type="checkbox" autocomplete="off" data-assistant-field="draw">${t('允许代抽奖（仅单抽，每次仍需本人再次确认）')}</label>
      <label>${t('授权期限')}<select autocomplete="off" data-assistant-field="days">${[1,7,30].map(days => `<option value="${days}">${t('{days} 天', {days})}</option>`).join('')}</select></label>
      <div class="assistant-actions">${button('approve', t('确认绑定并授权'), 'primary')}${cancel}${refreshButton(t)}</div>`;

    const active = state === 'linked';
    const permission = allowed => active && allowed ? t('已允许') : t('未授权');
    return `<h3>${active ? t('小衡 Bot 已绑定') : t('小衡 Bot 授权已过期')}</h3>${identity}${expiry}
      <p>${t('代签到')}：${permission(data.check)} · ${t('代抽奖')}：${permission(data.draw)}</p>
      ${active && data.draw ? `<p>${t('仅限单抽，每次仍需本人再次确认。')}</p>` : ''}
      <p class="muted">${t('撤销只解除小衡 Bot 绑定，不影响元衡账号。重新绑定需先撤销，再获取新编号。')}</p>
      ${active ? `<p class="muted">${t('请在关联的群里 @小衡，发送已授权的指令：')}${data.check ? '<code>/签到</code>' : ''} ${data.draw ? '<code>/抽一次</code>' : ''}</p>` : ''}
      <div class="assistant-actions">${button('revoke', t('撤销绑定'), 'danger')}${button('rebind', t('重新绑定'))}${refreshButton(t)}</div>
      <div class="assistant-actions">${link('/me', t('签到记录'), 'textlink')}${link('/pulse', t('抽奖记录'), 'textlink')}</div>`;
  }

  class View {
    constructor(panel, options) {
      this.panel = panel;
      this.options = options;
      this.snapshot = null;
      this.busy = false;
      this.disposed = false;
      panel.onclick = event => {
        const target = event.target.closest('[data-assistant-action]');
        if (target && panel.contains(target)) void this.act(target.dataset.assistantAction);
      };
    }

    clear() {
      clearTimeout(this.timer);
      this.snapshot = null;
      this.panel.textContent = '';
    }

    dispose() {
      this.disposed = true;
      this.panel.onclick = null;
      this.clear();
    }

    ready() {
      if (this.disposed) return false;
      if (decimal(this.options.owner) && this.options.current()) return true;
      this.dispose();
      this.panel.textContent = this.options.t('登录状态已变化，请刷新页面重新核对。');
      return false;
    }

    failure(message) {
      this.clear();
      this.panel.innerHTML = `<p role="alert">${message}</p>${refreshButton(this.options.t)}`;
    }

    // The browser clock only closes the UI. Only the server can grant or renew permission.
    checkTime() {
      if (!this.ready() || !this.snapshot) return false;
      clearTimeout(this.timer);
      const {state, expires} = this.snapshot;
      if (state === 'idle' || state === 'expired') return true;
      const remaining = expires * 1000 - Date.now();
      if (remaining <= 0) {
        // Only refresh a previously displayed challenge, never loop on an already stale response.
        if (!this.busy && (state === 'waiting' || state === 'review')) void this.refresh();
        else this.failure(this.options.t('有效期已到，请刷新状态重新核对。'));
        return false;
      }
      this.timer = setTimeout(() => this.checkTime(), Math.min(remaining, 2147483647));
      return true;
    }

    refresh() { return this.request(); }

    async request(body, rebind = false) {
      if (this.busy || !this.ready()) return;
      const {answer, owner, t} = this.options;
      const previous = this.snapshot;
      this.busy = true;
      this.clear();
      this.panel.innerHTML = `<p role="status">${body ? t('正在提交，请稍候…') : t('正在读取绑定状态…')}</p>`;
      try {
        const data = await answer.request(path, body ? {
          method:'POST', cache:'no-store', headers:{'Content-Type':'application/json','X-Metar-Request':'1'}, body:JSON.stringify(body),
        } : {cache:'no-store'});
        if (!this.ready()) return;
        const expected = {begin:'waiting', approve:'linked', cancel:'idle', revoke:'idle'};
        if (!valid(data, owner) || data.version === body?.version ||
            (body && expected[body.operation] !== data.state) ||
            (body?.operation === 'approve' && (data.check !== body.check || data.draw !== body.draw ||
              data.qq !== previous?.qq || data.group !== previous?.group))) {
          this.failure(t('无法核对绑定信息，请刷新状态后重试。'));
          return;
        }
        this.snapshot = data;
        if (!this.checkTime()) return;
        this.panel.innerHTML = `<div data-assistant-state="${data.state}">${content(data, this.options, rebind)}<p role="status" data-assistant-notice></p></div>`;
      } catch (error) {
        if (!this.ready()) return;
        const status = error?.status;
        if (status === 404 || status === 503) this.failure(t('小衡 Bot 绑定暂未开放，请稍后再试。'));
        else if (status === 409) this.failure(t('绑定状态已变化，请刷新状态并重新核对。'));
        else if (status === 401 || status === 403) this.failure(t('请重新登录并确认元衡账号已绑定。'));
        else if (error?.code === 'timeout') this.failure(t('请求超时，无法确认结果。请刷新状态后再操作。'));
        else this.failure(t('暂时无法确认结果，请刷新状态后再操作。'));
      } finally {
        this.busy = false;
      }
    }

    async act(action) {
      if (this.busy || !this.ready()) return;
      if (action === 'refresh') return this.refresh();
      if (!this.checkTime()) return;
      const data = this.snapshot, {t} = this.options;
      const notice = this.panel.querySelector('[data-assistant-notice]');
      if (action === 'copy' && data.state === 'waiting') {
        let copied = false;
        try { await root.navigator.clipboard.writeText(`/关联 ${data.code}`); copied = true; } catch (_) { /* Manual copy remains available. */ }
        if (this.ready() && this.snapshot === data) notice.textContent = copied ? t('已复制，请在群里先选中小衡。') : t('请长按或选中上方指令手动复制。');
        return;
      }
      const operation = action === 'rebind' ? 'revoke' : action;
      if (!actions[data.state].includes(operation)) return;
      const body = {operation, version:data.version};
      if (operation === 'approve') {
        const field = name => this.panel.querySelector(`[data-assistant-field="${name}"]`);
        const check = field('check').checked, draw = field('draw').checked, days = Number(field('days').value);
        if (!check && !draw) {
          notice.textContent = t('请至少选择一项权限：代签到或代抽奖。');
          return;
        }
        if (!field('self').checked || ![1,7,30].includes(days)) {
          notice.textContent = t('请核对 QQ、群号和授权期限，并勾选本人确认。');
          return;
        }
        Object.assign(body, {check, draw, days});
      }
      if (operation === 'revoke') {
        const message = action === 'rebind' ? t('先撤销当前小衡 Bot 绑定，再获取新编号？元衡账号不受影响。') : t('确认撤销小衡 Bot 绑定及全部权限？元衡账号不受影响。');
        if (!root.confirm(message) || !this.checkTime()) return;
      }
      return this.request(body, action === 'rebind');
    }
  }

  root.MetarAssistantBinding = Object.freeze({View});
})(window);
