# Agent Note: 统一社区浏览器标签图标

Status: implemented

## Problem

2026-11-02 线上帖子 `/questions/10010000000000102` 与标签页的 HTML 使用 `/favicon.ico`，公开 siteinfo 的 branding 四项均为空。Answer 1.7.1 的 SSR 与 React PageTags 都在未配置图标时回退到此路径；该路径仍返回 Answer 默认蓝色图标。METAR 首页单独使用绿色 SVG，VitePress 未声明图标，因此跨入口品牌不一致。

2026-12-29 反馈：网页顶栏已恢复 M，但 `/latest` 标签与收藏仍是旧笑脸。核对线上 SVG 确已内嵌原版 JPEG；新旧页面使用相同的 SVG 地址。保留旧图标缓存的浏览器再次访问时没有请求这张图。

2027-01-01 反馈：`/latest` 标签和书签显示黑色三角，活动页是 M。本地核对旧 ICO 的六张图都是原版 M。此前插件只处理无参数的根图标，遇到自定义地址会让出默认图标；Answer 的 PageTags 还可能同时写入方形图标和触屏图标。不同页面复用旧缓存和后加载的声明都可能影响结果，不能仅凭截图判定具体客户端的原因。

## Decision

[蓝色渐变 M 原图](../../../../metar-frontend/shared/brand-original.jpg)是唯一来源。页头、加载占位、下载页和知识库继续使用原始 JPEG 的逐字节副本。[导出工具](../../../../metar-frontend/shared/export-brand.cjs)从原图生成 16、32、48、64、128、256 像素的白底不透明 PNG，封装为真正的 32 位 ICO。`--favicon-only` 只更新 ICO、插件和博客中的内容版本，不重写移动端。

[静态构建](../../../../metar-frontend/production/build.py)按 ICO 的 SHA-256 前 12 位生成 `metar-m-<摘要>.ico`，并从中提取同名的 256 像素 PNG 供已有触屏链接使用。静态 HTML 和 [VitePress](../../../../sites/blog/docs/.vitepress/config.mts) 首屏各声明一个同源 ICO。博客使用站点根路径，资源由社区构建提供，不在 `/blog/` 下重复打包。[网关](../../../../deploy/nginx/meta-pulse.conf)沿用 `/metar-assets/` 和精确 `/favicon.ico` 两处映射。旧 ICO 地址和内嵌 JPEG 的 SVG 仍有效，Answer 默认 SSR 和默认 manifest 仍可回退到根图标。

[原生插件](../../../../services/forum-plugin/user-center-pulse/native-favicon.js)与静态页、博客共用同一段逻辑。仅观察 `head`，把首个标签图标规范为 M，缺失则补齐；去除重复候选、尺寸与媒体限制及单色遮罩。已有 Apple 触屏声明使用同源 PNG。Helmet 重建或后台配置的其他图标不再覆盖网页标签；不改数据库、上游模板、分享图片、manifest 或账号设置。

## Alternatives considered

- 仅更换查询参数或重新验证 HTTP 缓存：改动小，但浏览器可单独缓存收藏图标。改为内容派生的新文件名，避免每次访问都加时间戳。
- 仅在后台换图或由脚本补链接：前者遗漏静态页，后者不能保证无脚本首屏。保留真实 ICO 回退和首屏声明，再处理运行时替换。
- 将 `.ico` 路径返回 SVG：省去派生产物，但格式和响应类型可能冲突；旧 SVG 只作兼容资源。

## Verification

本次均为本地验证。[构建测试](../../../../metar-frontend/production/tests/test_build.py)核对六帧、触屏 PNG、各入口的唯一图标和文件摘要，并拒绝旧地址、冲突声明及失配文件。Pillow 解码六帧并与原图缩放结果比较，白底不透明。9 份社区 HTML 和 4 份 VitePress HTML 均指向同一 ICO，脚本从站点根路径加载。

[原生测试](../../../../services/forum-plugin/user-center-pulse/native-favicon.test.js)覆盖首屏缺图、方形图标、触屏图标、遮罩和幂等写入。[导航回归](../../../../metar-frontend/production/tests/navigation-v2.browser.cjs)在 `/latest` 注入旧链接及竞争图标，检查解码、文件字节、下载页和返回。离线 Chromium 另测原生帖子、后台、登录夹具及博客深浅主题。未写用户浏览器配置。

[网关回归](../../../../deploy/nginx/test-seo.py)同步核对新旧地址。此次用本机 Nginx 在回环地址单独加载仓库的两段图标路由，核对 ICO 字节、MIME、缓存头、HEAD、ETag/304 以及 PNG、SVG 和模块脚本；未运行完整 Docker 网关套件，也未访问生产。

## Consequences

独立构建的 Forum、博客与社区静态资源需使用同一版本。原生自定义 SSR 声明依赖插件加载后统一，未开启插件或禁用脚本时不能改写自定义 SSR。已有书签可能要重新访问原页面后才更新；网页不直接清理收藏或浏览器缓存。

[社交版](../feature/2026-12-29-social-blue.md)最初使用评审稿图标，现已按用户要求恢复蓝色渐变 M 原图、六尺寸 ICO 与对应缓存摘要。页头必须检查浏览器实际选择的图片，不能仅核对 `src`，否则 `srcset` 仍可覆盖原图。
