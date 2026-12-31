# 元衡脉冲计划 Meta Pulse｜完整项目架构

## METAR 2.0：社区内容与关系（v0.3.0）

- Answer 是身份、发帖类型、修订审核、采纳、作者关注与私人收藏的事实源。新类型随问题写入与审核，历史空值表示未分类。搜索在同一可见范围内先过滤再统计、分页，不维护第二套索引。
- 论坛插件只在论坛库保存名片和专栏编排、专栏关注、集市审核快照与作品互动、玩家展台引用及对应操作回执。写入依据服务端会话和当前角色，更新检查版本与请求重放。专栏、动态、创作里程碑和展台在读取时复核公开状态；不复制帖子正文为另一份内容源，不读游戏存档。
- 静态壳层与原生插件共享导航和账号语义；小衡默认在浏览器本地匹配摘录，不依赖推理服务。专栏章节与手动续读位置只存当前标签页，公开分享地址不携带私有编辑状态。详见[入口和降级](COMMUNITY_V2.md)。本次扩展不进入模型请求、账本、预算或结算流程。

## 当前边界：API 消费贡献已退役（2026-11-08）

API 消费、退款、差额结算和历史补录不再进入 Pulse：不读取 new-api LOG_DB，不新增 Usage Event、付费证明、贡献账本/账户/统计，不推进消费游标，不产生消费券或消费等级。历史表、账本和不可变规则快照保留供审计及恢复，不清零、不删表。

Worker 继续执行奖励结算、查询对账、旧周期关闭、内容采集和账本/预算监控；启动不再需要日志库账号。`backfill`、`backtest`、`cursor-seek`、`ingest-snapshot`、`access-check` 在连接数据库前拒绝，`--accept-ingest` 已退役。旧消费环境变量不会重新启用功能。

资料与概览保留兼容的零贡献字段、`level.key=retired`，并返回 `api_usage_enabled=false`、`contribution_status=retired`；概览账本仅展示券。社区不显示消费徽章、等级、贡献或倍率输入。Answer 自身 EXP 等级继续生效。内容奖励仍要求保护绑定、人工审核、独立预算和限额，但不再要求消费贡献。旧周期关闭不等待消费水位，也不再创建 `period_reward`；已有 Grant/Outbox 仍按原 source_ref 结算、查询、撤销和恢复。

所有 API/Worker/离线工具及 forum 静态资源必须一起升级。只有确认旧进程全部停止且新 Worker 健康后，才能回收 Meta API 专用只读账号。不要只撤销数据库权限或停止整个 Worker。回滚旧版会恢复消费摄入。代码发布与生产部署、真实到账验收分别报告。

下文涉及 Usage、Economics、消费等级、付费证明、消费游标和贡献型 Period Reward 的旧设计仅解释历史数据；现行行为以本节为准，不应按历史设计恢复接入。


## 社区经营数据边界

Answer 继续拥有用户、注册时间、内容与角色事实。UserCenter 插件的 `analytics` 包在 Answer MySQL 中维护 `metar_ops_config/visitor/day/member/label/audit`：分别记录观察起点、随机 Cookie 哈希与归因、日级去重、标签版本、管理员私有标签和事务审计。这些表属于运营投影，不产生 Ledger、Contribution、Ticket、Reward，也不读取 new-api 业务数据库；随 Answer 数据库备份恢复。

匿名 POST `/answer/api/v1/metar/analytics/anonymous` 只认随机访客 Cookie；认证 POST `.../visit` 只认 Answer 会话且实时检查账号状态，拒绝客户端 user_id。网关仅向采集路径转发合法格式的 `metar_ops`，其余论坛 Cookie allowlist 保持原身份边界。采集要求同源、自定义请求头、严格有限 JSON，并在网关/进程限流；不保存 IP、完整 URL 或用户内容，失败与论坛主流程解耦。

`/answer/admin/api/metar/analytics/{report,members,labels}` 受 Answer 管理员中间件及 MySQL 当前角色双重校验。标签保存以操作者 + Idempotency-Key 识别幂等请求，规范化相同 payload 重放原版本；同 key 不同 payload 或旧版本写入冲突。标签、版本与前后值审计同事务提交，不能影响内容标签、权限或经济奖励。统计连接固定 UTC SQL 会话，日界统一上海时区；未完整观察的队列不计流失，法定工作日日历缺年失败关闭。完整口径、保留与归因限制见[社区经营](COMMUNITY_ANALYTICS.md)。

## 1. 项目说明

### 一句话定义

**元衡脉冲计划（Meta Pulse）是一套围绕社区参与、带账本和预算约束的 C 端用户增长与回馈系统。**

它把原本单向的：

```text
充值 → 调用模型 → 扣费 → 再充值
```

变成：

```text
每日签到 / 有效社区互动 → 限额抽奖券 → 抽奖 → 奖励交付
```

用户看到的是“**签到/互动 → 获券 → 抽奖 → 获得回馈**”；后台运行的是一套严格的 **Economics + Ledger + Idempotency + Budget + Reward + Settlement + Experiment** 系统。

## 2. 为什么做

元衡 C 端 API 业务天然容易落入价格、模型数量、通道稳定性的横向比较。Meta Pulse 不是为了把元衡做成游戏平台，而是解决三个问题：

1. **提高留存**：让过去的真实调用形成持续积累；
2. **提高有效调用**：贡献值只来自真实付费使用；用户授权的社区签到/互动仅产生有日上限的赠券，不计入贡献毛利；
3. **建立差异化**：从纯 Token/API 交易平台，逐步形成自己的用户关系、经济规则和数据资产。

Pulse 成功后应同时产生：

- 用户价值：真实使用形成持续积累与回馈；
- 增长价值：提升券激活、次期参与、10 日留存、真实付费调用、沉默用户唤醒；
- 经济价值：活动真实成本 / 贡献毛利正常目标 8%–12%，硬上限 15%；
- 长期能力：沉淀模型成本、贡献倍率、Provider、用户行为与实验数据，反哺 Enterprise FinOps、AI Analytics、Provider Health、模型情报和智能路由。

战略边界：

> **C 端养现金流，B 端建壁垒。**

## 3. 用户体验

用户进入元衡控制台后看到：

```text
元衡脉冲 · 第 N 期
剩余时间

本期贡献值
脉冲券
已获得回馈

[ 开启一次脉冲 ]
      1 券

周期奖励池
最近贡献
最近用券
最近奖励
本期规则
```

用户不需要理解 Provider 成本、Ledger、幂等、Outbox 或 Budget，只需理解：

> 社区签到/互动 → 获得脉冲券 → 开启脉冲 → 获得回馈。

METAR 社区权益页通过按需加载的轻量 Canvas 展示“脉冲核心”演出：微光汇聚、晶体蓄能、裂变与奖励卡显现。视觉时间线等待已认证 Action 响应后才进入揭晓；跳过、减少动态效果和页面切换不创建额外 Action。服务端 Grant 仍是唯一结果来源，浏览器不随机选奖、不乐观扣券，也不把揭晓等同于已到账。沿用既有按用户隔离的操作编号恢复语义；页面刷新后的结果从原 action 查询恢复，券数和结算状态从服务端重新读取。动画结束后局部刷新数据，故障不抹除已确认的奖励显示。

左下角“跳过蓄能”复选框保存本地视觉偏好，沿用既有偏好键；勾选后省略汇聚与蓄能，在真实结果到达后从原时间线的 46% 开始，保留约 2.1 秒的外放光晕、光幕与翻牌。中途勾选只前进，揭晓期间不倒退或重播，取消勾选对下一次开启生效。慢 Action 保持轻量呼吸与粒子环绕，不提前揭晓奖项。pending 奖励先揭晓；卡片与结果提示只显示奖项、数量及揭晓进度，到账状态仅在折叠奖励记录中通过有次数上限的后台只读查询更新，不等待结算完成才开放下一次抽奖；下一次扣券仍以最新服务端资格为准。揭晓后先独立刷新绑定、券数与签名选择以开放下一轮，再异步读取历史/到账状态；历史缓慢或失败不持有抽奖按钮，失败保留原表格并提示，成功更新行且保留展开状态。资格查询失败仍禁止新扣券，历史查询成功不能解除该限制或覆盖失败提示；到账轮询不重绘卡片或修改抽奖提示及按钮。

五连抽是浏览器对五个普通 Action 的顺序编排，共用一次视觉演出；不新增批量资金事务、不改变单券规则或概率。开始前要求预览包含 5 次可执行选择，并在按社区用户隔离的 sessionStorage 中一次写入五组稳定 action_id / Idempotency-Key、协议版本及各次选择凭据；选择可以跨发放批次，均绑定同一最新规则，不保存中奖事实。每次确认一个真实 Grant 后才发送下一个 Action，每次仍独立执行原有 Ticket、Budget、Grant、Outbox 事务。遇到明确拒绝时停止剩余抽取并保留已中奖结果；遇到不确定响应时保留全部编号，恢复先逐个 Query，确认过的 Action 不再发送，未确认的仍使用原编号。临时错误在本次主动操作中最多自动恢复两次，分别退避 300ms、1000ms 后先 Query 原 Action，只有查询成功且未找到时才重发完全相同的请求；查询失败或异常数据不能视为未执行，明确拒绝、身份错误与冲突不自动重试。切页或身份改变后停止未发送请求；刷新只查询，超出自动恢复次数后继续扣券须点击“继续完成本轮抽奖”。兼容历史单抽请求记录，完成后清除恢复编号。连抽可能部分完成，已完成项不因后续失败而撤销。

紧凑演出使用白、蓝、紫、金、红五档光效，以卡片光幕、轮廓及内容依次显现完成揭晓；金红奖励强化光晕、宽幅光束和余辉，五张卡错峰完成同一段约 3.9 秒的演出。卡片几何与颜色在结果、尺寸或主题变化时缓存，逐帧不读取布局，演出结束停止动画帧循环。经验奖为白光，额度奖按已认证金额与 quota_per_unit 做 BigInt 比较：小于 0.5 单位为蓝光，0.5 起为紫光，2 起为金光，10 起为红光；缺少有效换算时使用白光且保留 quota 单位。五连抽由已确认奖励中的最高档驱动整体爆发，各卡保留自己的档位；分档只是视觉展示，不参与随机、预算、扣券或发奖。系统减少动态效果、页面隐藏和无 Canvas 环境使用独立的无动画分支，直接呈现已确认的真实卡片，优先于跳过蓄能偏好。

社区 BFF 在 Action 已提交并通过安全投影后直接返回结果；Action/奖励历史请求仅唤醒 Answer 插件后台 EXP 发放，不同步等待领取和 ACK。唤醒队列每进程最多 64 个用户、2 个工作协程，同用户合并且保留执行中到来的新唤醒；每次使用独立 8 秒上下文，最多尝试 3 次，重试间隔 1、2 秒。关闭页面不取消发放。每次尝试重新校验实时账号和受保护绑定，继续使用原 Grant 的 Award/ACK 幂等与撤销语义。

内存队列仅做唤醒，Pulse 持久化 community outbox 仍是发奖事实源。容量耗尽、进程退出或重试耗尽时，未确认奖励保留；后续奖励记录/抽奖请求或成长页同步再次处理，进程重启后不自动恢复内存唤醒。额度发放继续由 Pulse Worker 处理，Grant、预算、金额和随机结果均不改变。

## 4. 产品本质

Meta Pulse 不是签到积分，也不是充值后购买抽奖机会。

价值链：

```text
真实付费调用 → 按模型 / 渠道经济性计算贡献值 → 贡献与成本统计
社区签到 / 有效互动 → 限额抽奖券 → 用户回馈 → 奖励预算预留与结算
```

因此 Meta Pulse 首先是一套 **Margin-aware Loyalty Engine**，其次才表现为用户可感知的增长玩法。

## 5. 与 new-api 的关系

`new-api` 是模型调用与资金事实源，继续负责：

- 用户、登录、API Key / Token；
- 模型请求与 Provider / Channel；
- 计费、预扣、结算；
- 充值、余额、订阅；
- 消费与退款日志。

Meta Pulse 是调用完成后的增长与权益系统，负责：

- Usage Event；
- Economics Rule；
- Contribution Ledger；
- Ticket Ledger；
- 10 天 Period；
- Reward / Budget；
- Settlement 状态；
- Holdout / Experiment；
- 增长分析与对账。

核心关系：

```text
new-api = 模型调用与资金事实源
Meta Pulse = 调用之后的增长与权益系统
```

硬原则：

> **Pulse 可以停，new-api 不能停。Pulse 故障不得影响模型请求、计费、充值和余额。**

### 社区会话滑动保留

Answer 1.7.1 构建保留固定版本的小型会话补丁（`services/forum/answer-session-retention.patch`），不维护独立上游仓库。另有按顺序应用的管理员可选邮箱补丁与管理员用户列表补丁（`answer-admin-user-list.patch`：分页大小、跳页、列设置、最近登录与提问/回答数，服务端每页上限 100），以及仅改样式的特权页紧凑补丁（`answer-admin-privileges-compact.patch`：`/admin/privileges` 全宽、声望门槛多栏网格）；列表中的 API 绑定列只经插件只读接口复核实时管理员后读取 `user_external_login`，不改变身份与绑定边界。社区原生 bearer 会话与 visit 映射保存 30 天；通过有效 bearer 认证的访问刷新缓存、用户撤销索引和浏览器 visit Cookie。浏览器 `_a_ltk_` 继续使用 Answer 原生 localStorage，无独立客户端 TTL。匿名访问不会签发会话，连续 30 天无有效访问后必须重新登录。

会话缓存由 Answer 管理，默认是可落盘的内存缓存，不等同于 Pulse Redis。当前单 Answer 进程中，续期、注销和批量撤销使用同一仓库锁，防止读取后写回恢复已撤销 token；续期合并账号状态，封禁和删除不续期，状态变更缓存覆盖完整 30 天窗口。多进程共享缓存部署须先提供跨进程原子续期/撤销机制，不能仅复用进程锁。补丁不接入 Pulse、新 API 资金或 SSO 票据生命周期。

### 跨仓库身份链路

系统采用双身份事实源，而不是把社区账号委托给 new-api：

```text
new-api = API 登录、模型调用与资金身份事实源
Answer  = 社区注册、密码、会话、封禁、资料与内容事实源
```

两条登录链路彼此独立：

```text
Pulse 控制台：浏览器 / YuanHeng → new-api session → Signed BFF → Pulse
Pulse 社区权益：浏览器 → Answer 认证会话 → 保护绑定 → community-bff → Pulse
社区浏览：浏览器 → METAR 静态壳层 → 同源 Answer API
社区写入/登录：浏览器 → Answer 原生页面 → Answer session
```

Answer 用户可选通过 new-api 现有 `/api/forum/sso/start` 绑定 API 身份。绑定事实源是 Answer `user_external_login(provider=pulse_user_center)`；数据库约束保证 Answer user ID 与 new-api user ID 一对一且不可静默换绑、转移或普通解绑。未绑定用户仍可使用社区，但不能展示或领取 Pulse 权益。

Answer v1.7.1 在启用 UserCenter 展示能力后会统一发布登录/注册链接，其注册跳转实现还会误读登录地址。公网网关因此归一化 `/answer/api/v1/user-center/agent` 返回的两个公开跳转字段：登录固定接入带浏览器 flow 的 Connector，注册固定留在 Answer `/users/register`；框架 redirect 路由只作为兼容兜底。不得把二者都直接指向 new-api，也不得绕过 Connector 创建 flow。

Cookie 只发给各自服务。YuanHeng 可在隔离 WebView 中打开 new-api 控制台，但不得保存密码、向 Pulse 发送 Cookie，或自行声明可信 `user_id`。社区网关不得把 new-api session 或 Pulse 签名头转发给 Answer；Answer 前端自己的 Authorization 必须保留。METAR 静态壳层读取同源 Answer API，并通过同源社区 BFF 使用本人 Pulse 权益；复用 Answer 已有 `_a_ltk_` token，不得复制 token 到自有存储、外部入口或 Pulse 原始请求。

## 6. 总体系统架构

```text
                         用户
                          │
                          ▼
                 ┌─────────────────┐
                 │    new-api Web  │
                 │ /console/pulse  │
                 └────────┬────────┘
                          │ Signed BFF
                          ▼
                 ┌─────────────────┐
                 │ meta-pulse-api  │
                 └────────┬────────┘
                          │
                          ▼
                 ┌─────────────────┐
                 │   Pulse MySQL   │
                 │ Usage Event     │
                 │ Ledger          │
                 │ Account         │
                 │ Reward          │
                 │ Budget          │
                 │ Period          │
                 │ Experiment      │
                 │ Outbox          │
                 └────────┬────────┘
                          ▲
                          │
                 ┌────────┴────────┐
                 │meta-pulse-worker│
                 └───┬─────────┬───┘
                     │         │
             Read Only│         │ Benefit
                     ▼         ▼
              new-api LOG_DB   new-api Internal Benefit API
                                  │
                                  ▼
                            用户最终额度
```

不做分布式事务；Pulse → new-api 使用 **Transactional Outbox + 幂等 Benefit Receiver + Reconciliation** 实现最终一致。

浏览器和桌面端不能直连 Pulse 原始 API。对外仅暴露 new-api BFF 和受 Answer 会话保护的社区 BFF；`meta-pulse-api` 的用户 ID、角色和请求体均来自已验签的服务调用。Pulse 停止时，new-api 的模型请求、登录、计费、充值和余额链路仍必须可用。

## 7. 技术栈

Backend：

- Go 1.22+
- Gin
- GORM
- MySQL 8.0+
- Redis 7+

Frontend：复用 new-api 的 React 18 + Vite + Semi Design。

Runtime：Docker / Docker Compose / Nginx。

## 8. 代码结构

```text
meta-pulse/
├── services/pulse/
│   ├── cmd/{api,worker,tool}/
│   ├── internal/
│   │   ├── app/              依赖装配与 HTTP 生命周期
│   │   ├── config/           配置校验
│   │   ├── domain/           纯领域逻辑（后续里程碑补齐）
│   │   ├── ports/            应用接口与 UnitOfWork
│   │   ├── store/mysql/      Pulse DB GORM 实现
│   │   ├── store/redis/      Redis 运行时能力
│   │   ├── transport/http/   Gin 中间件与路由适配
│   │   ├── security/         HMAC、时间窗、Nonce
│   │   └── observability/    结构化日志与 Prometheus
│   └── migrations/           Goose SQL migration
├── services/forum-plugin/    Answer UserCenter 插件
├── sites/blog/               VitePress
├── metar-frontend/
│   ├── src/                  离线视觉/交互原型
│   └── production/           无 mock 的 Answer 生产适配层
└── deploy/                   Docker / Nginx
```

### `meta-pulse-api`

负责用户 Summary、Ledger 查询、Reward 查询、开启脉冲、当前 Period、Admin API、Health API。

### `meta-pulse-worker`

负责 Usage Ingest、Settlement、Benefit Reconciliation、Period Close、Period Reward、Metrics Aggregation、Ledger Reconciliation。

### `meta-pulse-tool`

负责 Backfill、Backtest、Reconcile、Ledger Check、Period Close、Reward Retry。

## 9. Period

### 持续规则与券龄（v0.2.17 起）

