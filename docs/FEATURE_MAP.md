# Meta Pulse: capability map

Code and test entry points rechecked on 2026-10-17 against v0.2.65 (f0125ba), with project-decision-kit integration below. This is a scoped navigation aid, not a complete product audit or a replacement for [existing guidance](../docs/ARCHITECTURE.md). Recheck implementation when using it; extend entries only as tasks confirm the relevant behavior. Do not treat roadmap ideas as implemented features.

| Capability | Entry / UI | API / orchestration | Implementation / data | Review boundary |
|---|---|---|---|---|
| 服务条款与隐私政策（2026-11-09） | 页脚「服务条款」`/tos`、「隐私政策」`/privacy`（METAR 壳，站内路由） | 无接口；`legal.js` 由构建从 SEO 正文生成并按需加载 | 唯一正文在 [seo-pages.json](../metar-frontend/production/src/seo-pages.json)；路由需登记于[共享路由清单](../metar-frontend/shared/routes.json)，再由[生成器](../metar-frontend/shared/generate-routes.py)同步浏览器、插件和[网关白名单](../deploy/nginx/meta-pulse.conf)；[构建](../metar-frontend/production/build.py)、[渲染](../metar-frontend/production/src/app.js) | 仅中文，英文界面提示以中文为准；新增数据处理须同步隐私政策；不再使用 Answer 后台 Legal 设置。 |
| 管理员创建与切换账号（2026-11-06；邮箱可选 2026-11-08） | `/admin/users` 原生批量添加支持邮箱留空；每行三点菜单切换登录；双端返回提示 | 复用 Answer 原生创建 API 与 active 状态；管理员一次性交接与返回认证 | [Answer 可选邮箱补丁](../services/forum/answer-optional-admin-email.patch)、[后端](../services/forum-plugin/user-center-pulse/admin_switch.go)、[共享 UI](../services/forum-plugin/user-center-pulse/account-switch.js)、Answer 别名与审计表 | [启用与恢复](ACCOUNT_MANAGEMENT.md)；真实邮箱仍校验格式/重复；无邮箱不能走 Answer 邮箱密码登录/找回或自动绑定；`make test-forum-optional-email`、`make test-account-switch-integration` |
| 管理员用户列表（2026-11-09） | `/admin/users` 移除最左侧序号、保留 ID 和头像昵称；每页 10/20/50/100（URL `page_size` + 本地偏好）、跳页、显示范围与筛选总数；列设置（ID、邮箱复制、声望、提问/回答、API 账号、登录方式、注册时间、最近登录、角色、抽奖券剩余/历史累计、已消耗券、已到账额度与经验、发帖、发帖获赞、评论含回答、主动点赞、帖子分享）与紧凑模式；累计获券不再显示清零/撤销/过期副行；统计列及资料列支持全部筛选用户升降序，完整加载后再分页 | Answer 管理员原生列表接口（补丁加最近登录/提问/回答字段并服务端限 100 条）；插件批量绑定与社区统计查询、Pulse 管理员签名券统计 `POST /v1/internal/admin/tickets/statistics`；分享按钮点击 `POST /answer/api/v1/metar/statistics/share` 不发权益。插件查询 `POST /answer/admin/api/metar/accounts/bindings` 复核实时管理员，仅接受一个完整 JSON 请求对象 | [Answer 补丁](../services/forum/answer-admin-user-list.patch)、[绑定查询](../services/forum-plugin/user-center-pulse/admin_user_bindings.go)、三点菜单仍由[共享 UI](../services/forum-plugin/user-center-pulse/account-switch.js)注入 | [路由测试](../services/forum-plugin/user-center-pulse/admin_user_bindings_test.go)、`make test-forum-admin-user-list`；绑定接口失败只显示「—」，不影响列表与操作 |
| Release CI 复用 | 标签发布入口只接受同仓库 main push、ci.yml、相同完整 SHA 的最新成功运行；限时等待，缺失/失败/异常补跑 | [调度](../.github/workflows/release.yml)、[查询与等待](../release/ci_reuse.py)、[发布规则](RELEASE.md) | [回归](../release/test_ci_reuse.py)覆盖身份错配、最新失败、等待超时、API 异常和发布门禁；标签校验、隔离打包及附件回读始终保留 |
| 博客 CI 构建 | VitePress 依赖以 `sites/blog/package-lock.json` 为唯一锁定事实源；CI 使用 npm ci 后构建，避免未锁定的传递依赖漂移 | [CI 工作流](../.github/workflows/ci.yml)、[本地锁文件](../sites/blog/package-lock.json) | Release Blog job 与本地博客构建共用同一 npm 锁文件 |
| 管理员手动赠券（2026-11-09） | `/admin/users` 每行三点菜单「赠送抽奖券」：数量 1–100、必填原因、同次提交单一幂等键 | Answer 管理员复核 + 一对一绑定解析 new-api 用户；Pulse admin HMAC；复用社区赠券的账本/券批次/审计事务 | [菜单与请求](../services/forum-plugin/user-center-pulse/account-switch.js)、[插件路由](../services/forum-plugin/user-center-pulse/admin_tickets.go)、[Pulse 服务](../services/pulse/internal/service/community_tickets.go)、[Pulse 路由](../services/pulse/internal/transport/http/community_tickets.go) | [插件测试](../services/forum-plugin/user-center-pulse/admin_tickets_test.go)、[路由测试](../services/pulse/internal/transport/http/community_tickets_test.go)、[MySQL 重放](../services/pulse/internal/service/community_tickets_test.go)、[菜单回归](../services/forum-plugin/user-center-pulse/account-switch.test.js) |
| 管理员特权页紧凑布局（2026-11-09） | `/admin/privileges` 取消右侧空栏改为全宽；级别选择独占一行，22 项声望门槛按 3 栏网格（窄屏单栏）标签与输入同行 | Answer 原生特权读取/保存接口，级别、自定义值与校验不变 | [Answer 特权页紧凑补丁](../services/forum/answer-admin-privileges-compact.patch)（在其他 Answer 补丁之后应用） | 仅改 UI 布局；Answer 升级需重新移植 |
| 头像裁剪与压缩（2026-11-10） | Answer `/users/settings/profile` 自定义头像：选择、拖动/缩放、圆形预览、确认上传，再保存资料 | 复用 Answer 原生文件上传与资料保存；插件仅替换确认后的 File，不写账号或会话 | [裁剪插件](../services/forum-plugin/user-center-pulse/avatar-cropper.js)、[资源嵌入](../services/forum-plugin/user-center-pulse/frontend_assets.go)、[使用边界](COMMUNITY.md#3-apache-answer-选型) | 512×512 JPEG ≤200 KiB；原图 ≤20 MiB，解码后 ≤40MP；[18 项回归](../services/forum-plugin/user-center-pulse/avatar-cropper.test.js)覆盖取消、重选、路由离开及事件交接；完整镜像与真实上传保存待验收 |
| 社区网页登录保持（2026-11-08） | Answer 原生登录、METAR 登录入口及同源社区 API | Answer access/visit 会话缓存与 `visit` Cookie 统一 30 天；有效访问滑动续期 | [Answer 构建补丁](../services/forum/answer-session-retention.patch)、[论坛镜像](../services/forum/Dockerfile)、[社区约定](COMMUNITY.md#41-账号原则) | 只改变 Answer 社区会话生命周期；退出、撤销、账号状态和 会话缓存丢失仍优先失效；`make test-forum-session`；Answer 升级需重新审阅补丁并执行论坛镜像构建 |
| 发帖类别与标签置顶（2026-11-06） | Answer `/questions/add` 与问题编辑页，标题上方 | 复用原生 TagSelector、推荐标签与提交/草稿校验 | [布局适配](../services/forum-plugin/user-center-pulse/composer-layout.js)、[原生样式](../services/forum-plugin/user-center-pulse/native-shell.css) | 整组字段在同一表单内前移，保留真实 DOM/键盘顺序；菜单按可视视口限高并向上翻转；不新增分类事实或写接口 |
| 社区任务赠券（2026-11-06） | `/me` 资料卡右上角直接签到、即时刷新经验；`/pulse` 保留签到与获取抽奖券；成长页展示成长信息 | Answer 保护绑定、后台采集与待交付回执；只读 tasks，内部 community-bff 专用赠券接口 | [采集/日上限](../services/forum-plugin/user-center-pulse/communitytickets/store.go)、[券账本](../services/pulse/internal/service/community_tickets.go)、[规则](COMMUNITY.md#社区互动与签到赠券) | 消费本身不产券；`make test-community-tickets-integration`、Pulse MySQL 100 并发重放/正常抽奖/贡献隔离；仅绑定且昨日有消费的正常签到周一/周五各3张，三张全部到账才完成，获取券面板仅展示签到规则及独立到账状态，不混展示互动计数或旧上限，不计贡献；[签到刷新回归](../metar-frontend/production/tests/pulse-checkin.test.js)覆盖自动到账刷新/故障恢复/身份隔离/绑定前已签到提示，发布与部署分开核验 |
| 社区经营指标与运营标签（2026-11-05） | 双端管理员头像 → `/admin/operations`；总览、队列、用户标签 | Answer 实时管理员校验；匿名/登录采集身份分离 | [口径与日历](COMMUNITY_ANALYTICS.md)、[服务](../services/forum-plugin/user-center-pulse/analytics/)、[路由](../services/forum-plugin/user-center-pulse/analytics_routes.go)、[页面](../metar-frontend/production/src/analytics.js) | `make test-analytics-integration`、前后台采集、权限与页面回归；无完整观察数据不补零 |
| 社区搜索与准则入口（2026-11-06） | `/latest` 与 `/topic/:slug`，搜索居中置于主内容顶部，准则提示位于搜索下、筛选上；页头移除开发者外链 | 复用 `/search`、Answer 搜索 API 与 `/guidelines`；其他页面保留页头搜索 | [app.js](../metar-frontend/production/src/app.js)、[样式](../metar-frontend/production/src/styles.css)和[加载模板](../metar-frontend/production/src/loading-view.html) | 移除静态推广；首屏/运行时一致，支持回车、按钮与 ⌘K/Ctrl+K，中英文、深浅主题及手机布局；不改变真实帖子置顶、分页和筛选。 |
| Community navigation and adapters (2026-10-15: desktop menu toggles sidebar/content width with browser-local persistence; mobile drawer stays transient; help/status removed from sidebar, status removed from footer; knowledge hidden in desktop/mobile/initial navigation until ready; direct routes retained) | [metar-frontend/production/src/router.js](../metar-frontend/production/src/router.js) | [metar-frontend/production/src/adapters.js](../metar-frontend/production/src/adapters.js) | [services/forum-plugin/user-center-pulse](../services/forum-plugin/user-center-pulse) | Production UI is separate from offline prototypes. Answer owns community identity and content. |
| Initial community shell and history recovery (2026-10-05) | All METAR-owned routes; [loading-shell.html](../metar-frontend/production/src/loading-shell.html), [loading-view.html](../metar-frontend/production/src/loading-view.html) | [seo.py](../metar-frontend/production/seo.py), [loading.js](../metar-frontend/production/src/loading.js), [app.js](../metar-frontend/production/src/app.js) | Anonymous HTML before app startup; public same-document restoration and background refresh; discussion order/category/pagination switches retain the committed list until success, with delayed progress and explicit retry; all owned pages start at filters, content or actions with matching compact skeletons | No private/financial snapshots; URL, language and session must match. Failed refresh is explicit; Answer native pages remain separate. |
| Compact community pages (2026-10-09) | Tags, search, knowledge, personal/account, support/status/guidelines and administrator pages; blog home | Existing page renderers and VitePress home | Remove outer breadcrumb/title/intro; retain accessible titles, inline tag context, search count and knowledge destinations. METAR [production styles](../metar-frontend/production/src/styles.css) use a 52px header with icon-only Chat and a compact circular translation icon with native language picker, compact rows/cards/forms and matching loading spacing | Article/profile font size and line height remain readable; authentication, confirmation, permission and error messages remain visible. Header offsets, mobile search, drawers and account menus follow the same height; mobile taxonomy options retain 40px targets. Native Answer spacing and blog article headings remain. |
| Categories, tags and member requests (2026-10-09) | `/topics`, `/topics?view=tags`, sidebar category/tag groups expanded by default with bounded previews, collapse, full directories and searchable slide-out dialog, inline discussion selectors, compact directory/request links, `/admin/taxonomy`; native ask/write/tag pages | [taxonomy.js](../metar-frontend/production/src/taxonomy.js), Answer siteinfo, tag and admin writing APIs | Answer recommended tags are categories; native tags and feedback posts own content; 13 starter categories and 7 common tags | Explicit admin sync preserves settings, stable slugs, original descriptions and custom names; only exact previous default names are renamed through native tag edits with readback. Manual review in request posts; no automatic approval, strict single-category tree or Pulse entitlement. [Guide](COMMUNITY.md#34-类别标签与新增申请). |
| Private and group chat (2026-10-10) | Header/account Chat, `/chat`, `/admin/chat` | Answer authenticated `/metar/chat/*`; [chat.js](../metar-frontend/production/src/chat.js), [chat_routes.go](../services/forum-plugin/user-center-pulse/chat_routes.go) | [chat store](../services/forum-plugin/user-center-pulse/chat), plugin-owned Answer MySQL tables, same-origin actor idempotency, incremental message versions | Explicit invitations and join history boundary, live account/membership/admin checks, unread, block/report, text-only and finite rates. Closing revokes pending invitations; members can leave closed groups and free capacity. No Pulse dependency, persistent browser message cache or public SEO projection; release is not production deployment. |
| Member sidebar, browser drafts and community events | `/me/drafts`, `/chat`, `/events`, `/admin/events`; native notification navigation | Shared native draft adapter; authenticated plugin event routes | Account-scoped browser draft records; Answer MySQL event/member/request/actor tables | Current browser only, explicit legacy import, native editor/publish recovery; free events, transactional capacity and idempotency, live admin-only roster. No Pulse dependency or automatic reward. |
| API 消费退役与历史审计 | Worker 不连接 LOG_DB；旧 CLI fail-fast | [worker](../services/pulse/cmd/worker/main.go)、[tool](../services/pulse/cmd/tool/main.go)、[profile/summary](../services/pulse/internal/service/summary.go) | 历史账本保留，测试夹具保留旧重放算法；不再影响当前权益 | 社区券、结算、查询恢复和 Answer EXP 保留 |
| Actions, rewards and settlement | [services/pulse/internal/service/action.go](../services/pulse/internal/service/action.go) | [services/pulse/internal/service/settlement.go](../services/pulse/internal/service/settlement.go) | [services/pulse/internal/adapter/newapi](../services/pulse/internal/adapter/newapi) | Do not put Pulse on the relay critical path or write new-api balances directly. |
| Current reward rule and stable refusals (2026-10-09) | `/pulse`, `/admin/pulse` | Authenticated rules v3 / actions + community BFF | [selection](../services/pulse/internal/service/action_selection.go), ticket lots, dual idempotency receipts | All unused tickets use current prizes/budget; original expiry and source ledger retained. Cross-batch five-draw plans, legacy result recovery. No production deployment. |
| 5 ⚡️ expectation prize preset and odds preview (2026-11-08, replaces 50% preset) | `/admin/pulse` | Existing admin rule creation and rules v3 | [admin-periods.js](../metar-frontend/production/src/admin-periods.js), BigInt presentation in [adapters.js](../metar-frontend/production/src/adapters.js) | Explicitly load/save nine prizes (weights sum 1000); 90% API chance, 5 ⚡️ API expectation, 0.57/5.7 EXP. Preserve expiry, preview configured odds in admin, never auto-apply on upgrade. |
| Pulse reward stage and private history (2026-10-15) | `/pulse` | Existing authenticated rules/rewards and stable Action recovery | [app.js](../metar-frontend/production/src/app.js), native details/dialog | Draw panel leads the page; three draw-rule paragraphs use a keyboard/touch question-mark disclosure and compact loading shell. Hide public prize/odds panel; a decorative gift backdrop frames larger result cards and single/five draw controls. The top-right ticket pill opens benefits; below, the five most recent own rewards reuse authenticated data. Full records remain in a native dialog; refresh preserves open state, focus and confirmed rows, settlement updates history only. The right panel shows a separately loaded anonymous reward feed; benefits remain in the ticket dialog. Post-draw history/settlement reads do not hold draw eligibility; transient Action failures query and retry the original selection at most twice. No persistent financial data cache. |
| Community reward feed (2026-11-09) | `/pulse` preview and dialog | Anonymous community-bff endpoint; separate Answer/admin-HMAC endpoint for usernames | Latest 100 settled draws, no date window; Answer protected binding resolves names | Anonymous users receive no identity fields; live admin checks, no-store, role/error cleanup; no ledger deletion or settlement side effect. |
| Pulse reveal and motion preferences | `/pulse`, [pulse-core.js](../metar-frontend/production/src/pulse-core.js), [i18n.js](../metar-frontend/production/src/i18n.js) | Existing authenticated Action orchestration in [app.js](../metar-frontend/production/src/app.js) | `Timeline`, `cardFrame`, `View`; [timeline regression tests](../metar-frontend/production/tests/pulse-core.test.js) | Skip charge-up keeps the flash/card reveal. Reduced motion, hidden pages and no Canvas show confirmed results without animation. Fixed jade palette; prize cards show icon/amount/unit without tier labels, numbering or completion counts; polling updates history only. No additional Action or reward source. |
| Deployment and frontend verification | [Makefile](../Makefile) | [deploy/update.sh](../deploy/update.sh) | [docs/IMPLEMENTATION_PLAN.md](../docs/IMPLEMENTATION_PLAN.md) | Compare the fetched SHA, checkout and running revisions. [Recovery tests](../deploy/update_test.sh) cover one bounded full retry, stale imagery, static rebuild and mounted file checks. `--force` and `--release` still rebuild. `preflight/` pushes run isolated CI without publishing. Update lock spans acceptance and backup retention; [backup-retention.py](../deploy/backup-retention.py) keeps one successful pre-update backup by default, reclaims older failed/interrupted attempts after a safe successful baseline, protects newer failures/unknown/pinned backups, and supports read-only preview plus locked prune. Release/build completion remains separate from production acceptance. |
| Infrastructure portability and recovery (2026-10-15) | [Guide](INFRASTRUCTURE.md), `metar backup` | [Compose wrapper](../deploy/compose.sh), [preflight](../deploy/lib.sh), [backup/restore](../deploy/backup.py) | Independent local/external modes, verified TLS/Redis ACL, Answer DSN checks, recovery sets and restic readback; bounded final-server TCP readiness and safe phase/error-code diagnostics | [Decision](../.agents/notes/implemented/architecture/2026-10-04-infrastructure-portability.md). MySQL 8.0/8.4 CI and disposable restore drills with delayed initialization; real offsite destination and production migration not enabled. Full Answer and production restore acceptance remain deployment-specific. |

The capability-review workflow (verified 2026-10-17) starts at [AGENTS.md](../AGENTS.md) and [the workflow guide](AGENT_NOTES.md). [Makefile](../Makefile) exposes `make verify-notes`; [CI](../.github/workflows/verify-notes.yml) uses the same target and [shell entry](../.agents/verify-notes.sh). Both call [project-decision-kit 1.0.1](../.agents/workflow.py), which checks [installation hashes](../.agents/workflow-install.json) and the managed rules before reusing the pinned Skill and existing project notes. Project provenance is retained [separately](AGENT_WORKFLOW_PROVENANCE.md). Structural checks do not replace product acceptance.

Keep README, architecture, community and implementation-plan reading requirements. The root is a Go workspace, not a module; use existing explicit module test targets.

Before adding a feature, inspect adjacent flows and the current source of truth; shared filters, data definitions and access rules must not diverge across entry points.

## METAR 2.0 · AI 创造者社区（v0.3.0）

以下条目按本次实现核对。历史索引中的首页布局、知识库入口、阅读与集市能力以本节及[操作指南](COMMUNITY_V2.md)为准；代码完成不等于生产启用。

| 能力与入口 | 实现、权限与数据来源 | 关键验证 |
|---|---|---|
| 首页与标签列表 · 密度、聊天、连续加载 | [列表控制器](../metar-frontend/production/src/discussion-stream.js)、[显示偏好](../metar-frontend/production/src/home-v2.js)、[大厅](../metar-frontend/production/src/lobby.js)；标签目录不阻塞帖子，关注未知时不回写 | [离线整站](../metar-frontend/production/tests/community_flow.py)、[筛选失败和历史恢复](../metar-frontend/production/tests/navigation-v2.browser.cjs) |
| 六类发帖、求助与采纳 · 原生发布及详情 | [问题和修订补丁](../services/forum/answer-intents.patch)、[原生表单](../services/forum-plugin/user-center-pulse/intent-native.js)、[类型映射](../metar-frontend/production/src/intents.js)；采纳与审核依旧归 Answer | [生命周期](../services/forum/test-intents.py)、[原生浏览器](../services/forum/test-intents.cjs) |
| `/search` · 作者、标签、范围、时间、排序 | [搜索页](../metar-frontend/production/src/search-v2.js)、[查询补丁](../services/forum/answer-search-filters.patch)；先过滤公开范围，后统计、分页 | [隔离 MySQL](../services/forum/test-search.sh)、[搜索单测](../metar-frontend/production/tests/search-v2.test.js) |
| `/me?studio=profile`、`/latest?creator=用户名`、`/latest?column=编号`、`/latest?order=following` | [创作者页面](../metar-frontend/production/src/creators.js)、[数据层](../services/forum-plugin/user-center-pulse/creators/)、[里程碑](../metar-frontend/production/src/showcase.js)；沿用 Answer 关注、收藏与帖子，专栏只编排本人公开内容 | [数据库与可见性](../services/forum-plugin/user-center-pulse/creators/mysql_test.go)、[名片与专栏](../metar-frontend/production/tests/creators.browser.cjs) |
| `/knowledge`、原生长文和编辑器 · 小衡 | [本地检索](../metar-frontend/production/src/knowledge-v2.js)、[原生读写](../services/forum-plugin/user-center-pulse/assistant-native.js)、[主动续读](../services/forum-plugin/user-center-pulse/reading-progress.js)；设备端可选，无远端模型调用 | [浏览器](../metar-frontend/production/tests/knowledge-v2.browser.cjs)、[原生规则](../services/forum-plugin/user-center-pulse/assistant-native.test.js) |
| 作品八类、六个专题、关注与反馈、活动联动 | [作品](../services/forum-plugin/user-center-pulse/marketplace/work.go)、[集市](../metar-frontend/production/src/marketplace.js)、[活动](../metar-frontend/production/src/member-pages.js)；公开版本和待审资料隔离，活动只链接原记录 | [审核和维护](../services/forum-plugin/user-center-pulse/marketplace/mysql_test.go)、[集市浏览器](../metar-frontend/production/tests/marketplace.browser.js) |
| 创作者主页 → 玩家展台 | [展示](../metar-frontend/production/src/spotlight.js)、[公开投影](../services/forum-plugin/user-center-pulse/spotlight/)；本人选择至多三款符合条件的游戏，既不推断游玩也不读取存档 | [撤下与可见性](../services/forum-plugin/user-center-pulse/spotlight/mysql_test.go)、[换页与排序](../metar-frontend/production/tests/spotlight.browser.cjs) |
| 管理员 → 社区经营 | [作者供给、求助队列](../services/forum-plugin/user-center-pulse/analytics/report.go)、[工作日日历](../services/forum-plugin/user-center-pulse/analytics/calendar.go)；不猜旧帖类型，不把未知当零 | [口径](COMMUNITY_ANALYTICS.md)、[报表回归](../services/forum-plugin/user-center-pulse/analytics/mysql_test.go) |

## Vibe Coding 集市（2026-11-07）

项目展示新增可选 4:3 游玩封面（选择本机图片直接上传并预览），审核通过且可用才从封面直达；后台可预填 Token 农场，仍走原帖所有权检查和现有审核流程。介绍卡兼容旧数据。已发布的 Token 农场和 Token 夺宝游玩卡仅在游戏入口和失效的旧附件路径同时匹配时，改用游戏自带的同站 4:3 封面；不覆盖新封面，不改变审核、可玩状态或其他作品。

| 入口 | 能力、权限与事实源 | 验证 |
|---|---|---|
| 左侧类别、顶部及原生导航 → `/marketplace` | 项目/想法、关键词/用途/GitHub/演示筛选、最新/精选、详情与关联作品；Answer 账号、帖子、评论和收藏，插件保存审核元数据 | [页面与恢复测试](../metar-frontend/production/tests/marketplace.test.js)、[后端](../services/forum-plugin/user-center-pulse/marketplace/)、[请求边界](../services/forum-plugin/user-center-pulse/marketplace_routes_test.go) |
| `/marketplace/publish`、`/marketplace/mine` | 原生介绍帖 + 本人投稿；草稿、提交、需修改、已发布、下架；Answer 实时激活和所有权检查、版本与请求幂等；不要求 API 绑定 | `make test-marketplace-integration`，专用 `_market_test` 库；并发重放、丢响应、审核快照、治理可见性 |
| `/admin/marketplace`、站内体验 | Answer 管理员会话 + MySQL 当前角色；审核来源、费用、隐私与嵌入许可；只有已审核 live 地址可主动加载受限 iframe，始终保留外站回退 | 无源码托管、模型代理或新增赠券；[使用与边界](VIBE_CODING_MARKETPLACE.md)，浏览器/生产验收另列 |

## 模型榜（2026-11-10，线上运行）

| 入口 | 能力、权限与事实源 | 验证 |
|---|---|---|
| 顶部导航「模型榜」→ `/models`、`/models/leaderboard`、`/model/:slug` | 匿名只读；独立 `services/intel` 与 `metar_intel` 库；来源原始评分 source-v3（TrueSkill 原值，每分类前 50）、领先卡片、筛选排序分页；近期新模型模块及全部更新入口已移除；模型评分榜首页综合榜复用完整数据、筛选与分页，列头显示 ↕/↑/↓ 并可切换排序；移除完整榜入口，旧地址兼容合并页；评分榜与开放权重榜不展示顶部标题、统计、更新时间和来源行；方法页及其入口移除，旧地址跳回首页；缺失数据显示「—」；nginx 公开代理仅允许 GET/HEAD 并清除浏览器凭据头 | `go test ./services/intel/...`、[页面测试](../metar-frontend/production/tests/models.test.js)、[网关凭据隔离回归](../deploy/nginx/test-seo.py) |
| 管理员头像菜单 → `/admin/models` | 校验后导入 JSON、导出、立即重算、导入审计；论坛插件 [admin BFF](../services/forum-plugin/user-center-pulse/intel_admin_bff.go) 实时核对 Answer 管理员后 HMAC 签名转发；数据源 Key 支持后台加密保存或环境变量托管，论坛 Answer 的 Brotli 压缩响应不得错误声明原始 Content-Length；导入幂等 | [BFF 与传输测试](../services/forum-plugin/user-center-pulse/intel_admin_bff_test.go)、[Brotli 代理回归](../services/forum-plugin/user-center-pulse/intel_admin_transport_test.go)、[页面测试](../metar-frontend/production/tests/admin-models.test.js)；修复理由见[响应完整性记录](../.agents/notes/implemented/bug-fix/2026-11-10-intel-admin-compressed-response.md)，生产浏览器验收随 v0.2.104 部署 |

## 2026-10-17 代码核对与测试索引

以下是本仓库源码和已有测试的导航索引，不把页面原型、跨仓库文档或生产配置视为实现证据。上表保留具体交互说明；本表补齐身份、数据来源和验证入口。未改动业务代码，也未在本次工具接入中完成新的生产浏览器/真实到账验收。

| 能力与真实入口 | 已核对的实现、权限与数据来源 | 相关测试 / 验证入口 |
|---|---|---|
| 社区列表、搜索、标签、原生页面交接 | [统一路由](../metar-frontend/shared/routes.json)、[router.js](../metar-frontend/production/src/router.js)、[adapters.js](../metar-frontend/production/src/adapters.js)：Answer 为内容源；旧详情和通知转原生页面，写入/账号 API 不由静态壳层接管；缓存仅覆盖公开列表；讨论首页和类别/标签结果首批 50 条、滚动每批 10 条，移除页码，按 ID 去重、失败重试及返回恢复 | [路由边界](../metar-frontend/production/tests/router.test.js)、[适配与缓存](../metar-frontend/production/tests/adapters.test.js)、[加载恢复](../metar-frontend/production/tests/loading.test.js)、[连续滚动](../metar-frontend/production/tests/discussion-stream.test.js)、[侧栏](../metar-frontend/production/tests/sidebar.test.js)；`make test-community` |
| 类别管理 `/admin/taxonomy` | [taxonomy.js](../metar-frontend/production/src/taxonomy.js)：复用 Answer 标签、推荐设置及管理员 API；保留自定义名称并读回验证，申请仍是原生帖子 | [taxonomy.test.js](../metar-frontend/production/tests/taxonomy.test.js)：普通/未激活账号拒绝、并发漂移、丢响应和名称保护 |
| 论坛前端打包完整性 | 两个插件 embed 清单保留 UI 入口及其依赖；[检查脚本](../services/forum/verify_frontend.py)在 Docker 构建前执行 | `make test-forum-frontend-assets`；部署后 `--base-url` 检查登录及帖子入口与静态资源 |
| 站点扩展与附件保护 | [镜像构建边界](../deploy/README.md#站点构建补丁)；[成品检查](../deploy/site-patch.sh)、[公开路由兼容夹具](../deploy/test-site-patch.sh)、[双活动路由分组回归](../services/forum-plugin/user-center-pulse/greeting_mysql_test.go)与[更新校验](../deploy/site_integrity.py)覆盖内置农场、可选扩展和网关挂载 | `make deploy-test` 检查扩展遗漏、输入冲突、附件卷替换、旧镜像与不完整切换 |
| 帖子列表发布者 | [作者补丁](../services/forum/answer-question-author.patch)为列表添加独立 user_info，复用批量用户资料；共用 questionRow 不使用 operator 冒充作者；独立 last_reply 使用真实回答作者与发布时间，非公开回答不输出；列表显示作者头像、28 字摘要、右侧回答数，底部作者与最后回复齐平，窄屏自动换行；头像固定尺寸且不重复注入等级，等级只显示在名字旁 | `question-author.test.js`；forum 与社区前端配套部署 |
| 个人中心导航与返回按钮 | `/me` 移除集市发布入口；签到抽奖站内 `/pulse`；[共用返回样式](../services/forum-plugin/user-center-pulse/back-button.css)覆盖壳层、原生页和页面返回链接 | 个人中心导航回归、社区前端构建；静态资源与 forum 插件配套部署 |
| 注册邮件失败反馈 | [Answer 邮件补丁](../services/forum/answer-mail-errors.patch)：注册、用户/管理员重发和 SMTP 测试同步确认，失败弹窗；已创建账号通过登录重发恢复 | `make test-forum-mail-errors`；SMTP 接受不等于最终收件，需部署 forum 并刷新语言资源 |
| 注册人机验证 `/users/register` | [Turnstile 插件](../services/forum-plugin/captcha-turnstile/README.md)：Answer Captcha hook、原生 email action、固定 Siteverify 与 hostname/action 校验；后台配置后启用 | Go 验证与并发配置、JS 生命周期回归；`make test-forum-captcha`、`make build-forum`；Release 不等于生产启用 |
| 独立社区账号与可选绑定 `/settings/binding` | [Connector](../services/forum-plugin/user-center-pulse/pulse_user_center.go)、[Ticket](../services/forum-plugin/user-center-pulse/ticket.go)、[Binding Guard](../services/forum-plugin/user-center-pulse/binding_guard.go)：元衡浏览器入口兼容旧域名并统一到 `meta-api.com`（保留同源 bootstrap、自定义地址）；Answer 本地身份；受保护一对一绑定与 Redis flow/nonce，未验证邮箱不自动匹配 | [绑定约束](../services/forum-plugin/user-center-pulse/binding_guard_test.go)、[Ticket](../services/forum-plugin/user-center-pulse/ticket_test.go)、[本地注册](../services/forum-plugin/user-center-pulse/local-registration.test.js)；`make test-forum-integration` |
| 本人 Pulse 权益 `/pulse`（签到后自动刷新权益并有限查询到账进度） | [community_bff.go](../services/forum-plugin/user-center-pulse/community_bff.go)、[community_identity.go](../services/forum-plugin/user-center-pulse/community_identity.go)、[API 装配](../services/pulse/cmd/api/routes.go)：实时 Answer 状态、绑定、独立 community-bff 签名；同源写保护；历史仅返回本人安全投影 | [BFF](../services/forum-plugin/user-center-pulse/community_bff_test.go)、[签名中间件](../services/pulse/internal/transport/http/signature_middleware_test.go)、[历史](../services/pulse/internal/service/reward_history_test.go) |
| API 消费贡献退役（2026-11-08） | [Worker](../services/pulse/cmd/worker/main.go) 移除消费任务；CLI 拒绝补录/回测/游标；无 LOG_DB 配置。资料/概览中性兼容；去掉倍率/徽章及付费贡献资格，旧周期关闭不发贡献奖励 | 历史重放夹具、summary/period-close/content-award、生产配置与社区赠券/结算回归 |
| 单抽/连抽、当前奖池与预算 | [action.go](../services/pulse/internal/service/action.go)、[签名选择](../services/pulse/internal/service/action_selection.go)、[会话恢复](../metar-frontend/production/src/adapters.js)：1–4 张可全部抽，5 张起每轮抽 5 张，无券时禁用；同轮集中揭晓，各抽保留独立签名及稳定 Action/请求回执，旧券按最新规则消费，原有效期保留；网页新规则额度/EXP 均显式不限总量（纯概率），历史有限预算保留 | [原结果恢复](../services/pulse/internal/service/action_replay_test.go)、[跨批次 MySQL](../services/pulse/internal/service/action_selection_mysql_test.go)、[前端连抽](../metar-frontend/production/tests/pulse-session.test.js)、[演出](../metar-frontend/production/tests/pulse-core.test.js) |
| 额度结算、对账与受控撤销；历史/原 Action 按 Outbox 展示受阻，`/admin/pulse` 显示受阻数量（2026-11-17） | [settlement.go](../services/pulse/internal/service/settlement.go)、[Benefit client](../services/pulse/internal/adapter/newapi/benefit.go)：Outbox、稳定 source_ref、timeout 先 Query、冲突不重发；实际余额由外部 new-api 持有 | [结算恢复](../services/pulse/internal/service/settlement_test.go)、[客户端](../services/pulse/internal/adapter/newapi/benefit_test.go)、[MySQL 租约与 fence](../services/pulse/internal/service/mysql_integration_test.go)；实际到账仍需外部验收 |
| 匿名中奖动态 `/pulse` | [reward_feed.go](../services/pulse/internal/service/reward_feed.go)、[BFF 投影](../services/forum-plugin/user-center-pulse/community_reward_feed.go)：仅已激活且绑定者可读；普通三字段匿名投影、管理员独立接口查看用户名；全局最近 100 条已结算抽奖，不触发结算 | [服务投影](../services/pulse/internal/service/reward_feed_test.go)、[BFF](../services/forum-plugin/user-center-pulse/community_reward_feed_test.go)、[轮询与身份切换](../metar-frontend/production/tests/pulse-feed.test.js) |
| Pulse 管理配置 `/admin/pulse` | [admin_bff.go](../services/forum-plugin/user-center-pulse/admin_bff.go)、[admin_identity.go](../services/forum-plugin/user-center-pulse/admin_identity.go)、[runtimeconfig](../services/pulse/internal/runtimeconfig/manager.go)、[period_admin.go](../services/pulse/internal/service/period_admin.go)：独立管理员密钥配对，实时角色，不要求 API 绑定；CAS/审计、分角色密文和不可变经济快照 | [管理身份](../services/forum-plugin/user-center-pulse/admin_identity_test.go)、[运行配置](../services/pulse/internal/runtimeconfig/manager_test.go)、[规则 MySQL](../services/pulse/internal/service/period_admin_mysql_test.go)、[前端配置](../metar-frontend/production/tests/admin-pulse.test.js)、[奖池预设](../metar-frontend/production/tests/admin-periods.test.js) |
| 社区成长 `/me/growth`、`/admin/growth`；签到 `/me`、`/pulse` | [growth_routes.go](../services/forum-plugin/user-center-pulse/growth_routes.go)、[growth store](../services/forum-plugin/user-center-pulse/growth/store.go)：内容经验不依赖 API 绑定；签到复核绑定与北京时间昨日消费。未绑定不可领，无消费仅 0.01 闪，不计经验、连签或赠券 | [路由](../services/forum-plugin/user-center-pulse/growth_routes_test.go)、[规则](../services/forum-plugin/user-center-pulse/growth/rules_test.go)、[MySQL](../services/forum-plugin/user-center-pulse/growth/mysql_test.go)、[前端](../metar-frontend/production/tests/growth.test.js)；`make test-growth-integration` |
| Pulse 经验奖交付与撤销 | [experience.go](../services/pulse/internal/service/experience.go)、[growth_pulse.go](../services/forum-plugin/user-center-pulse/growth_pulse.go)、[后台交付](../services/forum-plugin/user-center-pulse/growth_pulse_delivery.go)：保护绑定后写 Answer EXP，再 ACK Pulse；Grant 幂等和撤销墓碑，额度 Worker 不领取 EXP | [经验 MySQL](../services/pulse/internal/service/experience_mysql_test.go)、[交付后台](../services/forum-plugin/user-center-pulse/growth_pulse_delivery_test.go)、[跨服务同步](../services/forum-plugin/user-center-pulse/growth_pulse_test.go) |
| 私聊群聊 `/chat` 与举报 `/admin/chat` | [chat_routes.go](../services/forum-plugin/user-center-pulse/chat_routes.go)、[chat store](../services/forum-plugin/user-center-pulse/chat/store.go)：Answer MySQL、实时成员/管理员权限；邀请确认、历史边界、actor 幂等和有限速率 | [路由](../services/forum-plugin/user-center-pulse/chat_routes_test.go)、[MySQL](../services/forum-plugin/user-center-pulse/chat/mysql_test.go)、[前端](../metar-frontend/production/tests/chat.test.js)；`make test-chat-integration` |
| 本机草稿、活动 `/me/drafts`、`/events`、`/admin/events` | [drafts-store.js](../services/forum-plugin/user-center-pulse/drafts-store.js)、[events_routes.go](../services/forum-plugin/user-center-pulse/events_routes.go)、[events store](../services/forum-plugin/user-center-pulse/events/store.go)：草稿按本机账号隔离；公告公开，报名需活跃账号，名单仅管理员；事务容量与幂等，无自动奖励 | [草稿](../services/forum-plugin/user-center-pulse/drafts-store.test.js)、[活动路由](../services/forum-plugin/user-center-pulse/events_routes_test.go)、[MySQL](../services/forum-plugin/user-center-pulse/events/mysql_test.go)、[前端](../metar-frontend/production/tests/member-pages.test.js)；`make test-events-integration` |
| 内容奖励（内部管理员 API） | [内容读取](../services/pulse/internal/adapter/forum/content_reader.go)、[content_reward.go](../services/pulse/internal/service/content_reward.go)、[管理 handler](../services/pulse/internal/transport/http/content.go)：仅绑定后公开内容，人工审核、独立预算、限额与原 Grant 撤销；不把内容计为 contribution/ticket，未据此宣称已有 METAR 审核 UI | [内容映射](../services/pulse/internal/adapter/forum/content_reader_test.go)、[四道门禁](../services/pulse/internal/service/content_reward_test.go)、[管理权限](../services/pulse/internal/transport/http/content_test.go) |
| 周期关闭、运营、回测及诊断 | [tool CLI](../services/pulse/cmd/tool/main.go)、[period_close.go](../services/pulse/internal/service/period_close.go)、[operations_overview.go](../services/pulse/internal/service/operations_overview.go)、[调度器](../services/pulse/internal/job/scheduler.go)：稳定周期奖励、审计运维命令、私网指标；new-api 控制台属于外部仓库 | [关闭重入](../services/pulse/internal/service/period_close_test.go)、[回测](../services/pulse/internal/service/backtest_test.go)、[运营投影](../services/pulse/internal/service/operations_overview_test.go)、[任务隔离](../services/pulse/internal/job/scheduler_test.go) |
| 博客与搜索收录（2026-10-27 核对） | [VitePress 配置](../sites/blog/docs/.vitepress/config.mts)、[静态 SEO 构建](../metar-frontend/production/seo.py)、[网关](../deploy/nginx/meta-pulse.conf)：博客 `/blog/`，Answer 原生正文与权限，私人页面 noindex；[robots](../metar-frontend/production/src/robots.txt) 精确允许公开目录的 siteinfo/tag/tags 渲染依赖，API 本身仍 noindex | [SEO](../metar-frontend/production/tests/test_seo.py)、[目录实际请求与抓取规则](../metar-frontend/production/tests/taxonomy.test.js)、[构建边界](../metar-frontend/production/tests/test_build.py)、[网关 SEO](../deploy/nginx/test-seo.py)；`make build-blog build-community`，Google 实时测试检查渲染终态 |
| 部署、备份与发布 | [update.sh](../deploy/update.sh)、[backup.py](../deploy/backup.py)、[backup-retention.py](../deploy/backup-retention.py)、[发布构建](../release/build.sh)：快进更新、完整备份和独立恢复集；[整机迁移](INFRASTRUCTURE.md#整机迁移与已有前置机)复用固定回源、唯一写入端与私网身份；已发布版本重跑只读核对 tag、manifest、附件和校验和，不覆盖资产；版本/附件核验不代表生产升级 | [部署测试入口](../deploy/test.sh)、[基础设施](../deploy/test_infrastructure.py)、[真实恢复](../deploy/test_backup_integration.py)、[前置网关](../deploy/nginx/test-relay.py)、[发布清单](../release/test_release.py)；`make deploy-test`，真实恢复需隔离环境 |
| 能力核对、决策记录和安装管理 | [工作流指南](AGENT_NOTES.md)、[workflow.py](../.agents/workflow.py)、[安装清单](../.agents/workflow-install.json)：原版 v1.0.1 管理工具文件，项目说明/地图/笔记独立维护；沿用现有 Make/Shell/CI | [接入回归](../.agents/tests/test_workflow.py)、`python3 .agents/workflow.py doctor`、`make verify-notes`；哈希和笔记结构不证明业务语义 |

### 验证范围

本次核对覆盖上表入口、权限判断、实现位置、事实源及对应测试。单元/适配层验证使用 `make test`（两个显式 Go 模块、部署离线测试、正式前端与 Answer 定制测试）；构建使用 `make build`。需要 MySQL 的测试必须通过专用集成命令或 CI MySQL 8.0/8.4 矩阵执行，不能用无 DSN 时的跳过作为通过证据。

new-api 接收端与实际到账、生产普通账号流程、邮件与跨实例验收仍参见 [实施计划外部验收](IMPLEMENTATION_PLAN.md#8-当前未冒充完成的外部验收)。地图是本仓库代码索引，不是这些外部事项的完成证明。

## 正式域名入口（2026-10-30）

站点 Logo 与浏览器图标：[蓝色渐变 M 原图](../metar-frontend/shared/brand-original.jpg)的[逐字节副本](../metar-frontend/production/src/images/brand-logo.jpg)、派生 ICO 与自包含 SVG 随[静态构建](../metar-frontend/production/build.py)发布；[网关](../deploy/nginx/meta-pulse.conf)精确提供 `/favicon.ico`，统一 Answer SSR、React 页面和默认 manifest 的回退。首页、`/latest`、通用壳层和[博客](../sites/blog/docs/.vitepress/config.mts)的标签页与收藏栏统一用 `metar-m-<ICO 摘要前 12 位>.ico`，保留旧 ICO 和 SVG 兼容已缓存页面。主页/加载占位、[原生页头](../services/forum-plugin/user-center-pulse/native-shell.css)和[博客标题](../sites/blog/docs/.vitepress/theme/index.ts)以及下载页共用该 JPEG；其他图标不得替代论坛 M 标志。原图与启动资源不随 UI 改版更换。[构建测试](../metar-frontend/production/tests/test_build.py)核对原图、首屏、图标地址与嵌入字节，[站内导航测试](../metar-frontend/production/tests/navigation-v2.browser.cjs)检查下载及返回后仍只有一个图标，[浏览器测试](../metar-frontend/production/tests/home-v2.test.js)核对实际加载的图片。[真实网关检查](../deploy/nginx/test-seo.py)覆盖文件字节、MIME、缓存、安全头及博客 HTML。原生后台、静态社区和博客共用 [native-favicon.js](../services/forum-plugin/user-center-pulse/native-favicon.js)，在页面重建或追加图标时保留唯一论坛图标，相关回归见 native-favicon.test.js。生产部署与客户端旧缓存另行验收。

`https://metarhub.com` 复用 Answer 本地账号、受保护绑定和原有同源 BFF。SEO、博客和站点地图使用新域名；[主网关](../deploy/nginx/meta-pulse.conf)、[前置网关](../deploy/nginx/metar-relay.conf) 与[旧域名兼容](../deploy/nginx/metar-legacy-redirect.conf) 保持两段 TLS 校验、Cookie 隔离、ACME 和写请求边界。[双网关回归](../deploy/nginx/test-relay.py) 覆盖旧域名 GET/HEAD 跳转、写请求 409、SSO 参数丢弃及旧证书续期。Answer SiteURL 与 new-api 固定回调是独立运行配置，发布本身不替代[部署核验](../deploy/nginx/README.md#从-metaruk-迁移至-metarhubcom)。


| 论坛正文编辑器 | 已核对的入口与边界 | 验证 |
|---|---|---|
| 正文标题、加粗与斜体 | [原生工具栏补丁](../services/forum/answer-editor-formatting.patch)与[Markdown 选区处理](../services/forum/editor-formatting.mjs)供发帖、编辑和回答共用。标题与粗斜体可按任意顺序叠加，支持引用、列表和多行选区。保留原生预览、发布和独立的帖子标题框 | [CodeMirror 组合排版回归](../services/forum-plugin/user-center-pulse/tests/editor-formatting.test.mjs)覆盖局部选择、格式切换、占位文字与代码边界 |
| 原生发帖、回答、编辑与草稿 | [editor 插件](../services/forum-plugin/user-center-pulse/image-import-editor.tsx)、[队列与 Markdown 图片定位](../services/forum-plugin/user-center-pulse/image-import.js)、[认证下载](../services/forum-plugin/user-center-pulse/image_import.go)：Answer 会话和实时活跃账号，同源 POST，公开 HTTPS 光栅图片；复用原生上传/Storage/文件记录，成功才替换，不改普通链接或代码 | [下载边界](../services/forum-plugin/user-center-pulse/imageimport/fetch_test.go)、[身份与限流](../services/forum-plugin/user-center-pulse/image_import_test.go)、[真实 HTTP/Brotli/反向代理完整传输](../services/forum-plugin/user-center-pulse/image_import_transport_test.go)、[编辑恢复与上传](../services/forum-plugin/user-center-pulse/tests/image-import.test.mjs)；`make test-editor-images`、论坛 Go 测试与真实 Answer 构建 |

## 脉冲券清零与重新起算（2026-11-01）

账户级清零复用 `AdminAdjustmentService` 追加负向账本和审计；旧批次保留发行历史，通过旧来源账户归零及新持续规则隔离后续发券。未成券贡献必须按 `PendingContribution` 的跨规则公式处理，不能直接把全部历史贡献改为零。历史 `CursorSeekService` 曾支持移动采集起点；2026-11-08 起命令与 Worker 消费采集退役，不再续采。此次授权起点为 **2026-11-09 00:00 Asia/Shanghai**，不更改 new-api 余额或已中奖结果；详见[运营决策与验收](../.agents/notes/implemented/process/2026-11-01-ticket-reset.md)。

后续取消 API 消费获券：v0.2.82 停止兑换券；2026-11-08 进一步停止全部贡献摄入与游标续采，保留清零历史与旧游标审计，详见[渠道移除决策](../.agents/notes/implemented/simplification/2026-11-06-stop-usage-tickets.md)。

规则发布、抽奖与社区赠券共用预建的规则守卫；v0.2.83 迁移 00018 保留原幂等身份并改为直接锁行，避免并发赠券的重复键插入死锁。验收覆盖 MySQL 双版本的 100 路重放与周期重叠竞争。

## 当前社区导航（2026-11-11）

`/` 与 `/latest` 共用 METAR 讨论列表及 Answer API；精确 `/questions`、`/discover` 加载同壳层并规范到 latest，保留查询和旧 Hash。排行榜 `/users` 复用 Answer 近七天声望前 20 条，工作人员单列且不参与榜内排序；个人中心 `/me` 专用导航按真实角色提供管理入口，公共旧侧栏移除；Answer 后台保留共用容器中的管理导航和手机抽屉按钮，用户管理仍在 `/admin/users`。旧 Hash 书签经原生桥恢复，设置返回 `/me`，无历史返回 `/latest`；集市、知识库和工具保留各自入口。路由归属以 [routes.json](../metar-frontend/shared/routes.json) 为准，验证入口为 `make test-community`；上述代码状态不代表已完成生产浏览器验收。

## 顶栏工具分组（2026-11-08）

| 入口 | 能力、权限与事实源 | 验证 |
|---|---|---|
| 顶栏「工具」下拉、手机侧栏底部「工具」、Answer 原生页头 → `/tools`、`/tools/network` | 工具清单仅在 [app.js](../metar-frontend/production/src/app.js) `TOOLS` 定义；`/tools/network` 为「Claude 访问环境检测」：本地读取时区、语言、字体、Intl、UTC+8 偏移和 UA Emoji 风格，按 30/24/20/10/8/8 生成可解释参考分；浏览器直连 claude.com/claude.ai trace 展示独立出口；WebRTC 与社区出口仅作地址差异提示；DNS 经 [独立权威探测](DNS_PROBE.md) 观测随机查询的递归 IP，默认需部署启用与子域委派，不伪造地区或安全结果；环境特征不保存/上传，DNS 临时结果 90 秒清理，不读取账号或密钥。出口 IP 仍由 nginx `/metar/api/tools/ip` 返回，无 Answer/Pulse/Intel 依赖。 | [tools.test.js](../metar-frontend/production/tests/tools.test.js)、`make test-community`、`python3 .agents/workflow.py verify`；[入口决策](../.agents/notes/implemented/feature/2026-11-08-tools-network-check.md)、[面板决策](../.agents/notes/implemented/feature/2026-11-08-claude-environment-panel.md) |

类别/标签拖动排序（2026-11-10）：管理员 `/admin/taxonomy` 拖动或上下移动后显式保存；[展示模块](../metar-frontend/production/src/taxonomy.js)统一 METAR 侧栏、抽屉、筛选、目录顺序，集市也可排序。[排序 API](../services/forum-plugin/user-center-pulse/taxonomy_order.go)复用 Answer 管理员身份，以数据库版本条件更新；未知响应读回确认。原生发帖推荐顺序不变。验证：`make test-community`、`make test-forum-integration` 中的 `TestMySQLTaxonomyOrder`。

论坛镜像构建必须通过 `verify_binary.py` 的最终 Answer 二进制内嵌 HTML/JS/CSS 验收；仅 pnpm/go 返回零不代表存在可用页面。详见论坛前端资源完整性笔记。

历史券展示校正由迁移 00021 和 `pulse_ticket_statistics_baseline` 管理，不变更原账本与可用券；签到自动刷新以 `checkin_delivered` 而非全部任务统计判断到账。见 [修复说明](../.agents/notes/implemented/bug-fix/2026-11-13-ticket-statistics-and-checkin.md)。

## 管理员内容运营

`/admin/publishing` → [后台页面](../metar-frontend/production/src/admin-publishing.js)、[管理员发布服务](../services/forum-plugin/user-center-pulse/admin_publishing.go)、[Answer 原生适配](../services/forum/answer-operator-publishing.patch)。仅登记的无外部绑定运营账号，显式代发标识、JSON 文件/粘贴预览、持久化定时批次、同批父项引用、评论及评论回复、取消/原请求核对继续；[定时队列](../services/forum-plugin/user-center-pulse/publishing_plans.go)复用单项幂等与未知结果核对；规则见 [内容运营](CONTENT_OPERATIONS.md)，测试 `make test-operator-publishing`。

全站列表首页「站务公告」：管理员公开发布或审核通过的 `announcement` 帖按原始发布时间接替上一次置顶，首次升级校正已有公告。活跃和最新列表的首批数据同时决定横条，旧帖与普通置顶保留；见 [Answer 补丁与回归](../services/forum/answer-announcement-pin.patch)、[前端回归](../metar-frontend/production/tests/community-announcement.test.js)及[决策记录](../.agents/notes/implemented/feature/2026-12-26-latest-community-announcement.md)。「优秀内容评选」在列表上方；待回答、精选（`feeds` 高赞排序）、我的关注进入列表工具栏。

首页公共聊天室：全站列表右侧广告下方吸顶、折叠恢复推荐、手机精简显示、帖子「聊聊」分享。头像不追加等级，昵称和时间同排，正文独立换行；见[头像等级回归](../services/forum-plugin/user-center-pulse/growth-presentation.test.js)。仅已激活的社区成员读写，沿用聊天限额、举报与撤回，不写私信未读。见[使用说明](COMMUNITY.md#首页公共聊天室)、[客户端](../metar-frontend/production/src/lobby.js)、[前端回归](../metar-frontend/production/tests/lobby.test.js)、[MySQL 集成测试](../services/forum-plugin/user-center-pulse/chat/lobby_test.go)和[决策记录](../.agents/notes/implemented/feature/2026-12-26-home-lobby.md)。

帖子列表右栏包含「等你来回答」（Answer unanswered 前五条）与「精选阅读」（既有 feeds / 好文收藏、score 排序前五条），独立异步加载，隐藏查看全部并用细分隔线区分帖子，保留已关注标签；见 `discussion-rail.test.js`。

共享固定页脚背景贴合视口或手机导航边缘；个人侧栏保持边界。正文按 ResizeObserver 测得的页脚高度预留底部空间，防止换行后挡住末项；验证见 `footer.test.js`。

返回导航：共用 return-navigation.js 使用逐历史位置的 v2 快照，同一用户资料的标签、个人工作区、通知、后台及同个列表的筛选切换不逐项返回；不同用户、帖子与徽章等详情保留真实来源。原生页面与壳层一致，浏览器前进后退和刷新恢复各自历史快照。验证：`return-navigation.test.js`。

构建缓存与磁盘保护（2026-11-18）：`metar update` 保留 8 GB 常规 GC；[缓存助手](../deploy/build-cache.py)回读含 shared 总量，超过16 GB或空闲低于30 GiB时完整回收未使用缓存，20 GiB为失败门禁。[独立维护](../deploy/maintain-disk.sh)及[定时器安装](../deploy/install-disk-maintenance-timer.sh)每15分钟复用更新锁、单份备份保留与缓存校验，不依赖更新或业务配置。锁忙重试、错误留在journal，不删除业务卷/镜像/binlog/上传。验收见[缓存测试](../deploy/test_build_cache.py)、[维护入口测试](../deploy/test_disk_maintenance.py)及[运维说明](../deploy/README.md#构建缓存与磁盘保护)。

徽章提示关闭（2026-11-15）：[原生补丁](../services/forum/answer-badge-dismiss.patch)复用 Answer 通知与徽章，后台一律不自动弹窗，社区关闭状态按账号保留在当前标签页会话中，刷新/导航不重开，成就中心保留；后端按数据库过滤已读、删除或异属缓存。验证 `make test-forum-badge-dismiss`（100 次重放、失败关闭、后台路由、重挂载、禁用存储与账号隔离），部署需重建 forum。

精简讨论首页：单一顶部搜索、单分类与短摘要、固定回复框、隐藏列表等级；更多菜单保留热门/高赞，待回答三条、精选默认折叠，窄屏辅助区折叠，无关注时不展示空卡片；列表页页脚随文流动。

勋章提示：`answer-badge-context.patch` 区分默认问答勋章中文等级、在新通知与弹窗显示内容标题/获奖条件；授奖去重、阈值和多次获取规则不变。缓存兼容回归随论坛补丁在 `test-operator-publishing.sh` 中执行。

设置分支返回：`/users/settings/*` 与 `/settings/*` 共享来源区域，页面返回跳过同分支子页；旧 v2 历史同区域记录会在恢复时裁去，保留真实外部来源。

个人中心工作区：me 子页面、绑定、聊天与 Pulse 保留左侧菜单；新增 /me/settings、/me/badges，并将通知收在 /me/notifications。原生设置/勋章/通知仅在白名单同源容器内显示，表单保存沿用 Answer，未保存有离开提示；后台与元衡外站保持独立。入口与测试为 personal-workspace.js / personal-workspace.test.js，需同时部署静态壳层与 Nginx。

声望排行榜扩展：`answer-ranking-top100.patch` 在近7天聚合查询中先排除工作人员与删除账号再取100名；ranking.js 默认展示100，人数不足不补位，同分按用户ID稳定排序。需要重建论坛。

四类排行榜：/users?board=reputation|level|posts|answers；新增只读 /answer/api/v1/metar/ranking 使用growth经验余额及Answer公开帖子/回答统计，白名单kind、活跃已验证非工作人员、过滤后前100、计数字符串、失败独立提示；代码growth/ranking.go与ranking.js，测试ranking_routes_test.go、growth/ranking_test.go、ranking.test.js。

排行榜切换优化：进入/users并行预加载四榜，切换复用本页内存；回到窗口超过60秒后台刷新，失败保留对应榜缓存并提示；离页/切账号清除，不持久存储。

讨论列表两行摘要（2026-11-15）：标题后展示主分类，移除作者时间与最后回复第三行；统计区按参与者头像、浏览数、回答数排列。Answer `answer-question-participants.patch` 按当前页批量读取公开回答作者，作者首位、去重最多五人；查询失败保留作者，旧版本可降级展示最后回答者。复用 questionRow 与原有排序/分页，测试 question-author.test.js 与 Answer TestMetarQuestionParticipants。

帖子阅读进度：Answer 插件 reading-progress.js 在帖子详情导航下方展示3px蓝线，仅按主帖正文位置计算，图片/窗口变化重算，回答评论不计入，短帖完整可见显示100%，非详情隐藏；无阅读奖励或上报。验证reading-progress.test.js。

帖子投票：原生Ask底部与详情正文后；/answer/api/v1/metar/polls公开读取、/mine会话读取、/command同源会话写入。polls包拥有三张论坛库表，锁/版本/幂等防重复，投前隐藏聚合，不暴露选民；不关联权益。见TOPIC_POLLS.md、polls/*test.go、topic-polls.test.js。

原生顶栏对齐：header-presentation.js复用主页描边图标与实际角色入口；语言圆形图标、主题、工具菜单、搜索和紧凑布局，保留Answer原生事件与通知红点。自定义标签导航：主页显示全部与常用标签快捷入口，支持按标签筛选、添加、删除、排序并按账号/访客隔离保存；更多标签从实时目录读取。

搜索推荐：共用 `search-suggestions.js` 从热门/最新各选五条，去重补足最多十条；空白搜索直接打开推荐帖子，输入后正常搜索。主页搜索图标为可键盘操作的提交按钮，原生发帖页沿用同一推荐逻辑。

通知收件箱：`answer-notification-inbox.patch` 实现全部/评论/回答/点赞的服务端分页筛选与25字评论、回答预览；`personal-workspace.js` 保留筛选查询及同源内嵌边界。预览核查评论与父内容公开状态，原通知读取、未读动作沿用Answer。需同时部署forum和社区静态资源。

投票管理明细：`polls/voters.go` 与 `/metar/polls/voters` 提供管理员专用50人游标分页；每次读取核验真实账号与唯一角色2，普通作者/版主不可查看。`topic-polls.js` 在卡片提供入口并公开说明管理可见性，明细使用当前选项、改票时间和账号标识，不混入公开汇总。

优秀内容评选第一阶段：`awards/`、`awards_routes.go`、`content-awards.js`、`production/src/awards.js`。帖子提名日2/周10，北京时间次周周二 00:00 截止并开放周奖审核；作者首次采纳回应同步候选；周10/月5人，人工条件和理由、版本/幂等、公开名单、撤销与月奖复核。周奖 50 闪、月奖 100 闪，公布后由管理员点击发放，复用奖品到账机制；审核页宽屏分栏、手机堆叠。公开榜单默认展示所有已公布期次，从新到旧；带日期链接只看指定一期。审核页自动打开推荐期次，并可一键切近期。见CONTENT_AWARDS.md。

评选荣誉与人工发放：`awards/honors.go`从唯一有效周/月奖记录计算7/30天可选头衔和金色编辑者/学者累计；`award-titles.js`替换帖子作者等级旁声望数字展示，保留Lv与实际声望。个人中心荣誉页支持选择/隐藏及历史来源；历史手动发放登记保留且不重新发放。

管理员会话：answer-admin-session.patch取消独立7天管理员缓存门槛，使用有效社区bearer加数据库实时账号/角色校验；退出、重置密码、降权和封禁仍拒绝。session-tests/admin_session_test.go覆盖有效期与撤销边界。

用户管理布局：answer-admin-user-layout.patch标记筛选与奖励单元格；admin-user-scroll.js提供同步横向滑条。分类横向滚动、列菜单限高、闪/EXP同行，操作列仍固定右侧。


### 用户管理自定义时间范围统计

范围内评论数（含回答）、范围内点赞数可选开始/结束日期，默认今天。北京时间结束日包含全天；未来、倒序及单边日期被拒绝。范围随页面查询参数保留，切换范围重载翻页与全结果排序，不展示不匹配范围的旧数据。累计列不变；范围评论合计正常评论、评论回复和正式回答，范围点赞照旧统计未取消的主动点赞，均按创建时间计数。接口追加start_date/end_date，返回range_comments/range_likes和范围元信息。需重建forum及语言资源。

签到奖池政策升级：`checkin_reward_policy.go` 与 `meta-pulse-tool apply-checkin-reward-policy` 使用原规则发布事务，一次性切换至每券期望2.5闪；`deploy/update.sh` 在迁移后执行，后续升级保留管理员新规则。推荐预设同步；旧券期限与历史中奖结果不变。

金色评选勋章目录：`/me/badges` 将评选作为 Answer 原生徽章网格的一组；`/awards?view=honors` 保留独立荣誉目录。共用 `award-honors.js` 的勋章数据模型，显示编辑者/学者的条件和获得状态，故障不伪造授奖。

签到到账明细（2026-11-18）：`growth/store.go` 的 `Summary.checkin_receipt` 读取当天本人签到账本净经验，签到闪从独立服务器待发记录和Pulse结算状态投影，未绑定/绑定前为not_issued；`app.js` 的个人空间在签到和公开主页按钮下靠右展示 `3exp · 0.00⚡️` 形式的实际回执，结算状态保留在提示中；Pulse签到入口保留详细明细，金额缺失时不猜数。获取券区域移除期望值说明，签到赠券和抽奖规则保持。

[签到资格与两档回执](../.agents/notes/implemented/feature/2026-12-23-checkin-usage.md)：仅领闪固定 0.01，正常签到按日期随机；Forum communitytickets/flash.go生成并提交固定分闪记录；checkin_flash.go复核保护绑定后签名交付，后台与页面复用同一记录。Pulse service/checkin_flash.go按用户/日幂等创建独立快照、checkin奖励、预算和原SettlementOutbox；只读状态返回原金额及pending/settled/blocked/reversed。客户端只发空签到对象，展示服务器回执；2027 年前 0.01～1.50 等概率，之后按三档分布，不扣券，覆盖2026-11-18起缺记录签到。

图片粘贴与上传（2026-11-18）：原生发帖、回答、编辑、图片工具栏及外链导入共用 `/answer/api/v1/file`；[网关](../deploy/nginx/meta-pulse.conf)只对此精确路径设置 11 MiB 请求上限，容纳单个 10 MiB 文件及 multipart 开销。Answer 保留会话、格式、大小与存储校验。生产需更新网关，并在 Answer 后台将图片和附件的大小上限设为 10 MB。网关回归见 [test-seo.py](../deploy/nginx/test-seo.py)。

新版抽奖：`draw_bonus.go` 按不可变规则执行有效券必得闪 + 10% EXP，到期券仍只抽 EXP。`00022` 在同一 Grant 区分主奖与附加经验交付，保留单次扣券、重放和期限语义。本人历史、结算统计和后台概率预览按两类奖励分别展示。


AI 内容自报：`services/forum/answer-ai-content-disclosure.patch` 为原生发帖、回答、评论、回复及编辑提供可选声明，原生启动迁移追加默认未标注字段，联合发帖分别保存，METAR 帖子列表读取公开声明。保留原生权限和评选规则，不做检测。


签到预算与「伯乐」：仅周一/周五签到各 3 张新券，历史券与队列不改；2026 年版有效券主奖期望 2.42 闪，附加 EXP 保持 10%。优秀帖子周奖冻结推荐名单、金额与徽章来源，管理员专属名单和发放按钮，用户在个人荣誉页查询自己的记录与到账状态。

首页广告：管理员头像 → `/admin/ads` 上传横图、选择顶部 10:1 或侧栏 4:3、设置跳转链接或下架。公开列表与图片只读；后台写入校验 Answer 管理员。两个广告位独立轮播（15 秒），没有可用图片不占位；关闭只影响该位置本次展示，刷新后恢复。

广告管理卡片支持原位换图、改网址与后台备注。公开列表不返回备注；旧广告保留原图，新卡片保存时校验版本，避免并发覆盖。

广告列表可在「展示状态」选暂停或恢复：保存后只影响首页投放，保留海报、网址、位置和内部备注；「删除广告」才会移除记录。

## Token 农场兑券

正式农场集市：登录且已绑定的玩家可用 500 闪电币兑换 1 张论坛券。仅在指定机房试兑并确认到账后开放，状态不明显示待确认，不重复付款。 见[兑换与恢复说明](../.agents/notes/implemented/feature/2026-11-21-token-farm-exchange.md)。

## 2027 全员新年见面礼

从顶部导航、社区近期活动或贺信进入[见面礼页面](../metar-frontend/production/src/community-greeting.js)。北京时间 1 月 1 日至 7 日，已绑定或期间完成绑定的论坛成员可各领 20.27 闪，不限人数。与下方元旦红包分别领取。两个快捷入口各用本活动的匿名状态和服务端截止时间，窄屏在页头第二行并列展示，不占用下载和账号按钮。参见[社区说明](COMMUNITY.md#全员新年见面礼2027-年)、[活动记录](../services/forum-plugin/user-center-pulse/events/greeting.go)、[独立性测试](../services/forum-plugin/user-center-pulse/greeting_mysql_test.go)和[浏览器覆盖](../metar-frontend/production/tests/newyear-red-packet.browser.cjs)。

## 2027 元旦红包

活动入口在社区导航和活动页，停用时隐藏，见 [页面](../metar-frontend/production/src/newyear-red-packet.js) 与 [壳层](../metar-frontend/production/src/app.js)。游客看北京时间或已领总额；只有[预定批次](../services/forum-plugin/user-center-pulse/newyear_input.go)内原账号和有效绑定匹配时才能领取。管理员单独定额，未绑定不预留，零点不重算。独立 [冻结](../services/forum-plugin/user-center-pulse/events/newyear_store.go) 与 [回执](../services/forum-plugin/user-center-pulse/events/newyear_store_claim.go) 共用活动总量锁；复用 [已有交付](../services/forum-plugin/user-center-pulse/gift_sync.go)，不改普通赠礼及历史内容评选。单次活动的 [浏览器回归](../metar-frontend/production/tests/newyear-red-packet.browser.cjs)、[并发和时间边界](../services/forum-plugin/user-center-pulse/events/newyear_store_mysql_test.go)、[交付恢复](../services/forum-plugin/user-center-pulse/newyear_mysql_test.go) 使用合成数据。

## 限时赠礼
活动管理内手动开启一轮，规则不可中途修改；每个绑定账号每轮至多一次。昨日按北京时间，消耗按原始记录换算万或亿，点赞按发出、评论按已发布计数。新开启活动的点赞与评论门槛包含设定值，API 消耗仍须严格大于；既有活动保留原比较方式。管理者可按轮次查看已领取与各类奖品已到账明细。

管理页在宽屏并排展示基本设置和昨日门槛，三种奖品分别选择发放方式；发放记录按轮次或个人横向对照不同奖品。

赠礼发布记录直接显示在活动列表区，创建表单单独折叠。创建时可选近期活动作为模板，也可从任意往期记录点「用作模板」；只带入发布配置，可修改后再开启，不复制领取或到账记录；进行中或无法核实当前轮次时不允许另开一轮；管理员可延长当前轮的结束时间或立即停止，已领取不受影响，发布记录区分手动停止与自然结束。每种奖品点选不发放、固定或随机，随机时显示上下限。符合领取条件的用户在顶栏看到活动标题和倒计时，标题超出六个汉字宽度时省略。

同一轮赠礼可配置最多八组独立条件与奖品，按管理者设置的顺序从上往下匹配，只发首个满足且未满员的组，不叠加。每组可独立设置整轮领取人数上限，留空不限；满员直接跳过，抽中零张券的成功领取也占名额。活动管理的赠礼发布记录可横向查看每轮各档的原始规则、奖励配置、领取人数与实际到账汇总，并按档分页查看每人领取明细。未保存档位的旧回执单独展示，不重新推断。

赠礼进行中，管理员不受本人资格或领取记录影响，可进入页面查看领取总人数及逐人领取明细，明细支持分页及手动刷新，并复用活动管理的服务端权限检查；领取权限仍按同样规则校验。已领取显示自己的实际奖品和到账状态。

Pulse 抽奖卡显示对应闪电奖品的实际附加经验；已确认结果可同步附加经验到账状态，不重播开奖。

## 社区讨论联动

首页「聊聊」与原帖正文下方「相关聊天」共用[大厅客户端](../metar-frontend/production/src/lobby.js)、[关联索引](../services/forum-plugin/user-center-pulse/chat/topics.go)和[按帖提醒](../services/forum-plugin/user-center-pulse/chat/topic_notices.go)。仅已激活成员读取；普通公开评论统计、最近活跃、通知分类、详情预览与回答编辑器见 [Answer 补丁](../services/forum/answer-linked-discussions.patch)。[铃铛及手机消息](../metar-frontend/production/src/notices.js)沿用收件箱和原生定位。验证：[数据库回归](../services/forum-plugin/user-center-pulse/chat/topics_test.go)、[浏览器回归](../metar-frontend/production/tests/linked-discussions.test.js)、[补丁栈](../services/forum/test-intents.py)。[使用说明](COMMUNITY_V2.md#聊聊评论和消息) · [取舍](../.agents/notes/implemented/feature/2026-12-27-linked-discussions.md)。

## METAR 独立社区 App（Android / iOS）

- [双端工程与构建边界](../mobile/README.md) · [启动、主题与帖子链接](../mobile/lib/main.dart) · [登录与验证](../mobile/lib/auth.dart) · [会话、按来源未读与系统分享](../mobile/lib/hub.dart)。沿用 Answer 本人身份；不替换原手机网页或独立 API 工具。
- [首页、评论摘要和本机推荐](../mobile/lib/feed.dart) → [帖子与相关聊天、整理回答](../mobile/lib/post.dart) → [大厅、私聊与群组](../mobile/lib/chat.dart) → [按帖及原生通知](../mobile/lib/inbox.dart)。成员权限与上述社区讨论联动一致。会话和通知各自显示计数，系统推送为[独立可选适配器](../services/forum-plugin/user-center-pulse/mobilepush/)，不是未读来源。
- [客户端下载](../metar-frontend/production/src/app.js)（`/download`）：首页顶栏和「更多」、原生页「工具」。沿用[共享路由](../metar-frontend/shared/routes.json)。无需登录，Android 提供 1.1.1 Build 8 内测包，iOS 真机安装通过前只显示待开发中。[开放条件](../.agents/notes/implemented/feature/2026-12-29-community-download.md) · [下载回归](../metar-frontend/production/tests/navigation-v2.browser.cjs)。
- [每日签到与 Pulse 权益](../mobile/lib/pulse.dart) · [本人状态与恢复](../mobile/lib/pulse_state.dart) · [券面](../mobile/lib/pulse_stage.dart)。App 首页与「我的」直达；手机网页在首页聊天室旁和个人空间提供入口。沿用当前账号的绑定、资格与实际回执，单抽需确认，不以本地计算代替记录。[交互与隔离测试](../mobile/test/pulse_test.dart) · [网页入口测试](../metar-frontend/production/tests/home-v2.browser.js) · [决策和限制](../.agents/notes/implemented/feature/2026-12-29-mobile-pulse.md)。
- [发现与集市](../mobile/lib/discover.dart) · [创作者与公开样本](../mobile/lib/creator.dart) · [发帖与草稿](../mobile/lib/compose.dart) · [离线阅读](../mobile/lib/local.dart) · [本机助手](../mobile/lib/assistant.dart) · [我的与隐私](../mobile/lib/me.dart)。[注销申请](../services/forum-plugin/user-center-pulse/chat/closure_request.go)走管理员私信人工处理。验证：[移动测试](../mobile/test/) · [推送集成](../services/forum-plugin/user-center-pulse/mobilepush/mysql_test.go) · [取舍](../.agents/notes/implemented/feature/2026-12-28-community-mobile.md)。

- iOS 内测：[Mac 入口](../mobile/Export-iOS.command) → [签名导出与产物校验](../mobile/tool/export_ios.py) · [离线回归](../mobile/tool/test_export_ios.py) · [签名边界](../.agents/notes/implemented/process/2026-12-29-ios-test-export.md)。TestFlight 上传包和登记设备 Ad Hoc 包分开；[无签名预检](../mobile/tool/check_ios.sh)不产出 IPA。不会自动上传或邀请测试者。

- [iOS 云端无签名检查](../.github/workflows/ios-preflight.yml)：标准 macOS 主机，做真机 Release 编译和产物核对，不读取 Apple 凭据，不分发未签名应用，不走论坛部署。[运行边界](../.agents/notes/implemented/process/2026-12-29-ios-cloud.md)。

## METAR 社交版界面（B 布局、A 钴蓝）

- [网页列表与作者条](../metar-frontend/production/src/home-v2.js) · [网页导航](../metar-frontend/production/src/app.js) · [公共聊天室](../metar-frontend/production/src/lobby.css) · [原生阅读和编辑页](../services/forum-plugin/user-center-pulse/native-shell.css)。宽屏默认丰富，窄屏默认紧凑，尊重个人选择。网页作者来自本页帖子，外圈不表示在线。页头「更多」保留语言和主题，排行榜、成就、审查仍受既有身份与角色限制。
- [共享颜色](../metar-frontend/shared/theme-tokens.css) · [图标导出](../metar-frontend/shared/export-brand.cjs) · [App 平台底栏](../mobile/lib/community_bar.dart)。App 丰富模式取首批作者，Android 居中发布、iOS 右侧发布。验证：[真实壳层流程](../metar-frontend/production/tests/community_flow.py) · [原生页头](../services/forum-plugin/user-center-pulse/native-shell.test.js) · [跨平台底栏](../mobile/test/community_bar_test.dart) · [实施与限制](../.agents/notes/implemented/feature/2026-12-29-social-blue.md)。

## METAR 3.0 界面评审（离线设计稿）

[浏览三套方案](../metar-frontend/design-studio/README.md) · [本地样机](../metar-frontend/design-studio/index.html) · [浏览器回归](../metar-frontend/design-studio/test/studio.browser.cjs) · [评审边界](../.agents/notes/implemented/feature/2026-12-29-metar-design-studio.md)。网页双栏、Android、iPhone 及手机网页共用一组合成帖子。仅用于对照首页、帖子、相关聊天、消息、发现、发布与个人页，不接入站点，不是生产入口或原生构建。

## 个人回复列表与评论提及

个人空间的「我回过的帖」按本人最近一次可见回答或评论合并主题，支持标题查询和直接定位。评论和回复用原生编辑器选取参与者或搜索用户，复用通知中心；同一评论的回复、提及和作者提醒按接收人去重。只从公开已发布的评论提及发通知，不处理 AI 请求。

抽奖券随机区间允许下限为 0，包含两端并按张均匀抽取；零张结果也算已领取，不发券、不重抽。固定数量仍至少为一张。

个人空间和签到抽奖按需预览签到资格，区分正常赠券、正常不赠券、仅领闪和未核实；领取后核对当日实际到账。见[资格与回执](../.agents/notes/implemented/feature/2026-12-23-checkin-usage.md)及[个人空间回归](../metar-frontend/production/tests/profile-checkin.test.js)。

### 长期奖励与旧券保护（2027 年元旦）

[跨池回归](../services/pulse/internal/service/long_term_policy_test.go)验证三次实抽和百次重放只留下三笔待结算。隔离库用例按各自的测试周期清理待办，避免跨年后污染[结算并发与超时查询回归](../services/pulse/internal/service/mysql_integration_test.go)。

- 个人空间与抽奖页沿用同一到账记录。绑定且昨日有消费时，正常签到发生日决定金额分布；自 2027 年 1 月 1 日起为 0.01–0.75 闪，平均 0.30 闪。周一、周五仍各赠三张。
- Pulse 配置提供六档新券预设（0.50–50 闪，平均 0.90 闪）和预约提示；「我的权益」展示下一张券的真实奖池。受保护的旧券保留原有规则和期限，批量确认不跨奖池，重试沿用原结果。预览、消费及数据库回归见 [决策说明](../.agents/notes/implemented/feature/2026-12-15-long-term-rewards.md)。
- 优秀内容候选评审、公布及本人奖励办理实行利益回避；已有回执不改写。

## 小衡 Bot 绑定（2026-12-26）

[个人空间与账号绑定](../metar-frontend/production/src/app.js) → [小衡 Bot 绑定](../metar-frontend/production/src/assistant-binding.js)。登录的本人从账号快捷入口或原有绑定页发起，回到网页核对 QQ 和群，分别授权，撤销不改变元衡绑定。组件按需加载；站点未接入时明确提示。见[自助流程回归](../metar-frontend/production/tests/assistant-binding.test.js)和[决策](../.agents/notes/implemented/feature/2026-12-26-xiaoheng-binding.md)。

## METAR Connect（v0.4.0 起）

| 能力与入口 | 实现和权限 | 数据与回归 |
|---|---|---|
| 工具 → [连接中心](../metar-frontend/production/src/connect.js)，公开查询、按应用授权、撤销、本人待审草稿 | [服务](../services/connect/cmd/connect/main.go)、[授权](../services/connect/internal/consent/)、[白名单数据源](../services/connect/internal/catalog/)、[个人工具](../services/connect/internal/personal/) | [Answer 本人投影](../services/forum-plugin/user-center-pulse/connect/)、[SDK 流程](../services/connect/cmd/connect/main_test.go)、[网页](../metar-frontend/production/tests/connect.test.js) |
| 头像管理菜单 → MCP 管理，连接中心 → [管理模式](../metar-frontend/production/src/connect.js) | [独立管理授权](../services/connect/internal/consent/admin.go)、[管理工具](../services/connect/internal/server/management_tools.go)和[本人确认](../services/connect/internal/server/management.go)；默认关闭，逐次核对论坛唯一管理员角色 | [Answer 角色](../services/forum-plugin/user-center-pulse/connect/store.go)、[授权页来源策略](../deploy/nginx/test-seo.py)、[工具开关与审计](../services/connect/internal/server/policy.go)、[市场](../services/connect/internal/market/admin.go)、[端到端测试](../services/connect/cmd/connect/admin_test.go) |
| MCP 管理 → [安全策略](../metar-frontend/production/src/connect.js)，管理或会员授权页 → 时长与续期 | [范围和轮换](../services/connect/internal/consent/session.go)、[分组失效与审计](../services/connect/internal/server/policy.go)；仅论坛管理员站内提出并本人确认 | [操作说明](CONNECT.md#会话与安全策略)、[授权回归](../services/connect/internal/consent/session_test.go)、[跨资源与复核](../services/connect/cmd/connect/session_test.go)、[策略升级](../services/connect/internal/server/policy_session_test.go) |
| 作者与专栏 → 复制知识库 MCP | [创作者空间](../metar-frontend/production/src/creators.js) 与 [限定目录](../services/connect/internal/library/) | 仅本作者公开主帖或本栏章节，逐次复核；[浏览器](../metar-frontend/production/tests/creators.browser.cjs) |
| 工具 → [工具市场](../metar-frontend/production/src/connect-market.js) | [目录和开发者中心](../services/connect/internal/market/)，本人投稿、独立管理员审阅 | 公开原帖与经审版本；[入口回归](../metar-frontend/production/tests/connect-market.test.js) |
| 工具 → [小衡联网助手](../metar-frontend/production/src/connect-assistant.js)，[App 工具箱](../mobile/lib/connect.dart) | [站内公共分发](../services/connect/internal/server/)，经营数据另验管理员；[自动日报](../services/connect/internal/briefing/) | [助手回归](../metar-frontend/production/tests/connect-assistant.test.js)、[App 回归](../mobile/test/connect_test.dart)，[验收](CONNECT.md) |
