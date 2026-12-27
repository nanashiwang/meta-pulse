# Agent Note: 创作者关系与个人空间沿用 Answer 事实

Status: implemented

## Problem

成员需要追踪作者的新帖和回答、阅读作者编排的专栏并整理自己的收藏。标签关注无法表达这些意图。把动态、作品、授奖或收藏内容再存一份，会让下架内容和私人分类越过原来的可见性规则。

## Existing capabilities and impact

从[能力地图](../../../../docs/FEATURE_MAP.md)核对 Answer v1.7.1 源码、当前壳层和插件。与[作者归属](../bug-fix/2026-11-12-question-author.md)、[回复列表](2026-11-23-replied-threads-and-mentions.md)、[社区导航](2026-11-11-community-navigation-integration.md)、[作品集市](2026-12-26-marketplace-v2.md)、[评选](2026-11-16-content-awards-selection.md)和[金色勋章](../bug-fix/2026-11-17-gold-medal-catalog.md)部分重叠，沿用各自的事实与入口。作者、专栏、作品和标签关注是不同意图；签到、运营、通知、搜索和榜单笔记不持有这些关系。无待淘汰提案。

## Decision

- [关系与分类](../../../../services/forum-plugin/user-center-pulse/creators/social.go)按用户名解析目标，沿用 Answer `config` 中的 `user.follow` 类型、`activity` 的取消状态和用户关注人数，不另建作者关系。收藏夹沿用 `collection_group` 和 `collection`。默认夹不能改名或删除；删除自建夹把收藏移回本人的默认夹。移动核对原分类和本人收藏记录，不能把任意帖子变成收藏。收藏和取消收藏仍归 Answer，分组始终私密。
- [写入](../../../../services/forum-plugin/user-center-pulse/creators/store.go)只信任 Answer 会话及当前激活状态。本人行锁串行化操作，主页和专栏另校验版本。同一账号同一请求重放回执，不再执行；换内容冲突。回执不保存正文、图片或收藏夹名。照片在本机裁为 4:1，服务端核对尺寸、解码和重编码，只把缩略图与主页选择一起保存；没有原图地址或外部跟踪请求。
- [读取](../../../../services/forum-plugin/user-center-pulse/creators/read.go)在同一只读快照核对实际作者、可见原帖和有效回答。专栏只存有序引用，删专栏不删原文。关注动态按原始发表时间排，同帖命中多个专栏和作者只展示一次；标签关注保留原入口。名片沿用 Growth 等级、现有评选称号和实得 Answer 勋章。作品只接集市中已公开的本人项目；报名不是活动荣誉，不推算奖励或读取游戏存档。
- [壳层](../../../../metar-frontend/production/src/creators.js)沿用 `/me` 和 `/latest` 查询分支。[原生作者页](../../../../services/forum-plugin/user-center-pulse/creator-native.js)加入口和关注操作。名片就绪后由 `[data-creators]` 冒泡发出 `metar:creator-ready`，只传规范用户名、视图及可选里程碑，供[独立展示模块](../../../../metar-frontend/production/src/showcase.js)挂在 `[data-creator-showcase]`。隐藏成就时公开页不计算里程碑；本人编辑页仍可查看。数据缺失不替换为零。切页和换号后不应用旧响应。

### 展示与阅读

[里程碑](../../../../services/forum-plugin/user-center-pulse/creators/milestones.go)按当前可见内容计算首帖、他人采纳一次或十次、公开专栏、本人作品上架和帖子累计百次收藏。不是永久授奖。公开页遵循成就展示开关，分享只构造含规范用户名的公开地址，不复制当前编辑地址。另见[独立游戏推荐](2026-12-27-player-spotlight.md)。

[发现页](2026-12-26-xiaoheng-knowledge.md)只列有本人公开文章的专栏。专栏从第一篇或上次打开的文章进入原生详情；已激活用户点击章节时，按账号和专栏在当前标签页记一条帖子编号。移除章节后失效，也可手动忘记。它不是[主帖正文的阅读百分比](2026-11-15-post-reading-progress.md)，不会自动滚动。