后续额度总量模式：新持续规则支持 `quota_budget_unlimited=true`，对应 `pulse_reward_budget.unlimited=true`、`budget_type=loyalty`、`hard_cap=0`。零 cap 只有和显式 unlimited 标记同时出现才代表不限额度总量；旧数据默认 false，不能因 cap 为零放行。概率控制每券数学期望，不保证任何时间窗口内的实际支出上限。经验预算仍有限，已启用规则不原地改写。

迁移 00015 扩展预算约束和冻结触发器。不限额度奖池继续锁定预算行，记录预留、结算与撤销；应用和数据库均检查非负值及 int64 累计边界，继续保留 Ticket、Grant、Outbox 的事务和幂等语义。不通过删除预算行、伪造巨大 cap 或绕过数据库记账实现不限额度。保存模式进入审计与幂等指纹，仅支持持续规则；原有限预算和经验池依然执行硬上限。若已有不限额度数据，迁移 Down 拒绝执行，不能静默转换为有限额度。

2026-11-08 起网页不再提供额度与经验预算输入，新持续规则一律纯按概率：含额度奖项时 `quota_budget_unlimited=true`，经验池 `experience_budget_unlimited=true`，对应 `budget_type=community_exp`、`unlimited=true`、`hard_cap=0`。迁移 00019 放宽预算 CHECK 允许经验不限总量，Down 在存在不限经验行时拒绝。经验单奖项仍 ≤ 1,000,000 EXP；预留、结算、撤销与 int64 边界照常执行，历史有限预算不改写。后端以 `unlimited_experience_supported` 声明能力，旧后端禁用新编辑器。API 层仍接受有限预算以兼容旧调用。旧规则列表回显各自模式。期望额度按 `Σ(额度奖项数量×权重) / Σ(全部奖项权重)` 使用整数有理数计算，经验奖项贡献零额度但计入分母。显示原始比例和小数近似，供运营调参，不作为账本金额。后端通过 `unlimited_quota_supported` 声明能力；旧后端禁用新编辑器。

网页不再要求运营人员设置周期。`pulse_period` 同时承载不可变的规则快照：`continuous=true`、`quota_validity_days`（1—3650，网页默认 30），开始时间由服务器生成，结束时间使用 9999-01-01 哨兵值，不执行 Period Close。历史十天活动继续原有状态机，既有经济规则不改写。

新 Usage 按源事件时间选择已启用的最近持续快照，同一秒按 ID 较大者确定。已记账事件重放仍恢复原记录。v0.2.83 的迁移 00018 预建既有 `period_create_lock/global` 守卫，运行时直接唯一键 FOR UPDATE 锁行，避免重复键插入的间隙锁死锁；守卫前不创建普通读快照，缺失守卫失败关闭，回滚保留该行。保存新规则受全局创建锁和 `expected_period_id` 乐观检查保护；同请求恢复首次结果，新的服务器时间不进入重试指纹。时区为 Asia/Shanghai，数据库 DATETIME 写入与读取使用一致的本地时间。

历史持续规则的未成券贡献跨快照累计（v0.2.82 起仅保留核对公式，不再兑换券），按“持续规则贡献账本净额减去各快照铸券量乘以对应冻结门槛”重建，以任意精度中间运算检查 int64 溢出。当前实现对用户历史账本作锁定当前读，避免 Repeatable Read 下看到旧余额；读取成本随用户历史增长，后续缓存必须可从该公式重建，不能替代账本事实。

迁移 `00014` 新增 `pulse_ticket_lot` 发行快照、`pulse_ticket_allocation` 追加式消费分配和 `pulse_ticket_user_lock` 用户事务锁。v0.2.82 起 Usage 仅写贡献；社区赠券同一事务内写入赠券账本和发行批次；获得时间取实际入账时刻，期限为获得时间加 N×24 小时，均以 UTC 秒存储。铸券账本 metadata 同时记录获得时间与额度截止时间；消费账本 metadata 指向铸券 entry。批次剩余数量等于发行数减去关联的消费分配，可对照账本重建；金额事实仍以 Ledger 为准，批次不能独立增发券。数据库禁止更改发行身份、时间和期限，禁止更新或删除消费分配。

Action v3 对普通券使用当前最新启用规则的奖项、概率和预算（2027 年长期切换的受保护券例外，见下文）；发券来源与抽奖规则分别记录。扣券、Ticket Allocation 和 User Period Stat 归原发券账户，Grant、HMAC 随机、Budget 和 Outbox 归实际选定的奖池规则。消费账本 metadata 记录实际 reward_period_id / reward_config_version。既有账本、已发券数量、来源、贡献门槛和有效期不改写，历史余数仍可按原铸券规则重建，但不再触发发券。

券的原额度截止时间保留，修改新券有效天数不延长或缩短旧券期限。持续券在 `now >= quota_expires_at` 后使用**最新**规则的 `community_exp` 子奖项按权重归一化抽取；已过期的历史定期券不恢复，原关闭流程仍可销券。后台先选额度资格有效券，再按获得时间和来源排序，用户无需选择批次或历史规则。

管理员保存新规则创建不可变快照及其新预算，所有新抽奖只使用该最新快照的预算，不合并历史余额。已有 Grant 的预留、结算、撤销仍归原规则预算。最新预算不足时拒绝，不回退旧奖池、不改变权重、不扣券。经验和有限额度硬上限、不限额度的真实计数与整数边界保持生效。

公开规则使用验签身份返回统一余额、最新概率、原期限、预算状态、查询时间以及最多五次已签名选择。单抽使用第一张签名选择；同一奖池连抽可跨批次并绑定各自资格，个人权益展示下一张券的奖项和概率，管理员可预览草案。查询快照不预留券或预算。管理员入口仍为 `/admin/pulse`，通过 `current_reward_rule_supported` 声明新语义；新前端在旧后端上禁用编辑器。账号、受保护绑定、付费来源与发奖开关不变。

历史活动和旧 CLI 保留固定 10 天周期；新网页规则采用上文“持续规则与券龄”方案，不需要手动周期。历史状态机：

```text
draft → active → settling → closed
```

进入 `active` 后冻结：

- Economics Rules；
- 模型贡献倍率；
- Ticket Threshold；
- Reward 权重 / 概率；
- Budget；
- Holdout；
- Random Version。

禁止原地改写历史周期经济规则。

## 10. Usage Event

Pulse 不直接把 new-api 日志当成贡献值，而是先标准化：

```text
consume
refund
correction
```

消费产生正向价值；退款/纠错产生负向冲正。

主幂等身份：

```text
source_system = new-api-log
source_event_id = new-api log.id
```

唯一约束：

```text
UNIQUE(source_system, source_event_id)
```

同一事件重放 N 次只处理一次；同 ID 但 payload hash 不同进入 `pulse_ingest_conflict`，不得静默覆盖。

Backfill 与实时 Ingest 必须共用同一 Mapper 和同一业务逻辑。

### new-api LOG_DB 映射边界

Pulse 使用 new-api LOG_DB 只读账号，仅读取业务必需字段：

```text
logs.id       → source_event_id（稳定事件 ID）
logs.user_id  → opaque principal
logs.type     → consume / refund 分类
logs.quota    → 用户侧计费额度
```

当前 new-api 中 `LogTypeConsume = 2`、`LogTypeRefund = 6`。`quota` 是总计费额度，不证明资金来自付费充值。当前仅 `other.pulse_funding` 的 verified v1 凭证可证明其中 paid_quota；缺失/未知来源不产券。它仍不等同于 Provider 成本；在成本快照接入前，不能把它宣称为真实毛利。Pulse 使用 `(created_at, id)` 复合游标、UTC+8 的 `source_created_at` 半开周期归属，并在同一 Pulse 事务内提交事件、账本、券、统计和游标。

游标翻页对 LOG_DB 的查询形状是硬约束，不是实现细节。new-api 的 `logs` 索引为 `(created_at, type)`，因此每一页必须满足两点：**按单个 type 分别查询后在 Pulse 侧归并**，以及**带上冗余的 `created_at >= cursor.created_at` 下界**。`type IN (2, 6)` 会让两个 created_at 序列交错，索引无法按序输出，计划退化为全表扫描加 filesort；而只写 `(created_at, id) > (?, ?)` 或等价的 OR 形式同样不可索引 —— `id` 不在该索引中，优化器只能从最早一行开始走完整个索引。两者都会把一次毫秒级翻页变成分钟级全表读取。归并后按 `(created_at, id)` 排序并截断到 batch size，结果与单语句形式一致。

Usage 关联契约如下：

- 普通消费：`logs.request_id` 是请求关联键，`logs.id` 是事件主键；
- 异步任务退款/差额结算：new-api 在任务私有计费快照中保存原始 `request_id`，并将它写回退款/差额日志的 `logs.request_id`；`logs.other.task_id` 保存稳定任务键；
- 差额结算仍使用 `LogTypeConsume`（补扣）或 `LogTypeRefund`（退回），并在 `logs.other` 保存 `pre_consumed_quota`、`actual_quota`、`reason`；不另造不可追溯的 correction 类型；
- 历史或特殊任务若只有 `task_id`、没有原始 `request_id`/明确 `origin_log_id`，不得猜测原消费，必须进入 `manual_review` 与对账冲突；
- `logs.other` 中兼容读取 `origin_log_id`、`original_log_id`、`consume_log_id`、`related_log_id`、`log_id`，明确关联优先于 request 关联。

无法确认关联时不得直接改变贡献值。上述字段均为最小化关联元数据，禁止复制 prompt、response、IP、Token 或 Cookie。

### Provider 成本事实

当前 new-api `LOG_DB` 有用户侧 `quota` 及限定路径的付费来源凭证，但没有可审计的 Provider 实际成本。Pulse 回测和预算在成本快照上线前只能使用“用户收费 × 已配置倍率”的估算值，报告必须明确标注为成本代理值，不得宣称真实毛利。若进入正式 Margin-aware 运营，new-api 需在消费日志写入时保存不可变的整数定点成本快照（金额、币种、Provider/价格版本），退款和差额日志只关联原消费，不重算或覆盖该快照；Pulse 只读消费这些最小字段。

## 11. Economics Engine

核心公式：

```text
Contribution = Eligible Paid Usage × Contribution Multiplier
```

规则可以按 Model、Channel、Model+Channel、Pattern 匹配。

倍率使用 basis points：

```text
10000 = 1.00x
12000 = 1.20x
```

贡献值使用 fixed-point：

```text
1 contribution = 1000 contribution_milli
```

禁止使用 float 做账。

每个 Usage Event 必须保存当时命中的规则、`economics_config_version`、倍率、eligibility、contribution 快照，且规则版本必须与归属 Period 的 `config_version` 一致；后续规则变更不得重算旧事件。事件同时保留 model/channel 与最小化 request/correlation 字段，供退款对账；不得保存 prompt、response、IP、Token 或 Cookie。

## 12. Ledger

核心事实源：`pulse_ledger_entry`。

资产：

```text
contribution
ticket
```

Contribution 操作：

```text
contribution_earn
contribution_reverse
contribution_adjustment
```

Ticket 操作：

```text
ticket_mint
ticket_bonus
ticket_spend
ticket_reverse
ticket_expire
ticket_adjustment
```

规则：

- append-only；
- 历史金额禁止 UPDATE；
- 修正必须追加 reversal / adjustment；
- 每条业务 mutation 具有稳定 idempotency key；
- `pulse_ledger_entry.payload_hash` 持久化请求指纹，同 key 不同 payload 必须 conflict；
- Ledger 表由数据库 append-only trigger 拒绝 UPDATE/DELETE，应用层只允许 INSERT；
- `pulse_account` 只是 Ledger 快照。

必须满足：

```text
SUM(ledger.amount) = account.balance
```

## 13. Ticket 来源与退款

自 v0.2.82 起，按用户授权停止 API 消费获券。Worker、实时摄入和 backfill 共用的 UsageIngestService 仅记录 Usage、付费证明去重、贡献账本/快照、UserPeriodStat 与游标，不创建券分录或发行批次，不再计算 entitlement；保留历史 `entitled_tickets` 值。消费与退款均不增减券，退款仍验证原消费关联和累计冲正上限后冲正贡献。不会改写既有 Ledger、旧券数量/期限或中奖结果，历史异常可用审计调整处理。

新券仅来自下文社区任务赠券（互动每日 2+3，签到周一/周五各 3 张）。API 绑定仍用于身份与奖励交付；new-api 计费、余额和 Benefit 结算边界不变。历史 `ticket_threshold_milli` / `funding_policy`、铸券 operation 和离线 backtest 经济模拟保留兼容及审计用途，不是可重新开启消费获券的开关。管理页不再提供兑换门槛；创建新规则沿用历史字段，不原地修改 Active 规则。

所有消费采集 Worker 和离线工具必须使用此版本；仅升级网页/API 不能阻止旧 Worker 发券。回滚旧消费代码会恢复该来源，升级与回滚需统一进程版本。

## 14. Reward Engine

用户接口：

```text
POST /v1/internal/me/actions
Idempotency-Key: <required>
```

单事务：

```text
BEGIN
 ↓
校验 Idempotency
 ↓
检查 Period / Experiment Cohort
 ↓
锁 Ticket Account
 ↓
校验可用 Ticket
 ↓
锁 Reward Budget
 ↓
选择 Reward
 ↓
预占 Budget
 ↓
写 ticket_spend
 ↓
创建 Reward Grant
 ↓
创建 Settlement Outbox
 ↓
保存 Idempotency Response
 ↓
COMMIT
```

同一个 Action 无论网络重试多少次，只能对应一个 Reward Grant。

用户 Action 的持久化幂等范围不依赖当前周期或运行时配置：

- 请求范围：`pulse_action_request:{user_id}` + `Idempotency-Key`；
- 动作范围：`pulse_action_identity:{user_id}` + `action_id`，避免换请求 key 后再次扣券；
- v1 指纹保留原字节格式；v2/v3 额外覆盖原 `protocol_version + selection`，不能给历史请求补新默认值。v1/v2 仅用于恢复；新操作使用 v3，同 action 换 key 也必须匹配指纹。

单事务固定先锁 Action Identity，再锁 Request Identity（避免 MySQL 重放时的重复键/gap-lock 锁序循环），先返回已保存结果，再为真正的新操作核对所选规则及批次。首次请求、双幂等响应、扣券、预算、Grant 和 Outbox 一起提交；周期 closed、跨周期或密钥轮换不影响已提交结果的重放。同 key 改 payload 必须 conflict。新的用户操作必须使用新的 `action_id` 和请求 key，不能按周期复用固定值。

升级兼容保留原 `pulse_action:{period_id}:{user_id}` 记录及其指纹，不覆盖历史。首次读取旧记录时校验原响应、指纹与 Grant 后，在同一事务补建稳定映射；同一旧 key 或 action 对应多笔历史结果时 fail closed，交由人工对账，不猜测、不补发。旧记录按 key 查找、旧 Grant 按用户/action 查找，使用 `00009` 的辅助索引。上线必须排空旧 API 写请求，禁止混跑新旧 Action 实现；回退旧版前必须先封闭 Action 入口并解决新格式兼容，禁止删除幂等记录绕过校验。

### 最新抽奖规则与固定请求恢复（v0.2.38）

`GET /me/rules` 返回 `selection_version=3`、统一 `ticket_count`、`draws`（最多五项）、`can_draw_five`、最新规则及预算状态，不返回历史规则组选项。每项选择凭据由服务端 JSON 的 base64url + HMAC-SHA256 构成，MAC 用途为 `pulse-ticket-selection:v3`，绑定已认证用户、抽奖规则 ID/version、原发券 period_id、lot_id 和适用资格。定期券以 lot_id=0 绑定原账户；浏览器不能声明可信身份、奖项或金额。

新 Action 首先恢复稳定请求/动作身份，再校验 v3 选择。首次执行取得与管理员发布共用的 `period_create_lock:global`，随后对最新规则作 `FOR SHARE` 当前读，避免前面的历史请求查询建立的 Repeatable Read 快照看到旧配置。发布与首次抽奖以事务提交先后划定边界；锁前发布完成的新规则会让旧预览返回 `selection_changed`。用户、原券账户和当前预算锁后、首次金融写入前再次校验原有效期，不能静默换概率或跨期限改资格。

v3 请求为 `{action_id, trigger_type:"pulse", protocol_version:3, selection}`。社区 BFF 固定 trigger_type，严格校验字段，并允许旧 v2 请求原样恢复。旧 v1/v2 没有已提交结果时返回 `selection_required`，不能在新配置下重新解释。已提交 Grant、结果和 source_ref 优先恢复，不受新规则、预算、期限或密钥轮换影响；历史请求歧义仍冲突并人工核对。

沿用 v0.2.37 的持久拒绝语义：明确未扣券的 `selection_required`、`selection_changed`、`insufficient_tickets`、`budget_exceeded`、`actions_unavailable` 在任何金融写入之前保存双幂等回执，事务实际提交后再返回 HTTP 409。数据库/提交失败保持不确定状态。原编号回放同一拒绝；条件变化后的新尝试必须由用户确认并生成新操作。

单抽和五连抽沿用各自原编号及签名选择，五次可跨批次但不在重试中替换选择。本次用户主动操作内允许有界的原请求自动恢复；刷新只查询已提交结果，刷新后继续扣券须由用户触发；中途规则更新、批次耗尽或资格变化停止后续操作，保留已确认奖励。页面自动选择后台预览，无历史规则或批次选择器。

管理员展示最近 20 个规则预算的原始整数总额、预留、结算和可用额，历史预算留作核对，不能汇总成当前可用预算。本版无需数据迁移或重写历史记录。上线仍须整体更新 API、Forum BFF、正式前端并排空旧版写请求；回退前封闭 Action 并处理协议兼容，不得删除回执或重新发奖。新发券门槛只影响以后贡献转换；本次不新增每日券或统一周预算，也不自动改变预算数值或启用真实发奖。

v0.2.39 的 50% 额度概率方案（2026-11-08 起由 5 ⚡️ 期望方案替代）仅是管理员可加载的奖项预设，参数和成本基准见 [管理员配置](METAR_ADMIN_SETTINGS.md)。奖项经原创建/审计路径保存后才成为当前规则；升级静态文件不会发布经济规则。管理员预览的百分比和 API/EXP 期望通过整数比值计算，实际抽取继续使用服务端整数权重。预设不改发券、有效期或预算输入，已有规则的有限预算需重新核定，不自动复制历史上限或转移剩余预算。

v0.2.41 收起用户奖励记录并移除用户奖池概率面板；规则、奖励查询与签名选择契约不变，历史记录仍参与结果恢复和到账状态刷新。展开状态仅保留于当前页面，私人财务数据不进入公开页面缓存。

## 15. 确定性随机

随机结果不能因重试改变。

使用版本化 HMAC：

```text
random_value = HMAC-SHA256(
  period_secret,
  period_id + user_id + action_id + config_version
)
```

因此：

```text
同一个 Action → 永远相同 random_value → 永远相同 Reward Grant
```

`period_secret` 不写入 GitHub；Period 激活时可保存 `SHA256(period_secret)` 作为 commit hash 供审计。

## 16. Reward Definition

核心表：`pulse_reward_definition`。

首个 Reward 类型：

```text
newapi_quota
```

未来可扩展：

```text
entitlement
model_trial
fixed_benefit
```

