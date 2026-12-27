/* Member-only home lobby. Only the fold preference persists across sessions. */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.MetarLobby = factory();
})(typeof window === 'undefined' ? globalThis : window, () => {
  'use strict';
  const room = 'lobby';
  // Slow down only after several empty replies in an unattended room. The
  // server cursor, not the browser timer, determines what has been delivered.
  function pollDelay(quiet, engaged) {
    if (engaged || quiet < 4) return 3000;
    return quiet < 8 ? 6000 : 12000;
  }
  const maxLength = 500;
  const postID = /^[A-Za-z0-9]{1,64}$/;
  const postSuffix = /(?:^|\n)↗ ([^\n\r]{1,240}) \/questions\/([a-zA-Z0-9]{1,64})$/;
  const command = (op, fields) => ({op, room_id:room, ...fields});
  const display = person => person.display_name || person.username;
  // Keep the original desktop key. A small screen starts closed, even when
  // this account has previously opened the desktop rail on the same device.
  const sessionFolds = new Map();
  function foldPreference(user, host = window) {
    const key = narrow => 'metar.lobby.fold.' + (narrow ? 'mobile.' : '') + user;
    return {
      read(narrow) {
        let value = sessionFolds.get(key(narrow));
        try { value ??= host.localStorage.getItem(key(narrow)); } catch (_) { /* memory only */ }
        return value === '1' || (value !== '0' && narrow);
      },
      write(narrow, folded) {
        const name = key(narrow), value = folded ? '1' : '0';
        try { host.localStorage.setItem(name, value); sessionFolds.delete(name); }
        catch (_) { sessionFolds.set(name, value); }
      },
    };
  }
  function postLabel(id, title) {
    const clean = Array.from(title.replace(/\s+/g, ' ').trim()).slice(0, 100).join('');
    return postID.test(id) && clean ? `↗ ${clean} /questions/${id}` : '';
  }
  function bodyHTML(text, esc, questionHref) {
    const post = postSuffix.exec(text);
    if (!post) return esc(text);
    // Do not turn arbitrary pasted URLs or HTML into links.
    return esc(text.slice(0, post.index)) + `<a class="lobby-post" href="${esc(questionHref(post[2]))}">↗ ${esc(post[1])}</a>`;
  }
  function avatarUser(sender) {
    // Answer can store either a path or a serialized custom-avatar object.
    if (typeof sender.avatar === 'string' && sender.avatar.startsWith('{')) {
      try { return {...sender, avatar:JSON.parse(sender.avatar)}; } catch (_) { /* use initial */ }
    }
    return sender;
  }
  function mount(node, {chat, api, user, current, draft, english, avatar, esc, profileHref, questionHref, icon, recommendations}) {
    const t = (zh,en) => english ? en : zh;
    const client = new chat.Client(api);
    const home = node.closest('[data-lobby-home]');
    const layout = home.querySelector('.community-layout');
    const mobile = window.matchMedia('(max-width:900px)');
    const pref = foldPreference(user);
    const events = new AbortController();
    const listen = (target, name, fn, options) => target.addEventListener(name, fn, {...options, signal:events.signal});
    let view = 0;
    const topicParams = () => draft.topic ? {question_id:draft.topic.id} : {};
    let folded = false, timer = 0, frame = 0, busy = false, refreshPending = false;
    let messages = [], cursor = null, more = false, delay = 3000, unseen = 0, sending = false, quiet = 0;
    let menu = 0, reporting = 0, loadingOlder = false, actionBusy = false;
    const valid = () => !events.signal.aborted && current();
    const button = (action, label, content = esc(label)) => `<button type="button" data-lobby-action="${action}" aria-label="${esc(label)}" title="${esc(label)}">${content}</button>`;
    node.innerHTML = `<div class="lobby-panel">
      <div class="lobby-heading"><h2>${icon('chat')} ${t('公共聊天室','Community chat')}</h2>
        ${button('expand',t('在大窗口中打开聊天室','Open chat in a larger window'),icon('external','sm') + `<span>${t('大窗口','Enlarge')}</span>`)}
        ${button('fold',t('收起','Collapse'))}${button('close',t('返回首页','Back to feed'),icon('close'))}</div>
      <div class="lobby-content" id="home-lobby-content">
        <div class="lobby-topic" hidden>${button('all',t('全部聊天','All chat'),'← '+t('全部聊天','All chat'))}<a></a>${button('watch',t('订阅','Subscribe'))}</div>
        <div class="lobby-status" role="status">${t('正在连接…','Connecting…')}</div>
        <div class="lobby-transcript" role="region" aria-label="${t('聊天记录','Messages')}" tabindex="0">
          ${button('older',t('加载更早的消息','Earlier messages'))}<div class="lobby-messages"></div>
        </div>
        ${button('latest',t('回到最新','Jump to latest'))}
        <div class="lobby-tools" hidden><span></span><a class="lobby-draft-link" hidden>${t('整理为回答','Draft answer')}</a>${button('reply',t('回复','Reply'))}${button('report',t('举报','Report'))}${button('recall',t('撤回','Recall'))}${button('cancel',t('取消','Cancel'),icon('close','sm'))}</div>
        <form class="lobby-report" hidden><input name="reason" required maxlength="500" placeholder="${t('请填写举报原因','Reason for reporting')}" aria-label="${t('举报原因','Reason')}"><button>${t('确认举报','Report')}</button>${button('cancel',t('取消','Cancel'),icon('close','sm'))}</form>
        <div class="lobby-feedback" role="status"></div>
        <form class="lobby-compose">
          <div class="lobby-attachment" hidden><span></span>${button('detach',t('取消分享','Remove post'),icon('close','sm'))}</div>
          <div class="lobby-emojis" hidden>${['👍','🙌','❤️','😂','👀','🤔','🎉','😅'].map(emoji=>button('emoji',emoji)).join('')}</div>
          <div class="lobby-line">${button('emojis',t('表情','Emoji'),'☺')}<input name="text" aria-label="${t('发送到公共聊天室','Message the community')}" autocomplete="off" maxlength="500" placeholder="${t('所有成员可见…','Visible to members…')}"><button type="submit">${t('发送','Send')}</button></div>
          <div class="lobby-retry" hidden>${button('retry',t('重试原消息','Retry original'))}${button('discard',t('放弃重试','Stop retrying'))}</div>
        </form>
      </div></div><dialog class="lobby-dialog" aria-label="${t('公共聊天室','Community chat')}"></dialog>`;
    const get = cls => node.querySelector('.lobby-' + cls);
    const action = op => node.querySelector(`[data-lobby-action="${op}"]`);
    const panel = get('panel'), dialog = get('dialog'), list = get('messages'), scroll = get('transcript');
    const status = get('status'), feedback = get('feedback'), form = get('compose'), input = form.elements.text;
    const report = get('report'), tools = get('tools'), latest = action('latest'), older = action('older');
    const canExpand = typeof dialog.showModal === 'function';
    action('expand').hidden = !canExpand;
    action('expand').setAttribute('aria-haspopup', 'dialog');
    action('fold').setAttribute('aria-controls', 'home-lobby-content');
    function showEmojis(open) {
      get('emojis').hidden = !open;
      action('emojis').setAttribute('aria-expanded', String(open));
    }
    showEmojis(false);
    latest.hidden = older.hidden = true;
    input.value = draft.text || '';
    function compose() {
      const locked = sending || Boolean(draft.pending);
      input.readOnly = locked;
      form.querySelector('[type="submit"]').disabled = locked || cursor === null;
      action('emojis').disabled = locked;
      get('retry').hidden = !draft.pending || sending;
      const topic = draft.topic;
      const bar = get('topic');
      bar.hidden = !topic;
      if (topic) {
        const link = bar.querySelector('a');
        link.href = questionHref(topic.id);
        link.textContent = link.title = topic.title || t('查看原帖','Open post');
        const watch = action('watch');
        watch.textContent = topic.watching ? t('已订阅','Subscribed') : t('订阅','Subscribe');
        watch.title = topic.watching ? t('取消订阅','Unsubscribe') : t('接收本帖新聊天提醒','Notify me of new messages about this post');
        watch.setAttribute('aria-label',watch.title);
        watch.setAttribute('aria-pressed',String(!!topic.watching));
        watch.disabled = cursor === null || actionBusy;
      }
      get('attachment').hidden = !topic;
      get('attachment').querySelector('span').textContent = topic ? t('正在讨论：','Discussing: ') + (topic.title || '…') : '';
      action('all').disabled = locked;
      action('detach').disabled = locked;
    }
    function measure() {
      frame = 0;
      if (!valid() || dialog.open || folded || mobile.matches) return;
      const pinned = atEnd();
      const height = Math.max(220, Math.floor(window.innerHeight - node.getBoundingClientRect().top - 16));
      if (node.style.getPropertyValue('--lobby-height') !== height + 'px') {
        node.style.setProperty('--lobby-height',height + 'px');
        if (pinned) bottom();
      }
    }
    function resize() { if (!frame) frame = requestAnimationFrame(measure); }
    const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(resize) : null;
    // Both ad slots, the optional notice and the tag directory load independently.
    for (const el of home.querySelectorAll('[data-home-ad],[data-community-announcement],[data-tag-shortcuts]')) observer?.observe(el);
    listen(window, 'scroll', resize, {passive:true});
    listen(window, 'resize', resize);
    function atEnd() { return scroll.scrollHeight - scroll.clientHeight - scroll.scrollTop <= 24; }
    function bottom() { scroll.scrollTop = scroll.scrollHeight; unseen = 0; latest.hidden = true; }
    listen(scroll,'scroll', () => { if (atEnd()) { unseen = 0; latest.hidden = true; } }, {passive:true});
    function row(m) {
      const sender = m.sender, name = display(sender), mine = sender.id === user;
      const date = new Date(m.created_at*1000);
      const when = date.toLocaleTimeString(english?'en-US':'zh-CN',{hour:'2-digit',minute:'2-digit',hour12:false});
      const reference = m.question_id && !draft.topic ? `<div class="lobby-reference"><a class="lobby-post" href="${esc(questionHref(m.question_id))}">↗ ${esc(m.question_title)}</a><button type="button" data-lobby-action="related">${t('相关讨论','Thread')}</button></div>` : '';
      const color = [...String(sender.id)].reduce((sum,c)=>sum+c.charCodeAt(0),0)%5;
      return `<div class="lobby-message${mine?' is-mine':''}" data-lobby-seq="${m.seq}">
        <a class="lobby-person" href="${esc(profileHref(sender.username))}" title="${esc(name)}" aria-label="${esc(name)}">${avatar(avatarUser(sender))}</a>
        <div class="lobby-copy">
          <div class="lobby-meta">
            <strong class="lobby-name color-${color}" title="${esc(name)}">${esc(name)}</strong>
            ${mine?`<span class="lobby-self">${t('我','You')}</span>`:''}
            <time title="${esc(date.toLocaleString())}">${esc(when)}</time>
            ${m.removed?'':button('options',t('消息操作：','Message actions: ')+name,'···')}
          </div>
          <div class="lobby-body">${m.removed?`<em>${t('已撤回或移除','Message removed')}</em>`:reference + (m.question_id ? esc(m.body || t('分享了这篇帖子','Shared this post')) : bodyHTML(m.body,esc,questionHref))}</div>
        </div>
      </div>`;
    }
    function paint(keepBottom, prepend = false) {
      const previous = scroll.scrollHeight, top = scroll.scrollTop;
      older.hidden = !more;
      const visible = draft.topic ? messages.filter(m=>!m.removed) : messages;
      list.innerHTML = visible.length ? visible.map(row).join('') : `<p class="lobby-empty">${t('还没有消息，来聊聊吧。','Start the conversation.')}</p>`;
      if (keepBottom) bottom();
      else scroll.scrollTop = top + (prepend ? scroll.scrollHeight - previous : 0);
      if ((menu || reporting) && !messages.some(m=>m.seq===(menu||reporting) && !m.removed)) resetTools();
    }
    function active() { return valid() && !folded && !document.hidden; }
    function denied(e) {
      if (![401,403].includes(e?.status)) return false;
      for (const k of Object.keys(draft)) delete draft[k];
      dispose();
      recommendations();
      node.innerHTML = `<div class="lobby-gate"><strong>${t('公共聊天室','Community chat')}</strong><span>${t('请重新确认登录状态','Check your session')}</span><button class="btn small" type="button" data-action="retry-lobby">${t('重新加载','Reload')}</button></div>`;
      return true;
    }
    function failed(e) {
      if (e?.details?.error === 'lobby_slow_mode') return t('请间隔两秒再发送。','Please wait two seconds between messages.');
      if (e?.status === 400) return t('请输入 1–500 个字符。','Enter 1–500 characters.');
      return chat.errorText(e);
    }
    function schedule(ms) {
      clearTimeout(timer);
      if (active()) timer=setTimeout(poll, ms);
    }
    async function poll() {
      if (!active()) return;
      if (busy) { refreshPending = true; return; }
      busy = true;
      const revision = view;
      clearTimeout(timer);
      try {
        const first = cursor === null;
        const data = await client.get('messages', {room_id:room,...topicParams(),...(first?{}:{version:cursor})});
        if (!valid() || revision !== view) return;
        if (data?.room?.kind !== 'lobby' || !Array.isArray(data.messages) || !Number.isSafeInteger(data.cursor) || (draft.topic && !data.topic)) throw Error('Unexpected room');
        if (draft.topic && data.topic) {
          Object.assign(draft.topic,{title:data.topic.title, owner:data.topic.owner});
          if (!actionBusy) draft.topic.watching = data.topic.watching;
          setCount(draft.topic.id, data.topic.count);
          compose();
        }
        const count = Number(data.speakers) || 0;
        const label = data.topic ? t(`相关聊天 · ${data.topic.count} 条 · ${data.topic.speakers} 人参与`,`Related · ${data.topic.count} messages · ${data.topic.speakers} people`) : t('全体成员可见','Members only') + (count ? t(` · 近 10 分钟 ${count} 人发言`,` · ${count} active in the last 10 min`) : '');
        if (status.textContent !== label) status.textContent = label;
        status.classList.remove('offline');
        const pinned = first || atEnd();
        if (first) more = data.has_more;
        cursor = data.cursor;
        if (first || data.messages.length) {
          const last = messages.at(-1)?.seq || 0;
          // Old redactions should update a loaded row, not create a gap before the oldest page.
          const incoming = data.messages.filter(m=>first || m.seq >= (messages[0]?.seq || 0));
          messages = chat.mergeMessages(messages,incoming);
          if (incoming.some(m=>m.removed && m.seq===menu)) resetTools();
          if (incoming.some(m=>m.removed && m.seq===draft.replyTo)) delete draft.replyTo;
          if (!first && !draft.topic && incoming.some(m=>m.question_id || m.removed)) refreshCounts(true);
          if (pinned && messages.length > 300) { messages=messages.slice(-250); more=true; }
          if (!pinned) {
            unseen += incoming.filter(m=>m.seq>last && !m.removed).length;
            latest.hidden = !unseen;
            latest.textContent = t(`${unseen} 条新消息 ↓`,`${unseen} new ↓`);
          }
          paint(pinned);
          compose();
        }
        const engaged = dialog.open || node.contains(document.activeElement) || sending;
        quiet = first || data.messages.length || data.has_more || engaged ? 0 : Math.min(8, quiet+1);
        delay = pollDelay(quiet,engaged);
        if (!first && data.has_more) refreshPending = true;
      } catch(e) {
        if (!valid() || revision !== view || denied(e)) return;
        if (draft.topic && e.status===400) {
          messages=[];cursor=null;more=false;resetTools();draft.topic.title='';paint(true);compose();
          status.textContent=t('该帖当前不可用，请返回全部聊天。','Post unavailable. Return to all chat.');
          delay=30000;
          return;
        }
        status.textContent=t('聊天连接中断，正在重连…','Disconnected. Reconnecting…');
        status.classList.add('offline');
        delay=Math.min(30000,delay*2);
      } finally {
        busy=false;
        schedule(refreshPending ? 0 : delay);
        refreshPending=false;
      }
    }
    async function earlier() {
      if (!more || !messages.length || loadingOlder) return;
      const revision = view;
      loadingOlder=older.disabled=true;
      try {
        const page=await client.get('messages',{room_id:room,...topicParams(),before:messages[0].seq});
        if (!valid() || revision!==view || page.room.kind!=='lobby') return;
        messages=chat.mergeMessages(messages,page.messages);
        more=page.has_more;
        paint(false,true);
      } catch(e) {
        if (valid() && revision===view && !denied(e)) feedback.textContent=t('历史消息加载失败，请重试。','Could not load earlier messages.');
      } finally { loadingOlder=older.disabled=false; }
    }
    async function send() {
      if (!valid() || sending || cursor===null || folded) return;
      const body=input.value.trim() || (draft.topic && !draft.replyTo ? t('分享了这篇帖子','Shared this post') : '');
      if (!body || Array.from(body).length>maxLength) {
        feedback.textContent=t('请输入 1–500 个字符。','Use 1–500 characters.');
        return;
      }
      // Ambiguous network errors keep the original payload and key, even across list tabs.
      const pending=draft.pending ||= {payload:{body,...topicParams(),...(draft.replyTo?{reply_to:draft.replyTo}:{})},key:crypto.randomUUID()};
      sending=true; showEmojis(false); feedback.textContent=''; compose();
      try {
        await client.command(command('send',pending.payload),pending.key);
        if (!valid()) return;
        if (draft.pending===pending) { delete draft.pending; delete draft.replyTo; draft.text=''; }
        input.value='';bottom();schedule(0);
      } catch(e) {
        if (!valid() || denied(e)) return;
        if (e.status>=400 && e.status<500) delete draft.pending;
        if (e.status===400 && draft.replyTo) {
          delete draft.replyTo;
          feedback.textContent=t('原消息已失效，请确认后重新发送。','Original message unavailable. Review and resend.');
        } else feedback.textContent=failed(e);
      } finally {
        sending=false;
        if (valid()) {
          compose();
          if (!folded && (form.contains(document.activeElement) || document.activeElement===document.body)) input.focus({preventScroll:true});
        }
      }
    }
    function resetTools() {
      menu=reporting=0;
      tools.hidden=report.hidden=true;
      report.reset();
      feedback.textContent='';
    }
    function messageMenu(seq) {
      const m = messages.find(row=>row.seq===seq && !row.removed);
      resetTools();
      if (!m) return;
      const mine=m.sender.id===user;
      menu=seq; tools.hidden=false;
      tools.querySelector('span').textContent=display(m.sender);
      action('reply').hidden=action('report').hidden=mine;
      action('recall').hidden=!mine;
      const link = get('draft-link');
      link.hidden = !m.question_id || (!mine && !draft.topic?.owner);
      if (!link.hidden) link.href=questionHref(m.question_id)+'?chatMessage='+m.seq+'&draftChat=1';
      if (mine && Date.now()/1000-m.created_at>121) {
        action('recall').hidden=true;
        feedback.textContent=t('发送后两分钟内可撤回。','Recall is available for two minutes.');
      }
    }
    async function moderate(op,seq,reason) {
      if (actionBusy || !valid()) return;
      actionBusy=true;
      try {
        await client.command(command(op,{seq,reason}));
        if (!valid()) return;
        resetTools();
        if (op==='report') feedback.textContent=t('举报已提交。','Report submitted.');
        schedule(0);
      } catch(e) { if (valid()&&!denied(e)) feedback.textContent=failed(e); }
      finally { actionBusy=false; if (valid()) compose(); }
    }
    let returnFocus = null;
    function expand() {
      if (dialog.open || !canExpand) return;
      returnFocus = document.activeElement;
      if (folded) setFold(false);
      const pinned=atEnd(),top=scroll.scrollTop;
      dialog.append(panel);dialog.showModal();
      if (pinned) bottom();else scroll.scrollTop=top;
    }
    listen(dialog,'close',()=>{
      if (!valid() || dialog.open) return;
      const top=scroll.scrollTop;
      node.prepend(panel);resize();
      // Sharing opens the same panel temporarily, not a new chat preference.
      if (pref.read(mobile.matches)) setFold(true);
      else if (!unseen) bottom(); else scroll.scrollTop=top;
      if (returnFocus?.isConnected) returnFocus.focus({preventScroll:true});
      returnFocus = null;
    });
    function setFold(value) {
      folded=value;
      layout.classList.toggle('lobby-open',!folded);
      node.classList.toggle('lobby-folded',folded);
      get('content').hidden=folded;
      const label=folded?t('展开公共聊天室','Expand community chat'):t('收起公共聊天室','Collapse community chat');
      action('fold').textContent=folded?t('展开','Expand'):t('收起','Collapse');
      action('fold').title=label;
      action('fold').setAttribute('aria-label',label);
      action('fold').setAttribute('aria-expanded',String(!folded));
      clearTimeout(timer);
      if (folded) recommendations();
      else { quiet=0;measure();bottom();schedule(0); }
    }
    listen(node,'click',event=>{
      const target=event.target.closest('[data-lobby-action]');
      if (!target || !valid()) return;
      switch(target.dataset.lobbyAction) {
        case 'fold':
          setFold(!folded);
          pref.write(mobile.matches,folded);
          break;
        case 'expand':expand();break;
        case 'close':dialog.close();break;
        case 'latest':bottom();break;
        case 'older':earlier();break;
        case 'options':messageMenu(Number(target.closest('[data-lobby-seq]').dataset.lobbySeq));break;
        case 'cancel':resetTools();break;
        case 'recall':moderate('recall',menu);break;
        case 'report':reporting=menu;tools.hidden=true;report.hidden=false;report.elements.reason.focus();break;
        case 'all': case 'detach': if (!draft.pending) selectTopic();break;
        case 'watch': toggleWatch();break;
        case 'related': {
          const m=messages.find(row=>row.seq===Number(target.closest('[data-lobby-seq]').dataset.lobbySeq));
          if (m?.question_id && !draft.pending) share(m.question_id,m.question_title);
          break;
        }
        case 'reply': {
          if (draft.pending) break;
          const m=messages.find(row=>row.seq===menu && !row.removed);
          if (m) {
            if (m.question_id) {
              if (!draft.topic) selectTopic(m.question_id,m.question_title);
              draft.replyTo=m.seq;
            }
            input.value=draft.text='@'+m.sender.username+' '+input.value;
          }
          resetTools();input.focus();break;
        }
        case 'emojis':showEmojis(get('emojis').hidden);break;
        case 'emoji':
          if (!draft.pending) {
            input.setRangeText(target.textContent,input.selectionStart,input.selectionEnd,'end');
            draft.text=input.value;showEmojis(false);input.focus();
          }
          break;
        case 'retry':send();break;
        case 'discard':delete draft.pending;feedback.textContent='';compose();break;
      }
    });
    listen(input,'input',()=>{ draft.text=input.value;feedback.textContent=''; });
    listen(form,'submit',event=>{event.preventDefault();send();});
    listen(report,'submit',event=>{
      event.preventDefault();
      const reason=report.elements.reason.value.trim();
      if (reason && reporting) moderate('report',reporting,reason);
    });
    listen(node,'focusin',()=>{
      if (quiet >= 4) { quiet = 0; schedule(0); }
    });
    listen(document,'visibilitychange',()=>{quiet=0;schedule(0);});
    listen(mobile,'change',()=>{
      if (!dialog.open && valid()) setFold(pref.read(mobile.matches));
    });
    function dispose() {
      events.abort(); countObserver?.disconnect(); observer?.disconnect(); cancelAnimationFrame(frame); clearTimeout(timer);
      if (dialog.open) dialog.close();
      layout.classList.remove('lobby-open','lobby-enabled');
      node.classList.remove('lobby-folded');node.replaceChildren();
      home.querySelectorAll('[data-lobby-count]').forEach(label=>{label.textContent='';label.closest('button').setAttribute('aria-label',t('分享到公共聊天室','Share in community chat'));});
      messages=[];
    }
    function selectTopic(id,title) {
      if (draft.pending || sending) return;
      view++; refreshPending=busy; resetTools(); delete draft.replyTo;
      if (id) draft.topic={id:String(id),title}; else delete draft.topic;
      messages=[]; more=false; cursor=null; quiet=0; delay=3000;
      status.textContent=t('正在连接…','Connecting…');
      paint(true);compose();schedule(0);
    }
    async function toggleWatch() {
      if (!draft.topic || actionBusy) return;
      const topic=draft.topic;
      actionBusy=true;compose();
      try {
        await client.command(command(topic.watching?'unwatch':'watch',topicParams()));
        if (valid() && topic===draft.topic) topic.watching=!topic.watching;
      } catch(e) { if (valid() && !denied(e)) feedback.textContent=failed(e); }
      finally { actionBusy=false; if (valid()) compose(); }
    }
    function setCount(id,count) {
      if (!postID.test(id)) return;
      const label = home.querySelector(`[data-question-id="${id}"] [data-lobby-count]`);
      if (!label) return;
      label.textContent = count>0 ? String(count) : '';
      label.closest('button').setAttribute('aria-label', count>0 ? t(`${count} 条相关聊天`,`View ${count} related messages`) : t('分享到公共聊天室','Share in community chat'));
    }
    // Counts are member data: never mix them into the public feed cache.
    const stream=home.querySelector('[data-discussion-stream]');
    const counted=new WeakSet();
    let countRequest=0;
    async function refreshCounts(force=false) {
      if (!stream || !valid() || !api.request) return;
      const request=force ? ++countRequest : countRequest;
      const ids=[];
      for (const row of stream.querySelectorAll('[data-question-id]')) {
        if ((!force && counted.has(row)) || !postID.test(row.dataset.questionId)) continue;
        counted.add(row);ids.push(row.dataset.questionId);
      }
      while (ids.length && valid() && request===countRequest) {
        const batch=ids.splice(0,50);
        try {
          const counts=await client.get('topics',{ids:batch.join(',')});
          if (!valid() || request!==countRequest) return;
          batch.forEach(id=>setCount(id,counts?.[id] || 0));
        } catch(e) { if (valid()) denied(e); return; }
      }
    }
    const countObserver = stream && new MutationObserver(records=>{
      if (records.some(r=>Array.from(r.addedNodes).some(n=>n.nodeType===1))) refreshCounts();
    });
    countObserver?.observe(stream,{childList:true,subtree:true});
    refreshCounts();
    function share(id,title) {
      if (!valid() || !postID.test(id)) return;
      if (mobile.matches && canExpand) expand();
      else if (folded) setFold(false);
      if (!draft.pending && draft.topic?.id!==String(id)) selectTopic(id,title);
      compose();input.focus();
    }
    layout.classList.add('lobby-enabled');
    setFold(pref.read(mobile.matches));compose();
    if (draft.pending) feedback.textContent=t('上一条发送结果待确认。','Delivery unconfirmed.');
    return {dispose,share};
  }
  return {mount,postLabel,bodyHTML,avatarUser,foldPreference,pollDelay};
});
