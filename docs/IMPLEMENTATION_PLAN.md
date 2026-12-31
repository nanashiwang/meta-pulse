# Meta Pulse 实施计划

## METAR 2.0 · 四阶段集成（v0.3.0）

代码已实现，以下是各阶段的验收条件。站点是否已启用以独立的发布和部署记录为准。

| 阶段 | 交付 | 出口检查 |
|---|---|---|
| 1 · 讨论与检索 | 首页密度、六类发帖、求助采纳、服务端搜索 | 目录延迟不挡帖子，旧帖不猜类，采纳可撤销，64 条静态结果按 30/30/4 翻页。 |
| 2 · 作者与关系 | 名片、关注动态、专栏、私人收藏夹、创作里程碑 | 隐藏与删除后不残留公开正文，重复操作不重写，换账号隔离，章节可清除。 |
| 3 · 知识与小衡 | 公开资料匹配、周报草稿、原生读写辅助 | 可追到原文，草稿不发给模型，无设备端能力仍可阅读、编辑。 |
| 4 · 作品与生态 | 八类作品、专题与活动、审核日志、玩家展台、作者与求助指标 | 待审与公开版本隔离，下架停止展示，旧库与无样本不伪造结论。 |

完整操作路径、验证范围与升级依赖见[社区指南](COMMUNITY_V2.md)。

## 当前边界：API 消费贡献已退役（2026-11-08）

API 消费、退款、差额结算和历史补录不再进入 Pulse：不读取 new-api LOG_DB，不新增 Usage Event、付费证明、贡献账本/账户/统计，不推进消费游标，不产生消费券或消费等级。历史表、账本和不可变规则快照保留供审计及恢复，不清零、不删表。

Worker 继续执行奖励结算、查询对账、旧周期关闭、内容采集和账本/预算监控；启动不再需要日志库账号。`backfill`、`backtest`、`cursor-seek`、`ingest-snapshot`、`access-check` 在连接数据库前拒绝，`--accept-ingest` 已退役。旧消费环境变量不会重新启用功能。

资料与概览保留兼容的零贡献字段、`level.key=retired`，并返回 `api_usage_enabled=false`、`contribution_status=retired`；概览账本仅展示券。社区不显示消费徽章、等级、贡献或倍率输入。Answer 自身 EXP 等级继续生效。内容奖励仍要求保护绑定、人工审核、独立预算和限额，但不再要求消费贡献。旧周期关闭不等待消费水位，也不再创建 `period_reward`；已有 Grant/Outbox 仍按原 source_ref 结算、查询、撤销和恢复。

所有 API/Worker/离线工具及 forum 静态资源必须一起升级。只有确认旧进程全部停止且新 Worker 健康后，才能回收 Meta API 专用只读账号。不要只撤销数据库权限或停止整个 Worker。回滚旧版会恢复消费摄入。代码发布与生产部署、真实到账验收分别报告。

下文涉及 Usage、Economics、消费等级、付费证明、消费游标和贡献型 Period Reward 的旧设计仅解释历史数据；现行行为以本节为准，不应按历史设计恢复接入。


社区经营观察（v0.2.76）：管理员总览与用户运营标签复用 Answer 身份和事实，日级采集覆盖壳与原生内容页；自然日留存与中国法定七工作日活跃独立统计。出口包括真实 MySQL 去重、归因、成熟度、并发标签审计、法定调休与跨年、权限撤销、采集前后台和失败隔离，以及桌面/手机页面验收。指标定义与后续运营问题见 [COMMUNITY_ANALYTICS.md](COMMUNITY_ANALYTICS.md)。发布与生产升级分别验证。

本文档是 `docs/ARCHITECTURE.md`（系统基线）与 `docs/COMMUNITY.md`（社区层）之上的工程执行清单。目标不是先把页面做出来，而是先打通身份、日志、记账、预算和结算边界，再逐步开放奖励。

```text
先定义跨仓库契约 → 再建 Pulse 地基 → 再接真实日志 → 再展示 → 再发奖 → 最后做内容奖励
```

## 1. 当前状态

v0.2.35 完成基础设施连接与部署解耦：两套数据库和 Redis 独立选择本地/外部，增加 Answer 连接预检、完整恢复集、加密回读和隔离演练工具。8.0/8.4 回归与合成恢复纳入 CI。按用户要求，暂未配置真实异地目标、生产调度或生产迁库；原生页面、旧库恢复、外部 Benefit 对账与托管权限仍按 [运维指南](INFRASTRUCTURE.md) 验收。

v0.2.17 新网页取消手动经济周期，改为持续规则快照与按券龄判断额度资格。迁移 00014 新增发行批次和消费分配，保持旧券规则、剩余贡献累计、账本幂等和预算约束；上线仍须完成服务器升级，发布不会启用真实发奖。

```text
✅ 架构文档       ARCHITECTURE.md / COMMUNITY.md / AGENTS.md
✅ Monorepo 骨架  services/{pulse,forum,forum-plugin} + sites/blog + deploy
✅ P0 仓库实现     SSO / BFF / Benefit 契约、服务验签、角色隔离、Nonce、轮换与限流门禁
✅ M0 地基         配置、Gin、健康检查、GORM/Redis、Goose migration、指标与 Compose 验收
✅ M1 Ledger      追加式账本、账户快照、幂等冲突、重建、对账与人工调整审计
✅ M2 Ingest      只读日志游标、统一 Mapper、单事务记账、退款复核、等级 Profile
✅ M2.5 回测工具   只读回放、半开范围、异常/覆盖率报告、倍率对比与溢出保护
✅ M3 只读入口     new-api BFF/UI、YuanHeng 隔离 WebView、论坛等级与降级
✅ M3.5 社区账号   Answer 本地注册、可选绑定、一对一约束、flow/nonce 与内容身份映射
✅ M4 Reward      Shadow Mode、确定性随机、Ticket/Budget/Grant/Outbox 与并发恢复
✅ M5 Settlement  Benefit Client、退避、Query/Reconcile/Rollback、死信安全重试与终态冲突
✅ M6 运营闭环     可重入 Period Close、周期奖励、Holdout 固化、Audit、日指标与告警
✅ M7 内容奖励     候选采集、首次审核固化、独立预算、限额、幂等、结算、撤销与审计
✅ 部署自动化       生产配置模板、随机密钥初始化、迁移、健康检查、加锁更新与失败回滚提示
✅ METAR F0         原型/生产分离、runtime config、mock/身份头构建门禁与前端适配测试
🟡 METAR F1/F2     真实 Answer 浏览/个人/绑定状态已接通；原生写入口保留，SMTP 与完整个人操作待验收
✅ METAR F3 代码    社区认证 BFF、规则/抽奖/原动作恢复已接通；新抽奖和新到账默认关闭，生产待验收
✅ METAR 配置页     Answer 管理员鉴权、角色加密配置、CAS/幂等/审计和 API/Worker 热读取
```