Reward 权重与概率配置进入 active 后冻结。

## 17. Reward Budget

核心表：`pulse_reward_budget`。

必须支持：

- Period Total Budget；
- Instant Budget；
- Period Reward Budget；
- Reward Type Budget；
- User Budget；
- Hard Margin Budget。

Reward 创建前在同一事务预占 Budget，不允许事后发现超预算。

任何 Reward 都不得突破 hard cap。

## 18. Reward Grant

核心表：`pulse_reward_grant`。

状态：

```text
pending → settling → settled
                    ↘ failed
settled → reversed
```

Grant 一旦首次产生，其 reward type、amount、random value 不得重新随机。状态只能按前述方向推进；`settled → reversed` 必须保留原 `settled_at`，仅追加 `reversed_at`，不得抹去历史结算时间。

## 19. Settlement Outbox

Pulse DB 和 new-api DB 不做分布式事务。

Pulse DB 同一事务写入：

```text
ticket_spend
+
reward_grant
+
settlement_outbox
```

Worker 再异步调用 new-api Benefit。Outbox 使用 `dead` 表示重试耗尽但仍可 Query/Reconcile 的不确定结果，使用 `conflict` 表示 payload 非法、指纹冲突、已撤销或来源不一致等终态完整性冲突；`conflict` 不得重新进入自动 Reconciliation，只能保留 Grant 与预算预占供人工审计处置。

人工恢复使用 `reward-retry --grant-id <grant_id>` 精确选择一条 `dead` 记录。命令必须先 Query 原 `source_ref`：已到账则直接收敛，只有 `not_found` 才以 attempts fence 原子领取一次额外发送机会；attempts 不清零，`conflict` 永远不得人工重发。命令重复执行不能更换 source_ref，也不能覆盖已完成结果。

## 20. new-api Internal Benefit API

新增内部接口：

```text
POST /api/internal/pulse/benefits/grant
POST /api/internal/pulse/benefits/query
GET  /api/internal/pulse/benefits/query/:source_ref
POST /api/internal/pulse/benefits/rollback
```

Grant 示例：

```json
{
  "grant_id": "reward_grant_01J...",
  "user_id": 123,
  "amount": 50000,
  "transferable_quota": false,
  "source_ref": "reward_grant_01J...",
  "reward_type": "newapi_quota",
  "payload_hash": "<settlement payload sha256>"
}
```

固定语义：

```text
source_type = pulse_reward
source_ref  = reward_grant_id
action      = grant
target_type = user_quota
target_id   = user_id
```

new-api 的 Benefit Receiver 必须以 `source_ref` 唯一定位，并持久化请求的 payload fingerprint。Grant 请求的 `user_id` 必须与已验签的 `X-Pulse-User-Id` 完全一致，避免签名主体与实际入账用户脱钩；Query/Rollback 只使用服务身份签名，不从浏览器或请求体推导入账用户。Pulse Outbox 的 `payload_hash` 对 JSON 做稳定规范化（对象 key 排序、去除空白后再 hash），避免 MySQL JSON 列读回时的 key 顺序/空白变化造成误判；兼容历史 struct 字段序列化的记录时仍必须完成同一 payload 语义校验：

```text
同 source_ref + 同 payload → 返回第一次结果
同 source_ref + 不同 payload → conflict，不得吞掉 duplicate
```

Pulse 专用接收端已在 `BenefitChangeRecord` / `GrantUserQuotaTx` 基础上实现 payload 比较、审计记录、明确错误码及独立发放限额。同一 Reward 最多到账一次；新奖励强制 `transferable_quota = false`，不能把活动额度再次转移。新发放默认关闭，真实到账仍需部署验收。

Benefit 状态必须显式区分：

```text
applied / already_applied → 奖励当前有效，可收敛为 settled
rolled_back              → 奖励已撤销，applied=false，不得收敛为 settled
not_found                → 尚未找到奖励，可使用原 source_ref 重试
```

`status` 是跨版本判定依据；即使旧 new-api 在 `rolled_back` 响应中遗留 `applied=true`，Pulse 也必须按已撤销处理。Grant 在 rollback 后重放只能返回 `rolled_back`，不得返回 `already_applied` 或再次增加额度。Rollback 仅在确认 `rolled_back` 后才允许本地 Grant/Budget 收敛为 reversed。

发生 timeout 等不确定结果时必须先 Query 原 `source_ref`：只有 `applied / already_applied` 才标记 settled；`not_found` 才使用原 source_ref 重试；`rolled_back` 或 source_ref 不一致进入 terminal conflict，保留原 Grant 与预算预占供人工处置。Benefit Receiver 明确返回 payload conflict 时属于已确定的指纹冲突，必须直接进入 terminal conflict；Query 只返回生命周期状态，不能证明已到账 payload 与当前 Outbox 一致，因此禁止再用 Query 的 `applied` 覆盖该冲突。禁止生成新 source_ref 绕过幂等。

## 21. Period Reward

贡献型周期奖励已退役，不再根据旧贡献生成新的 `period_reward`。历史来源类型和 Budget 绑定保持不变，已有 Grant/Outbox 继续使用原 action_id/source_ref 结算、对账和撤销；用户 Action 仍不得伪装 `period_reward` 或 `content`。

## 22. Period Close

旧定期规则仍按 active → settling → closed 可重入关闭：锁定并重读周期，Ledger/Account 对账，按原定期规则到期处理券，提交 closed。不再读取或创建消费游标、不等待 Usage Watermark、不生成新的贡献型周期奖励。历史已经生成的奖励由独立 Settlement/Query/Reconcile 持续处理。持续规则的券龄与额度资格仍沿用现有语义。

## 23. Holdout Experiment

确定性分组：

```text
bucket = SHA256(experiment_id + user_id) % 10000
```

按 `holdout_bps` 决定 Treatment / Control。

同一用户在同一个 experiment 中必须稳定属于同一组。

核心指标：

- Ticket 激活率；
- Pulse 使用率；
- 次期参与率；
- 10 日留存；
- 有效付费调用；
- 沉默用户唤醒；
- Reward 成本；
- 活动真实成本 / 贡献毛利。

重点比较 Treatment vs Control。

## 24. 用户身份与 API

管理员账号切换由独立 Connector `metar_admin_switch` 复用官方会话签发，主插件与切换插件均需启用。管理 POST `/answer/admin/api/metar/accounts/start` 经过原生管理员认证、实时角色/状态复核、同源 Origin、自定义请求头及严格 JSON。目标用户名仅作为待授权查询条件；拒绝自己、管理员及不可用目标。账号锁串行化签发和映射，单管理员每分钟最多签发 10 次。

Answer 的 `metar_admin_switch` 表保存票据和原会话的 SHA-256、actor/target、签发/过期/消费/返回授权时间。事务一次性消费 60 秒票据并复核双方状态，独立 provider 的 `admin-switch:<Answer ID>` 仅映射现有账号，不传邮箱或注册资料，不写受保护的 API 绑定。交接成功只证明授权给官方登录流程，后续登录失败需重新发起，不能重放票据。浏览器 fetch callback，交接凭据只走请求头，原生 auth-landing token 不导航到地址栏；沿用网关禁止记录该回跳 URL 的保护。

发起标签页的 sessionStorage 暂存返回凭据，双端显示返回入口；共享 token 变化时完整刷新已加载新版脚本的其他标签页。返回管理 POST 用原会话重新认证并实时核验角色，再注销目标会话、恢复原 token；返回审计仅代表返回授权，网络失败可能尚未完成注销。目标会话具有正常权限和原生有效期，票据到期、管理员事后降权或插件禁用不会撤销已签发的目标会话。原会话失效不能凭返回记录签发新的管理员身份。别名及审计属于 Answer 备份边界，不改变 Pulse/new-api 账本和身份事实源。操作见[社区账号管理](ACCOUNT_MANAGEMENT.md)。

浏览器不得自行声明可信 `user_id`。Pulse 用户接口有两条受控链路：

```text
Browser / YuanHeng
  → new-api Session
  → new-api Signed BFF（服务端派生 user_id）
  → Meta Pulse

Community Browser
  → Answer 认证会话、激活及本地状态校验
  → 受保护的一对一绑定
  → Answer 插件 community-bff（独立角色和密钥）
  → Meta Pulse
```

服务签名头：

```text
X-Pulse-User-Id
X-Pulse-Role
X-Pulse-Timestamp
X-Pulse-Nonce
X-Pulse-Signature
```

签名至少覆盖规范化的 `method + path + user_id + timestamp + nonce + body_hash`；时间窗、Nonce、来源和密钥版本必须校验。new-api BFF 的 `user_id` 只能来自 new-api session；社区 BFF 的 API 身份只能来自真实 Answer 会话对应的受保护绑定；Worker 的 Benefit 用户必须来自不可变 Grant，并由 new-api 校验请求头与 body 一致。

社区身份独立属于 Answer。可选绑定链路为：

```text
Answer browser flow
  → new-api session 签发短期 Login Ticket
  → 固定社区 callback
  → Connector 严格验签并原子消费 flow + nonce
  → Answer 邮箱确认/本地账号绑定
```

Login Ticket callback 在验签前全部不可信。Connector 不使用未证明 verified 的 new-api Email 自动匹配 Answer 账号；`EnabledOriginalUserSystem=true`，并关闭 UserStatus/Rank 代理，避免 new-api/Pulse 覆盖 Answer 密码、资料、封禁和治理角色。现有 Ticket 未签名 `state`，浏览器 flow marker 只是额外门禁，不等价完整 OAuth state；后续 SSO 专项升级应把 state 纳入 Ticket 签名。本次付费来源与 Benefit 升级没有改变该 Ticket 契约。

以下是 Pulse 原始用户 API，只允许内网具有对应签名角色的 new-api BFF 或 Answer 社区 BFF 访问；浏览器和 YuanHeng 不得直接调用：

```text
GET  /v1/internal/me/summary
GET  /v1/internal/me/rewards
GET  /v1/internal/me/rules
POST /v1/internal/me/actions
```

周期信息包含在 summary/rules 中；原动作结果通过 `rewards?action_id=…` 精确恢复，没有单独的公开 Ledger 或 Grant 详情入口。`/healthz`、`/readyz` 是独立的私网健康检查，不属于用户 BFF 契约。

summary 的 `ledger` 仅返回当前周期最新 100 条贡献值与 Ticket 流水，按 ID 升序显示，`ledger_has_more` 标识是否还有更早记录，`ledger_limit=100` 明确投影上限。两类资产分别通过账户索引读取至多 101 条后合并，不在请求内加载全部历史。累计贡献、当期贡献、等级和可用券仍来自完整账户快照；Ledger 事实、全量重建与对账不受此展示上限影响。

运营概览的账实核验通过 `(user_id, period_id, asset_type, amount)` 覆盖索引一次聚合完整 Ledger，再与全部 Account 的余额及版本（流水条数）比较。空账户按零余额、零版本核验；该只读诊断不参与任何经济动作授权。

内部路由按角色最小授权：`new-api` 与独立 `community-bff` 访问本人 summary/action/reward/rules；`forum` 只使用独立 `PULSE_FORUM_HMAC_SECRET` 访问用户等级 Profile；内容奖励管理路由只接受 `admin`。Forum Profile 密钥不得与 Settlement/Worker、BFF、Admin、Reward Random 或 Forum SSO Login Ticket 密钥复用；角色缺失、未知、密钥复用或不匹配时 fail closed，且不得触发查询、记账或结算。

## 25. Admin / Operator

内部管理能力：

```text
Period
Economics Rule
Reward Definition
Budget
Settlement
Conflict
Reconciliation
Experiment
Metrics
Audit
```

active Period 核心经济配置只读。所有管理写操作必须带 reason，并写 `pulse_audit_log`。

## 26. 核心数据库表

```text
pulse_period
pulse_economics_rule
pulse_usage_event
pulse_ingest_conflict
pulse_ledger_entry
pulse_account
pulse_reward_definition
pulse_reward_budget
pulse_reward_grant
pulse_settlement_outbox
pulse_idempotency
pulse_worker_cursor
pulse_experiment_assignment
pulse_user_period_stat
pulse_metric_daily
pulse_audit_log
```

M7 扩展表：

```text
pulse_content_candidate
pulse_content_award
pulse_content_award_limit_guard
```

重要唯一约束至少包括：

```text
pulse_usage_event: UNIQUE(source_system, source_event_id)
pulse_ledger_entry: UNIQUE(operation, idempotency_key)，并保存 payload_hash
pulse_account: UNIQUE(user_id, period_id, asset_type)
pulse_reward_grant: UNIQUE(period_id, user_id, action_id)
pulse_settlement_outbox: UNIQUE(reward_grant_id)
pulse_idempotency: UNIQUE(scope, idempotency_key)
pulse_experiment_assignment: UNIQUE(experiment_id, user_id)
```

## 27. Redis 边界

Redis 可以用于：Cache、Nonce、Rate Limit、短锁、Worker Lease。

Redis 不得成为 Contribution、Ticket、Reward、Budget、Settlement 的最终事实源。

> Redis 全丢，账不能丢。

## 28. 安全边界

Pulse 不保存：

- Password；
- API Key；
- Cookie；
- Token Key；
- 完整 Prompt / Response；
- IP；
- 支付信息。

只使用 new-api `user_id` 作为 opaque principal。

Pulse 对 new-api LOG_DB 使用只读账号，并且无权限直接写 new-api 用户余额表。new-api session Cookie 不得转发给 Pulse 或论坛；YuanHeng 的 Cookie 必须隔离在 new-api WebView / 客户端安全存储边界内。社区使用新的独立 HTTPS 域名：首页 `/` 与 `/latest` 共用 METAR 讨论列表，精确 `/questions`、`/discover` 作为兼容入口；白名单内的 `/topics`、`/question/:id`、`/topic/:slug`、`/me/*`、`/admin/pulse` 等 History 路径由无 mock 的 METAR 静态壳层提供，`/blog/` 由 VitePress 提供，原生帖子详情 `/questions/:id`、发帖 `/questions/ask`、`/users/*` 和 `/answer/api/*` 仍由 Answer 提供。静态壳层只调用同源 Answer API 与认证社区 BFF，不自行实现身份或写权限判断。社区网关仅按 allowlist 转发 Answer `visit` 或 callback flow Cookie；callback 清除 Authorization，所有代理路由清除 Pulse 签名头，普通路由保留 Answer 自己的 Authorization；网关不直接代理 new-api 或 Pulse。

## 29. 对账与可观测性

必须能自动检查：

```text
SUM(Ledger) = Account
Ticket Spend = Pulse Action = Reward Grant
Reward settled => new-api Benefit exists
Budget reserved + settled <= cap
accepted UsageEvent => exactly one accounting effect
```

核心指标：

```text
pulse_ingest_lag_seconds
pulse_ingest_duplicate_total
pulse_ingest_conflict_total
pulse_account_reconciliation_errors
pulse_ticket_minted_total
pulse_ticket_spent_total
pulse_reward_pending_total
pulse_reward_failed_total
pulse_reward_settlement_latency_seconds
pulse_budget_used_ratio
pulse_api_latency_seconds
pulse_worker_job_failure_total
```

至少告警：Ingest Lag、Conflict、Ledger Mismatch、Settlement 堆积/Dead、Budget 接近上限、Period Close Failed、API 5xx 激增。

指标采集按进程归属：API `:8088/metrics` 只提供真实 HTTP 指标，路由标签使用模板或固定 `unmatched`，不使用用户 ID/原始路径扩张序列。Worker `:8089/metrics` 在运营快照事务成功提交后更新业务 Gauge，同时暴露周期失败和固定任务名的失败计数；该端点仅供内网 Prometheus 访问。

首次采集前业务 Gauge 为 `NaN`，`meta_pulse_operations_up=0`，最近成功时间为 0。采集失败保留最后成功的数值/时间，设置 up=0 并增加失败计数；需同时监控抓取失败、up=0 和 `time() - meta_pulse_operations_last_success_timestamp_seconds > 120`，不能把数据过期当作零故障。所有指标仍是可重建诊断，不授权任何经济写操作。

## 30. 故障模型

### Pulse MySQL 不可用

Pulse 不可用，new-api 正常。

### new-api LOG_DB 不可用

Ingest 暂停，恢复后从 Cursor 继续。运行中的 Usage、Settlement、Reconciliation、Period Close、运营聚合和可选 Content Ingest 各用独立任务循环与超时；慢日志读取不能消耗结算/对账的时间预算。单个任务自身不重叠执行，停机统一取消并等待在途任务退出；数据库事务和 Outbox fence 仍负责跨实例幂等，调度器不是记账锁。启动时的 LOG_DB 只读权限门禁仍保持 fail closed。

调用外部数据库的任务（Usage Ingest、Content Ingest）在连续失败时按指数退避重试，从 Interval 翻倍至 10 分钟封顶，任何一次成功立即重置。这条约束针对的失败模式是：游标停滞时每次重试都是同一条昂贵查询，固定间隔重试会把一条慢语句变成对外部库的持续压力，使故障无法自愈。只访问 Pulse 自身数据库的任务不退避。除调度节奏外，每页读取还带语句级 `MAX_EXECUTION_TIME` 上限作为内层兜底，使异常执行计划无法长时间占用 LOG_DB 线程；Go context deadline 仍是外层边界。

Usage Worker 默认每页最多 250 条，单轮硬超时仍为 20 秒。为避免正常积压因整页处理超时进入长退避，摄入另设 15 秒处理预算（含取页时间）：只在一条事件及其游标事务成功提交后检查预算，达到预算且仍有剩余事件时返回 `yielded=true`，按正常 30 秒间隔续跑。未处理尾部不推进游标、不缓存为事实源，下一轮从已提交游标重新读取。预算不是单条事件的超时保证；外部读取失败、事务失败、取消或硬超时仍返回错误并保留退避。批次统计只累计已成功提交的事件，不能把事务内已计算但最终回滚的结果当作入账进度。离线工具默认不启用该预算，仍受其自身 context 约束。

### Benefit API 不可用

Reward 保持 pending，Outbox 重试，不重新抽奖、不重复扣券。

### Worker 崩溃

重启后从 durable cursor / outbox / state 继续。

### HTTP Response 丢失

客户端复用同一 Idempotency-Key，返回原业务结果。

### Period Close 中断

State Machine Resume，重复执行不得重复发奖。

## 31. 部署

new-api 与 Meta Pulse/社区允许部署在不同服务器并独立更新。推荐拓扑：

```text
new-api 服务器：现有域名 + new-api + LOG_DB / Benefit API
社区服务器：metarhub.com + Nginx + Answer + VitePress + Pulse API/Worker + 独立 MySQL/Redis
```

两端只通过受控的只读 LOG_DB、Internal Benefit API、Signed BFF 与浏览器 SSO Bridge 建立联系。社区服务器不运行第二套 new-api，社区网关也不代理 new-api/Pulse 公网接口。

社区可以增加自有前置反代：`metarhub.com → 155.103.118.155 → HTTPS 104.168.114.150`，Cloudflare 仅管理 DNS。前置机使用独立证书并校验回源证书与 `metarhub.com` 主机名，不缓存页面/API，不在访问日志中记录 query、Referer 或凭据。源站只信任该前置机精确 IP 的 `X-Real-IP`，供访客限流与日志使用；转发给 Answer 的 X-Forwarded-For 重新生成为可信单值，不接受浏览器声明用户身份。Answer Cookie、Authorization、绑定与 Pulse 权限边界保持不变。两台机器的 ACME webroot 分开，前置机找不到的挑战文件才转发源站，分别验证自动续期。部署与 DNS 切换顺序见 `deploy/nginx/RELAY.md`。

