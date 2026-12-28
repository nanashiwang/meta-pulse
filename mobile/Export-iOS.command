#!/bin/bash
# Finder entry point; Xcode manages the account and all signing material.
set -eu
cd "$(dirname "$0")"
if [[ $(uname -s) != Darwin ]]; then
  echo '请在装有 Xcode 和 Flutter 的 Mac 上运行。' >&2
  exit 1
fi
export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin:$HOME/development/flutter/bin:$HOME/flutter/bin"
echo 'METAR 社区 · 导出内测 IPA（不会上传）'
echo '1  TestFlight 上传包：稍后上传并发邀请链接给测试者'
echo '2  Ad Hoc 安装包：需先在 Apple 开发者后台登记测试设备'
read -r -p '选择渠道 [1]：' choice
case "$choice" in
  ''|1) mode=testflight ;;
  2) mode=ad-hoc ;;
  *) echo '已取消。'; exit 1 ;;
esac
read -r -p '十位 Team ID（不是邮箱或密码）：' team
read -r -p '构建号（首次直接回车，重复上传请递增）：' number
args=("$mode" --team "$team")
if [[ -n $number ]]; then args+=(--build-number "$number"); fi
read -r -p '允许 Xcode 联系 Apple 创建或更新签名资源？[y/N] ' allow
case "$allow" in
  y|Y) args+=(--allow-provisioning-updates) ;;
  ''|n|N) ;;
  *) echo '已取消。'; exit 1 ;;
esac
python3 -B tool/export_ios.py "${args[@]}"
open build/ios-testing
