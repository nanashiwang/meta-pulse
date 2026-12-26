# Agent Note: 个人空间的小衡 Bot 绑定入口

Status: implemented

## Problem

成员找不到群内关联入口。现有元衡 API 身份绑定并不证明 QQ 身份，也不是对小衡代办的授权。需要让本人从网页发起、核对及停止独立授权，而不要求私聊或公开个人详情。

## Existing capabilities and impact

核对[个人空间、账号绑定和登录状态](../../../../metar-frontend/production/src/app.js)、[当前会话适配器](../../../../metar-frontend/production/src/adapters.js)、[站点构建边界](../process/2026-12-25-site-build-patches.md)。原有元衡绑定是一对一受保护关系。搜索过成员侧栏、会话保留、签到回执和站点扩展的已有决策；没有独立的 QQ 关联入口。复用现有页面、身份校验、样式和构建，不影响原有登录绑定和其他功能。

## Decision

[小衡 Bot 绑定](../../../../metar-frontend/production/src/assistant-binding.js)位于个人空间的账号快捷入口和既有账号绑定页。未绑定元衡先引导完成原流程；已绑定的本人可以发起关联，核对机器人从群事件确认的身份和群，分别选择权限与期限，并单独解除。通用页面只处理本人授权界面；站点专属逻辑独立维护。无扩展、状态变化或超时明确提示，不模拟成功。

## Alternatives considered

仅返回论坛链接无法完成授权；自动按 QQ 昵称匹配不能证明身份；新建登录入口重复已有账户和权限逻辑。复用原账号绑定页面，独立显示两种关系。

## Verification

[自助流程](../../../../metar-frontend/production/tests/assistant-binding.test.js)和[页面挂载](../../../../metar-frontend/production/tests/i18n.test.js)覆盖游客、未激活、未绑定、未配置、发起、手动刷新、核对、单项授权、取消、过期、撤销、账号切换和超时。正式静态资源构建和 383 项前端回归通过。用虚构身份在本机 Chromium 宽屏和 390px 视口验证两处入口、关联和撤销；不代表生产验收。

## Consequences

无需添加好友，身份关联与两项授权可以分别核对。移动端个人空间和绑定页横向显示导航，保留全部个人入口；绑定组件只在展开时按版本加载。等待时需要用户从 QQ 返回网页刷新，过期后重新申请。网页不把关联编号或个人信息写入链接、存储和日志；切换账号或离开页面后清空。通用论坛构建不包含站点服务，未配置只提示暂不可用，不代办。Windows 宿主无法运行原有 Unix 文件权限测试，仍需在 Linux 发布环境验证。