正式社区主域名为 `metarhub.com`。原 `metar.uk` 经可选兼容网关迁移浏览入口：GET/HEAD 保留路径跳转，写请求拒绝，旧 SSO callback 丢弃参数后重新登录。Answer SiteURL、new-api 固定回调、SEO 与两端证书必须协调切换；浏览器会话与本机草稿不跨域迁移。兼容网关仅重定向，不新增业务实例或身份来源。详见 `deploy/nginx/README.md` 的域名迁移步骤。

无论同机或跨服务器，都必须满足：

```text
服务独立
数据库独立
权限独立
```

建议：

- Pulse DB 用户：Pulse DB read/write；
- NEWAPI_LOG_DSN 用户：new-api LOG_DB 仅授予 `logs` 表的 SELECT（及必要的 USAGE/SHOW VIEW），由 `access-check` fail closed 验收；
- Internal Benefit API：内网/localhost + HMAC；
- Pulse 原始用户 API：仅内网，由 new-api Signed BFF 或独立 Answer 社区 BFF 代理；
- 对外 `/api/pulse/*`：由 new-api BFF 接管并清除浏览器提交的 Pulse 服务签名头，不把浏览器请求直接转发为 Pulse 原始请求；
- 社区使用新的独立 HTTPS 域名；精确根路径进入 METAR 静态壳层、Answer 原生/API 路径保持代理、`/blog/` 进入 VitePress，网关使用 Cookie allowlist，Login Ticket callback query 不进入边缘 access log；
- 仅开通社区账号与可选绑定可复用现有 SSO Bridge 配置；开放自动奖励还必须升级 new-api 付费来源证明和 Benefit 接收端，并按 `REWARDS_ROLLOUT.md` 验收；
- Secret 仅存服务器 Secret / 密码管理器，不写 GitHub。
- 生产配置按角色校验：API 需要 BFF/Admin/随机密钥，社区角色与受控撤销分别使用独立密钥；API 不持有 LOG_DB 凭据或发奖用的 `PULSE_SERVICE_HMAC_SECRET`，撤销密钥按需配置。Worker 仅持有结算服务/随机密钥及只读 LOG_DB/Benefit 配置，不注入 rollback/BFF/Admin 密钥；迁移和只读工具不因公共配置加载而被迫持有签名密钥，实际操作另行检查所需能力。
- 更新流程先获得部署锁、只读校验原 `.env`，fetch 并固定目标提交、检查快进关系；同分支同提交仍核对所选运行容器完整版本，只有版本一致且无待处理的验收失败才退出；实际更新备份原配置与数据库，再合并、构建和迁移。`--force` 用于同提交恢复/配置部署，显式 `--release` 仍完整核验和重建；只有安装可初始化凭据。更新配置缺失/占位时停止，不能自动重建密码或随机种子。Compose 使用已校验配置文件，不接受继承的应用环境变量隐式覆盖。
- API/Worker 均通过自身 `/readyz` 检查 Pulse MySQL/Redis；Worker 诊断端口为容器内 8089，不能将其公开到宿主机或公网。

### 基础设施连接与恢复边界

单机仍为默认部署。Pulse DB、Forum DB、Redis 通过独立 local/external 模式选择，部署入口组合 Compose 配置；外部模式不要求对应本地 root 凭据、不自动创建本地容器，保留原卷身份。数据库 DSN 与 Redis URL 配置化，TLS 验证不降级；Pulse 与只读适配器设置有界连接/读写超时，主库连接池可配置。连接变化不改变资金/身份事实源和幂等键。

Answer 主数据库与插件 Guard/成长连接必须指向同一 schema 和账号；论坛启动和部署预检校验两条连接，显式同步命令只修改主配置的数据库字段。Forum 只读内容采集仍使用独立账号。API/Worker 的私钥分卷、角色签名与权限隔离不变。

更新备份覆盖 Answer `/data`，数据库缺失或外部库备份失败不允许跳过。独立恢复集以清单校验两个数据库、Answer 配置/附件、部署配置和两份运行私钥；默认在线逐库备份不能声称跨库一致，显式 quiesced 模式暂停所有本部署应用写入者后备份，再恢复原容器运行状态。加密仓库上传需要回读验证；异地目标未配置时不启用调度。

恢复演练仅运行无外部网络的一次性 MySQL，通过容器内 loopback TCP 等待正式实例后再建库、导入及对账；初始化临时进程的 socket 成功不代表就绪。等待有截止时间，只有只读就绪查询可以重试，恢复 SQL 失败不自动重放；诊断仅保留固定阶段、退出码和数字错误码。演练不启动真实发奖。数据库恢复与 new-api 已到账状态不是原子回滚，必须继续使用稳定 source_ref 进行 Query/Reconcile；不得重发旧奖励或生成新私钥自愈。附件继续由 Answer 管理，对象存储及 `/data` 外的路径需要独立备份验收。详见 [基础设施与恢复操作](INFRASTRUCTURE.md)。

## 32. `opensource-loyalty` 复用边界

不 Fork。

借鉴：

- Stable Business Idempotency Key；
- Payload Fingerprint；
- Ledger；
- Reward Lifecycle；
- Deterministic Holdout；
- Resource-derived Event Identity；
- Replay / Conflict Test。

不采用：

- Foodservice Protocol；
- Order / Merchant / Location；
- LIP Reference Engine；
- Identity / Cloud / Wallet；
- 全状态内存加载与全量持久化模式。

若直接复制 Apache-2.0 代码，保留 NOTICE / License Attribution。

## 33. 工程红线

1. Pulse 故障不得影响 new-api 主链路。
2. 同一 Usage 重放 N 次只能记一次账。
3. Ledger 是业务事实源。
4. Ledger 历史金额禁止 UPDATE。
5. 修正只能走 reversal / adjustment。
6. 同一 Pulse Action 永远只有一个随机结果。
7. 1 张 Ticket 最多真正消费一次。
8. 一个 Reward Grant 最多真正到账一次。
9. 不确定 Benefit 是否到账时先 Query。
10. 禁止换 source_ref 绕过幂等。
11. 有限预算的 Reward 不得突破 Hard Budget；显式不限总量的持续额度/经验奖池仍须保证整数记账和完整审计。
12. Period Active 后核心规则不可原地修改。
13. Period Close 必须可重复执行。
14. 浏览器不得自行声明可信用户身份。
15. 金额与贡献值禁止浮点做账。
16. Holdout 必须稳定可复现。
17. 所有人工财务调整必须进入 Audit Log。
18. Pulse 无 new-api 用户余额直接写权限。
19. 论坛内容不得产生 contribution；仅用户明确授权的社区互动/签到可按固定日上限产生 ticket_bonus，其他内容不得产券。
20. Answer 允许本地独立注册；社区身份与 new-api API/资金身份是双事实源。
21. 可选绑定必须一对一，不得静默换绑、转移或普通解绑。
22. 未绑定用户和绑定前内容不得产生 Pulse 内容奖励。
23. Pulse 故障不得阻断论坛本地登录或浏览。
24. 论坛登录回调参数在验签通过前一律视为攻击者可控。
25. 未证明 verified 的 new-api Email 不得用于 Answer 自动绑定。
26. new-api/Pulse 不得覆盖 Answer 本地封禁、密码、资料和治理角色。

## 34. 社区层

论坛（Apache Answer）与博客（VitePress）是主要产品入口，Pulse 权益是绑定后的增强能力。

```text
Answer                    社区身份、会话、封禁、资料与内容事实源
new-api                   API 身份、模型调用与资金事实源
user_external_login       一对一绑定事实源
Meta Pulse                贡献值 / 券 / 等级 / Reward 事实源
```

- Answer 开启本地注册和密码登录；绑定 new-api 可选，未绑定用户仍可正常使用社区；
- 管理员可在 `/admin/users` 创建不提供邮箱的本地账号，沿用 Answer 原生管理员创建的可用状态；Answer 密码登录以邮箱为登录名，无邮箱账号不能通过邮箱密码登录或邮件找回，也不能自动绑定 new-api；
- 插件同时实现 Connector 与非权威 UserCenter：Connector 处理绑定，UserCenter 只提供可降级徽章；
- 绑定 guard 使用条件生成列、单列唯一索引和 INSERT/UPDATE/DELETE 触发器，防重复绑定、并发冒领、静默换绑和普通解绑；
- new-api 原有 `/api/forum/sso/start` 从 session 签发短期 Ticket；社区先经过 new-api 同源 bootstrap 页面，规避 `SameSite=Strict` session 在跨站首跳时不发送；插件要求浏览器 flow、严格字段集合、HMAC、时间窗及 Redis 原子 nonce，故障时 fail closed；
- new-api Email 未证明已验证，Connector 不传 Email/Avatar，绑定沿用 Answer 邮箱确认；
- Pulse 对论坛内容库只读；Answer 本地 ID 必须经受保护绑定映射为 new-api ID；
- 只采集绑定后发布的公开 available/closed 问题，未绑定、绑定前、隐藏、待审核或删除内容不进入候选；
- 内容奖励直接生成独立预算 Reward Grant，**不产生 contribution 或 ticket**；
- 社区首页 `/` 与 `/latest` 共用 METAR 讨论列表；静态壳层读取 Answer API，并通过同源认证社区 BFF 使用本人权益；不保存余额或中奖事实、不复制 Answer token、不直接调用 Pulse。社区网关仅代理 Answer（包含社区 BFF），不直接代理 new-api/Pulse；只转发 allowlist Cookie，callback 清除 Authorization，普通代理路由保留 Answer API Authorization，所有代理路由清除 Pulse 签名头；
- Pulse 故障时等级徽章降级为空，不影响 Answer 本地登录和浏览。

完整定义、剩余 signed-state 限制和上线门禁见 `docs/COMMUNITY.md`。

## 35. 最终工程范围

```text
Usage Ingestion
+
Economics Engine
+
Contribution Ledger
+
Ticket Engine
+
Reward Engine
+
Budget Engine
+
Settlement Engine
+
Period Engine
+
Experiment Engine
+
Analytics
+
User API
+
Admin API
+
new-api Pulse UI
+
Observability
+
Reconciliation
+
Backfill
+
Backtest
+
Ledger Check
```

项目最终原则：

> **用户真实调用产生平台价值，平台将其中一部分价值转化为用户可感知的权益；所有权益必须可追溯、可重放、可对账、可纠错、可控制成本，同时永远不能威胁元衡 API 主业务的稳定性。**

## 36. M6 周期与运营实现

Pulse 的周期关闭由 Worker 异步执行，严格遵循：

```text
draft → active → settling → closed
```

关闭前必须确认 Usage Cursor 的 `watermark_at >= period.ends_at`；随后在同一个 Pulse DB 事务内完成 Ledger/Account 重建校验、未消费 Ticket 过期、周期奖励 Grant/Outbox 写入和最终状态迁移。事务中断会整体回滚，重跑通过稳定 action id `period_reward:{period_id}:{user_id}` 和 `ticket-expire:{period_id}:{user_id}` 收敛，不重新随机、不重复扣券。周期奖励使用独立 `period_reward` Budget，强制 `transferable_quota=0`，并校验不可变 `config_version`。

人工财务调整必须携带操作人、原因和 request id；调整只追加 `contribution_adjustment` / `ticket_adjustment` Ledger 分录，并在同一事务追加 `pulse_audit_log`。历史分录和金额不得 UPDATE。实验分组先由版本化 HMAC 稳定计算，再由 `(experiment_id, user_id)` 唯一记录固化，后续配置变化不得覆盖历史 cohort。

运营指标是可丢失、可重建的诊断投影，不是经济事实源。Worker 从 Pulse 持久化表聚合 ingest lag、开放冲突、Ledger mismatch、Settlement retry/dead 和 Budget reserved/hard cap 到 `pulse_metric_daily`，并输出异常告警日志；Prometheus 由 API 提供 HTTP 指标、Worker 提供周期/结算/预算指标和采集新鲜度。Worker 各任务独立调度，指标聚合失败不得阻断用量记账或结算。

## 37. M7 内容奖励实现边界

内容奖励是社区内容到权益的窄入口，不能改变贡献值经济模型：

```text
Answer 只读元数据
  → pulse_content_candidate（游标 + payload fingerprint）
  → 管理员审核/档位/reason/audit
  → pulse_content_award
  → Reward Grant + Settlement Outbox
  → new-api Benefit（transferable_quota=false）
```

- `services/pulse/internal/adapter/forum` 只读取 Answer v1.7.1 `question` 与受保护的 `user_external_login` 映射：问题 ID、绑定后的 new-api 作者 ID、标题和创建时间；不读取正文、不写论坛库。仅采集绑定后发布且公开的 available/closed 问题；判定使用 `binding.created_at < question.created_at`，因为 Answer 的 `TIMESTAMP` 为秒级，同秒先后关系不明时保守排除。未绑定、绑定前/同秒、隐藏、待审核或删除内容不进入候选。读取先按原始 question ID 分页，不合格行只推进 durable cursor、不创建 Candidate，避免尾部不合格内容被永久重复扫描；Worker 使用独立只读 `FORUM_DB_DSN`，论坛库故障只影响候选采集。
- 内容奖励预算固定使用 `budget_type=content_reward`，与 `loyalty`、`period_reward` 分离；内容奖励不会写 Contribution/Ticket Ledger，也不进入贡献毛利分母。
- 发放必须同时通过真实付费门槛、管理员审核、用户周期上限/全站日上限和 Hard Budget 预占四道闸。限额检查先锁定 `pulse_content_award_limit_guard` 的固定行，跨实例串行化后以 locking current read 重算；全站日界按 Asia/Shanghai 的 `[day_start,next_day_start)`。未满足门槛或限额时只保留可审计的资格结果，不创建 Grant。
- 稳定 action 为 `content_award:{content_type}:{source_content_id}:{award_version}`；相同 action 重放返回原结果，payload 改变返回 conflict；随机值/Grant/source_ref 不因重试变化。
- Content Candidate 创建时固定为 `pending`，首次审核只能原子地从 `pending` 进入 `approved` / `rejected` / `deleted`，审核人、原因和时间不得被后续请求覆盖；追加 `award_version` 可复用已批准候选，但必须新增 Award 与 Audit Log，不能改写首次审核记录。
- Content Award 状态随共享 Grant 结算同步：`pending → settled → reversed`；结算在同一 Pulse 事务内把关联 Award 标记为 `settled`，已结算内容继续计入用户/全站限额，只有 `reversed` 才从活跃额度中排除。
- 内容删除或抄袭只能沿原 `GrantID/source_ref` 执行 Benefit rollback，再把原 Award 标记为 `reversed`；rollback 与本地提交之间发生故障时，重试必须先复用原 source_ref，不能换 key 发补偿奖励或重复释放预算。
- 管理路由只接受已签名且角色为 `admin` 的 Principal，操作人从签名身份派生；浏览器提交的 `user_id`、`actor_id` 等字段一律不可信。`Idempotency-Key` 是审核/撤销请求的必填字段。

Pulse 侧 M7 已具备实现和回归测试；Answer v1.7.1 表结构、绑定时间映射及一对一约束已在隔离 MySQL 8 验证。生产仍需验收只读权限、正式域名/邮件、跨实例 flow/nonce、new-api Benefit rollback/idempotency 及社区降级链路。

## 38. 用户奖励历史只读投影

`GET /v1/internal/me/rewards` 由已验签 Principal 派生用户身份，查询 Pulse 内部 Grant 记录但只返回 `grant_id`、周期、action、奖励类型、额度、状态和创建时间。`budget_type`、`source_ref`、随机值、内部 payload 和管理审计字段不得进入该响应；`user_id` 查询参数即使出现也不会改变查询主体。该接口只读，不改变任何 Ledger、Budget、Grant 或 Settlement 状态。

### 匿名社区中奖动态

普通接口 `/v1/internal/community/rewards` 仅允许 community-bff 签名，外部 `/metar/api/pulse/winners` 保留 Answer 激活状态和保护绑定校验。普通响应仅含奖励类型、整数金额、分钟级时间和 quota_per_unit，不含任何身份字段，统一显示匿名用户。

管理员使用独立 `/metar/api/admin/pulse/winners` → Answer admin 路由；每次复核 Answer 实时角色、状态和邮箱激活，再经独立 Admin HMAC 调用 `/v1/internal/admin/community/rewards`。Pulse 仅向 admin 返回最小 user_id 投影，论坛按受保护 user_external_login 的 provider/external_id 映射 Answer 用户名，浏览器只得到 username 而非 user_id。该名称不作为经济主键，映射缺失时仍匿名。不得用浏览器声明的角色或用户 ID 授权。

两种查询都从 Pulse Grant 读取全局最新 100 条已结算、未撤销、正金额的 pulse 抽奖，按 created_at/id 倒序；不再设 30 天窗口。100 是展示记录上限，同一用户多次中奖保留独立记录，不删除历史账本或奖励。继续复用 00017 索引，不新增迁移或结算副作用。

接口无筛选分页且 no-store。页面预览五条、弹窗最多百条，独立轮询，可见时每分钟刷新。普通临时错误可保留匿名记录；管理员读取失败清空含名数据，权限失败停止轮询，身份或角色变化不能接收旧响应；不写入持久缓存。

## 39. 周期开局与游标运营命令

周期只能由运营通过 `cmd/tool` 显式创建，Worker 不会自动开周期。没有 Active Period 时 `usage_ingest` 会直接失败并且**不推进游标**，源行原样保留等待重试，因此"缺周期"是可安全恢复的停摆，不是数据丢失。

```text
tool period-create --key … --starts-at … --multiplier-bps … [--activate]
  [--rewards-file … --reward-budget … --ticket-threshold-milli …]
  → 单事务：检查窗口重叠 → 建 draft 周期 → 写入经济规则及可选奖池/预算 → 完整校验 → 可选 draft→active → pulse_audit_log
```

- 周期窗口固定 10 天、半开区间 `[starts_at, ends_at)`，`ends_at` 由服务端推导，不接受调用方传入。
- 创建时必须至少写入一条经济规则，且规则与周期在**同一事务**内落库。这是不变量 #11 的直接结果：周期 Active 后规则不可原地修改，而无匹配规则的事件会被记为 `eligible=false / contribution=0` —— 那是被记录的不合格事件，不是隐式的默认奖励规则，事后无法补救。
- 重叠检查覆盖全部状态而非仅 Active。两个周期共享任一时刻都会让事件的周期归属产生歧义，即使它们都已 closed。窗口首尾相接不算重叠，与 `period.Contains` 的半开语义一致。
- 激活前调用 `economics.ValidateRules`，走与 ingest 热路径相同的校验，避免周期带着"每批都会失败"的规则上线。
- 带奖池时必须同时提供严格 JSON 奖项、正整数 quota 预算和产券阈值，资金策略强制 `verified-paid-v1`；奖项、权重、loyalty 预算及审计与周期同事务落库。未提供奖池的旧调用保留 legacy 摄入用途，不能开放真实抽奖。Active 后数据库冻结奖项与预算核心配置，预占/结算计数仍可推进；格式与操作步骤见 `REWARDS_ROLLOUT.md`。

