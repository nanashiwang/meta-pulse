#!/usr/bin/env bash
# 拉取代码、构建镜像、迁移并安全重建 Meta Pulse 服务。
set -Eeuo pipefail
IFS=$'\n\t'

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "$SCRIPT_DIR/lib.sh"

FORCE=0
NO_BUILD=0
SKIP_FORUM=0
SKIP_WORKER=0
REF=""
RELEASE_TAG=""
ACCEPT_INGEST=0
BACKUP_KEEP="${META_PULSE_BACKUP_KEEP:-1}"
BACKUP_PREVIEW=0

usage() {
  cat <<'USAGE'
用法：deploy/update.sh [选项]

默认核对远端提交和运行镜像；确认落后时最多自动补建一次，无法确认或重试失败需人工核对。
.env 只读校验，不会初始化或轮换凭据；缺失配置时停止。脚本使用 Git 锁避免并发更新。

选项：
  --backup-keep N   保留最近 N 份成功更新备份（默认 1；0 禁用清理）
  --backup-preview  仅预览现有备份清理计划，不更新、不删除
  --accept-ingest   更新后执行 180 秒只读摄入验收（需 python3）
  --env-file PATH   使用指定生产配置文件（默认：.env）
  --ref BRANCH      更新指定远程分支（默认：当前分支）
  --release vX.Y.Z  部署已发布版本，核对清单并完整重建所有服务
  --force           提交相同也备份并重新部署（失败重试或应用配置变更）
  --no-build        不构建镜像，仅使用已有镜像
  --skip-forum      不构建/重启 Apache Answer
  --skip-worker     不构建/重启 worker
  -h, --help        显示帮助
USAGE
}

while (($# > 0)); do
  case "$1" in
    --backup-keep)
      (($# >= 2)) || die "--backup-keep 需要数量"
      BACKUP_KEEP="$2"
      shift 2
      ;;
    --backup-keep=*)
      BACKUP_KEEP="${1#*=}"
      shift
      ;;
    --backup-preview)
      BACKUP_PREVIEW=1
      shift
      ;;
    --env-file)
      (($# >= 2)) || die "--env-file 需要路径"
      ENV_FILE="$(absolute_path "$2")"
      shift 2
      ;;
    --env-file=*)
      ENV_FILE="$(absolute_path "${1#*=}")"
      shift
      ;;
    --ref)
      (($# >= 2)) || die "--ref 需要分支名"
      REF="$2"
      shift 2
      ;;
    --ref=*)
      REF="${1#*=}"
      shift
      ;;
    --accept-ingest)
      die "API 消费摄入已退役，请移除 --accept-ingest；奖励结算继续由 Worker 执行"
      shift
      ;;
    --release)
      (($# >= 2)) || die "--release 需要版本号"
      [[ -n "$2" ]] || die "--release 需要版本号"
      RELEASE_TAG="$2"
      shift 2
      ;;
    --release=*)
      RELEASE_TAG="${1#*=}"
      [[ -n "$RELEASE_TAG" ]] || die "--release 需要版本号"
      shift
      ;;
    --force)
      FORCE=1
      shift
      ;;
    --no-build)
      NO_BUILD=1
      shift
      ;;
    --skip-forum)
      SKIP_FORUM=1
      shift
      ;;
    --skip-worker)
      SKIP_WORKER=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      die "未知选项：$1（使用 --help 查看用法）"
      ;;
  esac
done

[[ "$BACKUP_KEEP" =~ ^(0|[1-9][0-9]{0,5})$ ]] || die "备份保留数量必须是 0..999999 的整数（0 禁用清理）"
require_command python3

