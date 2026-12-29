# METAR 社区 · Android / iOS

这是独立的 Flutter 客户端，预设应用标识 `com.metarhub.community`，不覆盖旧网页客户端。论坛仍由 Answer 管理账号、帖子与权限。App 不接管余额、交易或运营管理。用户打开后连接 `metarhub.com`，**不是模拟服务器**。自动化测试使用本地数据，不需要线上账号。

## 1.1 社交版界面

- 应用默认使用丰富模式。首页按本次列表首批帖子展示不重复的作者，点头像进入作者页。仅显示确有的上传图片与公开评论；作者头像外圈不表示在线或关注。通过首页排序栏右侧按钮切换紧凑模式，沿用设备上已保存的选择。
- Android 底栏中央为圆角「＋」，iOS 最右侧为圆形「＋」。两者均打开独立发布页，退出后仍在原标签。消息页区分会话与通知，数字角标不靠颜色传达含义。
- 社区网页和 App 保留原版蓝色渐变 M 标识，采用同一钴蓝配色，深浅主题分别设置文字、链接、按钮和底色。所有 App 图片资源已提交，构建 App 无需设计工具或网页目录。

## 首次体验

- **首页 → 帖子 → 相关聊天**：看最新公开评论和回答数。已激活的成员还能回看同帖讨论、订阅、继续聊。符合条件时可勾选发言，经审阅后写入回答草稿，仍须本人确认发布。公开回答与成员聊天范围不同。
- **签到与 Pulse（1.1.1）**：点首页顶部「签到 · Pulse」（窄屏显示「签到」）查看权益。也可在「我的」首屏直接签到、看到账明细，或打开「Pulse 权益」查券、概率和本人记录。未绑定时可确认后在系统浏览器完成绑定，注意使用同一账号。仅闪档不计连签，赠券同步中不代表已到账。每次抽取前需确认，暂不支持连抽。
- **断网和换号**：只在前台限次核对待同步状态。结果不确定时先查原操作，需要继续时再次确认，不自动重试写入。安全存储仅按账号保留未确认的抽奖意图，不持久保存券数、签到回执或抽奖结果。不要清空应用数据来处理未确认操作。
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

上述测试不向论坛写数据。连接真机 `flutter run` 后，登录、签到、抽奖、发布、点赞、发消息等均为真实操作，只能在获准的环境和账号上做。不要导入生产数据库、用户会话或真实私人聊天作为测试夹具。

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

产物在 `build/app/outputs/flutter-apk/app-arm64-v8a-release.apk`。保留 `--split-per-abi`，避免其他架构仅因带有插件库就被误判为可安装。恢复原版 Logo 的 `1.1.1+8` 的 ARM64 分包版本码为 `2008`，高于此前内测版的 `2007`。内测开关只为 Release 优化包选用本机开发签名，不能作商店包。正式发版必须移除开关并从受控分发环境单独签名，验证签名、包名、ABI 及对齐。不同签名不能直接覆盖同包名的已安装版本，卸载前请先处理草稿和离线副本。

## 无 Mac 时先做 iOS 云端预检

GitHub Actions 中的 `iOS device preflight` 在公开的上游仓库 `feature/metar-ios-cloud` 分支上随客户端或该工作流变更运行，另声明了手动触发入口（GitHub 要求工作流在默认分支存在）。该检查和站点发布独立，不合并主分支、不打标签。只读检出后在标准 `macos-26-intel` 上核对固定 Flutter 版本，将临时副本的 Pub 源切到 `pub.dev`，按原版本和文件散列装依赖，执行分析、测试、无签名设备 Release 编译，并检查包名、目标系统、架构及应用框架。

绿色结果只代表设备目标的编译检查通过，不是安装包。过程不接收 Apple 密码、验证码或签名材料，不保留可下载产物，不上传至 Apple。云端签名应在得到明确授权的独立签名环境执行，不能把密钥加到此公开分支的推送任务。

## iOS 内测导出（仅在 Mac 运行）

本目录是源码，不是可安装包。网页和 Android 无需这个步骤。请在受信任的 Mac 上使用 Xcode 26+、iOS SDK、Flutter（项目验证版本 3.50.4）、Python 3.9+。完成 Xcode 首次启动、选择开发目录、安装 iOS 平台和所需依赖。在 Xcode 的 Apple Accounts 中由账户持有人自行登录并完成双重认证；受委托人员使用本人获授权的团队账号。不要提供密码、验证码、证书私钥或会话文件。

1. 在开发者团队核对显式 App ID `com.metarhub.community`、Push Notifications、Associated Domains、钥匙串访问组和签名权限。如需直接安装，先在开发者后台登记目标设备并确认描述文件包含它们。要走 TestFlight，上传之前还需确认 App Store Connect 已有对应应用记录。
2. 解压到可写目录，在 Mac 上运行 `mobile/Export-iOS.command`，或进入 `mobile` 执行 `bash Export-iOS.command`。按提示选择渠道、填写十位 Team ID（不是邮箱）并确认构建号。首次默认取 `pubspec.yaml`；同版本重复上传时使用未用过的递增构建号。脚本不修改工程里的团队配置。
3. 默认只用现有签名资源。只有选择 `y` 才会授权 Xcode 为此构建联系 Apple 创建或更新签名资源。脚本不上传、不邀请测试者、不注册测试设备。Flutter 与 Swift 包管理器仍需联网获取依赖；未设置 `PUB_HOSTED_URL` 时使用当前锁文件所列镜像，不自动解锁升级。
4. 只使用终端本次成功报告的 `build/ios-testing/<本次目录>/METAR-*.ipa`。失败时可能只留下 `.xcarchive`，不能将其视作可分发包。保留归档以定位问题，不向测试者转发归档、源码或未脱敏的日志。

| 渠道 | 交给谁 | 如何测试 |
|---|---|---|
| `testflight`（默认） | 交给负责上传的团队成员，不发给测试者 | 用 Transporter 上传，在 App Store Connect 等待处理，按要求填写测试信息与合规信息，添加外部测试组；首次外测审核通过后，发邮件或 TestFlight 邀请链接。 |
| `ad-hoc` | 已登记且在本包描述文件内的设备使用者 | 用 Apple Configurator 等受支持的工具安装。签名检查只报告设备数量，不保证指定设备已在名单中。Ad Hoc 描述文件含设备标识，不要公开分发。 |

命令行等价入口：`python3 -B tool/export_ios.py testflight --team "$TEAM_ID"`（也支持 `ad-hoc`、`--build-number`）。需要管理签名资源时仅在确认授权后追加 `--allow-provisioning-updates`。本地流程测试：`python3 -B tool/test_export_ios.py`，不接入 Apple、不签名。导出检查仅用于发现常见配置错误，不能替代 App Store Connect 的验证与真机安装测试。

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
