# Agent Note: 公开帖子内容核对不计浏览量

Status: implemented

## Problem

社区知识整理需要在引用之前核对新帖正文与可见性。列表只有摘要；反复读取详情会把机器复核计为读者浏览。

## Existing capabilities and impact

核对 [讨论流适配器](../../../../metar-frontend/production/src/adapters.js)、Answer 1.7.1 的问题控制器和 QuestionService、[原作者投影](../../../../services/forum/answer-question-author.patch)。沿用公开列表、原作者和匿名权限语义；现有详情仍计数，不改原始写入和会话边界。检索了讨论参与者、列表恢复、搜索收录相关笔记，尚无不计浏览的正文入口。

## Decision

[Answer 补丁](../../../../services/forum/answer-public-snapshot.patch)提供单帖公开快照。始终用匿名身份、空权限读取，不走浏览计数。只保留公开且正常的正文、标题、标签标识、原作者公开标识、版本时间及状态；不可见时不返回正文。响应不缓存、不参与搜索收录，快照标识用来区分帖子不存在和旧站点尚不支持。公开不等于授权收录。

## Alternatives considered

轮询详情影响统计；仅用列表摘要容易遗漏正文和编辑；外部读库越过内容权限且耦合版本。选择最少公开字段并保持原详情流程不变。

## Verification

使用本地 Answer v1.7.1 干净副本分别按 Dockerfile 和测试脚本顺序应用 21 和 16 个补丁（fuzz=0）。两套 controller、router、schema 测试通过；正文、评论、问题服务编译通过。新增测试覆盖长短 ID、无访问计数能力的匿名读取器、字段最小化、缓存、隐藏、待审、关闭、删除、作者不匹配、错误投影和参数异常。未部署或验证线上数据。

## Consequences

定时复核不会制造读者浏览，代价是仍要按帖读取正文，消费者需限频并在失去可见性时停止引用。旧站点、读取异常均不得回退到计数详情。原帖写操作和其他身份权限不变。
