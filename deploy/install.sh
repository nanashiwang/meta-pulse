#!/usr/bin/env bash
# 在已检出的 Meta Pulse 仓库中完成首次生产部署。
set -Eeuo pipefail
IFS=$'\n\t'

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "$SCRIPT_DIR/lib.sh"

NO_BUILD=0
SKIP_FORUM=0
SKIP_WORKER=0

usage() {
  cat <<'USAGE'
用法：deploy/install.sh [选项]

首次运行会创建并保护仓库根目录 .env；请填写 new-api LOG_DB 只读 DSN 后再次运行。

选项：
  --env-file PATH   使用指定生产配置文件（默认：.env）
  --no-build        不构建镜像，仅使用已有镜像
  --skip-forum      不部署/更新 Apache Answer
  --skip-worker     不启动 worker（仅用于 API 临时验收）
  -h, --help        显示帮助
USAGE
}

while (($# > 0)); do
  case "$1" in
    --env-file)
      (($# >= 2)) || die "--env-file 需要路径"
      ENV_FILE="$(absolute_path "$2")"
      shift 2
      ;;
    --env-file=*)
      ENV_FILE="$(absolute_path "${1#*=}")"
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

check_host_prerequisites
ensure_env_file
validate_environment
validate_dnsprobe_environment
if (( SKIP_WORKER == 0 )); then
  validate_worker_environment
fi
validate_compose
validate_site inputs
GATEWAY_ENABLED=0
if compose config --services | grep -Fx gateway >/dev/null; then
  GATEWAY_ENABLED=1
fi

on_error() {
  local rc=$?
  trap - ERR
  show_failure_logs
  printf '[meta-pulse] 首次部署失败（退出码 %s），未执行任何数据卷删除操作。\n' "$rc" >&2
  exit "$rc"
}
trap on_error ERR

log "拉取基础镜像"
infra_services=()
while IFS= read -r service; do [[ -z "$service" ]] || infra_services+=("$service"); done < <(local_infrastructure_services)
if ((${#infra_services[@]})); then compose pull "${infra_services[@]}"; fi

if (( NO_BUILD == 0 )); then
  build_services=(pulse-api)
  (( SKIP_WORKER == 0 )) && build_services+=(pulse-worker)
  (( SKIP_FORUM == 0 )) && build_services+=(forum)
  log "构建服务镜像：${build_services[*]}"
  compose build "${build_services[@]}"
fi
validate_site candidate

if (( GATEWAY_ENABLED == 1 )); then
  if (( NO_BUILD == 0 )); then
    log "构建社区博客与 METAR 正式前端"
    "$SCRIPT_DIR/build-blog.sh"
    "$SCRIPT_DIR/build-community.sh"
  fi
  [[ -s "$REPO_ROOT/sites/blog/docs/.vitepress/dist/index.html" ]] || die "社区网关已启用，但博客静态产物不存在"
  [[ -s "$REPO_ROOT/sites/blog/docs/.vitepress/dist/metar/index.html" ]] || die "社区网关已启用，但 METAR 正式前端产物不存在"
fi

log "启动数据库和 Redis"
if ((${#infra_services[@]})); then
  compose up -d "${infra_services[@]}"
  for service in "${infra_services[@]}"; do wait_for_service "$service" 180 || die "$service 未就绪"; done
fi
preflight_infrastructure

log "执行 Pulse 数据库迁移"
compose run --rm --no-deps --entrypoint meta-pulse-tool pulse-api migrate-up

services_to_start=(pulse-api)
(( SKIP_WORKER == 0 )) && services_to_start+=(pulse-worker)
(( SKIP_FORUM == 0 )) && services_to_start+=(forum)
log "启动服务：${services_to_start[*]}"
compose up -d "${services_to_start[@]}"
wait_for_service pulse-api 180 || die "Pulse API 未就绪"
wait_for_ready 120 || die "Pulse API /readyz 检查失败"
if (( SKIP_WORKER == 0 )); then
  wait_for_service pulse-worker 120 || die "Pulse Worker 未就绪"
fi
if (( SKIP_FORUM == 0 )); then
  wait_for_service forum 120 || die "Forum 未就绪"
fi
if (( GATEWAY_ENABLED == 1 )); then
  log "启动并校验社区 HTTPS 网关"
  compose run --rm --no-deps --entrypoint nginx gateway -t
  compose up -d gateway
  wait_for_service gateway 120 || die "社区网关未就绪"
  compose exec -T gateway nginx -t
fi

validate_site installed
if ! rollout_connect; then warn "Connect 服务未就绪；不影响论坛浏览与登录，请单独检查"; fi
if ! rollout_dnsprobe; then warn "DNS 探测服务更新失败，论坛与 Pulse 不受影响"; fi

trap - ERR
log "首次部署完成"
show_runtime_status
log "配置文件：${ENV_FILE}（权限已设为 600）"
log "后续更新请执行：$SCRIPT_DIR/update.sh"
log "安装 metar 快捷管理命令：bash $SCRIPT_DIR/install-cli.sh（默认写入 /usr/local/bin，需要写权限）"