游标前移是独立的、不可逆的运营动作：

```text
tool cursor-seek --skip-before … --reason … --confirm
  → 单事务：锁游标 → 断言只能前进 → 写入 "<skip_before-1>:<max_id>" 与 watermark → pulse_audit_log
```

- 被跳过的源行**永久放弃记账**：它们不会再产生 usage event、贡献、券或奖励。命令要求显式 `--confirm`。
- 游标只能前进。后退虽然对 `source_event_id` 幂等，却会把 period close 依赖的 `watermark_at` 一并回退。
- 游标值是 `"<unix 秒>:<id>"`，比较必须逐段按数值进行；字符串序会把 `"999:1"` 排在 `"1000:1"` 之后，从而放过一次跨位数的回退。

两条命令都强制携带操作人与原因，并在同一事务追加 `pulse_audit_log`（不变量 #16）。

## 40. 运营只读概览接口

`GET /v1/internal/admin/operations/overview` 是运营控制台的唯一数据源。它只读，且**没有注册任何写动词**：周期创建、规则写入和游标前移全部留在 `cmd/tool` 的审计路径上，控制台看得到状态，改不了状态。

```text
admin Principal（签名派生，不信任请求体）
  → ListPeriods（含规则数、用户数、事件数、券数）
  → ListRules（仅 draft/active 周期）
  → ListCursors（游标位置 + watermark 滞后）
  → OperationalSnapshot（可失败，失败不影响其余投影）
```

- 路由限定 `admin` 角色，并要求 Principal 带有非零 user_id。投影包含周期、游标和券计数，非管理员不可读，即使它不写入任何状态。
- 响应带 `Cache-Control: no-store`。控制台靠轮询判断摄入是否停摆，缓存页面会把停滞的游标显示成健康。
- 规则只为 `draft` 和 `active` 周期查询。closed 周期的规则是历史，不会再变，不值得每次刷新都付一次查询。
- `health` 区分两种停摆，因为运营动作不同：**没有覆盖当前时刻的 active 周期**（需要建周期），与 **active 周期没有任何经济规则**（每个事件都会记为 `eligible=false / contribution=0`，且不变量 #11 使其无法原地修复，只能关闭后重建）。后者比前者危险，因为它表面上看起来正常。
- 错误响应不回传底层错误文本。该文本会包含内部表名和列名，控制台只需要知道投影不可用。
- 投影不包含任何 Ledger 金额。控制台不应成为账本事实源的第二份、更弱的渲染。

已有运营概览位于 new-api `/console/pulse-ops`，通过同域 `/api/pulse/ops/overview` 访问本接口；new-api 从管理员会话派生用户及角色，并使用独立 `PULSE_ADMIN_HMAC_SECRET` 代签。Answer 角色不自动获得 Pulse 运营权限：新增 METAR 运行配置页仅在插件显式配对管理凭据后开放第 42 节的设置接口，不能据此修改本接口的周期、经济规则或账本。


## 41. 自动到账与付费证明安全边界

社区认证 BFF 已落地：Answer 原生认证与激活校验后，插件从真实会话读取本地身份，实时核验本地状态及保护绑定，使用独立 community-bff 密钥访问 `/v1/internal/me/{summary,rewards,rules,actions}`。公网 `/metar/api/pulse/*` 仅别名转发 Answer 插件，不能透传为 Pulse 原始 API。POST 固定同源 Origin、X-Metar-Request、严格JSON和Idempotency-Key；只允许 action_id，trigger_type由服务端固定pulse。summary不暴露内部身份/账本source，action不暴露随机值、配置内部字段或审计数据。查询结果no-store。

新奖池周期持久化 funding_policy=verified-paid-v1 和 ticket_threshold_milli，创建时与经济规则、奖项、loyalty预算、审计同事务写入。历史周期默认legacy，不能原地升级发奖或降回draft。Active后的核心周期配置、奖项与预算上限由数据库冻结，运行计数继续允许更新。产券使用周期固化门槛。API默认不允许新Action；Shadow状态也不能从社区扣券。已成功Action的跨周期恢复先于开关与周期校验。

new-api 新增本地付费资格账本与钱包结算凭证。首版只覆盖升级后的 Stripe/Creem/易支付真实支付回调入账，以及随后普通同步钱包的预扣、绝对金额结算和退款；使用稳定 request_id 与用户锁，新支付成功与资格入账同事务。历史余额来源保持未知、不回填资格；赠送、手动加额、普通/钱包兑换码、签到、邀请和 Pulse 奖励不增加付费资格。订阅、独立套餐令牌、异步任务、Realtime、强制预扣图像及其他未归因扣费路径暂不产券；不支持的扣费/转码/手工修改保守失效资格。该实现不依赖 Pulse 网络；上线须排空旧实例在途请求与旧余额 batch 后整体切换，不能混跑。

LOG_DB 最小事实为 `other.pulse_funding={version:1,status:"verified",paid_quota,non_paid_quota,unknown_quota,proof_ref}`，非负整数合计必须等于日志 quota。Pulse 只以 paid_quota 形成 QuotaDelta/贡献；同一 verified 凭证中的 non_paid_quota 和 unknown_quota 不计入贡献。凭证缺失、状态 unknown 或未支持的退款进入 manual_review；同步预扣失败退款在消费日志前完成，异步初次与后续日志暂不产券。proof_ref 与 Usage/Ledger/游标同事务使用 `paid_funding:{source_system}` 幂等记录永久占用，另一 log.id 重复携带同 proof 不可再次记贡献。老 Usage 和账本不重写；新周期服务层也拒绝无证明事件。付款追回冻结 new-api 新奖励资格，已发奖励保留原 Grant 审计，不自动重复或超额追扣。

Pulse使用事务预算预占；当余量不足最大单奖，暂停整个奖池以维持公开权重语义。new-api另以持久化锁和每日计数，在自己的事务中限制单笔、用户日、平台日毛发放额，固定Asia/Shanghai日界，撤销不返还当日限额。账户禁用/删除/支付风险冻结拒绝新Grant；现存同source_ref同payload先恢复，开关/限额不阻断重放。新奖励类型固定newapi_quota且不可转让。

结算与撤销权限分离：pulse-settlement只能grant/query；pulse-rollback只能query/rollback，独立密钥且禁止交给Worker。查询/撤销沿用服务主体+source_ref，不从浏览器派生受益人；grant仍必须签名主体等于请求user_id。余额不足时撤销明确拒绝，不能扣成负余额；Pulse保留原记录/预算等待人工审计。暂停新发奖后Query/Reconcile继续运行。`PULSE_ACTIONS_ENABLED` 与 `PULSE_BENEFIT_ENABLED` 默认 false，Shadow Mode 默认 true；Answer 插件缺少独立社区密钥时只关闭该 BFF，不阻断本地登录。代码实现与本地测试不代表生产已开放，完整部署步骤与限定支持范围见 `REWARDS_ROLLOUT.md`。

## 42. METAR 运行配置管理

`/admin/pulse` 通过同源 `/metar/api/admin/pulse/{settings,secret}` 访问 Answer 管理员 BFF。原生管理员认证之后仍需实时读取 Answer `user` 与 `user_role_rel`，核验唯一管理员角色、可用状态和邮箱激活；不依赖 new-api 绑定，不把普通用户或版主提升为 Pulse 管理员。插件须显式配置 `admin_hmac_secret` 配对 Pulse 的运营管理角色，不能复用用户社区 BFF/SSO/Profile/发奖密钥。浏览器没有直接 Pulse 地址/签名/actor 控制能力。

内部接口为 `GET/PUT /v1/internal/admin/settings` 和 `POST /v1/internal/admin/settings/secret`，只允许签名 `admin` Principal。管理 BFF 固定路径、拒绝 query token、限制请求/响应大小、严格 JSON 白名单并验证同源写请求；不转发 Answer token、浏览器指定的 Pulse 头或任意目标 URL。首次显式配对授予设置管理权限，不改变 Answer 的本地治理事实源。

新增 `pulse_runtime_config`、`pulse_runtime_role`、`pulse_runtime_secret` 与 `pulse_runtime_change`。数据库保存公共参数和角色加密密文，是网页覆盖配置的事实源；没有覆盖值的字段使用已登记的部署基线。Redis 不保存配置事实。单例行锁串行化角色登记、版本 CAS、幂等、设置和审计；同 actor+Idempotency-Key+相同规范请求返回第一次安全响应，改 payload/旧版本冲突。配置值、秘密明文、密文及指纹均不进入审计，审计只记录字段名称和安全状态；GET 不回显密钥。

API/Worker 分别持有独立卷中的 X25519 私钥，数据库仅登记公钥。配置密钥以临时 X25519 ECDH、HKDF-SHA256、AES-GCM 封装并绑定字段名/收件公钥；API 能封装提交的 Worker 发奖密钥，但不能解密已保存的 Worker 密钥。角色 SELECT 排除另一角色密文，运行时投影也删除另一角色的业务秘密。跨用途 current/previous 与随机种子通过内部指纹拒绝重复；随机种子不开放编辑，API/Worker 必须一致。首次生成配置加密私钥不修改任何已有业务 HMAC 或随机种子。

API 每次请求、Worker 每轮相关任务读取一个一致配置快照；缓存的路由仅在有效配置改变时重建，在途操作保留原快照。数据库/解密/校验失败时 fail closed，不使用旧快照继续放行；历史奖励、随机结果、Outbox 与 source_ref 均不因配置变化改写。财务工具使用 Worker 同一配置读取路径。新 API/Worker 均须完成迁移与升级，不能以旧版 Worker 的静态环境代替新配置。

网页仅管理运行开关、展示换算和对接密钥。Period 经济参数、Budget、随机种子、数据源连接与主计费仍保持原边界。Worker 首次登记把有效 new-api 目标固化到公共配置，登记后或出现任何 Grant 后，普通设置表单不可改变资金目标；更改 `.env` 也不会绕过已固化目标。不确定奖励的目标迁移必须经专门维护方案，不能用配置热更新切换资金事实源。

设置迁移为 `00012`。更新备份包括数据库、原部署配置及两个私钥卷；缺失原私钥且存在密文时拒绝启动/解密，不生成新业务密钥或清空密文自愈。同角色多实例共享原私钥和环境基线；API/Worker 之间不得共享私钥。恢复时数据库和密钥必须配套，具体步骤见 `METAR_ADMIN_SETTINGS.md`。

## 43. 正式版本与部署身份