**P0–M7 及 M3.5 社区账号改造已落地；第 12 节记录前期可靠性加固，第 13 节记录本次社区自动到账实现。** 功能实现不等于生产验收；真实 LOG_DB、new-api、Answer、邮件、正式社区域名和生产密钥等外部环境仍按第 8 节验收，不能用内存 fake、静态代码检查或本地桩冒充完成。

## 2. 已确认的跨仓库事实

### 2.1 身份事实源

身份拆分为两个事实源：

```text
new-api = API 登录、2FA、模型调用与资金身份事实源
Answer  = 社区注册、密码、会话、封禁、资料与内容事实源
```

new-api 的登录入口仍为 `POST /api/user/login` 和可选的 `/api/user/login/2fa`；YuanHeng 继续使用 session Cookie + `New-Api-User`，Pulse 不接收密码、Cookie 或客户端自报的可信 `user_id`。

Answer 开启本地注册和密码登录。用户可选通过 new-api 现有 `/api/forum/sso/start` 建立绑定；绑定事实源为 Answer `user_external_login(provider=pulse_user_center)`，并由数据库 guard 保证 new-api ID 与 Answer ID 一对一、不可静默换绑或普通解绑。未绑定用户仍能使用社区，但不能获得 Pulse 权益。

### 2.2 Usage 事实源

new-api 的 `LOG_DB` 中：

```text
LogTypeConsume = 2
LogTypeRefund  = 6
Log.id         = 稳定日志主键
Log.user_id    = 用户 ID
Log.quota      = 用户侧计费额度
```

Pulse 使用独立只读账号读取 `NEWAPI_LOG_DSN` 指向的日志库。`quota` 是总消费额；仅 verified v1 的 paid_quota 作为 Eligible Paid Usage 计贡献；v0.2.82 起所有 API 消费均不再产券；当前 Provider 成本不是日志事实源，已决策在成本快照上线前仅使用“用户收费 × 配置倍率”的估算值，并在报告中明确标注，不宣称真实毛利。

首版只覆盖升级后的 Stripe/Creem/易支付真实支付回调入账，以及随后普通同步钱包结算。历史余额来源保持未知、不回填资格；赠送、手动加额和兑换码不提供付费资格。订阅、独立套餐令牌、异步任务、Realtime、强制预扣图像与未归因路径暂不产券。混合来源的 verified 凭证仅 paid 部分有效，不能把其中 unknown 部分当作已付费。

关联契约已统一：普通消费和异步任务退款/差额结算使用 `logs.request_id`；任务日志额外保留 `logs.other.task_id`，差额日志保留 `pre_consumed_quota`、`actual_quota`、`reason`；明确的历史 `origin_log_id` 等字段优先。缺少稳定关联时进入人工复核，不猜测因果。

### 2.3 Benefit 事实边界

new-api 的 Pulse 专用 Benefit API 已在 `BenefitChangeRecord` 和 `GrantUserQuotaTx` 基础上实现 payload 比较与明确冲突语义：

```text
同 key + 同 payload    → 返回第一次结果
同 key + 不同 payload  → conflict
```

Pulse 奖励必须通过 new-api Internal Benefit API 发放，新奖励强制 `transferable_quota = false`，禁止直接写 `users.quota`。接收端独立发放限额已实现，新发放默认关闭。

## 3. 跨仓库目标链路

### 3.1 用户控制台 / YuanHeng

```text
浏览器或 YuanHeng 隔离 WebView
        ↓ session Cookie（仅发给 new-api）
new-api Session Auth / Signed BFF
        ↓ 服务端派生 user_id，并签名调用
Meta Pulse 用户 API
```

浏览器和桌面端都不直接访问 Pulse 原始 API，也不直接向 Pulse 传 session Cookie。

### 3.2 社区本地登录与可选绑定

```text
普通社区使用：Answer 本地注册/密码登录 → Answer session

可选绑定：
Answer Connector → 浏览器 flow Cookie + Redis marker
  → new-api /api/forum/sso/start（从 new-api session 派生用户）
  → 固定社区 callback
  → Nginx rewrite 到 Connector receiver
  → 严格字段解析 + Ticket HMAC + Binding Guard
  → Redis 原子消费 flow + nonce
  → Answer 邮箱确认后创建/绑定本地账号
```

new-api Email 未证明 verified，Connector 必须留空 Email/Avatar，禁止静默按邮箱接管。现有 Ticket 未签名 state；绑定链路以固定 callback、短期 flow、单次 nonce、邮箱确认和不可转移绑定收敛风险，后续 SSO 专项升级再把 state 纳入签名。本次付费来源和 Benefit 升级不改变该 Ticket 契约。

### 3.3 奖励结算

```text
Pulse DB 事务：Ticket Spend + Budget Reservation + Reward Grant + Outbox
        ↓
Pulse Worker 调用 new-api Benefit API
        ↓ timeout 时先 Query(source_ref)，不得换 source_ref
new-api 在自己的事务内变更用户额度并写 BenefitChangeRecord
```

### 3.4 社区 Pulse 权益

```text
浏览器 → 同源 /metar/api/pulse/* → Answer 插件认证、激活和本地状态检查
  → 受保护的一对一绑定 → 独立 community-bff 签名 → Pulse 本人安全投影
```

已实现 summary、rules、rewards 与 actions。周期包含在 summary/rules 中，原动作通过 rewards 的 action_id 精确查询。浏览器提交 action_id、Idempotency-Key、v3 协议版本与服务端签发的选择凭据；新抽奖默认关闭，关闭后仍可恢复原结果。

## 4. 目录职责