自选勋章全部失效不等于本人选择隐藏。公开页仍按原展示方式显示已达成的里程碑；编辑页保留“自选”并提示实际公开状态。由于保存自选至少需要一枚有效勋章，用户须重新选取或明确切换展示方式后再保存，不能因修改签名而自动隐藏。目录暂缺有效勋章时保留服务端已核实的选择，不切成自动展示。[名片回归](../../../../metar-frontend/production/tests/creators.browser.cjs)覆盖这两种情况以及明确隐藏后本人和访客的差异。

### 名片头像框

[成长外观](../../../../docs/COMMUNITY_EXPERIENCE.md)已有头像框资格和降级规则。名片沿用 `growth.AppearanceAllowed("frame", level)`，不写全站成长外观或 Answer 头像。青竹、潮汐、琥珀、星轨是名片专属的四个 CSS 样式，不新增身份标记、奖励或资产。未解锁时可在本地试戴，其他名片资料照常保存。写入非原样选择时按当前等级复核，读取时再次核对，降级或样式未知只展示原样。显式移除不要求等级。

新表直接带 `avatar_frame`，旧表在初始化时检查并补列，默认 `none`，不改动历史版本或图片。公开与登录路由可能同时初始化，只有并发补同名列的重复错误可接受。缺字段与选回原样语义不同：旧请求省略时保留原选择与历史请求指纹；显式 `none` 才清除。用户切换样式即时更新设置区与名片，保存成功后才在公开主页生效。

## Alternatives considered

- 复用全站成长装扮字段能少增加一列，却会把名片配色与原生论坛、等级徽章相互覆盖。合成新头像也会改写原图并让撤销依赖历史文件。名片只保存固定样式键，继续由原头像组件加载图片和首字母。
- 直接调用通用关注最省维护，但原生 `FollowController` 先解短 ID，再从带类型前缀的对象 ID 分派；用户 ID 是自增整数，不满足这两个前提。自建另一张作者关注表又会分裂现有关注和人数。
- 快照专栏能保留旧文案，但公开内容治理必须立即生效。只存顺序和引用，接受读取时联查。
- 浏览器存收藏夹不需后端改动，但不能跨端，且切换账号可能混用分类。
- 借用帖子上传服务可减少图片处理，却没有可绑定的真实原帖，图片会被视为孤儿附件。单张限尺寸缩略图随主页更新替换，不为背景伪造帖子或关闭清理。

## Verification

[隔离 MySQL 回归](../../../../services/forum-plugin/user-center-pulse/creators/mysql_test.go)在全新本地 MySQL 8.4 库验证并发关注与重放、隐藏和转移作者、空专栏、私有分类、里程碑可见性及背景替换。[请求边界](../../../../services/forum-plugin/user-center-pulse/creators_routes_test.go)覆盖未认证、跨站、重复字段和越界输入。[离线 Chromium](../../../../metar-frontend/production/tests/creators.browser.cjs)覆盖中英文、深浅主题、手机、图片裁剪、收藏整理、专栏、原生插入与展示区事件；浏览器使用夹具，不替代真实站点验收。

头像框回归从已存在的旧表与名片开始，覆盖并发和重复初始化、旧客户端更新、错误样式拒绝、权限变化、移除后重新升级、原生头像不变及历史请求指纹。浏览器回归验证中英文、深浅主题、手机和桌面下四款样式的双预览、公开读回与恢复原样；确认未解锁预览不写入装扮。

[名片测试](../../../../metar-frontend/production/tests/showcase.test.js)与[整站浏览器流程](../../../../metar-frontend/production/tests/community_flow.py)覆盖分享地址、成就可见性、公开目录、章节重开和清除；[异步导航](2026-12-27-community-v2-search.md)单独核对返回位置。

## Consequences

Answer 升级时复核关注活动、用户 ID、收藏分组及原生作者页结构。已建名片表首次升级需要插件具有补列权限；头像框样式只影响创作者名片，不改变讨论列表、原生用户页或其他位置的头像。按需联查避免撤回同步任务，代价是大关注列表的排序成本及名片缩略图传输。单个账号最多 20 个专栏，每栏 60 篇，精选 4 篇，展示 6 枚原生勋章。未确认的写入仅在当前挂载期保留原请求，导航离开后重新读取；不在浏览器持久化私有编辑内容。
