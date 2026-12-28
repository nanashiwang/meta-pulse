# Agent Note: METAR 社交布局与钴蓝主题

Status: implemented

## Problem

原主题主要用绿色区分操作，移动端默认组件抢过了帖子与创作者。用户已在[离线评审](2026-12-29-metar-design-studio.md)选定年轻社交布局和极简科技色系。改造必须保留已用的筛选、紧凑阅读、返回定位、内容查询和成员权限。

## Decision

在原网页壳层、Answer 原生页面和 Flutter 页面内换用蓝色笑脸标记、钴蓝操作色、浅蓝或冷灰层次。复用[独立客户端](2026-12-28-community-mobile.md)、[社区讨论联动](2026-12-27-linked-discussions.md)、[阅读密度](2026-12-26-home-density.md)和[站点图标](../bug-fix/2026-11-02-community-favicon.md)渠道。作者条只从已显示帖子提取，不编造在线或关注关系。项目中的原生导航和大厅保留权限及行为，评审页不接入生产。

[首页](../../../../metar-frontend/production/src/home-v2.js)的作者条独立于连续加载的帖子列表：按公开作者链接去重，追加或移除时更新；紧凑模式不显示。置顶帖、最新编辑者和参与者不能据此取得额外身份。封面仍使用同源上传路径，加载失败不影响标题。网页铃铛和聊天保持独立入口，语言、主题与按权限展示的成员链接放进原有菜单交互。原生阅读、评论和编辑页保留原链接与表单，不重写提交逻辑。

[图标脚本](../../../../metar-frontend/shared/export-brand.cjs)只在换标时运行，原图存档。网页保留白底 JPEG 及浏览器图标路径，透明 SVG 适配暗色。Android 与 iOS 使用[同一组标签状态](../../../../mobile/lib/main.dart)，[发布键](../../../../mobile/lib/community_bar.dart)分别放在中间和右侧，始终打开独立路由。App 作者取当前首批公开记录，推荐重排不会引入后续批次的作者。平台导航不改变账号、接口、离线与权限边界。

## Alternatives considered

把样机直接用作应用会丢掉真实会话、权限和交互。只改颜色较容易上线，但不会改变信息层级和导航体验。选择在已有真实入口上改布局，保留统一语义及平台差异。

## Verification

正式前端构建、VitePress 构建与标题资源检查、主题及路由同步、论坛资源校验通过。[离线浏览器流程](../../../../metar-frontend/production/tests/community_flow.py)验证 320 至 1440 像素、深浅主题、中英文、通知到原帖、同帖聊天、排序筛选与返回；[原生浏览器测试](../../../../services/forum-plugin/user-center-pulse/native-shell.test.js)检查表单草稿、原生事件、角色及窄屏。运行前端、插件和编辑器测试、插件 Go 测试与 vet；Windows 不执行依赖 POSIX 权限的两项断言。

Flutter 格式、静态分析与[客户端测试](../../../../mobile/test/)通过。合成数据加载真实 widget 验证两种平台布局、明暗主题、作者与封面、消息和聊天、发布与返回。构建 Android ARM64 内测包，核对与上版开发签名一致、版本、ABI、压缩包与 16 KiB 对齐。iOS 仅核验布局、图标、工程、清单和资源，未在 Mac 编译或签名。

## Consequences

窄屏网页延续紧凑默认值，切到丰富才有完整图文和评论摘录；App 默认丰富。新品牌资源须与网页、原生插件、知识库同步更新。截图使用本地合成内容，不是线上数据，也不代表已更新服务器、验证真机或完成商店发布。

[Mac 上导出 iOS 内测包](../process/2026-12-29-ios-test-export.md)是后续独立步骤。离线流程测试不代表已在 Xcode 编译签名或已分发。