if [[ -n "$RELEASE_TAG" ]]; then
  [[ "$RELEASE_TAG" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || die "正式版本必须为 vX.Y.Z"
  [[ -z "$REF" ]] || die "--release 不能与 --ref 同用"
  (( NO_BUILD == 0 && SKIP_FORUM == 0 && SKIP_WORKER == 0 )) || die "正式版本部署必须完整构建所有服务"
  require_command python3
fi

if (( ACCEPT_INGEST == 1 )); then
  require_command python3
  (( SKIP_WORKER == 0 )) || die "--accept-ingest 不能与 --skip-worker 同用"
fi

# Lock before reading or backing up deployment configuration. Updating must
# never initialize credentials or import shell overrides like install does.
require_command flock
GIT_DIR="$(git -C "$REPO_ROOT" rev-parse --absolute-git-dir)"
LOCK_FILE="$GIT_DIR/meta-pulse-update.lock"
exec 9>"$LOCK_FILE"
flock -n 9 || die "已有另一个 Meta Pulse 更新正在执行"

if (( BACKUP_PREVIEW == 1 )); then
  python3 "$SCRIPT_DIR/backup-retention.py" preview "$REPO_ROOT" --keep "$BACKUP_KEEP"
  exit 0
fi
check_host_prerequisites
require_existing_env_file
validate_environment
validate_dnsprobe_environment
if (( SKIP_WORKER == 0 )); then
  validate_worker_environment
fi
validate_intel_environment

# Maintain the cache even when a verified, current installation needs no work.
python3 "$SCRIPT_DIR/build-cache.py" "$REPO_ROOT"

CURRENT_BRANCH="$(git -C "$REPO_ROOT" symbolic-ref --quiet --short HEAD || true)"
[[ -n "$CURRENT_BRANCH" ]] || die "当前仓库处于 detached HEAD，请先 checkout 一个本地分支后再更新"
[[ -n "$REF" ]] || REF="$CURRENT_BRANCH"
[[ "$REF" != refs/* && "$REF" != -* ]] || die "--ref 只接受分支名"

# 只拒绝 tracked 修改；服务器上的 .env 和其他 ignored/untracked 文件不会阻断更新。
git -C "$REPO_ROOT" diff --quiet || die "存在未提交的 tracked 工作区修改，请先处理"
git -C "$REPO_ROOT" diff --cached --quiet || die "存在已暂存的 tracked 修改，请先处理"

OLD_COMMIT="$(git -C "$REPO_ROOT" rev-parse HEAD)"
OLD_BRANCH="$CURRENT_BRANCH"

if [[ -n "$RELEASE_TAG" ]]; then
  log "核实正式版本：$RELEASE_TAG"
  git -C "$REPO_ROOT" fetch --no-tags origin "refs/tags/$RELEASE_TAG:refs/tags/$RELEASE_TAG"
  TARGET_COMMIT="$(git -C "$REPO_ROOT" rev-parse "refs/tags/$RELEASE_TAG^{commit}")"
  python3 "$SCRIPT_DIR/verify-release.py" "$RELEASE_TAG" "$TARGET_COMMIT"
  [[ "v$(git -C "$REPO_ROOT" show "$TARGET_COMMIT:VERSION")" == "$RELEASE_TAG" ]] || die "标签与 VERSION 不一致"
  # Refuse a no-op merge when the checkout is ahead of the requested version.
  # Production Git history is never reset by the updater.
  git -C "$REPO_ROOT" merge-base --is-ancestor HEAD "$TARGET_COMMIT" || die "当前代码超前或分叉，不能快进到指定版本"
else
  git -C "$REPO_ROOT" check-ref-format "refs/heads/$REF" >/dev/null || die "无效的远程分支名"
  log "检查远程分支：origin/$REF"
  git -C "$REPO_ROOT" fetch --prune origin "+refs/heads/$REF:refs/remotes/origin/$REF"
  # Pin the fetched commit; do not trust a stale remote-tracking ref.
  TARGET_COMMIT="$(git -C "$REPO_ROOT" rev-parse 'FETCH_HEAD^{commit}')"
  git -C "$REPO_ROOT" merge-base --is-ancestor HEAD "$TARGET_COMMIT" || die "当前代码超前或分叉，不能快进到远程分支"
  if [[ "$CURRENT_BRANCH" != "$REF" ]] && git -C "$REPO_ROOT" show-ref --verify --quiet "refs/heads/$REF"; then
    git -C "$REPO_ROOT" merge-base --is-ancestor "refs/heads/$REF" "$TARGET_COMMIT" || die "目标本地分支超前或分叉，不能快进到远程分支"
  fi
fi

# A successful fetch/merge says nothing about the live containers. Use the same
# Compose project and selected services as the rollout, never mutable image tags.
services_to_start=(pulse-api)
(( SKIP_WORKER == 0 )) && services_to_start+=(pulse-worker)
(( SKIP_FORUM == 0 )) && services_to_start+=(forum)
check_revisions() {
  local phase="$1" service container revision version
  for service in "${services_to_start[@]}"; do
    container="$(compose ps -q "$service")" || die "无法查询 $service 运行容器"
    [[ -n "$container" && "$container" != *$'\n'* ]] || die "$service 未运行或有多个实例，请人工核对"
    revision="$(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$container")" \
      || die "无法读取 $service 版本"
    if [[ "$phase" == installed ]]; then
      [[ "$revision" == "$TARGET_COMMIT" ]] || die "$service 实际镜像与目标提交不一致"
      if [[ -n "$RELEASE_TAG" ]]; then
        version="$(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$container")" \
          || die "无法读取 $service 发布版本"
        [[ "$version" == "${RELEASE_TAG#v}" ]] || die "$service 实际镜像与发布版本不一致"
      fi
    elif [[ "$revision" != "$OLD_COMMIT" ]]; then
      # Do not silently downgrade an unrelated image or restart a stopped site.
      [[ ${#revision} == ${#OLD_COMMIT} && "$revision" =~ ^[0-9a-f]+$ ]] &&
        [[ "$(git -C "$REPO_ROOT" cat-file -t "$revision" 2>/dev/null)" == commit ]] &&
        git -C "$REPO_ROOT" merge-base --is-ancestor "$revision" "$OLD_COMMIT" \
        || die "$service 运行版本未知或不是当前代码的祖先，请核对后显式重试"
      warn "$service 仍运行旧提交 ${revision:0:12}，当前源码 ${OLD_COMMIT:0:12}"
      STALE=1
    fi
  done
}

# Keep one small, atomic checkpoint under the existing checkout lock. It is not
# a success receipt: every no-op still reads the actual serving revisions.
ROLLOUT_FILE="$GIT_DIR/meta-pulse-rollout"
record_rollout() {
  local temporary
  temporary="$(mktemp "$GIT_DIR/meta-pulse-rollout.XXXXXXXX")"
  printf '%s %s\n' "$TARGET_COMMIT" "$1" >"$temporary"
  mv -fT -- "$temporary" "$ROLLOUT_FILE"
}
previous=''
if [[ -e "$ROLLOUT_FILE" || -L "$ROLLOUT_FILE" ]]; then
  [[ -f "$ROLLOUT_FILE" && ! -L "$ROLLOUT_FILE" ]] || die '更新状态不是普通文件'
  previous="$(cat "$ROLLOUT_FILE")"
  state_pattern="^[0-9a-f]{${#TARGET_COMMIT}} (pending|retry|manual|partial)$"
  [[ "$previous" =~ $state_pattern ]] || die '更新状态损坏，请人工核对'
fi

STALE=0
FULL_REFRESH=0
attempt=pending
if [[ -n "$RELEASE_TAG" ]] || (( FORCE == 1 )); then
  FULL_REFRESH=1
  attempt=manual
else
  check_revisions before
  if [[ "$CURRENT_BRANCH" == "$REF" && "$OLD_COMMIT" == "$TARGET_COMMIT" ]]; then
    case "$previous" in
      "$TARGET_COMMIT retry"|"$TARGET_COMMIT manual")
        die '上次补建或显式更新未完成，停止自动重试。请核对后执行 metar update --force' ;;
      "$TARGET_COMMIT partial")
        if (( STALE == 1 )); then die '上次为局部更新，不能自动扩大范围，请核对后显式更新'; fi ;;
      "$TARGET_COMMIT pending")
        if (( STALE == 0 )); then die '镜像版本一致但上次验收未完成，请核对后显式重试'; fi ;;
    esac
    if (( STALE == 0 )); then
      log "当前代码已是最新版本：${OLD_COMMIT:0:7}（origin/${REF}），所选运行镜像版本一致，跳过备份和部署。"
      exit 0
    fi
    (( SKIP_WORKER == 0 && SKIP_FORUM == 0 && NO_BUILD == 0 )) || die '运行版本落后，局部更新不自动补建'
    attempt=retry
    warn '源码已快进但运行版本落后，将按原流程补建一次并重新验收'
  fi
  # The delta from the failed checkout may omit frontend or gateway changes.
  if (( STALE == 1 )) || [[ -n "$previous" ]]; then FULL_REFRESH=1; fi
fi
if (( SKIP_WORKER || SKIP_FORUM || NO_BUILD )); then attempt=manual; fi
# Spend the retry before creating another backup. A failed retry must not fill
# the volume even if it fails while dumping the database.
if [[ "$attempt" == retry ]]; then record_rollout retry; fi

BACKUP_NAME="$(date -u +%Y%m%dT%H%M%SZ)-$OLD_COMMIT-$$"
BACKUP_DIR="$REPO_ROOT/.data/deploy-backups/$BACKUP_NAME"
python3 "$SCRIPT_DIR/backup-retention.py" create "$REPO_ROOT" --name "$BACKUP_NAME" --keep "$BACKUP_KEEP"
# EXIT also covers explicit die, TERM and INT; SIGKILL leaves running protected until a later successful update.
on_exit() {
  local rc=$?
  trap - EXIT
  if (( rc != 0 )); then
    python3 "$SCRIPT_DIR/backup-retention.py" failed "$REPO_ROOT" --name "$BACKUP_NAME" || true
  fi
  if ! python3 "$SCRIPT_DIR/build-cache.py" "$REPO_ROOT"; then
    warn "构建缓存维护未完成，请检查磁盘；原更新状态保留"
    (( rc != 0 )) || rc=1
  fi
  exit "$rc"
}
trap on_exit EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

on_error() {
  local rc=$?
  trap - ERR
  show_failure_logs
  cat >&2 <<EOF_ERROR
[meta-pulse] 更新失败（退出码 $rc）。数据库迁移不会自动回滚，也未删除任何数据卷。
[meta-pulse] 当前代码可能已更新到：$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)
[meta-pulse] 原 commit：$OLD_COMMIT
[meta-pulse] 配置备份：$BACKUP_DIR/.env
[meta-pulse] 如需回退，请先确认新迁移与旧版兼容，保留本机覆盖、站点扩展与原镜像。
[meta-pulse] 原分支：$OLD_BRANCH。参见 deploy/README.md 回滚原则，勿仅按基础 Compose 文件重建。
EOF_ERROR
  exit "$rc"
}
trap on_error ERR

cp "$ENV_FILE" "$BACKUP_DIR/.env"
chmod 600 "$BACKUP_DIR/.env"
compose config >"$BACKUP_DIR/compose.before.yml"
chmod 600 "$BACKUP_DIR/compose.before.yml"

backup_database_if_running mysql "$BACKUP_DIR/pulse.sql"
backup_database_if_running forum-mysql "$BACKUP_DIR/forum.sql"
backup_runtime_keys_if_present pulse-api "$BACKUP_DIR/runtime-keys/api"
backup_runtime_keys_if_present pulse-worker "$BACKUP_DIR/runtime-keys/worker"
backup_forum_data "$BACKUP_DIR/forum-data"
# The model leaderboard is isolated: it is only rolled out when its own data
# was backed up, and its failures never fail the forum/Pulse update.
INTEL_ROLLOUT=0
INTEL_RESULT=disabled
if intel_enabled; then
  if backup_intel_database_if_present "$BACKUP_DIR/intel.sql"; then
    INTEL_ROLLOUT=1
  else
    INTEL_RESULT=skipped
  fi
fi

# A failure during preflight or backup has not advanced the checkout yet.
if [[ "$attempt" != retry ]]; then record_rollout "$attempt"; fi
if [[ -z "$RELEASE_TAG" && "$CURRENT_BRANCH" != "$REF" ]]; then
  if git -C "$REPO_ROOT" show-ref --verify --quiet "refs/heads/$REF"; then
    git -C "$REPO_ROOT" checkout "$REF"
  else
    git -C "$REPO_ROOT" checkout -b "$REF" "$TARGET_COMMIT"
    git -C "$REPO_ROOT" branch --set-upstream-to="origin/$REF" "$REF"
  fi
fi
git -C "$REPO_ROOT" merge --ff-only "$TARGET_COMMIT"
[[ "$(git -C "$REPO_ROOT" rev-parse HEAD)" == "$TARGET_COMMIT" ]] || die "部署提交与目标版本不一致"

validate_compose
validate_site inputs
GATEWAY_ENABLED=0
BLOG_CHANGED=0
COMMUNITY_CHANGED=0
GATEWAY_CONFIG_CHANGED=0
configured_services="$(compose config --services)"
if grep -Fxq gateway <<<"$configured_services"; then GATEWAY_ENABLED=1; fi
if ! git -C "$REPO_ROOT" diff --quiet "$OLD_COMMIT" HEAD -- sites/blog deploy/build-blog.sh; then
  BLOG_CHANGED=1
fi
if ! git -C "$REPO_ROOT" diff --quiet "$OLD_COMMIT" HEAD -- metar-frontend/production metar-frontend/src/styles.css \
    metar-frontend/shared deploy/build-community.sh 'services/forum-plugin/user-center-pulse/*.js' \
    'services/forum-plugin/user-center-pulse/*.css'; then
  COMMUNITY_CHANGED=1
fi
# 网关直接挂载 Nginx 文件。Git 快进可能替换源文件 inode，已有容器会继续
# 使用旧的 bind mount；此时仅 reload 不足，必须重建网关容器。
if ! git -C "$REPO_ROOT" diff --quiet "$OLD_COMMIT" HEAD -- deploy/nginx/meta-pulse.conf; then
  GATEWAY_CONFIG_CHANGED=1
fi
if (( FULL_REFRESH == 1 )); then
  # Covers a missed blog replacement, stale METAR shell and gateway bind mounts.
  BLOG_CHANGED=1
  COMMUNITY_CHANGED=1
fi
# Check the built artifacts before touching either live static files or services.
if (( NO_BUILD == 0 )); then
  python3 "$SCRIPT_DIR/build-cache.py" --check-only "$REPO_ROOT"
  log "构建服务镜像：${services_to_start[*]}"
  compose build "${services_to_start[@]}"
fi
validate_site candidate

if (( GATEWAY_ENABLED == 1 && (BLOG_CHANGED == 1 || COMMUNITY_CHANGED == 1) )); then
  if (( NO_BUILD == 0 )); then
    python3 "$SCRIPT_DIR/build-cache.py" --check-only "$REPO_ROOT"
    if (( BLOG_CHANGED == 1 )); then
      log "构建更新后的社区博客静态文件"
      "$SCRIPT_DIR/build-blog.sh"
    fi
    # VitePress rebuild clears its dist directory, therefore the METAR shell
    # must be rebuilt after every blog rebuild even when its own source did not change.
    log "构建更新后的 METAR 正式前端"
    "$SCRIPT_DIR/build-community.sh"
  else
    warn "检测到社区静态前端变更，但 --no-build 已跳过构建"
  fi
fi

preflight_infrastructure

# Drain every old API replica before the new idempotency implementation can
# accept writes. New-api's model/billing/login services are not stopped.
if (( SKIP_FORUM == 0 )); then
  log "停止旧社区采集器，保留待交付赠券回执"
  compose stop -t 15 forum
fi
log "排空旧 Pulse API 写请求（不影响 new-api 主链路）"
compose stop -t 15 pulse-api

log "执行数据库迁移（只前进，不执行 down）"
compose run --rm --no-deps --entrypoint meta-pulse-tool pulse-api migrate-up

log "发布签到及抽奖升级规则（保留已发券的有效期）"
compose run --rm --no-deps --entrypoint meta-pulse-tool pulse-api apply-checkin-reward-policy

log "重建服务：${services_to_start[*]}"
compose up -d "${services_to_start[@]}"
wait_for_service pulse-api 180
wait_for_ready 120
if (( SKIP_WORKER == 0 )); then
  wait_for_service pulse-worker 120
fi
if (( SKIP_FORUM == 0 )); then
  wait_for_service forum 120
fi
if (( GATEWAY_ENABLED == 1 )); then
  [[ -s "$REPO_ROOT/sites/blog/docs/.vitepress/dist/index.html" ]] || die "社区网关已启用，但博客静态产物不存在"
  [[ -s "$REPO_ROOT/sites/blog/docs/.vitepress/dist/metar/index.html" ]] || die "社区网关已启用，但 METAR 正式前端产物不存在"
  log "校验并更新社区 HTTPS 网关"
  compose run --rm --no-deps --entrypoint nginx gateway -t
  if (( GATEWAY_CONFIG_CHANGED == 1 || BLOG_CHANGED == 1 )); then
    # build-blog replaces the dist directory inode. Reloading nginx leaves its
    # bind mount attached to the removed directory and serves permanent 404s.
    log "检测到网关配置或博客目录变更，重建网关以刷新文件挂载"
    compose up -d --force-recreate --no-deps gateway
  else
    compose up -d gateway
  fi
  wait_for_service gateway 120
  compose exec -T gateway test -s /var/www/blog/index.html
  compose exec -T gateway test -s /var/www/blog/metar/index.html
  compose exec -T --user nginx gateway test -r /var/www/blog/metar/index.html
  compose exec -T --user nginx gateway test -r /var/www/blog/metar/assets/app.js
  # Checking existence alone accepts a bind mount still serving an old build.
  if (( NO_BUILD == 0 && (BLOG_CHANGED == 1 || COMMUNITY_CHANGED == 1) )); then
    for file in index.html assets/app.js; do
      local_hash="$(sha256sum <"$REPO_ROOT/sites/blog/docs/.vitepress/dist/metar/$file")"
      served_hash="$(compose exec -T --user nginx gateway sha256sum "/var/www/blog/metar/$file")"
      [[ "${local_hash%% *}" == "${served_hash%% *}" ]] || die '网关读取的社区静态版本与本次构建不一致'
    done
  fi
  compose exec -T gateway nginx -t
  compose exec -T gateway nginx -s reload
fi
validate_site installed

# Every step is checked explicitly: this runs in a condition, where set -e and
# the ERR trap are suspended so an Intel failure cannot abort the update.
intel_rollout() {
  if (( NO_BUILD == 0 )); then
    log "构建模型榜服务镜像：intel-api intel-worker"
    python3 "$SCRIPT_DIR/build-cache.py" --check-only "$REPO_ROOT" || return 1
    compose build intel-api intel-worker || return 1
  fi
  compose up -d intel-mysql || return 1
  wait_for_service intel-mysql 180 || return 1
  log "执行模型榜数据库迁移（只前进）"
  compose run --rm --no-deps --entrypoint metar-intel-tool intel-api migrate up || return 1
  log "重建模型榜服务：intel-api intel-worker"
  compose up -d --no-deps intel-api intel-worker || return 1
  wait_for_service intel-api 120 || return 1
  wait_for_service intel-worker 60 || return 1
}
if (( INTEL_ROLLOUT == 1 )); then
  if intel_rollout; then
    INTEL_RESULT=updated
  else
    INTEL_RESULT=failed
    warn "模型榜更新失败；论坛与 Pulse 不受影响，继续完成本次更新。已有的 Intel 容器若未被替换会继续运行"
    compose logs --tail=80 intel-api intel-worker intel-mysql 2>&1 || true
  fi
fi

if ! rollout_connect; then warn "Connect 服务未就绪；不影响论坛浏览与登录，请单独检查"; fi
if ! rollout_dnsprobe; then warn "DNS 探测服务更新失败，论坛与 Pulse 不受影响"; fi

check_revisions installed
if [[ -n "$RELEASE_TAG" ]]; then
  printf '%s\n%s\n' "$RELEASE_TAG" "$TARGET_COMMIT" >"$BACKUP_DIR/deployed-release.txt"
  chmod 600 "$BACKUP_DIR/deployed-release.txt"
  cp "$BACKUP_DIR/deployed-release.txt" "$REPO_ROOT/.data/deployed-release.txt"
  chmod 600 "$REPO_ROOT/.data/deployed-release.txt"
  log "运行版本已核实：$RELEASE_TAG ($TARGET_COMMIT)"
fi

show_runtime_status
if (( ACCEPT_INGEST == 1 )); then
  META_PULSE_ENV_FILE="$ENV_FILE" python3 "$SCRIPT_DIR/accept-ingest.py"
fi

# No success marker or deletion until every requested acceptance step has passed.
if (( SKIP_WORKER || SKIP_FORUM || NO_BUILD )); then
  record_rollout partial
else
  rm -f -- "$ROLLOUT_FILE"
fi
trap - ERR
log "更新及验收完成：$(git -C "$REPO_ROOT" rev-parse --short HEAD)"
case "$INTEL_RESULT" in
  updated) log "模型榜已更新（备份：$BACKUP_DIR/intel.sql，首次启用时无备份）" ;;
  failed) warn "模型榜本次未更新成功，请查看上方 intel 日志后重试；其他服务已更新" ;;
  skipped) warn "模型榜数据无法备份，本次未更新模型榜；其他服务已更新" ;;
esac
log "备份目录：$BACKUP_DIR"
if ! python3 "$SCRIPT_DIR/backup-retention.py" finish "$REPO_ROOT" --name "$BACKUP_NAME" --keep "$BACKUP_KEEP"; then
  warn "更新已成功，但备份保留未完成；请检查上方错误，备份可能超出保留数量"
fi
