#!/usr/bin/env bash
# Meta Pulse deployment helpers. This file is sourced by install.sh/update.sh.

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)"
TEMPLATE_FILE="$SCRIPT_DIR/meta-pulse.env.example"
ENV_FILE="${META_PULSE_ENV_FILE:-$REPO_ROOT/.env}"
COMPOSE_FILE="$REPO_ROOT/docker-compose.yml"
COMPOSE_OVERRIDE_FILE="${META_PULSE_COMPOSE_OVERRIDE_FILE:-$REPO_ROOT/docker-compose.override.yml}"

log() {
  printf '[meta-pulse] %s\n' "$*"
}

warn() {
  printf '[meta-pulse] 警告：%s\n' "$*" >&2
}

die() {
  printf '[meta-pulse] 错误：%s\n' "$*" >&2
  exit 1
}

require_command() {
  command -v "$1" >/dev/null 2>&1 || die "缺少命令：$1"
}

absolute_path() {
  local path="$1"
  if [[ "$path" == /* ]]; then
    printf '%s\n' "$path"
  else
    printf '%s/%s\n' "$PWD" "$path"
  fi
}

# Read KEY from the env file without sourcing it. Never execute deployment
# configuration as shell code because it contains credentials.
env_value() {
  local key="$1"
  awk -F= -v key="$key" '
    $1 == key { sub(/^[^=]*=/, ""); print; exit }
  ' "$ENV_FILE"
}

set_env_value() {
  local key="$1"
  local value="$2"
  local temp
  temp="$(mktemp "${TMPDIR:-/tmp}/meta-pulse-env.XXXXXX")"
  awk -v key="$key" -v value="$value" '
    BEGIN { prefix = key "="; replaced = 0 }
    index($0, prefix) == 1 {
      print prefix value
      replaced = 1
      next
    }
    { print }
    END {
      if (!replaced) print prefix value
    }
  ' "$ENV_FILE" >"$temp"
  chmod 600 "$temp"
  mv "$temp" "$ENV_FILE"
}

ensure_generated_secret() {
  local key="$1"
  local current
  current="$(env_value "$key")"
  case "$current" in
    ""|replace-me|CHANGE_ME|__GENERATE__)
      set_env_value "$key" "$(openssl rand -hex 32)"
      ;;
  esac
}

ensure_generated_password() {
  local key="$1"
  local current
  current="$(env_value "$key")"
  case "$current" in
    ""|replace-me|CHANGE_ME|__GENERATE__)
      set_env_value "$key" "$(openssl rand -hex 24)"
      ;;
  esac
}

ensure_env_file() {
  if [[ -e "$ENV_FILE" && ! -f "$ENV_FILE" ]]; then
    die "环境文件不是普通文件：$ENV_FILE"
  fi
  if [[ ! -f "$ENV_FILE" ]]; then
    [[ -f "$TEMPLATE_FILE" ]] || die "找不到生产配置模板：$TEMPLATE_FILE"
    mkdir -p "$(dirname "$ENV_FILE")"
    cp "$TEMPLATE_FILE" "$ENV_FILE"
    log "已创建生产配置：$ENV_FILE"
  fi
  chmod 600 "$ENV_FILE"

  if [[ "$(infra_mode PULSE_DB_MODE)" == local ]]; then
    ensure_generated_password PULSE_DB_PASSWORD
    ensure_generated_password PULSE_DB_ROOT_PASSWORD
  fi
  if [[ "$(infra_mode FORUM_DB_MODE)" == local ]]; then
    ensure_generated_password FORUM_DB_PASSWORD
    ensure_generated_password FORUM_DB_ROOT_PASSWORD
  fi
  ensure_generated_secret PULSE_SERVICE_HMAC_SECRET
  ensure_generated_secret PULSE_FORUM_HMAC_SECRET
  ensure_generated_secret PULSE_USER_BFF_HMAC_SECRET
  ensure_generated_secret PULSE_ADMIN_HMAC_SECRET
  ensure_generated_secret PULSE_COMMUNITY_BFF_HMAC_SECRET
  ensure_generated_secret PULSE_ROLLBACK_HMAC_SECRET
  ensure_generated_secret PULSE_REWARD_RANDOM_SECRET

  # Optional shell variables make non-interactive provisioning possible while
  # keeping DSNs out of command-line arguments and process listings.
  local key
  for key in PULSE_ENV FORUM_DB_DSN NEWAPI_INTERNAL_BASE_URL; do
    if [[ -n "${!key:-}" ]]; then
      set_env_value "$key" "${!key}"
    fi
  done
}

# Updates fail closed: only installation may create or repair credentials.
require_existing_env_file() {
  [[ -f "$ENV_FILE" ]] || die "更新需要已有配置：${ENV_FILE}；请从备份恢复，禁止重新生成已有数据卷的凭据"
}

require_env_value() {
  local key="$1"
  local value
  value="$(env_value "$key")"
  [[ -n "${value//[[:space:]]/}" ]] || die "$key 未配置，请编辑 $ENV_FILE"
}

validate_environment() {
  local pulse_env
  pulse_env="$(env_value PULSE_ENV)"
  [[ "$pulse_env" == production ]] || die "部署脚本只接受 PULSE_ENV=production（当前：${pulse_env:-未设置}）"

  local key value
  local -a password_keys=()
  [[ "$(infra_mode PULSE_DB_MODE)" != local ]] || password_keys+=(PULSE_DB_PASSWORD PULSE_DB_ROOT_PASSWORD)
  [[ "$(infra_mode FORUM_DB_MODE)" != local ]] || password_keys+=(FORUM_DB_PASSWORD FORUM_DB_ROOT_PASSWORD)
  validate_infrastructure_modes
  for key in "${password_keys[@]}"; do
    require_env_value "$key"
    value="$(env_value "$key")"
    case "$value" in
      replace-me|CHANGE_ME|__GENERATE__) die "$key 仍为占位密码，请恢复真实凭据" ;;
    esac
  done
  for key in PULSE_SERVICE_HMAC_SECRET PULSE_FORUM_HMAC_SECRET PULSE_USER_BFF_HMAC_SECRET PULSE_ADMIN_HMAC_SECRET PULSE_REWARD_RANDOM_SECRET; do
    value="$(env_value "$key")"
    [[ "${#value}" -ge 32 && "$value" != replace-me && "$value" != CHANGE_ME && "$value" != __GENERATE__ ]] \
      || die "$key 必须是至少 32 字节的非占位密钥"
  done

  if [[ "$(env_value PULSE_REWARD_SHADOW_MODE)" == false ]]; then
    warn "PULSE_REWARD_SHADOW_MODE=false：请确认 new-api Benefit、对账和回滚已完成真实环境验收"
  fi
}

validate_worker_environment() {
  require_env_value NEWAPI_INTERNAL_BASE_URL
}

compose() (
  # Compose normally prefers exported shell values over --env-file. Clear only
  # application configuration in this subshell so the validated/backed-up file
  # is also the configuration that is deployed. Docker connection vars remain.
  local key
  for key in $(compgen -e); do
    case "$key" in
      PULSE_*|NEWAPI_*|FORUM_*|INTEL_*|CONNECT_*|DNS_PROBE_*|COMPOSE_*|SSL_CERT_FILE|META_PULSE_CA_DIR|META_PULSE_MYSQL_IMAGE|META_PULSE_MYSQL_CLIENT_IMAGE) unset "$key" ;;
    esac
  done
  local -a compose_files=(-f "$COMPOSE_FILE")
  if [[ -f "$COMPOSE_OVERRIDE_FILE" ]]; then
    compose_files+=(-f "$COMPOSE_OVERRIDE_FILE")
  fi
  local setting overlay
  for setting in PULSE_DB_MODE FORUM_DB_MODE PULSE_REDIS_MODE; do
    if [[ "$(infra_mode "$setting")" == external ]]; then
      case "$setting" in PULSE_DB_MODE) overlay=pulse-db ;; FORUM_DB_MODE) overlay=forum-db ;; PULSE_REDIS_MODE) overlay=redis ;; esac
      compose_files+=(-f "$SCRIPT_DIR/external-$overlay.yml")
    fi
  done
  export META_PULSE_REVISION="$(git -C "$REPO_ROOT" rev-parse HEAD)"
  export META_PULSE_VERSION=dev
  if [[ -f "$REPO_ROOT/VERSION" ]]; then
    META_PULSE_VERSION="$(cat "$REPO_ROOT/VERSION")"
    [[ "$META_PULSE_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "VERSION 格式无效"
  fi
  # The model leaderboard is opt-in: its services join every Compose call only
  # once .env carries a real Intel database password.
  local -a profiles=()
  if intel_enabled; then
    profiles=(--profile intel)
  fi
  if connect_enabled; then
    profiles+=(--profile connect)
  fi
  if dnsprobe_enabled; then
    profiles+=(--profile dnsprobe)
  fi
  # ${a[@]+...} keeps bash 3.2 (macOS) happy with an empty array under set -u.
  docker compose --env-file "$ENV_FILE" "${compose_files[@]}" ${profiles[@]+"${profiles[@]}"} "$@"
)

intel_enabled() {
  local value
  value="$(env_value INTEL_DB_PASSWORD)"
  [[ -n "$value" && "$value" != replace-me && "$value" != CHANGE_ME && "$value" != __GENERATE__ ]]
}

# Read-only checks for an enabled leaderboard; never generates credentials.
validate_intel_environment() {
  intel_enabled || return 0
  local root secret
  root="$(env_value INTEL_DB_ROOT_PASSWORD)"
  [[ -n "$root" && "$root" != replace-me && "$root" != CHANGE_ME && "$root" != __GENERATE__ ]] \
    || die "INTEL_DB_ROOT_PASSWORD 缺失或仍为占位密码"
  secret="$(env_value INTEL_ADMIN_HMAC_SECRET)"
  [[ -z "$secret" || "${#secret}" -ge 32 ]] || die "INTEL_ADMIN_HMAC_SECRET 必须为空或至少 32 字符"
}

# Back up metar_intel before the code moves. A first rollout has no database
# yet, which is fine. Returns 1 when an existing database cannot be backed up,
# so the caller skips the Intel rollout instead of blocking the whole update.
backup_intel_database_if_present() {
  local output_file="$1" container status
  intel_enabled || return 0
  if [[ -n "$(env_value INTEL_DB_DSN)" ]]; then
    warn "INTEL_DB_DSN 指向外部数据库，更新脚本不备份 metar_intel，请使用该数据库自身的备份"
    return 0
  fi
  container="$(compose ps -a -q intel-mysql 2>/dev/null || true)"
  if [[ -z "$container" ]]; then
    log "intel-mysql 尚未创建，首次启用模型榜无需备份"
    return 0
  fi
  status="$(docker inspect --format '{{.State.Status}}' "$container" 2>/dev/null || true)"
  if [[ "$status" != running ]]; then
    warn "intel-mysql 已存在但未运行（$status），无法备份 metar_intel；本次更新将跳过模型榜"
    return 1
  fi
  log "备份数据库：intel-mysql"
  : >"$output_file"
  chmod 600 "$output_file"
  compose exec -T intel-mysql sh -c \
    'exec env MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump --single-transaction --no-tablespaces --set-gtid-purged=OFF --routines --events --triggers --hex-blob -uroot "$MYSQL_DATABASE"' \
    >>"$output_file" || { warn "metar_intel 备份失败；本次更新将跳过模型榜"; return 1; }
}

validate_compose() {
  log "校验 Docker Compose 配置"
  compose config >/dev/null
}

# Send the resolved model through a pipe only: it can contain credentials.
validate_site() {
  local revision
  revision="$(git -C "$REPO_ROOT" rev-parse --verify HEAD 2>/dev/null || true)"
  compose config --format json | python3 "$SCRIPT_DIR/site_integrity.py" "$1" "$revision" "${SKIP_FORUM:-0}" \
    || die '站点扩展、附件挂载或镜像校验失败，请核对本机覆盖配置，禁止改用通用镜像。'
}

# Encryption keys must be backed up with the DB containing UI overrides. Docker
# cp works for stopped containers too; absence of a mount means a pre-UI release.
backup_runtime_keys_if_present() {
  local service="$1" destination="$2" container mount_type
  container="$(compose ps -a -q "$service" | head -n 1)"
  [[ -n "$container" ]] || return 0
  mount_type="$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/app/runtime-keys"}}{{.Type}}{{end}}{{end}}' "$container")"
  [[ "$mount_type" == volume || "$mount_type" == bind ]] || return 0
  mkdir -p "$destination"
  chmod 700 "$destination"
  docker cp "$container:/app/runtime-keys/." "$destination/" >/dev/null
}

backup_database_if_running() {
  local service="$1"
  local output_file="$2"
  local container status

  local mode_key which dsn_key backup_key
  case "$service" in mysql) mode_key=PULSE_DB_MODE; which=pulse; dsn_key=PULSE_DB_DSN; backup_key=PULSE_BACKUP_DB_DSN ;; forum-mysql) mode_key=FORUM_DB_MODE; which=forum; dsn_key=FORUM_BINDING_GUARD_DSN; backup_key=FORUM_BACKUP_DB_DSN ;; *) die "未知数据库服务" ;; esac
  if [[ "$(infra_mode "$mode_key")" == external || -n "$(env_value "$dsn_key")" || -n "$(env_value "$backup_key")" ]]; then
    META_PULSE_ENV_FILE="$ENV_FILE" META_PULSE_COMPOSE_OVERRIDE_FILE="$COMPOSE_OVERRIDE_FILE" python3 "$SCRIPT_DIR/backup.py" dump --database "$which" --output "$output_file"
    return
  fi
  container="$(compose ps -q "$service" 2>/dev/null || true)"
  [[ -n "$container" ]] || die "$service 不存在，不能跳过更新备份"
  status="$(docker inspect --format '{{.State.Status}}' "$container" 2>/dev/null || true)"
  if [[ "$status" != running ]]; then
    die "$service 当前未运行，无法完成更新备份"
  fi

  log "备份数据库：$service"
  : >"$output_file"
  chmod 600 "$output_file"
  compose exec -T "$service" sh -c \
    'exec env MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump --single-transaction --no-tablespaces --set-gtid-purged=OFF --routines --events --triggers --hex-blob -uroot "$MYSQL_DATABASE"' \
    >>"$output_file"
}

wait_for_service() {
  local service="$1"
  local timeout="${2:-180}"
  local deadline=$((SECONDS + timeout))
  local container status

  log "等待服务就绪：$service"
  while (( SECONDS < deadline )); do
    container="$(compose ps -q "$service" 2>/dev/null || true)"
    if [[ -n "$container" ]]; then
      status="$(docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{else}}no-healthcheck{{end}}' "$container" 2>/dev/null || true)"
      case "$status" in
        "running healthy"*) return 0 ;;
        "running no-healthcheck") return 0 ;;
        "exited"*|"dead"*)
          compose logs --tail=80 "$service" >&2 || true
          return 1
          ;;
      esac
    fi
    sleep 2
  done
  compose ps >&2 || true
  compose logs --tail=80 "$service" >&2 || true
  return 1
}

wait_for_ready() {
  local timeout="${1:-120}"
  local deadline=$((SECONDS + timeout))
  while (( SECONDS < deadline )); do
    if compose exec -T pulse-api wget --spider --quiet http://127.0.0.1:8088/readyz >/dev/null 2>&1; then
      log "Pulse API /readyz 已通过"
      return 0
    fi
    sleep 2
  done
  compose logs --tail=120 pulse-api >&2 || true
  return 1
}

check_host_prerequisites() {
  [[ "$(uname -s)" == Linux ]] || die "部署脚本目标为 Linux 服务器"
  require_command docker
  require_command git
  require_command openssl
  docker info >/dev/null 2>&1 || die "Docker daemon 未运行，或当前用户无权访问 Docker"
  docker compose version >/dev/null 2>&1 || die "需要 Docker Compose v2（docker compose）"
  [[ -f "$COMPOSE_FILE" ]] || die "找不到 Compose 文件：$COMPOSE_FILE"
  if [[ -e "$COMPOSE_OVERRIDE_FILE" && ! -f "$COMPOSE_OVERRIDE_FILE" ]]; then
    die "Compose 覆盖配置不是普通文件：$COMPOSE_OVERRIDE_FILE"
  fi
  git -C "$REPO_ROOT" rev-parse --show-toplevel >/dev/null 2>&1 || die "当前目录不是 Git 仓库"
}

show_runtime_status() {
  compose ps
}

show_failure_logs() {
  warn "最近容器日志："
  compose logs --tail=120 pulse-api pulse-worker forum 2>&1 || true
}

# Defaults keep existing .env files and Compose volume identities unchanged.
infra_mode() {
  local value
  value="$(env_value "$1")"
  printf '%s\n' "${value:-local}"
}

validate_infrastructure_modes() {
  local key mode
  for key in PULSE_DB_MODE FORUM_DB_MODE PULSE_REDIS_MODE; do
    mode="$(infra_mode "$key")"
    [[ "$mode" == local || "$mode" == external ]] || die "$key 必须为 local 或 external"
  done
  [[ "$(infra_mode PULSE_DB_MODE)" != external ]] || require_env_value PULSE_DB_DSN
  [[ "$(infra_mode FORUM_DB_MODE)" != external ]] || require_env_value FORUM_BINDING_GUARD_DSN
  [[ "$(infra_mode PULSE_REDIS_MODE)" != external ]] || require_env_value PULSE_REDIS_URL
}

local_infrastructure_services() {
  [[ "$(infra_mode PULSE_DB_MODE)" != local ]] || printf 'mysql\n'
  [[ "$(infra_mode FORUM_DB_MODE)" != local ]] || printf 'forum-mysql\n'
  [[ "$(infra_mode PULSE_REDIS_MODE)" != local ]] || printf 'redis\n'
  return 0
}

preflight_infrastructure() {
  compose run --rm --no-deps -T --entrypoint meta-pulse-tool pulse-api infra-check
  # Existing Answer installations must target the same DB as their plugin.
  if [[ "${SKIP_FORUM:-0}" == 0 || "$(infra_mode FORUM_DB_MODE)" == external ]]; then
    compose run --rm --no-deps -T --entrypoint /usr/bin/forum-config forum check
  fi
}

backup_forum_data() {
  local destination="$1" container
  container="$(compose ps -a -q forum | head -n 1)"
  [[ -n "$container" ]] || die "Forum 容器缺失，无法备份配置和附件"
  mkdir -p "$destination"
  chmod 700 "$destination"
  docker cp "$container:/data/." "$destination/" >/dev/null
}

# Optional and isolated: failure does not block the community. Stop a previously
# enabled instance on explicit opt-out, without removing its private volume.
connect_enabled() { [[ "$(env_value CONNECT_ENABLED)" == true ]]; }
rollout_connect() {
  case "$(env_value CONNECT_ENABLED)" in
    '') return 0 ;;
    false) compose --profile connect stop connect || return 1; return 0 ;;
    true) ;;
    *) warn 'CONNECT_ENABLED 必须为 true/false'; return 1 ;;
  esac
  if (( NO_BUILD == 0 )); then compose build connect || return 1; fi
  compose up -d --no-deps connect || return 1
  wait_for_service connect 60 || return 1
  log 'METAR Connect 进程就绪；仍需独立验收外部连接和站点授权'
}

# Fixed zone/origin are intentionally not caller-controlled; production must
# delegate dnsprobe.metarhub.com to the configured authoritative source IP.
dnsprobe_enabled() { [[ "$(env_value DNS_PROBE_ENABLED)" == true ]]; }
validate_dnsprobe_environment() {
  local enabled
  enabled="$(env_value DNS_PROBE_ENABLED)"
  [[ -z "$enabled" || "$enabled" == false || "$enabled" == true ]] || die "DNS_PROBE_ENABLED 必须为 true/false"
  dnsprobe_enabled || return 0
  python3 - "$(env_value DNS_PROBE_BIND_IP)" <<'PYDNS'
import ipaddress, sys
try:
    address = ipaddress.ip_address(sys.argv[1])
    assert address.version == 4 and address.is_global
except (ValueError, AssertionError):
    sys.exit('DNS_PROBE_BIND_IP 必须为本机可绑定的公网 IPv4，不能留空或使用 0.0.0.0')
PYDNS
}
# Independent optional module: a probe failure must not stop the community.
rollout_dnsprobe() {
  dnsprobe_enabled || return 0
  validate_dnsprobe_environment || return 1
  if (( NO_BUILD == 0 )); then compose build dnsprobe || return 1; fi
  compose up -d --no-deps dnsprobe || return 1
  wait_for_service dnsprobe 60 || return 1
  log "DNS 探测进程就绪；仍需实际 NS 委派与公网 UDP/TCP 53 验收"
}