```text
services/pulse/internal/
├── app/              手工依赖装配：API / Worker / Tool
├── config/           环境变量加载与启动校验
├── domain/           纯 Go 领域逻辑，零 Gin/GORM/Redis/new-api 依赖
│   ├── money/        Milli / Bps 定点类型
│   ├── period/       draft → active → settling → closed
│   ├── economics/    规则匹配与贡献计算
│   ├── ledger/       append-only 分录、冲正、调整
│   ├── ticket/       产券、欠券、消费、过期
│   ├── reward/       权重表与确定性选奖
│   ├── budget/       预占、释放、hard cap
│   ├── experiment/   稳定分组
│   ├── level/        终身等级
│   ├── idem/         幂等键与 payload fingerprint
│   └── random/       版本化 HMAC 随机
├── ports/            service 所依赖的接口
├── service/          事务编排，不直接处理 HTTP
├── store/mysql/      GORM 持久化，不复制业务判断
├── adapter/newapi/   LOG_DB 只读游标与 Benefit API 客户端
├── adapter/forum/    论坛 DB 只读游标
├── transport/http/   Gin 路由、鉴权、handler、DTO
├── job/              Worker 任务与租约
├── security/         HMAC、时间窗、Nonce、allowlist
└── observability/    日志、指标、追踪
```

事务边界由 service 控制，统一使用：

```go
type UnitOfWork interface {
    Do(ctx context.Context, fn func(Repos) error) error
}
```

## 5. 里程碑与出口标准

### P0｜跨仓库接入契约与安全门禁

**负责人：new-api + Meta Pulse + 论坛插件 + 部署配置。M0 前置。**

- [x] new-api 已有 `/api/forum/sso/start`，使用固定 callback，禁止开放重定向；
- [x] new-api 从 session 读取用户资料并签发 Login Ticket；
- [x] Ticket 具备 TTL、未来时间拒绝、HMAC 验签、单次 nonce 和固定 callback；
- [x] Answer 保留本地账号体系，插件以 Connector 提供可选 new-api 绑定；
- [x] 浏览器 flow 与 Ticket nonce 使用 Redis 原子消费，进程内存实现仅保留给测试；
- [x] 新社区域名以 METAR 精确首页为入口、Answer 原生/API 路径为社区事实源、`/blog/` 为知识库；Nginx 按路由使用 Cookie allowlist；
- [x] new-api 实现 Pulse Signed BFF，浏览器访问 new-api，用户 ID 由 session 派生；
- [x] 更新社区 Nginx/网关：不代理 new-api/Pulse；callback 清除 Authorization、全部路由清除 Pulse 签名头，普通路由保留 Answer API Authorization；Pulse/Answer 不发布宿主机端口；
- [x] 统一服务签名覆盖 method、path、user、timestamp、nonce、body hash；
- [x] 定义 Benefit API 的 grant/query/rollback、payload fingerprint、conflict 和错误码；Grant 的请求体 `user_id` 必须与已验签 `X-Pulse-User-Id` 一致；
- [x] 定义 Usage Mapper：consume、refund、correction、异步 task 退款、差额结算；不确定关联进入人工复核；
- [x] 生产密钥不进入 Git，支持 current/previous 平滑轮换和 fail closed；
- [x] SSO 入口使用 CriticalRateLimit；Benefit 内部接口使用独立的已验签服务身份限流，不受公共 API IP 限流影响；
- [x] Pulse 侧实现规范化 `method/path/user/timestamp/nonce/body_hash` 验签、时间窗和重放拒绝，生产 Nonce 适配 Redis 原子 `SETNX`；签名请求体上限 64 KiB，角色/Nonce 头长度分别限制为 64/128 字节；
- [x] Pulse 内部用户路由按签名角色最小权限隔离：`new-api` 与独立 `community-bff` 访问本人摘要、Action、规则和奖励历史，`forum` 仅使用独立 `PULSE_FORUM_HMAC_SECRET` 访问用户 Profile，内容奖励管理仅接受 `admin`；Benefit 结算与撤销使用独立角色/密钥，Worker 不持有撤销密钥。不同信任角色、Forum SSO 与只读 Profile 密钥禁止复用，角色缺失、未知或不匹配时 fail closed，且不触发业务查询；
- [ ] 真实部署完成审计、限流压测、跨实例 Nonce 与密钥轮换演练。

**代码出口：**登录、2FA、可选绑定、Ticket/flow 重放、Cookie 隔离、BFF 越权和签名重放回归测试通过。真实域名、Answer 邮件、跨实例、轮换演练和公网门禁属于部署验收；P0 外部验收完成前社区不得开放公网，Pulse 奖励不得上线。

### M0｜Pulse 地基

- [x] Goose SQL migration 与 16 张核心表；
- [x] MySQL、Redis 连接与健康检查；
- [x] GORM store、ports、UnitOfWork、手工依赖装配；
- [x] Gin 路由骨架；
- [x] 结构化日志、Prometheus registry；
- [x] `.env.example` 与 `config.go` 一致，必填项缺失时启动失败；
- [ ] 验证 LOG_DB 使用只读账号、Pulse 无 new-api 主库写权限；
- [x] 明确 Period 使用半开区间 `[start,end)`、Asia/Shanghai（UTC+8），按日志 `created_at` 归属，Ingest 时间仅用于水位线；
- [x] 使用真实 MySQL/Redis Compose 完成迁移与 `/readyz` 验收；已验证 MySQL/Redis 断开返回 503，恢复后重新 ready。

**出口：**Compose 服务健康；16 张表迁移完成；DB/Redis 断开时 `readyz` 失败；服务重启不影响 new-api。

### M1｜Ledger 记账内核

- [x] `domain/money` 使用 `Milli` / `Bps`，禁止 float 做账；
- [x] Contribution / Ticket Ledger append-only；
- [x] reversal / adjustment 只能追加，历史金额禁止 UPDATE；
- [x] Account 作为派生快照；
- [x] 账本重建与 `ledger-check` 工具；
- [x] Ledger、Account、幂等键的数据库唯一约束。

**出口：**`SUM(ledger.amount) = account.balance`；账户可由分录完整重建；历史金额 UPDATE 被拒绝。

### M2｜Usage Ingest 与等级

- [x] LOG_DB 只读 cursor、批量读取、断点续跑；
- [x] Worker 默认批量 250；15 秒处理预算在已提交事件后让出批次，未处理尾部按 durable cursor 续跑，真实失败仍退避；
- [x] 共用 Mapper 实现实时 Ingest 和 Backfill；
- [x] `source_system + source_event_id` 幂等（真实 MySQL 重放 100 次与 payload conflict 已验收）；
- [x] payload hash 不一致写 `pulse_ingest_conflict`，不静默覆盖；
- [x] 单事务完成 UsageEvent、Contribution Ledger、Account、Ticket Entitlement、Ticket Ledger、UserPeriodStat；
- [x] Economics Rule 保存命中规则、倍率、eligibility、版本快照；
- [x] 处理异步任务退款与差额结算；不确定关联时进入人工对账队列；
- [x] 终身净贡献等级与只读 profile API；
- [x] `tools/backfill` 支持 dry-run、范围、报告和重复执行。

