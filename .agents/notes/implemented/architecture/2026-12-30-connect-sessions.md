# Agent Note: Connect 按授权范围限制可续期会话

Status: implemented

## Problem

短期凭证到期就要求回站授权会打断巡检。延长同一张持有者凭证又会放大意外泄露的影响；不能让客户端自行扩大管理范围或续到永远。

## Existing capabilities and impact

核对[连接中心](../../../../metar-frontend/production/src/connect.js)、[两套独立授权](../../../../services/connect/internal/consent/)、[管理复核](../../../../services/connect/internal/server/management.go)和[单写者策略](../../../../services/connect/internal/server/policy.go)。复用既有 OAuth、撤销、策略快照和论坛身份复核。接续[管理隔离](2026-12-30-connect-admin.md)与[社区工具边界](2026-12-29-connect.md)，调整固定期限与审计保留，不改变工具集合。

## Decision

[持续授权](../../../../services/connect/internal/consent/session.go)与短期访问分离。只有客户端显式登记、站点允许且授权期超过短期访问时才发可轮换凭证。每次续期检查原应用、资源、身份和授权范围，锁外查询后锁内再核对；凭证仅存摘要。同一家族中旧值重现即作废整次授权，不需要随轮换次数无限追加历史。客户端省略续期资源参数时只能沿用发行者唯一绑定的资源，不得更换。有效期取实际同意范围的最短上限，管理员仅用通过权限与参数校验的工具调用更新闲置时间，不计目录、握手、刷新或站内确认。

管理访问每 10 分钟内换新，变更申请的 5 分钟期限不因换新而重置。撤销用的应用标识在重新同意后仍会复用，因此待审申请改绑每次同意独有、轮换不变的内部引用；确认仍核验本人、角色、原授权和目标状态。重启不恢复管理授权。

修改策略只允许论坛管理员站内提案、本人确认。独立策略版本防止旧申请覆盖新决定；会员与管理两组失效版本随受影响设置更新，保证即使之后改回旧值也不能复活旧授权。版本和脱敏审计与工具开关共用既有原子快照，不需要跨授权目录提交。旧版快照先校验后升级，损坏不采用默认值。

## Alternatives considered

- 直接延长访问凭证最容易兼容旧客户端，但无法在每次续期检查角色、限制重放。
- 独立策略服务可以支持多实例，但会引入新的持久化与一致性边界；沿用现有单写者快照可将策略版本和审计一起提交。

## Consequences

旧登记和不支持续期的客户端到期需人工授权，续期响应丢失或并发重用可能需要再次同意。管理员修改设置前会看到影响范围；生效后相应类别的客户端都要重新授权，站内复核不能关闭。审计有 90 天与 5000 条双上限，面板展示最近 200 条。单写者不能鉴别停机恢复的合法旧备份，恢复应作废存量授权；新版状态不能直接交给旧二进制。详见[运行说明](../../../../docs/CONNECT.md)。

## Verification

[SDK](../../../../services/connect/internal/consent/sdk_test.go)验证真实客户端令牌源续期；[生命周期](../../../../services/connect/internal/consent/session_test.go)覆盖绝对与闲置到期、并发轮换、重放、撤销、角色变化和重启。[跨资源场景](../../../../services/connect/cmd/connect/session_test.go)覆盖申请随原授权存续、同一管理员复核、外部工具隔离与按类别失效；[策略测试](../../../../services/connect/internal/server/policy_session_test.go)覆盖旧版兼容、冲突、失败和审计保留。[前端回归](../../../../metar-frontend/production/tests/connect.test.js)和隔离浏览器联调核对权限组合、确认页、策略修改和移动端。合成身份只验证本地流程，不代表生产已启用。
