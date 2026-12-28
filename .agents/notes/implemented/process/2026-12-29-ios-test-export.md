# Agent Note: iOS 测试包的本地签名导出

Status: implemented

## Problem

[独立客户端](../feature/2026-12-28-community-mobile.md)的 iOS 预检仅验证编译，不能将[社交版](../feature/2026-12-29-social-blue.md)交给外部测试者安装。Windows 上没有 Xcode。可用的开发者资格不等于当前主机有签名环境。

## Decision

在受信任的 Mac 本机运行，复用现有 Flutter / Runner 工程与开发者本人配置的 Xcode 签名；区分只供 App Store Connect 上传的 IPA 与仅供已登记设备的 Ad Hoc IPA。不接收账户凭据、不自动分发，不替用户决定更新开发者团队的签名资源。

[交互入口](../../../../mobile/Export-iOS.command)只要求渠道、Team ID、构建号和本次是否允许更新签名资源。[导出工具](../../../../mobile/tool/export_ios.py)先跑 Flutter 依赖锁定、分析和测试，再用 Flutter 生成构建设置，由 Xcode 对通用 iOS 真机目标归档及导出。签名团队只在构建时指定，更新签名资源默认为否。导出目标固定为本地文件，不运行上传指令。原[无签名预检](../../../../mobile/tool/check_ios.sh)不变。

归档成功不等于导出成功。每次在独立目录暂存，检查新产物数量、签名、团队、应用与版本、权限、描述文件有效期和对应渠道后才移出暂存区。设备列表仅在本机内存中核对是否非空，不打印标识。本机构建结果和归档不进仓库。

## Alternatives considered

直接让测试者安装未签名包不可行。远端自动签名要额外授权、托管证书、维护构建机；目前没有受托环境。Xcode Organizer 可以手工操作，但不便重现导出方式和核对产物。

## Verification

[离线回归](../../../../mobile/tool/test_export_ios.py)模拟构建工具输出，覆盖两个导出渠道、更新签名资源的显式选择、错误主机和输入、签名或权限异常、错误渠道、空输出、多包输出与旧产物隔离。Windows 上另测 Bash 入口语法与非 Mac 拒绝路径、iOS 工程资源结构、Flutter 锁文件、静态分析及组件测试。没有连接 Apple 验证账户、实际运行 Xcode 或真机安装。

## Consequences

持有开发者权益仍需受信任的 macOS 签名环境。描述文件检查不替代 Apple 验证、设备名单核对、推送验证或外测审核。构建负责人负责保护归档和 Ad Hoc 包中的设备信息，外部人员通常只需要 TestFlight 邀请。

没有自有 Mac 时可先做[云端无签名预检](2026-12-29-ios-cloud.md)。该检查不使用团队签名，也不代替导出与分发。
