# Agent Note: 管理 MCP 与会员连接分离

Status: implemented

## Problem

管理员需要通过受托客户端巡检 Connect，且不能把会员授权或网页会话直接变为外部管理权限。角色撤销、错误确认或旧授权重放不能导致实际变更。

## Existing capabilities and impact

[原连接边界](2026-12-29-connect.md)覆盖[会员授权](../../../../services/connect/internal/consent/)、[个人投影](../../../../services/forum-plugin/user-center-pulse/connect/)和[连接中心](../../../../metar-frontend/production/src/connect.js)。旧决定保留，管理资源独立；本次扩展只允许受限运维读取和变更申请，不把网页管理能力原样交给外部客户端。不改变普通 OAuth 和知识库资源的权限。

## Decision

独立管理资源、发行者和短期授权，实时核对 Answer 唯一管理员角色。只允许有界统计和应用摘要。变更有有效期、发起人和版本，回到站内确认后才能执行，保留最少审计字段。普通工具暂停时同时限制网页及知识库调用。

授权使用独立的资源、发行者和目录。默认仅请求巡检，经营汇总和变更申请分别选择。角色复核失败拒绝访问，重启不恢复管理授权。审核沿用市场修订号与自审回避，断开应用比较现有授权集合，不将操作效果授予外部客户端。

## Alternatives considered

- 在会员目录增加 admin 权限可以减少接入配置，但混用客户端、授权与持久化状态，不利于撤权隔离。
- 让助手直接执行变更更快，但第三方资料可能影响模型，站内复核能让管理员核对目标和影响范围。

## Consequences

需要同版插件、客户端支持带路径的独立发行者以及同版网关。单张管理访问凭证最长 10 分钟，申请最长 5 分钟，身份和角色再次检查会增加调用延迟。管理状态单写者，临时请求丢失后需重新发起。工具暂停跨进程重启保留；关闭管理入口不清空策略。审计不保存凭据或任意文本；授权续期和保留期限见后续[分级会话](2026-12-30-connect-sessions.md)决定。断开应用和市场决定分别写入原有存储，审计先写执行意图；中断后只能据现状复核，不能推断已完成或自动重放。

网关按原始请求路径识别连接页，不能使用 `try_files` 已改写的静态文件路径。共享 HTML 不覆盖响应头，代理响应只设置一条来源策略。这样授权和管理页不会沿用普通页面的同源完整来源。见[真实网关回归](../../../../deploy/nginx/test-seo.py)。

## Verification

[独立 OAuth SDK](../../../../services/connect/internal/consent/admin_test.go)、[跨资源联调](../../../../services/connect/cmd/connect/admin_test.go)、[策略与并发测试](../../../../services/connect/internal/server/management_test.go)和[浏览器回归](../../../../metar-frontend/production/tests/connect.test.js)覆盖角色降级、两种资源互斥、独立撤销、到期、错人确认、并发重放、暂停与恢复。合成账号在隔离环境完成授权、申请、站内确认和撤销。真实站点启用需另行授权与验收。