**出口：**同一 Usage 重放 100 次只产生一次业务记账；同 ID 不同 payload 进入 conflict；历史日志可回放；论坛 profile API 可用。

### M2.5｜真实日志回测

- [ ] 用真实 LOG_DB 样本回放消费、退款、task、结算失败数据（当前仓库已提供只读回放命令，待配置只读 LOG_DB 后执行）；
- [x] 输出用户覆盖率、贡献值、券产出、异常率和数据缺口；
- [x] 对比人工倍率、模型倍率、渠道倍率的结果；
- [ ] 基于真实报告标定 Ticket Threshold、Reward 权重、预算上限；
- [x] 当前阶段采用“用户收费 × 配置倍率”的成本代理值，并在报告中明确不等同真实毛利；
- [ ] 正式 Margin-aware 运营前，让 new-api 提供不可变整数定点 Provider 成本快照。

当前实现：`meta-pulse-tool backtest --from ... --to ...` 使用与 Ingest 相同的 LOG_DB Mapper，范围按 `[from,to)`，只读 Pulse DB，不推进生产游标、不写 Ledger/Account。由于当前环境未提供可验证的真实 LOG_DB 样本，真实回放与参数定标不能伪造完成。

**出口：**得到可审计的活动成本 / 贡献毛利数字；M4 参数必须引用回测报告。

### M3｜只读产品入口

- [x] new-api `/api/pulse/*` BFF；
- [x] new-api `/console/pulse` 页面与路由；
- [x] Pulse 提供只读 `/v1/internal/me/summary`，用户由已验签 Principal 派生，不接受浏览器 user_id；
- [x] Pulse profile/summary 返回当前 Period、贡献值、可用券、等级和当前周期 Ledger；
- [x] Pulse 奖励历史只读投影 `/v1/internal/me/rewards`，仅返回当前 Principal 的安全字段；
- [x] YuanHeng 通过隔离 WebView 打开 `/console/pulse`；
- [x] YuanHeng session/API Token 改用 OS 安全存储，用户名密码不落盘；
- [x] 论坛展示 Pulse 等级，Pulse 故障时降级；
- [x] 只读灰度入口保持无 Pulse Action；正式灰度仍需部署验收。

**出口：**用户能看到数据；浏览器/桌面端不能越过 new-api 的 Pulse 身份边界，论坛绑定不能越过 Answer/new-api 双身份边界；Pulse 故障不影响登录、模型调用、充值和论坛浏览。

### M3.5｜社区独立账号与安全绑定 ✅

- [x] Answer 保留本地注册、密码、会话、资料和封禁，`EnabledOriginalUserSystem=true`；
- [x] Connector 复用 new-api 现有 SSO Bridge，不修改 new-api 源码；
- [x] flow Cookie 与 Ticket nonce 在共享 Redis 原子消费，callback 严格拒绝缺失、重复和额外参数；
- [x] `user_external_login` 增加条件生成列、单列唯一索引和不可变触发器，防账号冒领、重复绑定、换绑和普通解绑；
- [x] new-api 未证明 verified 的 Email/Avatar 不传给 Answer；本地封禁和治理角色不被 UserCenter 覆盖；
- [x] 内容采集只通过受保护绑定映射 new-api user ID，排除未绑定、绑定前、隐藏、待审核和删除内容；
- [x] 社区网关不代理 new-api/Pulse；普通请求只转发 `visit` 且保留 Answer API Authorization，callback 只转发 flow 并清除 Authorization，所有路由清除 Pulse 签名头；
- [x] 真实 MySQL 8 验证 Answer v1.7.1 schema、约束和绑定时间映射。

**出口：**社区可独立注册和登录；绑定一对一、不可静默转移；未绑定或绑定前内容不解锁权益；Pulse 故障不阻断本地登录和浏览。

### M4｜Reward 内核与 Shadow Mode

- [x] API mutation 必须使用 Idempotency-Key；
- [x] 版本化 HMAC 确定性随机，保存 random value 和 config version；
- [x] 一个 Action 只能消费一张 Ticket、生成一个 Grant 和一个随机结果；用户入口的 `trigger_type` 固定为 `pulse`，周期与内容来源只能由服务端生成；
- [x] Budget reservation 与 hard cap；
- [x] 单事务写入 Ticket Spend、Budget Reservation、Reward Grant、Settlement Outbox；
- [x] 先只生成 `pending` Grant，不真实发额度；Shadow outbox 不进入结算发送；
- [x] 同一 Action/Idempotency-Key 重放 100 次及串行化并发测试；
- [x] 真实 MySQL 并发、commit 后响应丢失、DB 重启恢复测试（已在 Compose MySQL 验收）。

**出口：**同一 Action 重放 100 次只有一个 Grant；并发不超扣券、不超预算；网络失败不重新随机。

### M5｜Settlement 与 Benefit API

- [x] new-api Grant / Query / Rollback 内部接口；
- [x] Pulse Benefit Client 使用 HMAC 服务认证、时间窗、nonce、来源绑定；仅接受无凭据/查询/片段/子路径的 HTTP(S) 根地址，响应上限 1 MiB；
- [x] Benefit payload fingerprint 和 conflict 错误已进入统一契约；
- [x] 使用 `GrantUserQuotaTx`，奖励额度 `transferable_quota=0`；
- [x] Outbox 指数退避；`dead` 表示重试耗尽且仍可 Query/Reconcile，`conflict` 表示不可自动收敛的终态完整性冲突；`reward-retry --grant-id <grant_id>` 只允许精确恢复 `dead`，先 Query 原 `source_ref`，仅 `not_found` 原子领取一次额外尝试且保留累计 attempts；
- [x] timeout 必须先 Query 原 `source_ref`，禁止更换 source_ref；
- [x] Benefit Reconciliation 可重复查询并收敛状态；
- [x] 真实 MySQL Outbox 并发 Claim（100 个 Worker 仅一次 Grant）与 Benefit timeout 后原 `source_ref` Query 恢复已验收；
- [x] rollback 调用原 source_ref，Pulse 侧只更新可审计状态；new-api 侧必须以 reversal 记录落账；内容奖励撤销使用 Idempotency-Key 并校验同 key 的 payload conflict。
- [x] Benefit 显式区分 `applied/already_applied`、`rolled_back`、`not_found`；已撤销状态不得误收敛为 settled，异常 source_ref 进入 terminal conflict 并保留预算预占待人工处置。

