# Meta Pulse｜元衡脉冲计划

[METAR Connect](docs/CONNECT.md)（v0.4.0）：让 AI 客户端查询公开讨论、模型与项目，按用户授权查看本人信息并交接待审草稿。包含创作者知识库、工具市场和小衡助手。独立可选服务，默认关闭。另有仅限论坛管理员的[管理模式](docs/CONNECT.md#论坛管理员专用管理模式)，单独开启、授权和站内复核。

[METAR 2.0 · AI 创造者社区](docs/COMMUNITY_V2.md)（v0.3.0）：从发出求助、找到答案，到关注作者、阅读专栏和发布作品。指南包含移动端入口、小衡的本地处理范围、升级依赖与验收清单。

按 API 消费记贡献、直接发券已退役。签到只核对绑定账号昨日是否有消费。社区签到赠券、抽奖、额度与经验奖励继续运行；历史贡献仅保留审计。升级边界见 [架构说明](docs/ARCHITECTURE.md#当前边界api-消费贡献已退役2026-11-08)。

社区管理员可从头像菜单进入「社区经营」，查看活跃、留存、注册转化与内容回应并维护用户运营标签，详见[指标定义与运营建议](docs/COMMUNITY_ANALYTICS.md)。

**元衡脉冲计划（Meta Pulse）是以社区为主要产品入口、以社区参与权益为增长内核的用户社区与回馈系统。**

社区账号由 Apache Answer 独立管理，注册、讨论、内容经验和成长等级无需 API 绑定。签到需绑定元衡 API 账号：北京时间昨日有消费可正常签到，领取经验和随机闪，周一、周五各赠 3 张券；昨日无消费仅可领取 0.01 闪，不计连续签到。消费本身不产生贡献或券。见[社区签到规则](docs/COMMUNITY.md#社区互动与签到赠券)。

社区参与链路为：

```text
符合条件的周一、周五签到 → 限额抽奖券 → 抽奖 → 奖励交付
```

用户看到的是“**符合条件的签到 → 获券 → 抽奖 → 获得回馈**”；后台运行的是 **Economics + Ledger + Idempotency + Budget + Reward + Settlement + Experiment**。

## 为什么做

元衡当前 C 端 API 业务天然容易陷入价格、模型数量和通道稳定性的横向竞争。Meta Pulse 的目标不是把元衡做成游戏平台，而是：

- 提高真实付费用户留存；
- 提高有效社区参与；
- 通过签到与有效互动形成社区成长；
- 建立不只依赖低价 Token 的产品差异化；
- 沉淀可复用到 Enterprise FinOps、AI Analytics、Provider Health、模型情报和智能路由的数据能力。

战略边界：

> **C 端养现金流，B 端建壁垒。**

## 与 new-api 的关系

```text
new-api = 模型调用与资金事实源
Meta Pulse = 社区任务与增长权益系统
```

`new-api` 继续负责用户、API Key、模型请求、Provider/Channel、计费、充值、余额、订阅和消费/退款日志。

Meta Pulse 负责社区任务脉冲券、长期经济规则快照、Reward、Budget、Experiment、增长分析和奖励结算状态。数据库中的历史快照保留发券来源与已中奖奖励的审计记录，不再作为用户可见的周期概念。

管理员在 **Pulse 配置 → 设置奖励规则** 配置额度资格天数（默认 30 天）、奖项权重和预算。规则长期生效，用户参与需社区账号活跃、保护绑定和可用券（历史已发券或限额社区赠券）；新券满设定天数后仅抽经验，普通券使用最新奖池，2027 年切换前已发且闪电资格仍有效的旧券保留原奖池，所有券的原有效期不变，API 消费不再记录贡献或发券。详见 [管理配置说明](docs/METAR_ADMIN_SETTINGS.md)。

论坛与博客构成社区层，负责注册登录、搜索引流、内容沉淀和等级展示。Answer 是社区身份事实源；new-api 是 API/资金身份事实源；二者通过一对一、不可静默转移的可选绑定关联，详见 [docs/COMMUNITY.md](docs/COMMUNITY.md)。

硬原则：

> **Pulse 故障不得影响 new-api 模型调用、计费、充值和余额，也不得阻断论坛本地登录或浏览。**

社区网页登录采用 30 天滑动有效期，每次有效认证访问续期；已有未到期会话下次访问自动沿用新期限。需部署新版 forum 才生效，详见[社区会话说明](docs/ARCHITECTURE.md#社区会话滑动保留)。

社区注册支持 Cloudflare Turnstile，部署后需在 Answer 后台配置并启用，见[验证码配置与验收](services/forum-plugin/captcha-turnstile/README.md)。

## 技术栈

- Go 1.22+
- Gin
- GORM
- MySQL 8.0+
- Redis 7+
- React 18 / Vite / Semi Design（new-api 控制台）与 METAR 静态社区壳层
- Apache Answer（论坛）/ VitePress（博客）
- Docker / Docker Compose / Nginx

## METAR 前端改造

`metar-frontend/` 保留 43 个页面入口的离线视觉/交互原型；原型仍只使用本地 mock，**不能直接部署**。正式实现位于 [`metar-frontend/production/`](metar-frontend/production/)，已经与原型彻底分离，并接通 Apache Answer 的真实只读能力：

- 发现、问题列表、详情、回答、话题与搜索；
- 当前用户、个人资料、收藏、通知与账号绑定状态；
- 右上角「更多」中切换中英文界面，与 Answer 原生论坛共享浏览器语言偏好；
- Answer 原生登录、注册、找回、发帖和写操作入口；
- VitePress 知识库入口，以及未登录、未激活、未绑定和服务不可用状态。

首页 `/` 与 `/latest` 共用 METAR 讨论列表，提供作者时间线和紧凑模式，保留筛选、连续加载和 History 导航。[Android / iOS 客户端](mobile/README.md)共用社区主题，独立安装。精确 `/questions`、`/discover` 加载同一壳层并规范到 `/latest`，旧 Hash 链接继续可用。个人中心、顶栏和声望榜保留。帖子详情、发帖、`/users/*`、`/answer/api/*` 等路径仍由 Answer 原生 UI/API 负责，因此前端回退不会修改社区数据、会话或权限规则。Pulse 用户权益通过受 Answer 身份保护的社区 BFF 接通总览、奖池、抽奖及奖励记录；默认关闭新抽奖，未完成配置时明确显示不可用状态。后续阶段见 [`docs/METAR_FRONTEND_REFACTOR_PLAN.md`](docs/METAR_FRONTEND_REFACTOR_PLAN.md)。

管理员可在 `/admin/pulse` 显式载入 **5 ⚡️ 期望方案**：额度中奖率 90%，奖励 1/3/10/30/100/500 ⚡️，有效券平均 5 ⚡️ 与 0.57 EXP，到期券平均 5.7 EXP。管理员预览按当前配置计算概率，加载预设不会改动有效期；核对保存才生效。参数见 [管理员配置](docs/METAR_ADMIN_SETTINGS.md)。

本地验证：

```bash
make test-community
make build-community  # 产物写入现有博客静态卷的 metar/ 子目录
```

管理员可从 `/admin/users` 使用原生「添加用户」批量创建社区账号；启用「管理员账号切换」插件后，可从用户列表「切换登录」并返回管理员。操作与恢复见[社区账号管理](docs/ACCOUNT_MANAGEMENT.md)。

管理员「[内容运营](docs/CONTENT_OPERATIONS.md)」支持 JSON 导入多运营账号发帖、定时回答及楼中楼；可使用[示例文件](docs/content-operations-example.json)修改账号、内容和时间，预览确认后服务端执行。

社区新增 [Vibe Coding 集市](docs/VIBE_CODING_MARKETPLACE.md)：项目与想法讨论、GitHub/演示、投稿审核与站内体验入口位于 `/marketplace`，复用社区账号和原生讨论。

## 快速开始

正式版本、下载附件及指定版本升级见 [发布与部署](docs/RELEASE.md)。发布页为 [GitHub Releases](https://github.com/nanashiwang/meta-pulse/releases)，已有服务器使用 `metar update --release v0.2.0`。

### 服务器首次部署

Meta Pulse 使用独立的 Pulse MySQL、Redis、API、Worker 和 Answer 容器；new-api 继续在原服务器独立运行。正式社区首页为 `https://metarhub.com/`，Answer 原生论坛路由继续位于同域名，博客位于 `https://metarhub.com/blog/`，`www.metarhub.com` 跳转主域名。推荐在 Linux 服务器执行：

```bash
git clone https://github.com/nanashiwang/meta-pulse.git /opt/meta-pulse
cd /opt/meta-pulse
./deploy/install.sh
```

首次执行会创建 `/opt/meta-pulse/.env` 并生成随机凭据。填写真实的 `NEWAPI_LOG_DSN`（只读账号）、`NEWAPI_INTERNAL_BASE_URL` 和可选的 `FORUM_DB_DSN` 后再次执行。论坛启用后，在 Answer 后台配置插件。本地论坛和可选账号绑定复用 new-api 已有 SSO Bridge，配置 `PULSE_FORUM_SSO_SECRET` 与固定 callback 即可；自动抽奖还必须升级独立运行的 new-api 付费来源证明及 Benefit 接收端，完成限额和实际到账验收，不能仅靠 SSO 配置开放。无需在社区服务器再部署一套 new-api。脚本在配置不完整时会安全退出，不会删除数据卷。

### 一键更新

已部署的服务器可以一次性安装 `metar` 管理命令（默认写入 `/usr/local/bin`，需要相应权限）：

```bash
cd /opt/meta-pulse
./deploy/update.sh --ref main
bash deploy/install-cli.sh
metar
```

`metar` 打开数字菜单；也可直接执行 `metar update`、`metar restart`、`metar stop`、`metar start`、`metar status`、`metar logs pulse-worker -f`。`metar uninstall` 需输入确认词，只移除容器和网络，保留数据卷、配置与源码。停止/重启/卸载覆盖整套 METAR 服务，包括社区和数据库；不操作独立的 new-api。

`metar update` 复用下方更新脚本，支持 `--ref main --skip-forum`。首次安装命令只是注册快捷入口，不会部署或升级服务；注册后无需手动 `git pull`，后续直接使用 `metar update`。自定义配置与普通用户安装见 [管理命令说明](deploy/README.md#metar-快捷管理命令)。

```bash
cd /opt/meta-pulse
./deploy/update.sh
```

更新脚本会先加锁、只读校验已有配置，先 fetch 检查远程提交；同分支同提交也要核对所选容器的运行版本；确认落后时最多自动补建一次。实际更新先备份数据库和原配置、fast-forward 合并代码、执行迁移、重建服务并检查 API/Worker 的 `/readyz`。全部验收成功后默认保留最近 1 份成功部署备份，并回收更早的失败/中断备份；最新失败、旧版无状态和显式固定备份仍保护；`--backup-preview` 仅预览，`--backup-keep N` 配置数量（0 禁用清理）。自动补建失败、版本无法确认或有配置变更时，先核对原因，再显式使用 `metar update --force`；显式 `--release` 保留完整重建。更新不会生成或轮换凭据；配置缺失时必须先恢复原配置。详细参数、日志、回滚和外部依赖见 [`deploy/README.md`](deploy/README.md)。

Pulse API 不持有发奖用的 `PULSE_SERVICE_HMAC_SECRET`，该密钥只交给 Worker 与 new-api 接收端；API 按需配置独立 `PULSE_ROLLBACK_HMAC_SECRET`，仅用于受控查询和撤销。Worker 不持有撤销、BFF 或 Admin 密钥。

更新后自动摄入验收：`./deploy/update.sh --ref main --accept-ingest`。只读观察三个以上 Worker 批次及游标前后变化；无流量时输出“证据不足”，不宣称追平。详见 [验收命令](deploy/README.md#自动摄入验收只读)。

### 本地验证

```bash
python3 .agents/workflow.py doctor # project-decision-kit 安装完整性检查
make verify-notes # 工具完整性、决策笔记结构、链接与归档校验（需 Python 3.9+、Bun）
make test       # Go 测试 + 部署脚本 + METAR 正式前端测试
make test-community
make vet
make deploy-test
make deploy-config-test  # 生产 Compose 配置 + API/Worker/Tool 最小权限校验
# FORUM_INTEGRATION_DSN=.../forum_integration?... make test-forum-integration
```

### 运行监控与数据库回归

- API 的 `:8088/metrics` 提供 HTTP 指标；Worker 的 `:8089/metrics` 提供账本、结算、预算、周期失败与任务失败指标。两者均只允许内网采集，不发布宿主机端口。
- 业务指标必须同时检查 `meta_pulse_operations_up` 和最近成功采集时间，不能把未采集/过期数据当作正常。
- `make test-integration` 必须显式提供专用测试库的 `PULSE_INTEGRATION_DSN`，执行真实 MySQL 事务、100 并发/重放、跨周期和旧版幂等恢复测试；**禁止指向业务数据库**。CI 自动创建隔离 MySQL。
- `make test-forum-integration` 验证 Answer v1.7.1 表结构、一对一不可变绑定及绑定后内容映射；测试会重建表，schema 名必须以 `_integration`、`-integration`、`_test` 或 `-test` 结尾。
- 新的开启操作使用统一入口、新的 `action_id`、`Idempotency-Key` 和服务端 v3 选择凭据；响应丢失时复用原协议及全部原值，即使期限已过，也恢复首次结果或拒绝回执。

## 仓库结构

Monorepo，三条 track 并行推进：

```text
meta-pulse/
├── go.work                          Go 工作区（pulse + forum plugin）
├── services/
│   ├── pulse/                       Track A｜Pulse 主线
│   │   ├── cmd/{api,worker,tool}/
│   │   ├── internal/
│   │   ├── migrations/
│   │   └── Dockerfile
│   ├── forum/                       Track C｜论坛构建定义
│   │   └── Dockerfile               重编译 Answer + 插件
│   └── forum-plugin/
│       └── user-center-pulse/       可选账号绑定 + 等级徽章插件
├── sites/
│   └── blog/                        Track B｜VitePress 博客
├── deploy/nginx/                    HTTPS 分域网关与 Cookie 隔离
└── docs/
```

Apache Answer 源码不进入仓库，通过官方镜像与 Go module 引入。

## 文档

- [项目总览与已实现入口](docs/OVERVIEW.md)
- [完整项目架构](docs/ARCHITECTURE.md)
- [社区架构（论坛 + 博客）](docs/COMMUNITY.md)
- [实施计划（里程碑与出口标准）](docs/IMPLEMENTATION_PLAN.md)
- [工程约束](AGENTS.md)
- [能力地图](docs/FEATURE_MAP.md)与[决策笔记工作流](docs/AGENT_NOTES.md)
- [基础设施解耦、备份与恢复](docs/INFRASTRUCTURE.md)
- [数据库迁移说明](services/pulse/migrations/README.md)
- [服务器一键部署与更新](deploy/README.md)

## 社区抽奖与自动到账

METAR 管理员可在 `/admin/pulse` 配置额度换算、抽奖开关、影子模式与各用途的 HMAC 密钥，并通过「设置奖励规则」保存长期生效的奖励有效期和奖池规则。已保存的规则快照用于审计，所有未用券的新抽奖统一采用最新规则，不在产品界面展示周期切换。首次在 Answer 插件后台完成管理通道配对，之后无需为这些参数反复修改 `.env` 或重启；密钥按 API/Worker 分角色加密，保存有版本校验、幂等与审计。启用、备份和恢复步骤见 [METAR 管理员配置](docs/METAR_ADMIN_SETTINGS.md)。

代码已接通绑定本人账号的自动到账链路、Pulse 预算与 new-api 独立金额上限、操作恢复和独立撤销权限。新抽奖与新到账默认关闭，新奖池需审计创建与真实环境验收。签到复用昨日消费统计，不读取日志库或付费来源证明。配置和发布步骤见 [REWARDS_ROLLOUT.md](docs/REWARDS_ROLLOUT.md)。

长期奖励安排：自北京时间 2027 年 1 月 1 日起，符合条件的签到可得 0.01～0.75 闪，平均 0.30 闪，周一和周五仍各赠 3 张券。有效新券每抽最低 0.50 闪、平均 0.90 闪并保留 10% 附加经验机会。切换说明见 [社区规则](docs/COMMUNITY.md)。

## 当前状态

**P0–M7 功能里程碑已落地；社区身份已调整为“Answer 独立账号 + 可选绑定 new-api”，并补齐数据库约束、重放防护、内容映射和网关隔离。正式上线仍需真实外部环境验收。**

当前保留范围包括：社区赠券、Ledger/Account、确定性 Reward、Hard Budget、Transactional Outbox、Benefit Query/Reconciliation/Rollback、可重入 Period Close、运营审计与指标，以及论坛本地注册、一对一不可变绑定、Pulse 徽章和独立预算的内容奖励。

运营只读页面已位于 **new-api `/console/pulse-ops`**，由管理员 BFF 接通 Pulse 周期、经济规则和摄入游标；它不属于 METAR 社区原型后台。部署时需核对两端独立的 Admin 密钥与私网地址。运营接口明确返回消费已退役，保留账本、预算及结算诊断。

仍需完成的外部验收包括new-api Benefit 实际到账与密钥轮换、社区正式域名、Answer 初始化/邮件发送、跨实例 Redis flow/nonce 和生产灰度。明细见 [实施计划第 8 节](docs/IMPLEMENTATION_PLAN.md#8-当前未冒充完成的外部验收)。

实现不得改变 `docs/ARCHITECTURE.md` 定义的系统边界、事实源和工程红线，以及 `docs/COMMUNITY.md` 定义的社区层边界。里程碑、出口标准和外部验收清单见 `docs/IMPLEMENTATION_PLAN.md`。

全站列表首页提供[成员公共聊天室](docs/COMMUNITY.md#首页公共聊天室)，可边看帖边聊天。顶部的[私聊与群组](docs/COMMUNITY.md#社区私聊与群组v0252)仍按原会话成员隔离。聊天使用已激活的 Answer 社区账号，无需绑定 API。消息随 Answer 数据库备份。
