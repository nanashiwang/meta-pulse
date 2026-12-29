# Agent Note: 论坛公开客户端下载与平台开放条件

Status: implemented

## Problem

[独立 App](2026-12-28-community-mobile.md)已有 Android 1.1.1 内测安装包，[iOS 编译](../process/2026-12-29-ios-cloud.md)通过不代表能安装。[社交版](2026-12-29-social-blue.md)的网页缺少对访客和成员都可见、能贴进公告的稳定下载入口。

## Decision

复用论坛导航、主题、语言和共享路由提供官方下载页，Android 明示内测、版本、要求和文件校验，iOS 仅呈现待开发中；完成安装验证后另行开启。当前 APK 使用独立的 Android 预发布附件，不改服务端稳定版，不混入源码。不让下载依赖登录、后台配置或第三方追踪。

## Alternatives considered

直接贴 APK 不方便桌面用户换到手机，也难以在旧帖中维护最新版本。仅用弹窗不能直接分享。源码或未签名 iOS 构建都不是安装入口。

## Verification

匿名完整下载 Android 1.1.1 Build 8（版本码 2008，21,156,037 字节），核对 SHA-256 并确认与 Build 7 使用相同签名；移动预发布指向已验证客户端提交，未影响服务端稳定版。验证[网页入口](../../../../metar-frontend/production/tests/home-v2.test.js)、[正式构建深链接与点击下载](../../../../metar-frontend/production/tests/navigation-v2.browser.cjs)、原生浏览页导航、共享路由、前端资源和二维码识别。覆盖访客、登录成员、身份查询失败、主题、语言、窄屏、返回路径和 iOS 禁用；没有在真机上安装。320 像素英文页在较宽系统字体下会挤出账号按钮；窄屏保留具备无障碍名称的返回箭头，另以加宽字体复测页头。

## Consequences

公告可链接到 `/download`，二维码仅指向本站下载页，不携带身份。Android 版本、链接、实测字节数和摘要需随内测包一起更新；不直接替换旧附件，不把 APK 或签名材料放进源码。iOS 没有安装链接或自动启用开关。下载、实际安装及站点上线分别验收。