当前实现不会把 `shadow` Outbox 发送到 new-api；只有关闭 `PULSE_REWARD_SHADOW_MODE` 且 new-api 接收端完成验收后才会处理 pending Outbox。

**出口：**同一 Benefit 重放 100 次只到账一次；不同 payload 进入 conflict；new-api 成功但 Pulse 超时可恢复；禁止换 source_ref 有测试保护。

### M6｜周期与运营

运营只读入口已在 new-api `/console/pulse-ops` 实现，经管理员 BFF `/api/pulse/ops/overview` 访问 Pulse；社区原型的 F5 工作台不因此视为完成。部署及摄入积压验收见 [deploy/README.md](../deploy/README.md#运营入口与摄入验收)。

- [x] Period Close：active → settling → closed，可重入；
- [x] Watermark 确认、Ledger/Account 对账、周期奖励、券过期；
- [x] Period Reward 使用稳定 action ID；
- [x] Holdout 稳定分组并持久化首次 assignment；
- [x] Admin、Audit Log、冲突处理、人工财务调整；
- [x] 日指标、告警、Settlement 堆积和预算预警；
- [x] close 中断后的恢复测试（真实 MySQL 事务回滚、重入和连接重启已验收；Compose 容器重启另行执行）。

当前实现：`PeriodCloseService` 在 watermark 到达后执行 Ledger/Account 对账、Ticket 过期、周期奖励和状态迁移；`AdminAdjustmentService` 只追加 adjustment 分录并同步 Audit Log；`ExperimentService` 固化 HMAC cohort；`MetricsAggregationService` 将运营快照写入 `pulse_metric_daily`，Worker 已接入周期关闭与指标聚合。

**出口：**Period Close 重跑不重复发放；中途崩溃可继续；预算、账本、奖励和 Benefit 可对账。真实 MySQL 唯一约束、事务回滚、连接重启与故障恢复已完成条件集成验收；生产容器和基础设施演练归入第 8 节外部验收。

### M7｜内容奖励 ✅（Pulse 侧完成）

- [x] 论坛 DB 只读游标与 Content Candidate：Worker 通过可选 `FORUM_DB_DSN` 读取 Answer v1.7.1 公开问题，并经受保护绑定映射 new-api 作者；绑定时间采用严格 `<`，同秒关系不明时保守排除；原始 question ID 分页且不合格行只推进 durable cursor，未绑定/绑定前/同秒内容不采集、不反复扫描，不复制正文；论坛库不可用时仅停用内容采集；
- [x] 人工审核、档位、reason、Audit Log：管理员请求必须使用已签名 `admin` Principal，actor 不从 JSON 读取；
- [x] 独立 `content_reward` budget：内容奖励汇入通用 Reward Grant/Settlement，但预算线与 loyalty、period_reward 隔离；
- [x] 付费门槛、单用户上限、全站日上限；持久化 MySQL guard 串行化跨候选/跨实例检查，锁定后使用当前读并按 Asia/Shanghai 半开日区间聚合；未达标/超限只写审核与资格结果，不生成 Grant；
- [x] `content_award:{type}:{id}:{version}` 幂等，并校验同 action 的 payload 冲突；
- [x] 内容 Award 随共享 Grant 从 pending 同步为 settled；已结算内容计入用户/全站活跃限额，撤销后 settled → reversed 并从限额中排除；
- [x] 删除/抄袭后的 settled → reversed：撤销复用原 Grant/source_ref，Benefit rollback 与本地状态更新均可重试；撤销请求本身按 Idempotency-Key 幂等，payload 变化进入 conflict；
- [x] 内容不产生 contribution 或 ticket。

**出口：**四道防刷闸全部生效；内容奖励与忠诚度预算、账本、贡献值完全隔离。Pulse 侧代码、迁移、管理路由和回归测试已完成；正式 Answer 数据库只读账号、真实 schema、SSO 及 new-api Benefit 接收端属于跨仓库部署验收，不在本仓库内冒充完成。

## 6. 跨仓库任务清单

### new-api

- [x] 可选账号绑定复用现有 Forum SSO Bridge 与 Login Ticket，无须为绑定修改其契约；自动奖励另需付费来源和 Benefit 接收端升级；
- [ ] 生产配置 `PULSE_FORUM_SSO_SECRET` 与新社区固定 callback；付费来源升级前排空旧实例在途请求与余额批处理，再整体切换，禁止新旧钱包实现混跑；
- [x] Pulse BFF，服务端派生 user ID；
- [x] Pulse Internal Benefit API；
- [x] Benefit 重复请求 payload 比较与 conflict；严格拒绝尾随 JSON，保持 Benefit 指纹边界一致；
- [x] `/console/pulse` 路由、页面和导航入口；
- [x] 明确 `LOG_CONSUME_ENABLED` 的生产门禁：new-api 新增 `PULSE_USAGE_LOG_REQUIRED=true`，启用后拒绝后台和配置同步关闭消费日志；
- [x] 明确 refund/task/correction 关联字段：`request_id` 为主关联，`other.task_id` 为任务键，差额用 consume/refund 正负事件表达，缺失关联进入人工复核；
- [x] 完成 Provider 成本快照评估：当前不具备成本事实，先采用估算口径；正式上线前由 new-api 增加不可变整数定点成本快照并由 Pulse 只读消费；
- [x] 代码层支持 Benefit/SSO current/previous 密钥轮换、fail-closed，以及 SSO CriticalRateLimit 和 Benefit 服务身份限流；
- [ ] 生产部署完成密钥轮换、审计、限流压测与跨实例演练。

### YuanHeng Desktop

- [x] 复用 new-api 登录、2FA、session、`New-Api-User` 方式；
- [x] 通过隔离 WebView 打开控制台 Pulse 页面；
- [x] 不直接访问 Pulse、不存 Pulse 密钥；
- [x] session Cookie、API Token 迁移 OS 安全存储；
- [x] session 过期、重新登录、退出登录状态联动；
- [x] 不持久化用户名密码。

### Meta Pulse

- [x] M0-M6 主线代码、迁移和回归测试；隔离 MySQL 集成测试已纳入 CI，生产 Compose 联调仍见第 8 节；
- [x] new-api LOG_DB 只读适配器；
- [x] new-api Benefit 客户端；
- [x] BFF 签名校验；
- [x] 论坛 profile 与 content 只读适配器；
- [x] 对账、回放、回测、指标和告警；真实样本与数据库权限验收仍待完成。

### 论坛与博客

- [x] Answer 继续使用插件，不 Fork 上游；
- [x] Answer 本地注册/密码登录保持开启，new-api 绑定可选；
- [x] 一对一不可变 Binding Guard 与共享 Redis flow/nonce；
- [x] 未验证 Email 不自动绑定，本地封禁/资料/治理权保持 Answer 权威；
- [x] Pulse 不可用时徽章降级，不阻断本地登录或浏览；
- [x] 内容仅在绑定后进入候选，且不产生 contribution/ticket；
- [x] 博客独立使用 VitePress，内容不接入经济账本。

## 7. 待决策事项

### D1｜毛利事实源（已决策）

当前 new-api 日志有用户收费 `quota` 及限定路径的付费来源凭证，但没有 Provider 成本。M2.5 使用“用户收费 × 配置倍率”的估算口径，报告和预算告警必须标注“成本代理值”；正式 Margin-aware 运营前，new-api 需要新增不可变整数定点成本快照（金额、币种、Provider/价格版本），Pulse 仅只读消费。

### D2｜Period 口径（已决策）

全局统一周期使用半开区间 `[start,end)`、Asia/Shanghai（UTC+8）；按日志 `created_at` 归属，Ingest 时间只用于水位线和延迟指标。实现与测试已对齐。

### D3｜Refund / Correction 口径（已决策）

`request_id` 是普通消费与异步任务退款/差额结算的主关联键，任务使用 `other.task_id` 辅助审计，明确的 `origin_log_id` 等历史字段优先。差额不新增日志类型：补扣记 consume，退回记 refund，并保留预扣/实际额度。没有稳定原消费关联的记录进入 `manual_review` 与人工对账，禁止直接计入贡献。

### D4｜社区域名与 Cookie 拓扑（已决策）

使用新的独立社区域名，精确根路径由 METAR 正式壳层提供，Answer 继续负责原生页面/API，`/blog/` 由 VitePress 提供；new-api 保持原域名和服务器。社区网关不代理 new-api/Pulse，普通请求只转发 `visit` 并保留 Answer API Authorization；callback 只转发 flow 且清除 Authorization；所有路由清除 Pulse 签名头，容器默认不发布宿主机端口。

### D5｜Ticket Debt 展示（M3 前）

技术上保留 debt，产品上决定显示“欠券/抵扣中”还是只显示可用券，避免用户误认为系统漏发。

### D6｜内容奖励档位（M7 前）

论坛先以纯荣誉模式观察内容质量和灌水率，再确定额度档位、付费门槛和限额。

## 8. 当前未冒充完成的外部验收

以下是必须由真实外部系统、账号、流量和密钥完成的上线验收；本仓库的加固、回归和 CI 不能替代真实结果：

- new-api `LOG_DB` 只读账号、Pulse 独立数据库及无主库写权限；
- 真实 LOG_DB 回放与参数定标；Provider 成本快照的正式接入仍待 new-api 变更；
- 新社区正式域名、TLS、Answer 初始化/邮件发送、本地注册、绑定/登录、等级降级和跨实例 flow/nonce；
- new-api 生产 SSO secret/callback 验证，以及付费来源/Benefit 版本的排空、整体升级与回滚验证；该钱包升级不能以新旧实例混跑替代验收；
- new-api Benefit 真实到账、重放 100 次、timeout Query、rollback 及密钥轮换演练；
- 生产环境的 SSO/Benefit 审计、限流压测、真实域名和跨实例 Redis nonce 演练。
- 服务器首次部署与更新脚本已纳入仓库，但仍需在真实服务器完成 Docker、网络、备份和故障恢复演练。
- Usage 分批续跑提供 `deploy/update.sh --accept-ingest` 只读验收：核验 commit、实际批量、至少三个批次与游标前后快照；无流量为“证据不足”，生产续跑及追平结论仍待真实窗口证据。

本轮使用隔离的 MySQL 8/Redis 容器验证了本地数据库回归与生产配置下 API/Worker 原生进程启动；这些结果不等于真实 new-api、Answer 或服务器部署验收。

## 9. 测试底线

以下测试必须长期保留：

| 场景 | 里程碑 | 要求 |
|---|---|---|
| Usage 重放 100 次 | M2 | 真实 MySQL 唯一约束（已验收） |
| Action 重放 100 次 | M4 | 一个 Grant、一个随机结果（真实 MySQL 已验收） |
| Benefit 重放 100 次 | M5 | 只到账一次 |
| Period Close 重跑 | M6 | 不重复发放（真实 MySQL 已验收） |
| 并发 Pulse | M4 | 不超扣 Ticket、不超 Budget |
| DB commit 后响应丢失 | M4 | 同 key 可恢复 |
| Benefit 成功但 Pulse timeout | M5 | Query/Reconciliation 恢复 |
| Ledger/Account 重建 | M1 | 可重建、可对账 |
| Login Ticket 重放 | P0/M3.5 | forged/expired/future/replay 拒绝，flow+nonce 原子消费 |
| 账号绑定并发/转移 | M3.5 | 双向一对一，UPDATE/DELETE/复合索引削弱均拒绝 |
| 内容身份映射 | M3.5/M7 | 只认受保护绑定，未绑定/绑定前内容排除 |
| BFF 越权/签名重放 | P0 | 浏览器不能伪造身份 |
| 签名请求体超限/尾随 JSON | P0/M5 | 超过 64 KiB 或存在第二个 JSON 值时拒绝，且不消费 nonce |
| 内容撤销重放/同 key 改 payload | M7 | 只执行一次，改 payload 返回 conflict |

内存 fake 不能替代真实 MySQL 唯一约束测试；所有人工调整、冲正、rollback 都必须有审计断言。

## 10. 推进顺序

```text
P0 跨仓库身份/服务契约与 Cookie 安全
  ↓
M0 Pulse 地基
  ↓
M1 Ledger
  ↓
M2 Usage Ingest
  ↓
M2.5 真实回测
  ↓
M3 new-api UI + YuanHeng 入口 + 论坛等级
  ↓
M3.5 Answer 独立账号 + 可选安全绑定
  ↓
M4 Reward Shadow Mode
  ↓
M5 真实 Benefit Settlement
  ↓
M6 Period / Admin / Experiment
  ↓
M7 内容奖励
```

博客和 Answer 基础部署可以并行，但论坛公网开放必须等待 P0；内容奖励必须等待 M5，并经过纯荣誉观察期。

## 11. 工程约束

- 仓库根不是 Go module，Go 命令必须显式列出模块路径；
- domain 不依赖 Gin、GORM、Redis 或 new-api SDK；
- Redis 只做缓存、nonce、限流、短锁和租约，不能成为事实源；
- 不用浮点做金额、贡献值、余额、预算或券账；
- Period active 后冻结核心经济配置；
- 任何改变系统边界、事实源、幂等、结算、身份或状态机的实现，都必须同步更新架构文档。


## 12. 可靠性加固与回归

- [x] Action 跨周期/关闭后重放使用稳定身份；换 key 不能让同一 action 再发奖，同 key 改 payload 返回 conflict；兼容旧版周期范围记录，歧义结果交人工对账。
- [x] API/Worker/Tool 按角色检查生产密钥；Worker 不持有 BFF/Admin 密钥；新增不连接数据库的 `config-check --role` 和真实 Compose 渲染回归。
- [x] Worker 每项任务独立循环、独立超时、单任务不重叠；慢数据源不再使后续结算/对账继承过期 context。
- [x] 更新不初始化/轮换凭据；先加锁，缺配置/占位密码即停止；原文件备份可验证，外部 shell 应用变量不能隐式覆盖 Compose。
- [x] Worker 提供私网业务监控与 `/readyz`；指标接入已提交运营快照，增加未知值、采集失败/最近成功时间、周期和任务失败计数；API 不再发布未采集的业务零值。
- [x] CI 执行部署脚本回归、生产角色配置门禁、隔离 MySQL 事务/并发/重放与恢复测试；集成入口缺少 DSN 时失败，不允许全跳过后显示成功。
- [x] 社区绑定完成对抗性回归：Ticket/callback/flow 重放，Redis/Guard 故障，一对一并发约束，UPDATE/DELETE/绑定时间篡改，复合索引与布尔分组削弱，跨角色密钥复用，未验证 Email、本地封禁、同秒绑定内容及连续不合格游标推进。
- [x] 论坛集成测试增加可丢弃 schema 名门禁，防误把会 DROP Answer 测试表的 DSN 指向业务库。

历史验证记录（2026 年 9 月 6 日）：新增入口 `make test-forum-integration` 顺序执行 Binding Guard 与 Answer 内容映射真实 MySQL 回归；CI 与 Pulse 财务集成测试共用隔离 MySQL schema。当时已实际通过 `make fmt`、`make test`、全量 `go test -race`、`make vet`、`make deploy-config-test`、`make build-pulse`、`./deploy/nginx/test-config.sh`，以及一次性 MySQL 8 容器中的 Pulse/论坛集成回归。这些是当时版本的证据，不替代当前版本验证。完整本地验证命令为 `make fmt test vet deploy-config-test build-pulse` 与 `./deploy/nginx/test-config.sh`。Answer 镜像构建仍需在可访问 Docker Registry 的 CI/服务器执行。

该次发布注意：先备份并应用 `00009_action_replay_indexes.sql`，排空旧 API 写请求，禁止新旧 Action 实现并行发奖。Prometheus 需要新增 Worker `:8089` 内网抓取及采集过期告警。当前自动奖励版本还需应用 `00010`、`00011` 并按 `REWARDS_ROLLOUT.md` 完成升级。生产身份、真实额度到账、网络和备份恢复演练仍保留在第 8 节，不能直接关闭 Shadow Mode。


## 13. 社区自动到账交付

- 已接通 Answer 认证社区 BFF、独立角色/密钥、同源写保护、本人权益/规则/抽奖/原action查询及正式前端。
- 奖池创建一次固化资金策略/阈值/权重/预算；旧周期不能原地开放奖励，数据库冻结核心配置。
- new-api 付费来源凭证正向归因，Pulse 仅记 paid 部分并对 proof 永久去重；首版支持范围见第 2.2 节，历史余额与未覆盖来源保持 unknown，不能补填为付费。
- new-api独立事务限额、默认关闭、账号风险冻结、撤销密钥隔离与余额不足保护。
- `PULSE_ACTIONS_ENABLED` 与 `PULSE_BENEFIT_ENABLED` 默认 false，Shadow Mode 默认 true；缺少独立社区 BFF 密钥时仅权益入口不可用。测试与发布不代表生产开放；真实配置、付款来源和小额到账按 `REWARDS_ROLLOUT.md` 验收。

## 14. METAR 管理员配置

- 新增社区管理入口、管理员实时角色/激活状态复核，以及显式管理密钥配对；无需 new-api 绑定。
- 公共运行参数与分角色密文落入 Pulse DB，配置版本、幂等响应和审计同事务；API/Worker 私钥分卷，发奖密钥只由 Worker 解密。
- API 新请求和 Worker 新任务使用最新配置，失败不回退旧开关/密钥；随机种子和 Period 经济参数不开放修改，结算目标登记后锁定。
- 新增迁移 `00012`、私钥卷备份、并发/重放/权限/密文隔离/丢响应恢复回归。真实服务器升级、首次配对、私钥恢复演练及实际到账仍需部署验收。

## 15. 网页经济周期配置

- 管理员可在 Pulse 配置页设置新周期贡献倍率与产券门槛，并一次创建完整奖池；已启用周期只读。
- Answer 管理身份复核、固定 BFF 路由、同源写保护、整数校验、事务幂等与审计复用既有安全边界。
- MySQL 回归覆盖 100 次并发重放、不同请求创建重叠周期的冲突以及刷新后读取保存值；网页覆盖精确小数、丢响应恢复、旧后端降级。生产更新仍需按发布流程部署，不自动变更真实周期或发奖开关。

## 社区成长扩展

- 社区 EXP 独立账本、五倍等级门槛、签到、观察期内容事件、来源撤销、规则版本、成长页与管理入口。
- 真实 MySQL 并发/幂等/上限/撤销回归纳入 CI；本地真实 Answer 验收与线上部署分别记录。
- 已实现 Pulse 经验奖项独立预算、community-bff 领取/确认、来源撤销和持久重试；额度 Worker 隔离 EXP，已生效奖池不修改。
- 本地 MySQL 验证 100 次并发抽奖/确认/撤销、超过历史分页窗口领取、确认失败后重试与迟到消息防复活；真实生产升级和新周期启用仍分别验收。

## 未用券统一最新规则与原请求恢复（v0.2.38）

- 新抽奖的奖项、概率和预算来自最新规则，扣券账本仍归原发放账户；原有效期与历史事实不改写。
- 统一入口与余额，最多五次签名选择支持跨批次五连抽；各次选择纳入 v3 指纹，规则切换、目标耗尽和跨期重新确认。
- v1/v2 已提交结果和拒绝回执原样恢复，未提交请求要求升级确认；规则发布与首次抽奖使用共同事务锁及当前读。
- 管理员披露新规则覆盖全部未用券，历史预算只用于原奖励结算。发布不等于生产部署；每日券、新消费门槛、概率和成长参数继续待设计。

### v0.2.39 奖池预设与概率可读性

沿用统一最新规则的创建、执行与恢复机制，在管理员表单提供已确认七档方案：API 50%，单券 API 期望 0.25 ⚡️；EXP 1/4/20，对应有效券期望 2.76、到期券期望 5.52。预设仅替换奖项，不重置产券、期限或预算设置。百分比及期望使用整数比值计算，用户查看实际已发布规则。已有有限预算不自动复制，需独立核定新预算。本版不改变后端随机/预算语义，也不增加每日券或统一周预算；线上参数与真实账号验收仍须在部署后另行完成。

### v0.2.41：收紧 Pulse 用户页面

用户奖池概率面板移除，记录改为「查看奖励记录」折叠入口，默认收起。管理员概率预览与规则发布继续沿用 v0.2.39；后台规则选择、重试及结算查询保持原语义。刷新保留当前展开状态，记录仍可查看完整金额、时间、状态与编号。

## 社区文字聊天（v0.2.52）

已实现：顶部聊天入口替代重复发布按钮；一对一私聊、显式群邀请和确认、群成员/群主治理、未读与增量消息、撤回、屏蔽及报告处理。复用 Answer 本地账号和 MySQL，Pulse/new-api 不在聊天依赖链上。

出口验证包括 MySQL 并发 100 次同 key 发送仅一条、双向同时建私聊、成员边界/重新加入、未激活/封禁/管理员降权、限额、历史分页与旧消息撤回增量；本地真实 Answer 三账号验收私聊、建群、邀请确认、未读、草稿、单条举报、响应丢失后的原请求恢复，以及桌面/手机中英文深浅主题。CI 将聊天事务测试加入 MySQL 8.0/8.4 矩阵。文字以外的媒体、推送、在线状态和自动保留策略不在本版范围；生产部署和实际运营容量验收仍单独执行。

聊天发布复核补充（v0.2.53）：关群与待确认邀请取消为同一事务；旧已解散邀请不占名额；已解散群组允许成员主动退出。增加关闭、邀请容量释放、群主/成员退出及历史隔离回归。


## 2026-11-06 授权扩展：社区赠券

新增有上限的社区获券来源（后续 v0.2.82 已取消 API 消费获券），复用已有签到、Answer 互动事实、保护绑定和 Pulse 账本/奖池。规则、上线时间、跨日和恢复边界见 [社区赠券](COMMUNITY.md#社区互动与签到赠券)；不改变 new-api 计费或把社区互动计为贡献。代码验收必须覆盖真实隔离 MySQL 的来源过滤、分项阈值、日上限、100 次并发重复交付、丢响应和抽奖；部署及普通用户线上领取仍是独立验收。

## 已授权调整：取消消费获券（2026-11-06）

v0.2.82 移除 UsageIngestService 的券发行路径，实时采集与历史补录只计贡献。保留历史券、奖励和绑定交付边界，社区任务仍按 2+3+1 发券。用户入口和管理兑换门槛同步移除；消费重放、跨规则、退款/补录、旧券抽奖和社区券隔离均须验证。发布与生产 Worker 升级分别验收。


## Vibe Coding 集市扩展（2026-11-07 授权）

首版复用 Answer 社区事实，提供项目/想法目录、GitHub/演示链接、人工审核、作者维护、关联作品和受限 iframe；发布经原生介绍帖再收录，不另建帖子/评论系统。核心经济链路保持现有里程碑边界。验证包括请求边界、规范化幂等/100 路并发重放、live 快照隔离、内容治理、原生导航和前端恢复。真实上线依次完成生产备份、正式更新脚本、健康检查和页面验收；不以设计文档或模拟页代替生产交付。详见 [集市说明](VIBE_CODING_MARKETPLACE.md)。

## 签到资格调整（2026-12-23）

个人空间、签到抽奖和后台补录共用每日领取结果。验收未绑定拦截、昨日正消费正常签到、零消费或已确认无记录仅领 0.01 闪、核实失败可重试，以及赠券日和跨日重放。未绑定成员仍可正常使用论坛与内容经验。见[社区签到规则](COMMUNITY.md#社区互动与签到赠券)。

## 2027 年元旦奖励方案

签到分档、长期奖池预约、原券保护和管理员回避须联合验收。确认切换前后签到、跨月补录、不同来源的混合券、原截止时间、管理员预览与真实抽取一致，重复操作不重复消费。Git 发布与正式环境安装、启用和验收是独立步骤。

### 全员新年见面礼独立验收

单独验证首周首尾、未登录与绑定后返回、活动中新绑定、每账号一次、双活动互不排斥、重复提交、未确认状态和到期后原单恢复。验证手机和桌面从活动列表、贺信进入，无自动领取。上线验收须独立于本地测试；先核实正式活动和邮件素材可访问，再按社区活动邮件订阅偏好投递。

### 元旦红包独立验收

将元旦自然日的固定红包与长期规则分开验收。检查定额名单不可替换、原单可重放、三类金额守恒、管理员独立定额、未绑定排除、北京时间跨零点、游客与登录返回、并发领取、金额不符拒绝、延迟确认和未领取过期。完整批次无法冻结时不发放。测试与 Git 更新不代表人工评审、正式启用或实际到账。

## v0.4.0 · Connect 四组能力一次集成

公开检索、授权和待审内容、社区工具市场与限定知识库、小衡工具及管理员日报使用一套[交付与验收清单](CONNECT.md)。默认关闭站点服务；真实客户端授权、站点证书、独立数据卷备份和可选上游联调均为发布现场验收项。CI、源码推送、构建通过均不代表已在现网站点启用。

## Connect · 论坛管理员专用管理模式

[管理模式](CONNECT.md#论坛管理员专用管理模式)单独部署验收。出口条件：默认关闭、仅 Answer 实时管理员可授权、三个管理范围与会员权限互斥、角色变更和撤销即时复核；工具暂停、应用断开、市场退回及下架只有在站内本人明确确认后生效。覆盖过期、并发重复、版本冲突、重新启动、客户端和移动网页。不触发正式环境变更作为本地验证手段。

[会话策略](CONNECT.md#会话与安全策略)追加出口：支持续期的登记与旧版短期连接分开验收；验证混合权限取短、闲置和绝对到期、轮换重放撤权、角色变化、在途复核绑定、策略冲突及按类别终止旧授权。核对策略升级、审计过期清理、重启和恢复时授权不复活。
