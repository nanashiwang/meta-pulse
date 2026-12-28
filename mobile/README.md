# METAR 社区 · Android / iOS

这是独立的 Flutter 客户端，预设应用标识 `com.metarhub.community`，不覆盖旧网页客户端。论坛仍由 Answer 管理账号、帖子与权限。App 不接管余额、交易或运营管理。用户打开后连接 `metarhub.com`，**不是模拟服务器**。自动化测试使用本地数据，不需要线上账号。

## 首次体验

- **首页 → 帖子 → 相关聊天**：看最新公开评论和回答数。已激活的成员还能回看同帖讨论、订阅、继续聊。符合条件时可勾选发言，经审阅后写入回答草稿，仍须本人确认发布。公开回答与成员聊天范围不同。
- **首页铃铛 / 消息**：铃铛只计论坛通知和相关聊天，底栏另含私聊、群聊和邀请。会话与通知各有计数；首次打开时若只有通知未读，就先显示通知。进入页面不等于全部已读。前台提示可在「我的 → 消息与免打扰」关闭。
- **发现 / 发布 / 我的**：搜索、标签、作品、专栏、社区活动、六种发帖类型、Markdown 预览与草稿、收藏、离线阅读、阅读历史、创作者数据。创作统计是最近至多 30 篇公开帖的样本，非后台累计。部分投稿、编辑和工具使用系统浏览器，不传递 App 会话。
- **小衡阅读助手**：默认提取本机原句；主动点击「端侧 AI 总结」后才尝试本机模型，设备不支持或模型不可用时仍显示原句。Android 桥接 ML Kit GenAI，iOS 26 及以上桥接 Foundation Models。不会把正文提交给远程模型，不主动下载模型，不会自动发布。

### 依赖和限制

1. 首页评论摘要、同帖聊天、按帖提醒依赖配套的 Answer 补丁和论坛插件；注销申请与系统推送需要本分支的插件。安装客户端不会更新论坛。站点未升级或未配置时，不能把这些项目当成已上线。
2. 登录使用社区邮箱，必要时单独打开人机验证组件。App 内不保留密码；会话和草稿使用平台安全存储。本机历史、兴趣和手动保存的公开内容按账号分开；断网不恢复私有身份。离线副本不是同步备份，仅保留已加载的公开正文与回答，不含聊天，图片离线可能不可用。
3. 私聊、群聊不使用公开图片链接；大厅传图前提示公开范围。聊天搜索只在本机筛选已获授权的分页，加载较早记录需主动继续。注销申请需选择公开内容处理方式并确认，经私信交给社区管理员人工核验；**提交不代表已删除**。
4. 默认构建没有推送项目配置。前台角标不依赖系统推送。iOS 签名、设备模型、真实系统推送、网站唤起及真实账号注册等仍需独立验证。

## 本地开发

本次工程使用 Flutter 3.50.4 / Dart 3.14.4。以下命令从 `mobile/` 运行；用源码 ZIP 时先进入解压后的 `mobile` 文件夹。`pubspec.lock` 记录本次使用的 pub 镜像；若使用其他可信源，请核对锁文件中的版本和摘要，不随意升级依赖。

```sh
flutter doctor -v
flutter pub get
dart format --output=none --set-exit-if-changed lib test tool
flutter analyze --no-pub
flutter test --no-pub
```

上述测试不向论坛写数据。连接真机 `flutter run` 后，登录、发布、点赞、发消息等均为真实操作，只能在获准的环境和账号上做。不要导入生产数据库、用户会话或真实私人聊天作为测试夹具。

## Android 内测

最低 Android 8（API 26），本次使用 JDK 21、Android SDK 36、NDK 28.2 和工程指定的 Gradle。在 Windows PowerShell 中，限本地内测：

```powershell
$env:METAR_INTERNAL_APK = '1'
try {
  flutter build apk --release --no-pub --split-per-abi --target-platform android-arm64
} finally {
  Remove-Item Env:METAR_INTERNAL_APK -ErrorAction SilentlyContinue
}
```

产物在 `build/app/outputs/flutter-apk/app-arm64-v8a-release.apk`。保留 `--split-per-abi`，避免其他架构仅因带有插件库就被误判为可安装。本次 `1.0.0+5` 的 ARM64 分包版本码为 `2005`。内测开关只为 Release 优化包选用本机开发签名，不能作商店包。正式发版必须移除开关并从受控分发环境单独签名，验证签名、包名、ABI 及对齐。不同签名不能直接覆盖同包名的已安装版本，卸载前请先处理草稿和离线副本。

## iOS 在 Mac 上验证

准备装有 Xcode 26 或以上、iOS SDK 和 Flutter 的 Mac，选择正确的 Xcode 开发目录并完成首次启动。工程最低 iOS 15，使用 Swift Package Manager。下面两个命令是各自独立的本地检查，无发布步骤：

```sh
bash tool/check_ios.sh simulator  # 模拟器调试构建
bash tool/check_ios.sh device     # 真机 Release 编译，不签名，不产生可安装 IPA
open ios/Runner.xcworkspace
```

1. 在 Xcode 选择 **Runner → Signing & Capabilities**，用自己的 Apple Developer Team。确认 App ID 可用、所有构建配置的标识一致；不要提交个人签名设置。若调整标识，同步项目、推送配置、域名关联生成器及测试。
2. 核对 Keychain 访问组、Associated Domains、Push Notifications 与后台远程通知能力。检查签名后的实际环境与描述文件匹配。未接入消息服务时，不要把具备推送权限等同于已能收到通知。
3. 选连接的 iPhone，先检查启动、中文输入、深色模式、照片选择、分享、前后台与无网阅读。正式归档前再复核隐私清单、账号注销处理流程、商店资料和设备验证。脚本不会注册应用、操作开发者账号或上传 TestFlight。

## 可选集成

- **系统提醒**：客户端由受控构建环境按平台提供 Firebase 客户端配置（见 `lib/push.dart`）；仅接受可随应用分发的客户端标识。服务器凭据、APNs 私钥、签名文件、设备令牌不得进源码或 App。Android 需要可用的 Google 推送服务，未接厂商替代通道。iOS 需要对应 APNs 配置。服务端默认关闭，须另行配置；成员主动授权后才登记，夜间免打扰为北京时间 22:00 至次日 08:00。提示不含标题、昵称或正文，不能代替站内收件箱。
- **帖子链接**：`dart tool/association_files.dart APP_ID_PREFIX RELEASE_CERT_SHA256` 只在 `build/` 新目录生成两个候选文件。参数是公开的 Apple App ID 前缀和实际分发证书 SHA-256 指纹（冒号分隔），不是密钥，不使用内测签名。文件只包含本应用声明；网站若已关联其他应用，必须合并并复核原有条目。工具不读取证书，不连接网站，不发布文件。在域名关联获准生效前，不能保证从外部打开 App。