可选站点构建补丁只影响本地镜像。论坛与 Pulse 按服务独立指定构建期只读输入和固定摘要，在各自的构建工作目录内按上下文应用变更并核对目标程序；公共构建不依赖站点文件。输入或成品校验失败时中止构建，不切换在用服务。此能力不改变身份、数据来源或账本语义。见[构建边界](../deploy/README.md#站点构建补丁)。

更新以同一 Compose 项目在用和已停止容器的扩展标签、绑定挂载及论坛附件卷为基线。切换前比对解析后的本机覆盖、输入摘要和候选镜像版本；已启用的扩展不能随配置遗漏而隐式退出。切换后复查容器和实际挂载。构建始终检查内置农场能力，无需将站点实现放进公共仓库。

博客重建前将已有静态目录移入 `.data/static-builds/` 保留原 inode 与内容，运行中的网关可继续读取旧版本；构建失败不删除仍可能被挂载的静态目录。新产物与服务准备好后，升级脚本重建网关并检查可读性和健康状态。旧静态目录只能在确认没有容器使用后清理，不能因下一次构建或失败自动删除。

`VERSION`、Git 标签、Release 清单及三个运行镜像的版本/提交共同确定部署身份。标签发布先复用完整 CI，再从指定提交构建并下载校验全部附件，最后公开 Release；发布流程不接触生产凭据。指定版本升级必须核对已发布清单、快进到完全相同的提交、备份数据库及两个私钥卷，并在健康检查后验证 API、Worker、Forum 的实际镜像身份。失败不自动回滚数据库或轮换密钥；运行配置与业务状态不随版本发布改变。流程与恢复要求见 `RELEASE.md`。


## 44. 社区普通路径与讨论列表

所有静态入口在主脚本运行前输出匿名页头、内容骨架及手机导航（公共旧侧栏已移除）；构建和运行时共用内容骨架模板，沿用 Python 构建，不增加服务器 Node 依赖。骨架不含身份、权限或业务数值，公开 SEO 正文在无脚本回退中保留。脚本失败或长时间未加载完成时提供重新加载与原生社区入口。

历史恢复只允许已完成、同一 URL（含筛选/分页）、同一语言与会话的公开页面保留当前 DOM，再后台更新；会话一致性仅在当前文档内比较，不新建持久 Token/HTML 存储。更新失败保留内容并明确提示其尚未更新、允许重试；更新不抢焦点、不主动滚到页首。私人、管理、绑定、Pulse 与服务状态页不保留旧页面作为当前结果，仍重新校验身份和加载实时数据。

METAR 使用 History 路由；社区首页 `/` 与 `/latest` 共用讨论列表，精确 `/questions`、`/discover` 返回相同壳层并用 replaceState 规范到 `/latest`，保留 query/fragment。避免反向 HTTP 重定向与旧版本永久重定向缓存形成循环。旧 `/#/…` 与 `/questions#/…` 书签只恢复已登记的壳层地址；普通回答锚点、外站地址及敏感回调不接管。壳层站内导航使用 pushState，原生路径使用文档导航；浏览器前进后退重新读取当前路径。只拦截带内部路由标记的同源普通点击，修饰键、新窗口、下载和原生 Answer 链接保留浏览器行为。

公开内容与身份查询并行，受保护页面等待身份快照完成；身份失败保留公开浏览并对私人入口失败关闭。公开问题列表、标签、搜索允许当前文档内存中最多 24 项、15 秒的短暂复用与同请求合并，按 Answer token 和语言隔离；身份变化、主动刷新、主动搜索和 bfcache 恢复清理，失败不缓存。身份、绑定、权限、个人信息、通知、成长、Pulse 和管理接口不进入此缓存，服务状态始终执行实时查询。缓存只是 Answer 响应的短期浏览加速，不构成新的内容或财务事实源。讨论流首次读取 50 条，随后用 page_size=10 从第 6 页起逐批追加，按字符串 ID 去重，不新增后端查询或内容事实源。整页缓存恢复且 URL、语言、会话相同时保留已加载讨论 DOM；冷恢复重新读取首批及所需后续批次。站内切页复用导航，滚动位置与讨论流加载进度（URL、语言、下一批页码，不含内容和凭据）仅写入本页面的 history state；迟到响应不替换新页面，也不重置其滚动。

Nginx 只对白名单中的壳层页面返回静态首页，不使用全站 SPA fallback。原生 `/questions/ask`、`/questions/:id`、`/notifications`、`/users/*`、`/answer/*`、SSO callback、博客与静态资源仍归各自处理器。壳层收藏与通知使用 `/me/bookmarks`、`/me/notifications`，避免与原生路径相互覆盖。缺少静态构建仍返回 404；认证、Cookie 过滤、HMAC 签名、CSP 和同源写保护不因路由改变而放宽。

讨论行只投影 Answer 返回的标题、标签、作者、最近参与者、回答数、浏览量和活动时间。筛选与分页读取由 Answer API 完成，讨论列表用连续滚动替代页码控件，不推断未读数或伪造参与者；没有内容、错误与访客状态仍显式展示。首页移除介绍统计卡和右侧推荐卡，不更改帖子、绑定、奖励或账本。

类别的事实源为 Answer 撰写设置的 `recommend_tags`，标签与申请帖仍由 Answer 持有，不新增 Pulse 分类或审批表。`/topics` 展示实际推荐标签；空目录只展示待初始化的起步预览，不提供伪造可用的类别链接。`/admin/taxonomy` 仅向已激活管理员提供初始化，创建标签及写设置仍经原生 API 权限校验。写前读现状、保留既有条目与其他设置、检测并发漂移、写后读回核实；未知写入结果不自动重试，重新执行先查询。原生设置缺少 CAS，管理员需避免并发修改。类别筛选失败不阻断讨论读取。新增申请使用原生发帖预填模板和反馈帖人工审核；普通标签、申请帖和审核回复均不产生 Pulse 权益或改变绑定边界。详细操作见 `COMMUNITY.md` 第 3.4 节。

路由归属唯一配置为 `metar-frontend/shared/routes.json`，生成 METAR/Answer 两端路由策略与 Nginx 白名单；`make test-community` 拒绝未同步产物。Answer 插件在原生 History 导航提交后识别 METAR 页面，并用完整页面加载接入其处理器（社区入口规范到 `/latest`）。同样覆盖登录回跳、前进后退与 bfcache 恢复；不拦截提交前的点击，不绕过编辑器未保存提醒，不修改原生 history state，不接管 API、callback、发帖及尚未迁移的账号页面。query/fragment 随跳转保留，重载使用 replace 避免添加无用历史项。

社区、Answer 插件和 VitePress 共用 `shared/theme-tokens.css` 配色与 `_metar_theme` 浏览器偏好。原生页头扩展只提供品牌、导航与主题控件，保留原生页面、表单、权限菜单和编辑器；该层不写用户/站点配置、不创建会话，也不改变 API 或内容事实源。视觉一致与功能迁移分别验收，不通过重定向隐藏尚未覆盖的原生能力。

## 45. 搜索抓取与公开内容投影

公开静态入口构建基础 HTML；Answer 仍是问答可见性与正文事实源，原生详情 SSR、canonical 和动态 sitemap 不被静态快照替代。壳层详情通过 canonical 指向原生帖子，网页错误标记 noindex。站点入口与博客 sitemap 分开生成并由 robots 声明，博客未知地址返回 404。网关按原始请求地址给个人、通知、绑定、管理、奖励和 API 路由加 noindex，不能在 try_files 改写 URI 后误判。认证、Cookie/HMAC 边界和私有数据权限保持不变；不向爬虫绕过权限，不依赖 User-Agent 区分内容。

robots 精确允许公开渲染依赖：问题/回答/标签列表和问题详情，以及类别目录、标签介绍与共享导航使用的 Answer `siteinfo`、`tag`、`tags` 匿名 GET。只匹配端点本身和查询串，子路径与账户、管理、权益接口继续禁止抓取；API 响应本身仍 noindex，写权限由 Answer 认证维持。公开 `/topics` 和 `/topics?view=tags` 不能因遗漏这些依赖而渲染成错误页；验收需覆盖 robots 约束下的实际请求与渲染终态，不能只验证原始 HTML。

## 46. 统一入口与本地注册适配

内容互动、登录注册、密码找回、资料设置和社区管理继续复用 Answer 原生页面，静态壳层的旧入口只做同源导航交接。公开资料与当前会话的私人入口分开，不接受 URL 中的 user_id 作为可信身份。插件对 Answer 1.7.1 UserCenter 注册 URL 的前端适配仅在 Meta Pulse 启用且本地账号模式开启时生效；不改后端注册开关、验证、身份、角色或会话。此兼容层不得推广为绕过原生权限守卫的通用重定向机制。


### 管理员网页创建经济周期（v0.2.13—v0.2.16 历史方案）

METAR `/admin/pulse` 提供贡献倍率、每张券贡献度与完整奖池的创建表单。浏览器仅访问固定同源 `/metar/api/admin/pulse/periods`（GET / PUT），经 Answer admin session、正常/激活/管理员身份实时复核和同源校验，再由独立 admin 签名调用 Pulse `/v1/internal/admin/periods`；actor 来自签名身份，禁止浏览器声明。新周期固定 10 天、Asia/Shanghai、verified-paid-v1，创建即冻结；不提供编辑已启用周期的接口，也不变更运行/发奖开关。

网页创建复用 `PeriodCreateService`，`period_create:{actor_type}:{actor_id}` + Idempotency-Key 对规范化完整命令做 SHA-256：同 key 同内容返回首次结果，不同内容冲突。Period、Economics、Reward Definition、Budget、Audit 和幂等响应在同一事务提交。CLI 与网页创建均先锁定 `pulse_idempotency` 的永久 `period_create_lock/global` 行后检查周期重叠，防止不同 key 并发创建相交时间段；此行仅作为数据库事务互斥，不作为账本事实。创建审计包含规则倍率、门槛、奖池、预算、操作者、原因与请求编号。失败回滚，响应丢失复用原 key 恢复；无历史账本重写。

## 社区经验（EXP）事实边界

社区成长由 Answer 插件独立维护，详见 [COMMUNITY_EXPERIENCE.md](COMMUNITY_EXPERIENCE.md)。Answer 本地账号是唯一社区身份；EXP 不产生 Pulse contribution/ticket/new-api 余额，不替代 Answer reputation 或治理角色。等级阈值为 0/150/600/1750/4500/10000/22500/45000/90000。

Answer 库中的 `metar_exp_ledger` 是 EXP 事实源、`metar_exp_account` 是快照；事件、规则版本、通知、采集游标和审计存于插件自有表。每次加减与事件状态、账户快照、升级通知在一个 MySQL 事务内提交，账户行锁串行化并发额度检查。历史仅追加，撤销采用负流水；每日限额按正向原始流水累计，不被撤销返还。

幂等身份：签到 `user+Asia/Shanghai日期`，问题/回答/采纳 `kind+object`，点赞 `object+actor`，精选 `object`，脉冲经验 `grant_id`；管理员请求 `actor+request_key`，同 key 不同 payload 冲突。撤销墓碑禁止迟到成功响应恢复奖励。来源记录在首次采集时冻结规则，后续版本变更不能增加该来源奖励。

经验路由使用 Answer 官方认证组，从服务器会话读取本人身份，禁止 query token、客户端指定领取身份或金额；写请求校验同源。成长管理额外实时读取本地角色和账号状态。公开投影仅含等级与装扮，不暴露本人账本。经验池独立初始化和降级，Pulse 或 EXP 故障不得阻断论坛本地功能。签到 UI 位于 `/me` 资料卡右上角与 `/pulse`，未绑定成员须先绑定，绑定成员正常签到后只读轮询 tasks，确认交付后刷新权威抽奖资格，不在浏览器预加券数。tasks.checked_in 来自当前自然日的 EXP 签到事实；checkin_ineligible_reason 只读说明 before_binding / before_start / not_scheduled，签到完成与赠券资格分开，既不补发历史券也不重写事件。

### Pulse → Answer 经验奖励交付

新增非货币奖项与独立预算类型 `community_exp`，不改动 contribution 的产生条件；券来源包含后续授权的社区赠券。额度奖项继续使用 loyalty 预算和 new-api Benefit 结算；经验预算不参与金额合计。抽奖按固定顺序锁定 loyalty、community_exp 预算，任一启用奖项所属预算不足以覆盖其最大单次金额时拒绝抽奖，不改变冻结的随机分布。

复用每个 grant 唯一的 settlement outbox，但经验使用 `community_pending → community_delivered` 状态，额度 Worker 不领取；Shadow Mode 仍为 shadow，不交付经验。GET `/v1/internal/me/experience` 和 POST `/v1/internal/me/experience/ack` 仅允许独立 community-bff 角色，身份来自验签 principal。查询返回至多 20 条未确认交付，不用自增 ID 游标，以免跳过晚提交的事务。

Answer 验证受保护的一对一绑定后，先提交 EXP 账本，再 ACK。ACK 在 Pulse 同一事务内锁 grant、outbox、预算，把 pending grant 置 settled、预留转已发、outbox 置 delivered；所有状态读取为锁定当前读，重复确认不重复结算。丢响应和进程退出由下次本人访问重试相同 grant 恢复，经验事实仍在 Answer。单次请求最多三批，成长页限时两秒；Pulse 不可用不阻断本地经验。

独立 admin 角色 POST `/v1/internal/admin/experience/reverse`，幂等范围 `experience_reverse:actor`，同 key 同 payload 返回原结果，不同 payload 冲突。只对 community_exp 允许 pending/settled → reversed；同事务释放对应 EXP 预算、重置待交付、追加审计。Answer 下次同步追加 reversal 或墓碑，再确认 reversed，迟到的 pending ACK 冲突。该流程不返券、不调用 new-api 撤销接口，不保证离线账号即时扣回。

无需新增 Pulse 表；仅扩展既有奖项/预算类型和 outbox 状态。升级需同时更新 Pulse API/Worker、Answer 插件与静态资源；启用经验奖池后不可把 API/Worker 回退到不认识经验类型的旧版，需先暂停新抽奖并清理待交付，再执行经过验证的整体回退。

## 部署备份生命周期

Git 工作区可能早于服务完成快进。更新器在同一锁内以固定目标提交对照 Compose 运行容器的镜像版本；只允许已确认的祖先版本触发同提交全量补建。Git 目录内的原子检查点仅约束未完成阶段与一次补建预算，不替代镜像检查或备份状态。无法确认、局部更新、重复失败或切换后的验收未完成不得自动扩大发布范围。补建、跨失败版本更新与显式重建须刷新配套静态资源；最终按运行容器、站点扩展及网关实际可读文件验收。见[更新状态说明](../deploy/README.md#同提交不等于已部署)。

`deploy/update.sh` 的 Git flock 覆盖备份、更新、健康/版本与可选摄入验收及保留清理。固定 `.data/deploy-backups` 内的备份使用本地 schema 1 状态：创建为 running，正常失败为 failed，全部验收通过后原子发布 success；未知与旧版无状态始终保护。成功历史备份进入数量筛选，默认 1（0 禁用）；早于最近安全成功基线的 failed/遗留 running 一并回收，之后的新失败/中断现场保留到后续更新成功，当前备份始终保留作为更新前回滚基线，`.keep` 保护额外恢复点。清理失败单独报告，不改变已通过验收的部署结果；不自动回滚数据库或密钥。预览与单独 prune 复用同一筛选规则和更新锁，prune 不伪造成功状态；链接、越界和不安全文件类型不进入删除路径。这是本地运维元数据，不是业务账本或生产版本健康的替代证据。

## 首页站务公告

公告使用 Answer 现有问题、标签关系及原生置顶标记，不额外维护公告表。首次迁移与新公告公开发布共用选择条件：有效的 `announcement` 关系、可见且已发布、原作者为已激活且角色唯一的论坛管理员。并发发布在标签行上串行，按创建时间和数值 ID 取最新，单事务切换该标签下的置顶标记；非公告置顶、内容、回复与阅读数据不变。已发布帖子不因置顶交接失败而重新提交。首页活跃与最新列表在数据库分页前排序，横条直接引用同一批数据。手动撤下后不按访问触发回写。

## 首页成员公共聊天室

大厅是 Answer 聊天库内唯一 `kind=lobby`、保留键为 `site:lobby` 的独立房间。插件在原有建表锁内幂等创建，不转换已有私聊或群，不创建全站成员行。只有固定逻辑地址允许在实时账号检查后读取全量大厅历史（每页至多 50 条）及发送、撤回、举报；任何数字房间号仍须通过私有成员校验。成员管理、私信未读和容量统计均不包含大厅。全站成员均可浏览大厅，不代表匿名可读，不能把消息投影到公开列表、缓存或搜索索引。

大厅共用下述 actor、会话锁、消息版本、幂等回执、举报与审核链路。`metar_chat_lobby_activity` 每位发言者仅保留最近一次发言时间，与消息同事务写入，用于两秒发言间隔和十分钟去重发言人数，不跟踪浏览者在线状态。大厅普通更新不逐个写成员未读。客户端仅将折叠偏好持久化；收起、后台或离开页面停止轮询，身份失效清除消息。首页聊天故障不阻断帖子、公告或广告。

### 帖子关联与提醒

`metar_chat_topic` 以大厅 `(room_id,seq)` 唯一关联 Answer 问题和可选回复目标，正文不复制。发送事务检查可见问题、同房间有效父消息及一致的帖号；普通大厅消息无关联，私聊不能使用这些字段。`metar_chat_topic_import` 首次初始化固定旧消息上界，成员读取关联时每次至多检查 500 个旧序号，严格识别旧版附件，推进断点，不补发通知。计数、详情、提醒均过滤隐藏问题和已移除消息，增量保留撤回信号。关联只在成员请求内返回，每批至多 50 帖；公开列表单独聚合当前可见的评论，聊天不进入列表缓存、SEO 或搜索索引。

`metar_chat_topic_notice` 只记首次分享、关联回复及有限的明确提及对应的接收人，不保存聊天正文。`metar_chat_topic_watch` 记录订阅起点，`metar_chat_topic_read` 按账号和帖子（0 为全部）保存单调已读序号。读取时与订阅合并、排除本人、屏蔽及已失效内容，每帖一条，优先定位直接回复和提及。与 Answer 收件箱分别读取、标记和容错，不改私信、成就或奖励。回答整理在浏览器中显式审阅后才追加至 Answer 编辑器，沿用草稿、审核、公开发布与采纳，不新增代发入口。

## 社区移动客户端与可选设备提醒（2026-12-28）

[Flutter 客户端](../mobile/README.md)与社区网页并列。Answer 仍是身份、权限、内容与未读事实源，App 不是登录代理。API 仅访问固定 HTTPS 源，不跟随重定向，不自动重放写请求；登录切换使旧请求失效。系统分享、浏览器与原生人机验证页不接收会话。来自网站或通知的定位信息只作提示，必须重新按当前账号读帖、会话或收件箱。

移动签到与 Pulse 复用现有本人访问与绑定校验。资格、签到回执、券和抽奖结果仍取自社区和 Pulse，App 不参与核算或发放。页面共用随账号销毁的内存状态；仅未确认的抽奖意图按账号写入系统安全存储。自动恢复只查询结果，不确定时阻止新抽奖；继续原操作需要本人再次确认。该能力不可用不阻塞登录、看帖或聊天。

会话和按账号隔离的编辑草稿进入平台安全存储；手动离线副本只复制当时可见的公开帖和匹配的公开回答白名单字段，不镜像成员聊天或治理信息。断网仅允许本机阅读，不凭本机快照恢复成员身份。兴趣推荐、聊天关键词筛选、提取原句及主动发起的端侧模型处理在设备上完成。聊天摘要公开前仍须复核有效性、人工审阅并走原有回答发布流程。上传产生公开链接，私聊与群聊不接入该上传能力。

前台分别读取原生收件箱、会话与邀请、相关聊天提醒。按来源比较变化，单项不可用不抹掉上次成功值；首次读取不弹历史积压。切换页面不推进全部已读。后台系统提示由 [mobilepush](../services/forum-plugin/user-center-pulse/mobilepush/) 选择性发送，默认不启动，无启动时外部依赖。配置有效后使用独立的两连接池与后台任务，不加入登录、发帖或聊天写事务。设备注册由已激活本人授权；独立表按用户串行化、记录幂等回执、存放加密的设备令牌和分流游标。注册有效期 30 天，可续期、轮换或注销；新启用从当前末尾起算。系统推送的权限与会话权限互不替代。

后台仅在有有效设备时读取近期合格的未读互动和仍有权限的私聊、群聊末条消息。按设备和来源先占用游标，再在事务外请求推送服务；合并同源提示，用北京时间判断免打扰。只传固定文案、类别和必要定位编号，不传正文、标题、账号或昵称。明确可重试失败有退避和次数限制，无效令牌清理；接受极端情况下丢失提示，不保证送达或去重到手机，不改站内已读状态。大厅订阅未读只来自原有按帖索引。服务端秘密只属于受控运行环境。

[注销申请](../services/forum-plugin/user-center-pulse/chat/closure_request.go)使用既有聊天事务、屏蔽、配额和幂等回执。服务端确定有效管理员，不接受客户端指定收件人或自定义申请正文。`metar_chat_closure_request` 只按申请人记最近成功时间，24 小时限一次；无可用收件人不记成功。它不是删除任务或管理授权，不改变账号、内容或其他系统的身份关系。

## 社区私聊数据边界（v0.2.52）

聊天属于 Answer 社区域。现有 user-center-pulse 插件中的独立 `chat` 包使用 Answer MySQL 的 `metar_chat_room/member/message/request/limit/block/report` 表；会话、成员、消息序号、历史可见边界和未读计数是事务内数据，包含在 Answer 备份边界内。独立连接池最多 4 个连接，通过具备建表权限的现有 `FORUM_BINDING_GUARD_DSN` 懒初始化；不读取 Pulse/new-api 账号、资金、券或奖励，不能产生 EXP、贡献值或内容奖励。

身份只能来自官方 Answer 已认证路由及精确会话主体，所有查询/写入重新读取 Answer 账号激活/封禁状态，读消息还须校验实时成员资格。群邀请只有确认后成为 active，加入/重入将 `since_seq` 设置为当前尾序号之后；移出/退出后不能读取旧消息。屏蔽约束在私聊发送和邀请时双向检查。消息正文仅作为纯文本渲染，不进入公开投影、页面快照缓存、站点地图或 SEO 内容。聊天 API 为 no-store，`/chat` 与 `/admin/chat` 为 noindex。

所有写入通过同源 JSON、`X-Metar-Request`、Answer Authorization 与 actor + Idempotency-Key 校验。actor 锁串行化限额与回执；room 锁串行化消息、成员与 read 游标；同 key 同 payload 返回首次结果，同 key 不同 payload 为 conflict。已撤销成员的旧请求不能恢复访问。消息与结果回执在同一 MySQL 事务提交，响应丢失后重试原 key，不重新创建消息。死锁有限重试，不依赖进程锁或 Redis。read 游标只能前进且不能超过当前尾序号；发送本身不自动确认未展示的消息。

房间级 version 为消息新增和撤回/审核移除提供增量游标，撤回旧消息也会出现在后续变化中；分页最多 50 条，客户端只在可见且滚到底部时确认已读。会话总数有限，列表读取联表获取对方公开资料，避免按会话重复查询；后台标签停止轮询、失败退避。正文、历史和回执不写入浏览器持久缓存。

举报事务存储单条被举报内容的快照；管理员路由及服务层均重新核验当前 Answer role，管理员只能读取待处理快照并移除/驳回，不能借治理权限读取未参与的会话。处理说明、操作者和时间保留审计。解散群组不删除历史，在同一事务取消 pending 邀请；成员可离开已解散群组，原群主不再需要转让。旧 closed 房间的邀请不计入成员容量，避免不可操作的邀请占用名额。退出只撤销该成员访问，其他成员历史不受影响。撤回清空原消息正文但不覆盖已生成的举报证据。当前不自动删除历史、回执或审计，限额控制写入速率而不是永久容量上限。

## 社区成员草稿与活动边界

- 草稿正文只保存在浏览器的账号命名空间，以可信会话返回的 Answer 稳定账号 ID 区分本机数据；它不是服务端身份声明或权限凭据。原生编辑器和社区列表共用存储适配器，保留 Answer 写入、发布与退出提醒。草稿限制、冲突检测及显式旧数据导入属于客户端恢复策略，不改变内容事实源。
- 活动公告与报名由论坛插件在 Answer MySQL 中维护 `metar_event`、`metar_event_member`、`metar_event_request`、`metar_event_actor`。Pulse 与 new-api 不参与读取、发布或报名，也不因此授予奖励。
- 公告公开；本人报名读取与变更依赖 Answer 会话及实时正常/激活状态，发布、编辑、取消和名单查询需实时管理员角色。身份不从浏览器 JSON 接收；写入保留同源保护、严格 JSON、体积限制和每分钟操作上限。
- 事务先锁账号再锁活动，名额快照与报名记录、原请求回执一起提交。账号锁行独立初始化，避免满员拒绝回滚时重复争抢空索引间隙；死锁执行有界重试。同用户同 Idempotency-Key 同 payload 返回原回执，改 payload 冲突；回执重放仍先复核账号/管理员权限。
- 活动使用 published → cancelled 状态，结束状态由时间派生；取消不删除已有报名，报名者仍可主动撤回。修改使用版本号，容量不能低于已报名人数。所有这些数据纳入现有 Answer 数据库备份；Redis不保存事实数据。


## 社区外链图片导入边界

公共上传 `/answer/api/v1/file` 的网关请求体上限为 11 MiB（仅此精确路径），容纳单个 10 MiB 文件和 multipart 开销。认证头、Cookie allowlist 与身份头剥离规则与原生 API 一致。文件大小、格式与 Storage 事实仍由 Answer 校验。其他写接口不放宽。

Answer 官方 editor 插件在帖子/回答的编辑上下文中识别图片，经过认证的同源 POST `/answer/api/v1/metar/images/fetch` 下载光栅字节，再调用原生 `/answer/api/v1/file` 保存；只有上传成功才修改当前编辑器正文。插件不保存帖子、不直接写附件或文件记录；Answer 仍拥有发布、内容、文件、权限、Storage 和孤儿清理事实。原生本地账号即可使用，不需要 new-api 绑定。

下载接口使用 Answer 服务端会话主体并重新查询 `user.status/mail_status`；浏览器不能指定身份。拒绝 URL 查询参数、非同源写入、非 HTTPS/非标准端口、带凭据 URL、内网及保留地址。每次 DNS 查询验证所有结果，连接固定到已验证 IP；重定向重新执行 URL 和 DNS 校验，禁止环境代理与凭据/Referer 转发。有限大小、像素、时间、单账号与进程并发/速率保护控制资源；进程内限流不声称是多实例全局配额。下载 API no-store，不作为公开 GET 代理。

浏览器只在当前编辑器内保留短期任务和成功映射，上传响应不确定时原文不改写，重试可能留下由 Answer 清理的孤儿文件；不承诺文件级 exactly-once。发布等待正在导入的任务结束；失败可重试或保留原外链。部署不重写既有帖子，打开编辑器后发生的替换仍须原生提交才成为正文事实。


## 社区任务赠券边界（2026-11-06）

用户明确授权在原真实付费产券之外增加限额社区赠券。一般内容奖励、社区经营、活动报名、EXP 均不产生 contribution；此新增例外仅允许收到评论、主动评论/点赞和签到产生 `ticket_bonus`，互动日上限分别为 2、3；签到仅北京时间周一、周五各 3 张，每周共 6 张。未绑定与绑定前事件不补发，资格来自 Answer 的真实记录和受保护绑定，不来自浏览器计数。

Answer 插件的 `communitytickets` 维护 `metar_ticket_config/cursor/source/day/outbox`：冻结上线起点、四类来源游标、永久来源去重、用户自然日事务锁及赠券回执。按 Answer v1.7.1 的 comment/answer/activity 与现有 metar_exp_event 签到读取；公开可用内容、账号状态、绑定时间和自互动排除在服务端校验。只存来源 ID 与计数所需元数据，不复制正文。点赞按操作者与对象永久去重，评论按原始内容 ID 去重。日计数以 Asia/Shanghai 计算，分项取整，不跨日携带余数；新门槛只统计当前有效来源。已生成回执不因撤赞删帖返还当日名额或重新生成。

首次游标起点先通过独立只读 SELECT 取得，再写插件游标；禁止 INSERT SELECT 读取来源表以免 Repeatable Read 下加共享锁，已有游标不重新扫描。每个来源、日资格和 outbox 在一个 Answer 事务内提交；游标在处理成功后推进，重放来源不会重复生成资格。采集依赖绑定约束 Ready，通过数据库命名锁串行化实例；日行锁和唯一键保护并发。后台与签到/发帖请求分离，持久 outbox 不依赖在线页面。待发记录按持久重试时间公平轮转，单用户禁用不会永久阻塞其他用户。Answer 全库备份覆盖这些表。

`POST /v1/internal/me/community-tickets` 只允许 community-bff；签名身份派生受益人，JSON 只允许 day/category/ordinal。Forum 每次交付重新验证活跃账号和一对一绑定，必须与原 outbox 的 external_id 相同。Pulse 固定有限编号空间 `(user,上海日期,类别,日序号)`，禁止任意数量；同一编号只生成一条 `ticket_bonus` Ledger、Account 增量、发行批次、Audit 和持久响应，同一 Pulse 事务提交。失败/丢响应用原编号继续，跨日和规则更新返回首次结果。前端只读 `/metar/api/pulse/tasks`，不代理这个内部写接口。

新发券与规则发布、Action 共用 `period_create_lock`，然后锁用户券账户，首次选择当前持续规则及其有效天数。奖金券沿用当前奖池与预算，发行批次从实际 Pulse 入账时间计龄，抽奖使用当前最新规则。`ticket_bonus` 不进入 `PendingContribution` 的已铸券扣减，不改 Usage Stat 的付费 entitlement、不产生 Usage/Contribution/Reward；真正抽奖才预留预算并创建 Grant/Outbox。回退到不认识该账本操作的版本前必须暂停新操作并制定兼容方案，不能删除历史账本或重新发券。


## 管理员手动赠券（2026-11-09）

用户授权管理员在 `/admin/users` 每行三点菜单「赠送抽奖券」手动发券，用于验证规则或运营补偿。浏览器只提交 Answer 用户名、数量（1–100）和原因，并为一次提交生成 Idempotency-Key；Forum 插件复核实时管理员身份，按用户名查 Answer 账号，再经 `CommunityIdentity` 校验活跃状态与一对一绑定得到 new-api 用户 ID，未绑定返回 `binding_required`。插件以独立 admin HMAC 调用 `POST /v1/internal/admin/tickets/grant`，幂等键按管理员加前缀。

Pulse 在同一事务内锁 `period_create_lock`、幂等回执（`admin_ticket_grant`，payload 含操作人/用户/数量/原因，同键不同内容冲突）、当前持续规则、用户券锁，追加一条 `ticket_bonus` 账本分录（`source_type=admin_ticket_grant`）、铸造一个 `issued=count` 的券批次并写 `pulse_audit_log`。有效期按当前规则天数从发放时起算；不受社区任务日限，不产生 contribution，不改 new-api 余额。撤回只能追加负向调整，不改写历史。

## Vibe Coding 集市数据与体验边界（2026-11-07）

项目展示新增可选 4:3 游玩封面，审核通过且可用才从封面直达；后台可预填 Token 农场，仍走原帖所有权检查和现有审核流程。介绍卡兼容旧数据。 play 类型的本站豁免仅针对固定的农场顶层导航，不适用于嵌入。

集市复用 Answer 身份、原生帖子正文、评论/回答、点赞、收藏及内容治理。`marketplace` 插件包仅在 Answer MySQL 中新增 `metar_market_item/actor/request/audit`；不访问 Pulse/new-api 的账本、余额或模型请求。投稿者先用原生编辑器发布介绍，再将本人帖子关联为集市草稿或提交审核；原帖按 Answer 原有可见性发布，集市草稿/待审核元数据仅本人和管理员可读。每个原帖最多一条收录，项目与想法类型及原帖 ID 不可变，想法的实现通过新项目反向关联，不转移作者身份。

Item 的 `entry_json` 保存当前投稿，`live_json` 保存审核通过的运行元数据。状态为 `draft → pending_review → published`，审核可退回 `changes_requested`，作者/管理员可设为 `archived`。已发布作品只能提交更新审核，待审版本不能原地修改；新审核通过前继续按旧 `live_json` 展示 GitHub/Demo、费用和作者关系。下架清空 live 快照。每次公开查询联查 Answer 的帖子归属、status/show 和作者激活/封禁状态；原生正文编辑不改变已审核运行地址。

写入只接受 Answer Authorization 会话与实时账号状态；管理员另走 `/answer/admin/api/metar/marketplace/admin/*` 并查当前角色。拒绝客户端 user_id、跨源写、重复/未知 JSON 字段和非法 HTTPS/GitHub 地址。用户 + Idempotency-Key 识别规范化命令，同 key 同 payload 恢复首次结果，不同 payload 返回冲突；actor 行锁串行化本人写入、版本检查、日/分钟限流、元数据、审计和响应回执在同一 MySQL 事务内提交。HTTP 响应丢失复用原 key；浏览器按账号暂存原请求，无可靠站点存储则不发送新写入。事务回滚不得留下半条元数据/回执。

站内体验只主动加载服务端审核的外部 HTTPS Demo，iframe 使用 `sandbox="allow-scripts allow-forms"`、no-referrer，禁用相机、麦克风、定位、支付和剪贴板写权限；不授予 same-origin、顶层导航、弹窗或下载。METAR 不向 iframe 传递论坛会话、Authorization、API Key 或余额授权。外站自身 Cookie 策略由浏览器决定。加载事件不能证明调用成功，拒绝嵌入始终可外站打开；更高权限应用应使用外站演示。壳层 CSP 仅新增 HTTPS frame-src，其他脚本、连接与表单来源约束保持。

集市浏览、投稿、收藏、运行及关联不创建 Contribution/Ticket/Reward；关联原帖的有效互动仅按现有社区任务采集一次。建表在独立 Answer pool 的首次使用中加锁执行，失败只影响集市；表随现有论坛数据库备份。部署仍经 `deploy/update.sh` 的备份、构建、迁移与健康检查，不修改 new-api。

## Claude 环境工具隐私与外部请求边界

`/tools/network` 在浏览器本地计算六项环境特征参考分，不识别用户国籍，不产生账户风控事实，也不写入 Answer/Pulse/Intel 数据或经济账本。Canvas 只测字体宽度，Emoji 风格来自 UA 启发式；缺失信号使结果标为不完整。页面不采集 Claude 账号、API Key、Cookie、对话或终端环境变量。

社区出口仍由 nginx `/metar/api/tools/ip` 直接返回访问源地址。用户点击扫描后才由浏览器向 `https://claude.com/cdn-cgi/trace`、`https://claude.ai/cdn-cgi/trace` 发起无凭据、无 referrer 的请求，并使用 `stun.cloudflare.com` 收集 WebRTC 地址。环境特征不持久化或上报；DNS 探测标识和递归 IP 在独立服务临时保留；这些网络目标会看到请求源 IP。首页及 History 壳层 CSP 的 connect-src 仅额外允许两个固定 trace 路径及 *.dnsprobe.metarhub.com，以支持 SPA 导航；不开放通配第三方域名、内联脚本或服务端代理。离开工具页会取消未完成探测。

CORS、超时与无效响应显示未知，不能借社区出口冒充 Claude 出口；WebRTC 无候选或缺少基准不能视为安全。DNS 使用独立可选 services/dnsprobe 权威服务，随机域名与独立回读凭据隔离，浏览器触发 A/AAAA/HTTPS 查询后轮询递归出口；只返回 IP，不猜测地区或作安全判定。默认不启动，公网 NS 委派及 UDP/TCP 53 必须单独验收，见 [部署说明](DNS_PROBE.md)。结果无数据库，仅在内存保留最多 90 秒并每秒清理；不记录查询日志，不读取论坛 Cookie/Authorization，不提供区外递归。参考文献的 Unicode 隐写主张与本页可观测结果分开呈现，未验证的客户端行为不当作事实。

## 社区注册人机验证（2026-11-09）

forum 编入独立 `metar_turnstile` Captcha 插件，复用 Answer 注册 API、原生表单与 email action。管理员配置并启用后，匿名注册必须提交 Cloudflare Turnstile token，后端固定 Siteverify 校验 success、允许域名和 `answer_captcha` action，错误、超时或缺配置时拒绝。token 的单次使用及有效期由 Cloudflare 验证，服务端不缓存成功结果；公开配置只返回 Site Key 和 action，Secret Key 保留在 Answer 管理配置。浏览器成功回调不能作为服务端可信证据。

验证码启用范围沿用 Answer：email action 每次验证，普通登录及其他写操作保留原生阈值，管理员权限例外沿用上游。禁用插件恢复 Answer 无验证码策略；发布不代表已启用，必须按[启用与验收](../services/forum-plugin/captcha-turnstile/README.md)完成域名密钥配置和生产验收。Cloudflare 故障仅拒绝需要验证的操作，不成为 Pulse、资金或普通浏览的依赖。

## 模型情报原始评分（2026-11-10）

Intel 的来源观测为评分事实，快照仅用于查询。当前 `source-v3` 读取 LLM Stats `/v1/rankings` 的 `conservative_rating`，不再从评测做 min-max 或加权合成；general 对应综合分，agents 对应 Agent，每分类最多 50 名。单项原始 score 使用 raw- 标识追加，不改写旧百分比观测。API、worker 与离线重算统一使用新版本，不回退历史 v1。独立服务边界不变，详见 [模型情报](MODEL_INTEL.md)。

2026-11-10 生产修复：分类 general/reasoning/code/agents 经真实 API 验证，直接采用 conservative_rating；top_scores 不再用于评分。升级缺少 source-v3 快照时先同步，随后只读取最新排名批次；榜单展示 API 前 50 名限制。

### 管理员用户统计（2026-11-10）

用户管理复用现有 Answer 管理员列表及受保护的批量绑定接口，社区互动计数直接读 Answer，券历史累计/剩余/消费/清零撤销量与已到账抽奖奖励经独立 admin HMAC 的 `POST /v1/internal/admin/tickets/statistics` 批量读取 Pulse 券账本与 Reward Grant 投影，最多 100 人。奖励只包含 pulse/settled 且未撤销的 Grant，额度与 EXP 分开，整数以字符串传输。显式全局排序复用原生筛选，浏览器逐批加载全部用户及统计后排序再分页；失败不显示部分排名，取消/超时终止加载，无独立统计事实表，也不声称跨批次事务快照。浏览器提交的 Answer ID 只用于管理员查询，不用于声明登录身份；券用户 ID 必须从保护绑定解析。两侧统计独立降级为缺失值，不影响列表操作；发帖数可回退原生列表的 `question_count`。管理员券查询使用迁移 00020 的 `(user_id, asset_type, operation, amount)` 覆盖索引，在保持账本口径的同时避免百万级历史账本回表扫描。迁移命令预算为 30 分钟，00020 在列序列完全匹配时可重入，恢复 MySQL 已完成 DDL 但 Goose 尚未记录成功的超时窗口。

Answer 插件启动迁移在既有迁移锁内创建 `metar_question_share(question_id, clicks)`，仅保存主帖分享按钮累计点击，不保存 IP 或访客身份，不反推历史转发，不进入权益事务。匿名同源 `POST /answer/api/v1/metar/statistics/share` 仅接受有效可见主帖、以数据库原子加一计数；有界进程内限流只保护统计负载，不是资金事实源。有效主帖分享计数汇总至作者，删帖后从统计排除。完整口径见 [用户管理](ACCOUNT_MANAGEMENT.md#用户列表统计)。

## 社区目录展示顺序

Answer 数据库的 `metar_taxonomy_order` 单行记录只拥有 METAR 类别/标签的展示顺序（slug 数组与整数 version）；标签、推荐类别及权限事实继续由 Answer 拥有。它不涉及 Pulse 账本或绑定。随论坛数据库备份恢复，首次请求幂等建表；不可用时公共展示回退原顺序，管理员读取失败禁止编辑。

公开 GET `/answer/api/v1/metar/taxonomy/order` 仅返回顺序；管理员 PUT `/answer/admin/api/metar/taxonomy/order` 需要 Answer 管理员会话、实时激活/角色检查、同源与自定义请求头，拒绝未知字段、重复 JSON 键、重复 slug 和超过 1 MiB 的请求。以 version 条件更新保证多实例并发不丢更新；同版本、同内容在下一版本重放返回原保存结果，不同内容或更旧版本返回冲突。前端任何保存都读回核验，响应丢失不自动覆盖新顺序。

### 注册邮件故障反馈

Answer 的注册激活邮件、用户/管理员重发和后台测试邮件同步返回 SMTP 接收结果。配置、激活码缓存或 SMTP 错误返回 503；详细错误留在服务日志，公开消息不暴露配置与凭据。账号写入与外部 SMTP 不构成事务，注册发信失败保留待验证账号，用户用原密码登录后重发，不删除账号或自动激活。SMTP 交换限制在 8 秒内，其他通知沿用异步入口。SMTP 成功只表示接收，不保证最终投递；超时可能结果不确定。实现及部署约束见 [社区说明](COMMUNITY.md#注册邮件发送结果反馈)。

### 券展示统计校正（2026-11-13）

迁移 00021 将每个已有券流水用户的累计获券展示基线设为历史已消耗券，移除统计基线设为零。pulse_ticket_statistics_baseline 保存校正前累计、消费、移除、抵扣量、时间和原因，INSERT IGNORE 保证已有校正不覆盖。统计查询用原始汇总减固定抵扣量，未来活动继续计入；不变更 pulse_ledger_entry、账户余额、券批次与奖励，不修改历史账本。可用余额仍由原始账本派生，新累计不再用于余额对账。回滚保留基线审计表。

### 管理员内容运营边界

新增 `/admin/publishing` 管理界面及同源管理员 API。Answer 库 `metar_operator_account` 定义显式运营目标，`metar_operator_publication` 保存管理员、目标、不可变请求摘要、原始输入、唯一内容标识与处理结果。发布项先持久化 running，再通过原生控制器创建；相同项使用 MySQL 命名锁，未知结果只按标识核对不重发。目标为正常激活且无外部绑定的普通运营账号；内容显式标记代发。原生内存能力不公开路由，复制请求时清除管理员凭据并设置目标普通权限，仅受控调用免交互验证码。内容校验、审核、标签与回答限制由 Answer 继续执行。正文和审计不构成同一事务，因此需要显式 needs_review 恢复状态；细节见 [内容运营](CONTENT_OPERATIONS.md)。

### 部署缓存磁盘保护

更新入口在现有 Git 锁内回收本机默认 Docker builder 的未使用缓存，8 GB 为保留目标；仓库、Docker 与 containerd 文件系统至少 20 GiB 空闲才允许更新，构建前复查并在退出时维护。确认运行版本一致时仍维护但不备份、不构建；确认落后后的补建同样受空间门禁约束。仅改变可再生成的构建缓存，不删除镜像、数据卷、binlog、上传和恢复备份；在用缓存及单次构建峰值不受硬配额控制，空间不足失败关闭更新。详见 [部署说明](../deploy/README.md#构建缓存与磁盘保护)。


内容运营定时扩展：Answer 库 `metar_operator_plan` 保存不可变批次输入/摘要、状态与逐项进度。论坛进程约 15 秒轮询，`queued → completed / needs_review / cancelled`；人工核对允许 `needs_review → queued`，保留原单项请求键，只恢复未确认项。批次命名锁串行化多实例执行与取消，单项沿用原发布审计和未知结果标识查询，进度写入失败重启后不会重新创建已尝试内容。后台使用入库管理员 ID 的内部上下文（无浏览器凭据），每项重查实时管理身份及运营账号资格。JSON 的前向无环 parent 引用映射到原生 question/answer/comment；评论的回复使用原生 reply_comment_id，仍有原生审核/权限及显式代发标识。批次未执行不依赖浏览器，停机恢复补执行到期项，不倒填时间，不进入 Pulse/new-api 请求链。

### 个人中心原生内容容器（2026-11-14）

/me/settings、/me/badges、/me/notifications 为私有静态壳层路由，原生 Answer 仍拥有设置写入、认证和通知权限。仅内嵌同源 settings profile/notify/account/interface、notifications inbox/achievement 与 badges 列表/详情；Nginx 在这些精确模式页面隐藏上游 DENY 并统一 SAMEORIGIN、frame-ancestors self、no-store，继续过滤 Cookie 与清除伪造服务身份头。登录、认证回调、后台及 API 不改变策略。不开放任意 URL、跨源桥接、postMessage 凭据通道或新数据权限。设置成功通过原生请求响应确认，失败不丢弃未保存输入。

### 讨论参与者只读投影

Answer QuestionPageResp 的可选 `participants` 字段复用公开 UserBasicInfo：当前列表问题 ID 范围内一次查询，以 available 回答按用户聚合最近时间、每帖至多五个候选，复用批量用户查询并与原作者合并为最多五人。无额外事实表，不读取回答正文，不使用编辑者归属；辅助查询失败退化为作者头像，不改变帖子权限或排序。原 `last_reply` 字段兼容保留，前端不再显示最后回复文字。

### 帖子选项投票（2026-11-15）

Answer仍为账号、帖子与可见性事实源；UserCenter插件在论坛库新增metar_topic_poll、metar_topic_poll_ballot、metar_topic_poll_command。每帖唯一投票、账号+帖子唯一选择、账号+请求键唯一操作指纹；事务锁帖子/投票并校验选择版本，锁后时间判断截止；既有授奖/财务链路不变。投票前仅本人可见自己的选择，聚合在投后或截止公开，选民身份不通过接口暴露。

帖子先由Answer原生接口保存，客户端得到ID后创建附属投票，两步不承诺原子性；失败保留账号隔离恢复记录、同键重试，不重复创建帖子。创建仅作者，参与仅活跃且邮箱验证会话；公开读和写入均重查帖子状态，隐藏/删除/待审不公开。原生Ask补丁与前端插件必须配套部署，数据库表随论坛备份。
元衡浏览器登录主域为 `https://meta-api.com`。Connector、品牌与控制台入口将已保存的 HTTPS 元衡旧根地址 `meta-api.vip`、`cn.meta-api.vip`、`nan.meta-api.vip` 精确映射到该主域，自定义地址保持原值。登录仍先经过同源 `/api/forum/sso/bootstrap`，只有主域有效会话可以复用；不跨域搬运 Cookie，不改变签名回调、一对一绑定或 Answer 本地登录。需部署新版 forum 生效。

### 受阻结算的产品投影（2026-11-17）

历史与原 Action 查询批量读取 Outbox 状态：额度 Grant 为 pending 且 Outbox 为 dead/conflict 时，只在用户安全投影返回 settlement_dead（发放受阻，待处理）。数据库 Grant 保持 pending，原编号恢复、Query/Reconcile 与预算状态机不变；已到账/撤销和经验奖励不受此映射影响。

社区 `/admin/pulse` 通过 Answer 实时管理员权限与独立 admin HMAC 读取既有运营概览，仅返回观测时间、受阻及重试数量。缺失/失败快照显示不可用，不视为零异常；不暴露错误原文、私有规则、用户或签名字段。告警为管理页访问时显示，既有监控指标保留，不代表新增邮件或站内信通知。

## 周一周五签到与奖池政策切换（2026-11-17）

签到经验仍由 Answer 每日一次记录；社区采集按原事件的上海日期生成三条 `checkin_weekly` 回执，仅周一、周五有效。政策实际发布日及之前的旧 `checkin` 单券回执保留恢复；之后日期拒绝旧类别新增。互动来源和管理员赠券不变。任务投影新增 `checkin_ticket_target`，`checkin_delivered` 仅在该签到的全部回执交付后为真，部分到账仍刷新可用券。

部署命令 `apply-checkin-reward-policy` 沿用规则守卫、当前规则 CAS、不可变快照创建及审计发布 `rules-checkin-20261117-v1`，每券额度期望为 2.5 闪（包含经验奖项概率分母）；读取 API 角色运行时配置的 quota_per_unit，以整数生成额度奖项。保留当前规则额度资格天数、贡献兼容元数据及预算模式/额度，不修改历史奖励、旧规则与已发券期限。没有启用规则时不创建隐式活动，新站从管理员新预设创建。固定政策 key 存在后升级不再覆盖后续管理员配置；发布失败阻止新 API 启动。

## 签到实际到账投影（2026-11-18）

Answer经验summary和checkin回执增加可选checkin_receipt（day、experience、flash_amount、flash_status）。仅当前上海自然日已签到时提供，experience在同一用户事务内按本人checkin事件关联的EXP账本净额汇总，不使用当前规则金额、余额差或其他类型奖励。Summary固定一次Now用于日期判断，避免请求内跨零点混用日期。2026-11-18起签到闪由独立持久队列和Pulse奖励单发放，投影从该记录及只读状态回执取得固定金额与状态；未绑定/绑定前签到仍为0.00/not_issued，不混入抽奖结果。浏览器只读展示回执，缺失或非法值不替代为零；本人身份和写入边界沿用Answer认证及原签到接口。

## 签到资格与无消费领取（2026-12-23）

Forum 先校验当前账号和受保护绑定。首次领取复用限时赠礼的北京时间昨日消费快照，不读取账户余额、不恢复消费摄入或贡献记账。等待快照在经验事务外进行；只有日期一致且已就绪的非负整数或明确无记录才有效。不可核实、跨日或绑定不一致时未完成的新领取不落账，可重试。

个人空间和签到抽奖按需请求本人资格预览，复用该快照和上海日期排期。仅返回当日档位和预计券数，不下发消费金额；不可核实则省略预览。预览不落签到事件，提交仍独立复核。签到后仅以当天该来源全部交付的回执显示到账，不根据其他券、余额、经验或闪推算。普通成长总览不触发预览。

正常签到与仅领闪共用用户和自然日的唯一来源，账户锁内复核。正消费保留原签到和连续天数规则；零消费或已确认无记录只保存独立领取事实，不产生经验流水、不更新最后签到日期、不进入赠券采集。两种领取复用原签到闪回执；后台补录对仅领闪固定取 1 分闪，不再查消费或随机。不能用实际经验为零判断档位，已达经验上限的正常签到仍按原规则处理。历史结果不重算。

## 服务器随机签到闪（2026-11-18）

Forum从真实EXP签到事件验证正常社区账号及签到前一对一绑定，在Answer数据库metar_checkin_flash中保存整数分闪（1–150）、事件ID、上海日期、API账号、Grant及交付状态。crypto/rand.Int使用无偏均匀采样；按社区用户/日期主键与event_id唯一键去重，在提交事务后才可发送。正常签到经验及周一/周五三券沿用原规则。后台每15秒扫描，恢复2026-11-18起尚未建闪记录的合格签到，不依赖用户在线；跨日仍保留原日期和金额，绑定前不补发。

专用community-bff签名POST /v1/internal/me/checkin-flash只接受day/cents/event_id，身份来自签名；浏览器签到仍仅提交空对象，不可提交金额。Pulse按API用户+日期固定幂等，首次payload固定日/金额/来源，变化冲突。币值换算只接受quota_per_unit为100正整数倍且不溢出，重放不重新换算。

签到使用checkin-flash-v1-<unit>独立内部draft规则快照：创建时一次写150档定义和不限量loyalty预算；永不激活，不影响普通抽奖当前规则，不在管理员抽奖规则列表显示。创建与发奖使用原规则守卫；之后只读固定定义。Grant的trigger_type=checkin、随机凭据为已持久化来源金额摘要、不消费Ticket，Grant+预算预留+SettlementOutbox+审计在同一Pulse事务提交。数据库层仅允许checkin绑定newapi_quota、loyalty预算及有效定义。Worker原Benefit流程、接收端限额、查询恢复和reward-retry沿用，不直接写new-api余额。

专用GET /me/checkin-flash/:id按签名用户验证归属并只读查询Grant与Outbox；pending/dead或conflict投影为blocked，settled才显示闪已到账。Forum保存原金额，后台pending/blocked记录继续查询原Grant，不换单；回执金额与本地不一致拒绝保存，迟到pending不能覆盖settled。个人空间和Pulse最多自动查询12次，页面退出或切换身份忽略旧响应；金额未生成显示准备中，不冒充0闪到账。新表随Forum数据库备份，完整升级Pulse与Forum后生效。预算沿用当前不限总量经营规则，月度24000闪是规划预算，不在本次引入全站硬上限；接收端限额继续拦截超额并保留待审核奖励。

## 有效券必得闪与附加 EXP（2026-11-18）

新版不可变快照用 `draw-bonus-v1-` 配置版本标识，旧规则与历史请求不重解释。额度资格有效时，原随机种子从额度子池抽主奖；域分离派生值从「无额外奖：9 倍经验权重、原经验子池：1 倍」中抽附加经验。过期券只用原经验子池做主奖，不触发额外经验。截止时刻仍以已发券的 `quota_expires_at` 为准，并保持写前复查。

每抽仍只有一条扣券、一条 Reward Grant、一个额度结算操作。附加经验金额与交付状态保存在同一 Grant；扣券事务先按恒定顺序检查并分别预留额度及 EXP 预算。闪继续走原 new-api 结算，EXP 通过原 Answer 认证读/确认接口使用同一公开 Grant ID 去重发放；附加经验确认与撤销只改变 EXP 状态和预算，不改变额度结算。影子模式不交付附加经验；旧的纯经验 Grant 继续沿用既有 community outbox。实际到账统计按成分状态分别汇总。

发布在密钥和配置完整、已有持续规则时一次性继承当前有效奖项权重、预算与默认有效天数并创建新快照；不更新原有券记录，不覆盖以后保存的规则。无启用规则不隐式开启活动。升级须先迁移 `00022`，回执列禁止破坏性降级。


## 内容 AI 自报（2026-11-18）

公开 AI 标注是 Answer 的帖子、回答与评论行上的 `contains_ai_generated`，与正文通过同一原生写入保存。字段默认 false，不产生历史鉴定；客户端更新字段省略时不参与写入，只有原作者可明确设置或清除。原有编辑期限、权限、可见性与审查机制不变。METAR 只投影公开布尔字段，不参与检测、评选或 Pulse 计账。新镜像启动先跑 Answer 自身升级，字段缺失时不会提前对外提供内容服务。


签到预算方案发布独立不可变 `draw-bonus-v1-signin-budget-20261118` 快照，复用当前预算模式与券默认有效期，不改旧券截止和历史抽奖。论坛终止新增互动赠券队列行，既有待发回执仍走原交付流程。优秀帖子周奖在原事务冻结推荐奖励整数分闪，唯一键为帖子/推荐者；Answer 保存人工发放记录与徽章来源，既不直接写余额，也不新增 Pulse 或赠券结算。

### 独立磁盘维护（2026-11-18）

主机每15分钟运行独立维护入口，与部署共用 Git 更新锁；锁忙跳过并重试，先复用备份保留规则，再运行缓存助手。8 GB常规回收后核验含shared总量，超过16 GB或任一文件系统可用不足30 GiB时完整回收未使用构建缓存，回读未达到16 GB上限或20 GiB空闲门禁则失败。维护不依赖版本、业务配置或网络，不重启服务，不改变账本/备份保护边界；in-use缓存及非缓存增长仍须诊断。systemd timer/service提供执行与失败记录，未配置外部通知。详见[部署说明](../deploy/README.md#构建缓存与磁盘保护)。

## Token 农场兑券

Token 农场兑换以已付订单为来源：每 500 闪电币换 1 券。扣款与订单在农场 SQLite 同事务提交；论坛插件校验扣款凭据与保护绑定，Pulse 在独立事务内用同一订单号提交账本、可抽券批次和审计。不恢复 API 消费获券。 见[兑换与恢复说明](../.agents/notes/implemented/feature/2026-11-21-token-farm-exchange.md)。

农场签名身份通过论坛版本建立信任，不要求额外配置论坛宿主机。签名私密材料不离开农场；版本发布与活动向全服开放是两个独立步骤。

### 限时赠礼
论坛会话和保护绑定决定领取身份。论坛事务内固定每轮规则、期限、发起人和逐人奖品，领取与实际到账分开记录。经验复用论坛经验账本；券与闪分别复用 Pulse 券批次、奖励预留及结算回执。后台恢复使用同一轮次与用户，不依赖领取页面保持打开。消费快照按绑定账号和北京时间昨日覆盖，缺失和服务不可用不作为达标依据，不产生贡献。
论坛数据库与 Pulse 数据库分别保留领取事实和实际发放记录；两者之间的投递副本可重建，不是第三套账本。

规则可选填整轮领取人数上限。新领取回执记录命中的规则序号，作为该规则名额的事实来源。锁定赠礼轮次后复核名额、写入领取回执；并发时已满规则不开奖，继续匹配下一个仍有名额的规则。派发成功与否不改变已登记名额，旧轮次无上限，旧回执不追溯规则序号。

### 全员新年见面礼（2027 年首周，北京时间）

见面礼与下方固定红包分别启用和记录。论坛按服务端北京时间的活动区间（1 月 1 日含至 1 月 8 日不含）接受本人主动领取，不采用预定名单。当前有效社区账号和受保护绑定决定资格，活动中新增绑定也能领取。每个论坛账号、每个绑定身份在本活动中各自唯一。固定 20.27 闪，不设总额或人数上限，不占普通赠礼时段、旧红包额度，也不改变贡献、经验或券。

领取记录和到账结果分开，沿用既有赠礼保障。重新访问、重复点击、处理中断和活动结束后的核对都不会增加领取次数。发现绑定变更时不能改投新账号。确认前仅显示处理中。页面和邮件不承载领取权限，群发不是活动启动条件。

### 元旦固定红包（2027 年 1 月 1 日，北京时间）

元旦红包是独立的一次性活动，不修改签到、经验、券或贡献账本，也不恢复消费日志摄入。名单和逐人金额由私有离线流程提前核定；论坛只校验只读批次、版本、摘要、绑定及金额，不接收原始用量，不在零点或领取时重算。只有已绑定的名单成员可以领取。普通成员的消费和已核实贡献按整数分闪合并，管理员只有独立定额，不能叠加。三个分项分别受限，总额受同一硬上限约束。未配置时关闭，12 月 31 日内成功冻结后才可于次日开放；重启只认同一批次，错过窗口不能补造。

论坛的单行活动记录与逐人红包在同一事务中冻结。论坛与外部身份各自唯一，金额分项不可变；通过本人会话、有效账号和受保护绑定复核后，首次点击才在活动锁内写入领取时间并预留合计金额。未领取不会进入交付；已确认额 ≤ 已预留额 ≤ 已冻结额 ≤ 活动硬上限。在职能上沿用既有赠礼交付和结算，不允许网页直接记账。回执使用独立活动标识和原收款人，首次领取即投递；活动日的队列唤醒只缩短正常等待，不能跳过验证、失败退避、原单查询或持久化幂等。恢复扫描只处理已领未确认项，过期仍核对原单，不重新分配。若投递后身份失效，只核对原单，不能重新投递或改收款人。只有金额、原始订单和已结算记录相符时，才在同一事务内累计对外总额和标记个人到账。

### 优秀内容评选发放

经管理员确认后，从已公布获奖记录或已冻结的伯乐奖记录建立唯一发放凭据。论坛锁定评选周期并确认资格、绑定和历史发放状态，同事务写审计、发放凭据；奖品后台复用既有额度预留、异步交付和确认对账。发放提交不是到账确认；重试保持同一来源，手动历史不会重发。评选撤销仅修改奖项及荣誉资格，不追回已提交的款项。

### 限时赠礼时长管理

管理员只能对仍有效的轮次修改结束时间，原门槛、奖品、名额和回执不变。时长管理与创建共享轮次门闩，与领取共享轮次行锁；时间变更、操作者记录和幂等回执同事务提交。手动停止不取消已登记的领取或后来到账。延长从原截止时刻累加，本轮总时长不得超过 30 天；历史模板继续使用首次发布时配置的时长。

## 长期奖励与存量券保护（2027-01-01，北京时间）

长期档位以一次性、不可变的持续规则发布。新券 0.90 闪修订采用新的独立快照；若先前已预约 1.20 闪，起始时间相同时按较新的快照优先，原记录不变。半闪要求能精确表示，不能向上或向下舍入。允许事先准备，但生效不早于约定日期；迟于约定时间升级则从实际发布时生效，不把历史抽奖改价。普通规则编辑不提供自定义预约时间；重复升级不会覆盖已有快照或管理员后续保存的规则。正常签到按社区记录的获得日分档，2027 年起正常签到为 1–75 分闪，均值 30 分闪；保留旧日的 150 个等概率分值和已生成结果。无须迁移签到记录、券、账户或账本。

统一使用最新奖池的例外仅限本次切换前签发、仍具闪电资格的持续券：预览和事务内消费都按批次的原奖池确定奖项、预算和版本。后续管理员修改普通奖池不会移除保护。到期仍进入当前经验子池；普通券继续使用最新规则。若下一批属于不同奖池，当前连抽在边界截断，由用户确认实际张数，其余券不消费。历史结果和拒绝回执在规则判断之前恢复。上线需完整更新论坛、奖池服务与静态页面后核对时间及首张券展示。

评选沿用原候选、推荐名单、事务与权限边界。周帖推荐人不得评审本人推荐的候选，有相关利益的管理员不得公布该批次或为自己办理奖励；更换无利害关系的管理员处理。已完成记录的重复确认不重新评审。

## 可选群助手的身份边界（2026-12-26）

[账号绑定页](../metar-frontend/production/src/assistant-binding.js)仅管理本人关联和限时许可，不能替成员执行个人操作。Answer 会话及原有受保护的元衡账号关系仍为前提；群内编号不授予权限，审批必须以本人看到的最新状态为准。站点能力独立于通用构建，缺失时不影响原有登录、绑定或论坛浏览。群助手故障不得影响正常网页操作、模型调用或计费。

## METAR Connect · 独立社区工具服务（v0.4.0）

[Connect](CONNECT.md) 是可选入口，不是新的账号、聊天、计费或内容事实源。实现见 [Go 服务](../services/connect/cmd/connect/main.go)、[Answer 只读投影](../services/forum-plugin/user-center-pulse/connect/) 与[架构决策](../.agents/notes/implemented/architecture/2026-12-29-connect.md)。

- 公开 MCP 与小衡站内工具复用同一注册表和 JSON Schema，站内通用分发拒绝任何非公开范围。匿名读取只走固定来源，父级内容、作者、版本和可见状态在请求时重新核对。机器详情查询和真人浏览按独立条件处理，机器查询不增加浏览计数。作者/专栏资源不可切换范围，也不能调用通用或会员工具。
- Answer 负责实时身份、激活和角色。站点的浏览器 Bearer 仅用于同站本人身份校验，不持久化或转给 MCP 客户端。公开与会员 MCP 独立，使用无状态 Streamable HTTP；授权决策、访问期限、客户端回调和资源绑定由独立服务验证。已被撤销的应用、被停用账号、失效绑定或缺少权限不得读取成员数据。游戏范围单独选择，经实时保护绑定检查后只读取最小进度，未配置不开放。
- 市场以可核验的 Answer 原帖为发布前提。审阅与当前发布快照分离；版本冲突重读，不按作者昵称授权。会员仅能创建限时交接草稿，不能读取本机草稿、替作者操作编辑器或直接发表。用户导入后仍由原生 Answer 负责提交和审核。
- 经营统计来自既有 analytics。站内日报由管理员本人按需订阅，每次生产和查看都重新核验角色，仅保存最近七份聚合，个人订阅与历史不属于对外 MCP。模型总结默认关闭；用户明确选择某份公开查询结果后才重新取公开数据、剔除查询参数与标识字段并请求摘要，不接收自定义模型端点、不自动进行写操作。
- [管理模式](CONNECT.md#论坛管理员专用管理模式)是默认关闭的第三类主资源，使用独立发行者、注册与授权存储和工具白名单。浏览器凭据只用于本人登录；管理令牌不能用作站内确认。插件复用 Answer 实时账号与唯一角色查询，管理确认、换码、资源访问和工具调用均校验。角色校验失败时拒绝访问，观察到角色失效的管理授权被清除。会员服务、限定库、站内助手不会获得管理工具。
- 管理访问凭证最长 10 分钟，权限分为巡检、独立经营汇总、申请变更，不提供经济、身份切换或自动发布能力。只读经营汇总按日重算，不读取个人定时日报。变更申请仅存在进程内，按申请人、原始委托和目标状态约束；实际写入只由同一论坛管理员站内复核触发。工具开关和变更事件共用原子快照；断开应用、市场治理沿用各自存储和条件检查，不跨存储承诺原子提交。详见[决定](../.agents/notes/implemented/architecture/2026-12-30-connect-admin.md)。
- [分级会话](CONNECT.md#会话与安全策略)不延长单张凭证。管理员巡检和报表、会员授权默认最长 24 小时，申请变更 2 小时，混选从短；管理会话仅由有效工具调用更新 30 分钟闲置时钟。续期由客户端显式登记、实时核验身份并单次轮换，凭证仅存摘要。重用旧刷新凭证终止原授权；管理申请绑定本次同意而非某张短期凭证，轮换不会改变 5 分钟复核期限。重启不恢复管理授权。
- 安全策略只能由论坛管理员站内申请并由本人复核。策略、独立版本、会员/管理两组失效版本及脱敏事件在同一原子快照中提交；变更即终止受影响类别的旧授权，放宽策略也不续接旧会话。审计最多 90 天且最多 5000 条。见[会话决定](../.agents/notes/implemented/architecture/2026-12-30-connect-sessions.md)。
- 单写者私有卷保存授权摘要、有限期草稿、市场和管理员日报；进程内保存临时授权请求、限流计数和脱敏用量，重启后需重新发起未完成的确认。失败不回退到跨用户数据。只读上游独立限时，不将 Connect 纳入登录、浏览或模型转发健康依赖；升级与停用单独验收。
