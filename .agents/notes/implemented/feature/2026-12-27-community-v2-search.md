# Agent Note: 创作者社区统一入口与可翻页检索

Status: implemented

## Problem

搜索总数超过三十时无法浏览后续内容。讨论首屏等待标签和关注数据，新增的创作者、知识、集市页面也必须能独立装载，不应把可选扩展变成新的首屏依赖。

## Existing capabilities and impact

复用[社区列表](2026-11-11-restore-community-feed.md)、[滚动恢复](2026-11-22-discussion-infinite-scroll.md)、[公告](2026-12-26-latest-community-announcement.md)和原有搜索、原生详情及壳层 History。已核对 [Answer 插件](../../../../services/forum-plugin/user-center-pulse/index.ts)、[加载](../../../../metar-frontend/production/src/loading.js)、[构建](../../../../metar-frontend/production/build.py)。旧导航和标签笔记继续约束地址，模型榜、运营统计和私聊权限独立。

## Decision

[Answer 定制](../../../../services/forum/answer-search-filters.patch)在帖子和回答的公开查询中先筛选，后合并计数和分页。作者用用户名，回答的标签取所属问题；仅标题只搜帖子标题，已解决只取已采纳的帖子。时间按当前时刻回推 7、30、90 或 365 天。相同排序值追加 ID 倒序。保留原查询语法；显式筛选遇到不兼容的原生操作符或搜索提供方时拒绝，不悄悄放宽范围。

[搜索页](../../../../metar-frontend/production/src/search-v2.js)每页 30 条，关键词、筛选、排序和页码随 URL 返回，未转义的原文不拼入高亮 HTML。最近搜索只在文档内存中保存；首次提交等按需脚本就绪后再记录，切换身份时清除，直达链接、翻页和历史返回不记为新搜索。清除列表不清除浏览器访问历史。[知识库](2026-12-26-xiaoheng-knowledge.md)里的本地输入独立，只有明确转到论坛搜索才提交。

[页面编排](../../../../metar-frontend/production/src/app.js)先启动帖子读取，再并行读取标签目录，身份确认后才读个人关注。目录失败不阻塞主列表，关注状态未知时不覆盖选择。搜索、知识库、[创作者](2026-12-27-creator-spaces.md)按路由装载并卸载；名片就绪前先注册里程碑和[玩家展台](2026-12-27-player-spotlight.md)。浏览器返回异步页面时，若占位高度不足，等内容可容纳原坐标再恢复；用户操作、下一次导航或超时立即停止。保留[讨论失败切换](../bug-fix/2026-10-15-discussion-switch.md)时原列表的滚动能力，不改写新筛选的历史。

## Alternatives considered

- 只过滤第一页实现容易，但跨页命中与总条数会互相矛盾。完整前端遍历则反复下载正文并拖慢首屏。
- 建第二个全文索引便于自由排序，但会额外引入删除和内容可见性同步，目前没有必要。
- 顶栏直铺全部新入口简单却挤占搜索、消息和小屏空间。使用现有地址、上下文链接与发现入口。

## Verification

[隔离数据库回归](../../../../services/forum/test-search.sh)只允许回环实例的独立空库，非空时在建表前停止。检查静态样本 64 条分为 30/30/4、无重复、组合条件和总数一致。[浏览器流程](../../../../metar-frontend/production/tests/community_flow.py)覆盖目录未返回时先看帖子、详情返回、搜索翻页和清空筛选、窄屏及访客英文；[异步恢复回归](../../../../metar-frontend/production/tests/navigation-v2.browser.cjs)检查专栏、知识库返回位置及目标筛选失败后的追加、重试。数据和会话均为本地夹具。

## Consequences

搜索不再丢弃首屏之后的命中，但分页不是跨时刻快照，实时增删可能使页间记录移动。全站查询会出现在地址栏和浏览器历史，不能输入隐私信息。Answer 升级须核对查询投影、范围、排序与补丁顺序；原生前端、插件和静态壳层需要同版本验证。
