# Agent Note: 玩家展台只保存本人选择的集市引用

Status: implemented

## Problem

成员希望在个人主页推荐最多三款游戏并调整顺序。推荐不代表创作归属、游戏进度或实得荣誉。即使成员主动选过，集市下架、体验停用或原帖隐藏后，主页也不能继续展示。

## Existing capabilities and impact

[创作者空间](2026-12-27-creator-spaces.md)提供公开名片、本人编辑页和就绪事件；[集市](2026-12-26-marketplace-v2.md)负责作品审核、公开版本与演示状态。关注作品、展示本人项目和展示成就各有独立含义，没有一项代表成员同意公开推荐。展台新增这一种有序关系，不改变现有名片、集市审核和成就规则。

## Decision

[独立路由](../../../../services/forum-plugin/user-center-pulse/spotlight_routes.go)复用 Answer 会话、同源检查和 `uc.experienceStore` 的数据库连接。本人选择、撤下和排序统一提交完整目标顺序，只接受零至三个不重复的集市作品 ID 与当前版本，不从请求体接收操作人。空数组表示全部撤下。

[保存事务](../../../../services/forum-plugin/user-center-pulse/spotlight/store.go)先锁定有效账号，再核对幂等回执、版本和所选作品。`metar_player_spotlight` 只保存账号、顺序和版本，`metar_spotlight_request` 保存账号范围内的请求键、指纹、结果版本与时间。同键同内容只重放结果，不重新发布旧选择；异内容或过期版本冲突时重新读取。结果不明时客户端只重试原请求或重新读取。

[候选和公开读取](../../../../services/forum-plugin/user-center-pulse/spotlight/read.go)以集市已审核的线上版本为准，不读取投稿草稿。新版按明确的游戏类型识别，旧版仅兼容未标类型的游玩卡，包括已有农场和夺宝。作品修改送审不撤销上一版已批准的展示资格。保存及每次公开读取都核对作者激活状态、原帖归属与公开状态、作品未下架、体验标为可用且有符合规则的演示地址。不向游戏发送探测请求。公开结果不含演示地址、失效引用或编辑版本；本人仍能撤下已不可用项。

[前端](../../../../metar-frontend/production/src/spotlight.js)监听 `metar:creator-ready`，核对当前名片用户名和视图，在成就墙之后创建独立槽位。未选择或没有可展示项时公开页不占位。卡片只跳往集市介绍，使用站内公开封面或[本地绘制的占位图](../../../../metar-frontend/production/src/spotlight.css)。不访问游戏存档、玩家资产或私密资料，不推断或生成荣誉。切页、换号和名片失效会清理展台，迟到响应不能写入下一位成员的主页。

名片回读不等于身份失效。同一已核对的本人、会话和编辑页刷新名片时，保持成就墙挂载，复用展台已有的编辑中保护。未保存的增删、排序不因保存签名被丢弃或公开。切换账号、离开页面或名片回读失败仍清空当前展台，不把草稿带到下一次挂载。

## Alternatives considered

- 复用已有作品关注关系可以省去一次选择，但关注不代表同意公开，也没有推荐顺序。只有用户在展台明确保存的选择才对外展示。
- 保存标题、封面和游玩地址快照可以减少联查，但会让下架和审核变化滞后生效。只存引用，接受展示时一次最多三项的批量核对。
- 并入名片保存可以省一套版本控制，却会使游戏排序与签名、背景或成就编辑互相覆盖。独立版本让两者可以分别保存和恢复。

## Consequences

展台依赖集市线上版本的可见性规则，集市调整分类或审核语义时需要一起复核。集市表缺失时不代建集市、不阻断名片；空选择仍可保存。临时不可用的作品恢复后，如果本人没有撤下，仍按原顺序展示。本人明确撤下后不再自动出现。可用性表示集市当前批准的体验状态，不代表对外部服务实时可达性的保证。

## Verification

- [路由测试](../../../../services/forum-plugin/user-center-pulse/spotlight_routes_test.go)和[选择测试](../../../../services/forum-plugin/user-center-pulse/spotlight/store_test.go)覆盖登录与同源边界、请求字段、数量及重复限制、旧游玩卡和封面白名单。Go 格式与静态检查通过。
- [隔离 MySQL 测试](../../../../services/forum-plugin/user-center-pulse/spotlight/mysql_test.go)在新建的本地 MySQL 8.4.11 空库通过，覆盖 12 次并发同键重放、跨账号隔离、旧版本冲突、撤下与重排、审核和可见性变化、缺表及分页。临时实例已关闭。
- [前端单测](../../../../metar-frontend/production/tests/spotlight.test.js)与创作者、成就墙相邻单测共 10 项通过；[离线 Chromium 回归](../../../../metar-frontend/production/tests/spotlight.browser.cjs)3 项通过，使用真实创作者模板和模拟数据，覆盖中英文、深浅色、320/375/1140 像素布局、主动保存、同键重试、换号与迟到响应。不调用真实业务服务。
- [名片与展台联合回归](../../../../metar-frontend/production/tests/spotlight.browser.cjs)覆盖独立保存、刷新期间换号与名片失效、公开页仅展示已保存顺序。
