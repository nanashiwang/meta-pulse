#!/usr/bin/env bash
# Execute update.sh against a disposable Git repo with mocked Docker/network.
set -Eeuo pipefail
IFS=$'\n\t'
ROOT="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/meta-pulse-update-test.XXXXXX")"
tmp="$(cd "$tmp" && pwd -P)"
trap 'rm -rf "$tmp"' EXIT
export REAL_GIT="$(command -v git)"
mkdir -p "$tmp/repo/deploy/nginx" "$tmp/repo/metar-frontend/src" "$tmp/mock"
cp "$ROOT/deploy/"{update.sh,lib.sh,site_integrity.py,backup-retention.py,meta-pulse.env.example} "$tmp/repo/deploy/"
printf 'server {}\n' >"$tmp/repo/deploy/nginx/meta-pulse.conf"
printf 'body{}\n' >"$tmp/repo/metar-frontend/src/styles.css"
cat >"$tmp/repo/deploy/build-community.sh" <<'BUILD'
#!/usr/bin/env bash
printf 'build-community\n' >>"$MOCK_LOG"
site="$MOCK_REPO/sites/blog/docs/.vitepress/dist/metar"
mkdir -p "$site/assets"
printf 'built entry\n' >"$site/index.html"
printf 'built script\n' >"$site/assets/app.js"
BUILD
cat >"$tmp/repo/deploy/build-blog.sh" <<'BUILD'
#!/usr/bin/env bash
printf 'build-blog\n' >>"$MOCK_LOG"
BUILD
chmod +x "$tmp/repo/deploy/build-community.sh" "$tmp/repo/deploy/build-blog.sh"
cat >"$tmp/repo/deploy/build-cache.py" <<'CACHE'
import os
import sys
with open(os.environ['MOCK_LOG'], 'a') as log:
    log.write('cache-maintenance ' + ' '.join(sys.argv[1:]) + '\n')
sys.exit(int(os.environ.get('MOCK_CACHE_FAIL', '0')))
CACHE
cp "$ROOT/docker-compose.yml" "$tmp/repo/"
"$REAL_GIT" -C "$tmp/repo" init -q
"$REAL_GIT" -C "$tmp/repo" add deploy docker-compose.yml
"$REAL_GIT" -C "$tmp/repo" -c user.name=Test -c user.email=test@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm fixture
export MOCK_LOG="$tmp/commands.log"
export MOCK_REPO="$tmp/repo"
# Git, built images and running containers advance independently. A failed
# build after fast-forward must leave all three running labels untouched.
export MOCK_REVISION_DIR="$tmp/revisions"
mkdir "$MOCK_REVISION_DIR"
for service in pulse-api pulse-worker forum; do
  "$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD >"$MOCK_REVISION_DIR/$service"
  cp "$MOCK_REVISION_DIR/$service" "$MOCK_REVISION_DIR/$service.built"
done
cat >"$tmp/mock/uname" <<'MOCK'
#!/usr/bin/env bash
printf 'Linux\n'
MOCK
cat >"$tmp/mock/flock" <<'MOCK'
#!/usr/bin/env bash
printf 'lock\n' >>"$MOCK_LOG"
[[ "${MOCK_FLOCK_FAIL:-0}" != 1 ]] || exit 1
python3 -c 'import fcntl; fcntl.flock(9, fcntl.LOCK_EX | fcntl.LOCK_NB)'
MOCK
cat >"$tmp/mock/git" <<'MOCK'
#!/usr/bin/env bash
for arg in "$@"; do
  if [[ "$arg" == fetch ]]; then
    printf 'fetch\n' >>"$MOCK_LOG"
    if [[ "${MOCK_FETCH_WAIT:-0}" == 1 ]]; then
      touch "$MOCK_REPO/fetch-waiting"
      while [[ ! -e "$MOCK_REPO/fetch-release" ]]; do sleep 0.05; done
    fi
    if [[ "${MOCK_TERMINATE:-0}" == 1 ]]; then kill -TERM "$PPID"; exit 42; fi
    if [[ "${MOCK_FETCH_SUCCEED:-0}" == 1 ]]; then
      before="$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)"
      changed=0
      if [[ "${MOCK_NGINX_CHANGED:-0}" == 1 ]]; then
        printf '# updated\n' >>"$MOCK_REPO/deploy/nginx/meta-pulse.conf"
        changed=1
      fi
      if [[ "${MOCK_COMMUNITY_CHANGED:-0}" == 1 ]]; then
        printf '/* updated */\n' >>"$MOCK_REPO/metar-frontend/src/styles.css"
        changed=1
      fi
      if [[ "$changed" == 1 ]]; then
        "$REAL_GIT" -C "$MOCK_REPO" add deploy/nginx/meta-pulse.conf metar-frontend/src/styles.css
        "$REAL_GIT" -C "$MOCK_REPO" -c user.name=Test -c user.email=test@example.invalid -c commit.gpgsign=false commit -qm fixture-update
      fi
      "$REAL_GIT" -C "$MOCK_REPO" rev-parse "${MOCK_TARGET:-HEAD}" >"$MOCK_REPO/.git/FETCH_HEAD"
      "$REAL_GIT" -C "$MOCK_REPO" reset --hard "$before" >/dev/null
      exit 0
    fi
    exit 42  # Stop before any real network/Git update.
  fi
done
if [[ "${MOCK_FETCH_SUCCEED:-0}" == 1 ]]; then
  case " $* " in
    *' show-ref --verify --quiet refs/remotes/origin/'*) exit 0 ;;
    *' merge --ff-only '*)
      printf 'merge\n' >>"$MOCK_LOG"
      exec "$REAL_GIT" "$@"
      ;;
  esac
fi
exec "$REAL_GIT" "$@"
MOCK
cat >"$tmp/mock/docker" <<'MOCK'
#!/usr/bin/env bash
printf 'docker %s\n' "$*" >>"$MOCK_LOG"
if [[ -n "${MOCK_DOCKER_FAIL:-}" && "${MOCK_DOCKER_FAIL:-}" != health && "$*" == *"$MOCK_DOCKER_FAIL"* ]]; then exit 46; fi
case " $* " in
  *' config --format json '*)
    printf '{"name":"fixture","services":{"forum":{},"pulse-api":{}}}\n'
    ;;
  *' ps -a --filter '*)
    [[ "${MOCK_SITE_LOST:-0}" == 1 ]] && printf 'abc123\tforum\tFalse\n'
    ;;
  *' inspect '*org.metar.site-patch.sha256*) printf '%064d\told\t[]\n' 1 ;;
  *' config --services '*)
    [[ "${MOCK_GATEWAY:-0}" == 1 ]] && printf 'gateway\n'
    ;;
  *' inspect '*)
    if [[ "$*" == *'org.opencontainers.image.revision'* ]]; then
      id="${!#}"
      service="${id#fixture-}"
      case "$service" in pulse-api|pulse-worker|forum) ;; *) exit 47 ;; esac
      printf 'revision %s\n' "$service" >>"$MOCK_LOG"
      if [[ "${MOCK_WRONG_REVISION:-0}" == 1 ]]; then printf 'old-image\n'; else cat "$MOCK_REVISION_DIR/$service" || exit 47; fi
      # Even plausible stdout is not evidence if the command failed.
      [[ "${MOCK_INSPECT_FAIL:-}" != "$service" ]] || exit 47
    elif [[ "$*" == *'org.opencontainers.image.version'* ]]; then
      cat "$MOCK_REPO/VERSION"
    elif [[ "$*" == *'.Mounts'* ]]; then
      [[ "${MOCK_RUNTIME_KEYS:-0}" == 1 ]] && printf 'volume\n'
    elif [[ "$*" == *'.State.Health'* ]]; then
      if [[ "${MOCK_DOCKER_FAIL:-}" == health ]]; then printf 'dead\n'; else printf 'running healthy\n'; fi
    else printf 'running\n'; fi
    ;;
  *' cp '*)
    [[ "${MOCK_RUNTIME_COPY_FAIL:-0}" == 0 ]] || exit 45
    printf 'public-test-private-key-fixture' >"${@: -1}/role.key"
    chmod 600 "${@: -1}/role.key"
    ;;
  *' gateway sha256sum '*)
    file="${!#}"
    if [[ "${MOCK_STALE_WEB:-}" == "$file" ]]; then printf 'stale\n' | sha256sum
    else sha256sum "$MOCK_REPO/sites/blog/docs/.vitepress/dist/metar/${file#/var/www/blog/metar/}"; fi
    ;;
  *' ps -a -q '*) printf 'fixture-container\n' ;;
  *' ps -q '*)
    service="${!#}"
    [[ "${MOCK_MISSING_CONTAINER:-}" != "$service" ]] || exit 0
    if [[ "${MOCK_MULTIPLE_CONTAINERS:-}" == "$service" ]]; then printf 'extra-instance\n'; fi
    case "$service" in
      pulse-api|pulse-worker|forum) printf 'fixture-%s\n' "$service" ;;
      *) printf 'fixture-container\n' ;;
    esac
    [[ "${MOCK_PS_FAIL:-}" != "$service" ]] || exit 48
    ;;
  *' build '*|*' up -d '*)
    for service in "$@"; do
      case "$service" in pulse-api|pulse-worker|forum) ;; *) continue ;; esac
      file="$MOCK_REVISION_DIR/$service"
      if [[ " $* " == *' build '* ]]; then
        printf '%s\n' "${META_PULSE_REVISION:?}" >"$file.built" || exit 49
      elif [[ "${MOCK_KEEP_REVISION:-}" != "$service" ]]; then
        cp "$file.built" "$file" || exit 49
      fi
    done
    ;;
  *' config '*)
    [[ -z "${NEWAPI_LOG_DSN+x}" && -z "${PULSE_DB_PASSWORD+x}" ]] || exit 43
    printf 'services: {}\n'
    ;;
esac
exit 0
MOCK
chmod +x "$tmp/mock/"*
export PATH="$tmp/mock:$PATH"
# Missing configuration must not be silently recreated.
if bash "$tmp/repo/deploy/update.sh" --force --skip-worker >"$tmp/output" 2>&1; then
  echo 'missing configuration accepted' >&2; exit 1
fi
[[ ! -e "$tmp/repo/.env" ]]
grep -q '更新需要已有配置' "$tmp/output" || { cat "$tmp/output" >&2; exit 1; }

# Build a fixture using install's initializer, never the user's real env.
(
  source "$tmp/repo/deploy/lib.sh"
  ensure_env_file
  set_env_value NEWAPI_LOG_DSN 'readonly@tcp(logs:3306)/logs'
) > /dev/null
cp "$tmp/repo/.env" "$tmp/original.env"

# Empty secrets and placeholder passwords must fail without repairing the file.
for entry in 'PULSE_REWARD_RANDOM_SECRET=' 'PULSE_DB_PASSWORD=replace-me'; do
  key="${entry%%=*}"; value="${entry#*=}"
  ( source "$tmp/repo/deploy/lib.sh"; set_env_value "$key" "$value" )
  cp "$tmp/repo/.env" "$tmp/before.env"
  if bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then echo 'invalid config accepted' >&2; exit 1; fi
  cmp "$tmp/before.env" "$tmp/repo/.env"
  [[ ! -d "$tmp/repo/.data" ]]
  cp "$tmp/original.env" "$tmp/repo/.env"
done

# A competing updater must exit before any config/backup mutation.
if MOCK_FLOCK_FAIL=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then echo 'lock failure ignored' >&2; exit 1; fi
grep -q '已有另一个' "$tmp/output"
cmp "$tmp/original.env" "$tmp/repo/.env"
[[ ! -d "$tmp/repo/.data" ]]

# Shell values cannot replace the file or leak into effective Compose config.
: >"$MOCK_LOG"
if NEWAPI_LOG_DSN='untrusted-shell-dsn' PULSE_DB_PASSWORD='untrusted-shell-password' bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then
  echo 'mock fetch failure ignored' >&2; exit 1
fi
grep -q '^fetch$' "$MOCK_LOG"
[[ ! -d "$tmp/repo/.data" ]]
! grep -q mysqldump "$MOCK_LOG"
cmp "$tmp/original.env" "$tmp/repo/.env"
# The lock precedes the first Compose config rendering (not just Git fetch).
awk '/^lock$/{locked=1} / config$/{if(!locked) exit 1}' "$MOCK_LOG"
# Disk protection must stop before backup, fetch or build.
: >"$MOCK_LOG"
if MOCK_CACHE_FAIL=1 bash "$tmp/repo/deploy/update.sh" >"$tmp/output" 2>&1; then
  echo 'disk guard failure ignored' >&2; exit 1
fi
grep -q '^cache-maintenance ' "$MOCK_LOG"
! grep -Eq '^fetch$|mysqldump| compose .* build ' "$MOCK_LOG"

# These helpers exercise the real updater in a fresh process for every poll.
# Report only the expectation, never dump the captured configuration/logs.
check_update() {
  local expected="$1" result=ok
  shift
  : >"$MOCK_LOG"
  MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$MOCK_REPO/deploy/update.sh" "$@" >"$tmp/output" 2>&1 || result=failed
  if [[ "$result" != "$expected" ]] || { [[ "$result" == failed ]] && grep -q '更新及验收完成' "$tmp/output"; }; then
    echo "unexpected update result at line ${BASH_LINENO[0]} (expected $expected)" >&2; exit 1
  fi
}

check_poll() {
  local before
  before="$(printf '%s\n' "$MOCK_REPO/.data/deploy-backups/"*/)"
  check_update "$@"
  grep -qx fetch "$MOCK_LOG"
  [[ "$before" == "$(printf '%s\n' "$MOCK_REPO/.data/deploy-backups/"*/)" ]]
  if grep -Eq 'mysqldump|^merge$|^build-| build | migrate-up| apply-checkin-reward-policy| stop | up -d' "$MOCK_LOG"; then
    echo 'read-only poll performed rollout work' >&2; exit 1
  fi
}

check_full_rollout() {
  awk '
    /mysqldump/{backup=1}
    / build pulse-api pulse-worker forum$/{if (!backup) exit 1; built=1}
    /^build-blog$/{blog=1}
    /^build-community$/{if (!blog) exit 1; community=1}
    / migrate-up$/{if (!built) exit 1; migrated=1}
    / up -d pulse-api pulse-worker forum$/{if (!migrated) exit 1; started=1}
    started && /^revision /{checked[$2]=1}
    END {if (!community || !started || !checked["pulse-api"] || !checked["pulse-worker"] || !checked["forum"]) exit 1}
  ' "$MOCK_LOG" || { echo 'incomplete rollout or missing post-start revision checks' >&2; exit 1; }
}

# A successful same-commit check must have no backup or rollout side effects.
: >"$MOCK_LOG"
check_poll ok
for service in pulse-api pulse-worker forum; do
  grep -q " ps -q $service\$" "$MOCK_LOG"
  grep -qx "revision $service" "$MOCK_LOG"
done
grep -q '当前代码已是最新版本' "$tmp/output"
grep -q '^cache-maintenance ' "$MOCK_LOG"
[[ ! -d "$tmp/repo/.data" ]]
! grep -Eq 'mysqldump| build | migrate| stop | up -d|^merge$' "$MOCK_LOG"
# A stale/ahead/diverged checkout fails before backup even with --force.
current="$("$REAL_GIT" -C "$tmp/repo" rev-parse HEAD)"
tree="$("$REAL_GIT" -C "$tmp/repo" rev-parse 'HEAD^{tree}')"
other="$(printf 'unrelated\n' | "$REAL_GIT" -C "$tmp/repo" -c user.name=Test -c user.email=test@example.invalid commit-tree "$tree")"
: >"$MOCK_LOG"
if MOCK_TARGET="$other" MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then
  echo 'divergent target accepted' >&2; exit 1
fi
[[ ! -d "$tmp/repo/.data" ]]
[[ "$("$REAL_GIT" -C "$tmp/repo" rev-parse HEAD)" == "$current" ]]
! grep -Eq 'mysqldump|^merge$' "$MOCK_LOG"
# A failed fetch above has likewise left no backup directory.

# Missing containers, command errors, abbreviated/unknown revisions and
# unrelated local commits are neither evidence of success nor safe to repair.
MOCK_PS_FAIL=pulse-worker check_poll failed
MOCK_INSPECT_FAIL=pulse-api check_poll failed
MOCK_MISSING_CONTAINER=forum check_poll failed
MOCK_MULTIPLE_CONTAINERS=forum check_poll failed
for label in '' '<no value>' unknown HEAD "${current:0:12}" "${current:0:39}g" "$(printf '%040d' 1)" "$other"; do
  printf '%s\n' "$label" >"$MOCK_REVISION_DIR/forum"
  check_poll failed
  grep -qx 'revision forum' "$MOCK_LOG"
done
check_poll ok --skip-forum
grep -qx 'revision pulse-worker' "$MOCK_LOG"
printf '%s\n' "$current" >"$MOCK_REVISION_DIR/forum"
MOCK_MISSING_CONTAINER=pulse-worker check_poll ok --skip-worker
grep -qx 'revision forum' "$MOCK_LOG"
# Explicit force must recover even from an unreadable old image label.
printf 'unknown\n' >"$MOCK_REVISION_DIR/forum"

# Successful rollout must include the host-local Compose override and drain all
# old API writers before migration/restart.
cat >"$tmp/repo/docker-compose.override.yml" <<'OVERRIDE'
services:
  pulse-api:
    ports:
      - "10.77.0.2:8088:8088"
  gateway:
    image: nginx:1.27-alpine
OVERRIDE
mkdir -p "$tmp/repo/sites/blog/docs/.vitepress/dist/metar"
printf '<!doctype html>' >"$tmp/repo/sites/blog/docs/.vitepress/dist/index.html"
printf '<!doctype html>' >"$tmp/repo/sites/blog/docs/.vitepress/dist/metar/index.html"
: >"$MOCK_LOG"
MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1 || { cat "$tmp/output" >&2; exit 1; }
grep -Eq -- '-f .*/docker-compose\.yml -f .*/docker-compose\.override\.yml config' "$MOCK_LOG"
cmp "$tmp/original.env" "$tmp/repo/.env"
awk '
 / stop -t 15 pulse-api$/{stopped=1}
 / migrate-up$/{if(!stopped) exit 1; migrated=1}
 / apply-checkin-reward-policy$/{if(!migrated) exit 1; policy=1}
 / up -d pulse-api/{if(!policy) exit 1; started=1}
 END {if(!stopped || !migrated || !policy || !started) exit 1}
' "$MOCK_LOG"
grep -q 'run --rm --no-deps --entrypoint nginx gateway -t' "$MOCK_LOG"
check_full_rollout
grep -q 'up -d --force-recreate --no-deps gateway' "$MOCK_LOG"
grep -q 'exec -T gateway nginx -s reload' "$MOCK_LOG"
# Lost site config must abort before either replacing the static site or draining services.
: >"$MOCK_LOG"
if MOCK_SITE_LOST=1 MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 MOCK_COMMUNITY_CHANGED=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then
  echo 'site extension removal accepted' >&2; exit 1
fi
grep -q 'existing site extension omitted' "$tmp/output"
! grep -Eq 'build-community| build | migrate-up| stop | up -d' "$MOCK_LOG"
# 直接挂载的 Nginx 文件在 Git 快进后可能更换 inode；配置变更时必须重建网关，不能只 reload。
: >"$MOCK_LOG"
MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 MOCK_NGINX_CHANGED=1 bash "$tmp/repo/deploy/update.sh" >"$tmp/output" 2>&1 || { cat "$tmp/output" >&2; exit 1; }
grep -q 'up -d --force-recreate --no-deps gateway' "$MOCK_LOG"
grep -q '检测到网关配置或博客目录变更' "$tmp/output"
awk '/^fetch$/{fetched=1} /mysqldump/{if(!fetched) exit 1; backed=1} /^merge$/{if(!backed) exit 1; merged=1} END {if(!fetched || !backed || !merged) exit 1}' "$MOCK_LOG"

# 正式前端复用原型视觉 CSS；该文件变化也必须触发 METAR 重建。
: >"$MOCK_LOG"
MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 MOCK_COMMUNITY_CHANGED=1 bash "$tmp/repo/deploy/update.sh" >"$tmp/output" 2>&1 || { cat "$tmp/output" >&2; exit 1; }
grep -q 'up -d gateway' "$MOCK_LOG"
grep -q '^build-community$' "$MOCK_LOG"
if grep -qx build-blog "$MOCK_LOG"; then echo 'CSS-only update rebuilt blog' >&2; exit 1; fi

# 模型榜默认不启用：未填写 Intel 密码时更新流程不触碰任何 Intel 服务。
! grep -q 'intel' "$MOCK_LOG"

# No failed update record: independently changing a running container is
# enough to need repair. Never let a stale peer mask an unreadable label.
"$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD^ >"$MOCK_REVISION_DIR/pulse-api"
MOCK_INSPECT_FAIL=forum check_poll failed
check_poll failed --no-build
check_poll failed --skip-worker
check_update ok
check_full_rollout
check_poll ok

# A healthy but stale container must fail postflight. Each iteration starts
# a different fast-forward and leaves exactly one service at its ancestor.
for service in forum pulse-api pulse-worker; do
  old="$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)"
  MOCK_KEEP_REVISION="$service" MOCK_NGINX_CHANGED=1 check_update failed
  target="$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)"
  [[ "$target" != "$old" ]]
  awk -v stale="$service" '/ up -d pulse-api/{started=1} started && $0=="revision " stale {seen=1} END{exit !seen}' "$MOCK_LOG"
  for role in forum pulse-api pulse-worker; do
    expected="$target"; if [[ "$role" == "$service" ]]; then expected="$old"; fi
    grep -qx "$expected" "$MOCK_REVISION_DIR/$role"
  done
  check_update ok
  check_full_rollout
  [[ "$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)" == "$target" ]]
  check_poll ok
done

# Reproduce merge -> failed image build. Poll again without a new diff or
# --force: allow one automatic repair, never a loop of backups/migrations.
for retry in success failure; do
  old="$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)"
  MOCK_COMMUNITY_CHANGED=1 MOCK_DOCKER_FAIL='build pulse-api' check_update failed
  awk '/mysqldump/{backup=1} /^merge$/{if (!backup) exit 1; merged=1}
       / build pulse-api/{if (!merged) exit 1; built=1} END{if (!built) exit 1}' "$MOCK_LOG"
  target="$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)"
  [[ "$("$REAL_GIT" -C "$MOCK_REPO" diff --name-only "$old" "$target")" == metar-frontend/src/styles.css ]]
  for service in forum pulse-api pulse-worker; do grep -qx "$old" "$MOCK_REVISION_DIR/$service"; done
  if [[ "$retry" == success ]]; then
    check_update ok
  else
    MOCK_DOCKER_FAIL='build pulse-api' check_update failed
    grep -q mysqldump "$MOCK_LOG"
    grep -q ' build pulse-api' "$MOCK_LOG"
    check_poll failed
    check_poll failed
    check_update ok --force
  fi
  check_full_rollout
  [[ "$("$REAL_GIT" -C "$MOCK_REPO" rev-parse HEAD)" == "$target" ]]
  check_poll ok
done
printf '运行版本核对、同提交有界修复与静态资源全量重建回归通过\n'

# A partial rollout is not consent to bring a deliberately omitted service up.
MOCK_COMMUNITY_CHANGED=1 check_update ok --skip-forum
check_poll ok --skip-forum
check_poll failed
check_update ok --force
check_full_rollout
check_poll ok

# Switching all images is not success if the gateway still serves the old shell.
for entry in index.html assets/app.js; do
  MOCK_COMMUNITY_CHANGED=1 MOCK_STALE_WEB="/var/www/blog/metar/$entry" check_update failed
  grep -q '网关读取的社区静态版本' "$tmp/output"
  check_poll failed
  check_update ok --force
  check_full_rollout
  check_poll ok
done
# An intervening backend-only commit must not hide a failed frontend rollout.
MOCK_COMMUNITY_CHANGED=1 MOCK_DOCKER_FAIL='build pulse-api' check_update failed
MOCK_NGINX_CHANGED=1 check_update ok
check_full_rollout
check_poll ok

# 启用后：先备份 metar_intel，再构建、迁移、重建；Compose 全程带 intel profile。
(
  source "$tmp/repo/deploy/lib.sh"
  set_env_value INTEL_DB_PASSWORD "$(printf 'i%.0s' {1..48})"
  set_env_value INTEL_DB_ROOT_PASSWORD "$(printf 'r%.0s' {1..48})"
  set_env_value INTEL_ADMIN_HMAC_SECRET "$(printf 's%.0s' {1..64})"
)
: >"$MOCK_LOG"
MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1 || { cat "$tmp/output" >&2; exit 1; }
grep -q -- '--profile intel config' "$MOCK_LOG"
grep -q 'exec -T intel-mysql sh -c' "$MOCK_LOG"
intel_backup="$(find "$tmp/repo/.data/deploy-backups" -name intel.sql -type f | head -n 1)"
[[ -n "$intel_backup" && "$(stat -c %a "$intel_backup" 2>/dev/null || stat -f %Lp "$intel_backup")" == 600 ]]
awk '
 /exec -T intel-mysql sh -c/{backed=1}
 / merge$/ || /^merge$/{if(!backed) exit 1}
 / build intel-api intel-worker$/{built=1}
 /entrypoint metar-intel-tool intel-api migrate up$/{if(!built) exit 1; migrated=1}
 / up -d --no-deps intel-api intel-worker$/{if(!migrated) exit 1; started=1}
 END {if(!backed || !built || !migrated || !started) exit 1}
' "$MOCK_LOG"
grep -q '模型榜已更新' "$tmp/output"
# 模型榜构建失败只告警：论坛与 Pulse 照常完成，且不会用失败镜像重建 Intel。
: >"$MOCK_LOG"
MOCK_DOCKER_FAIL='build intel-api' MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1 || { echo 'Intel failure aborted the update' >&2; cat "$tmp/output" >&2; exit 1; }
grep -q '模型榜更新失败' "$tmp/output"
grep -q '更新及验收完成' "$tmp/output"
grep -q ' up -d pulse-api' "$MOCK_LOG"
! grep -q 'up -d --no-deps intel-api intel-worker' "$MOCK_LOG"
! grep -q 'metar-intel-tool intel-api migrate up' "$MOCK_LOG"
# 启用但仍是占位 root 密码：在任何备份或拉取前拒绝，且不改写配置。
( source "$tmp/repo/deploy/lib.sh"; set_env_value INTEL_DB_ROOT_PASSWORD replace-me )
cp "$tmp/repo/.env" "$tmp/intel-before.env"
: >"$MOCK_LOG"
if bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then echo 'Intel placeholder accepted' >&2; exit 1; fi
grep -q 'INTEL_DB_ROOT_PASSWORD' "$tmp/output"
cmp "$tmp/intel-before.env" "$tmp/repo/.env"
! grep -q '^fetch$' "$MOCK_LOG"
cp "$tmp/original.env" "$tmp/repo/.env"
printf '模型榜可选启用、备份、迁移顺序与故障隔离回归通过\n'

# Back up private role key mounts even for stopped containers, and never
# continue an upgrade when an existing key volume cannot be copied.
: >"$MOCK_LOG"
MOCK_RUNTIME_KEYS=1 MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1 || { cat "$tmp/output" >&2; exit 1; }
grep -q 'runtime-keys/api/' "$MOCK_LOG"
grep -q 'runtime-keys/worker/' "$MOCK_LOG"
: >"$MOCK_LOG"
if MOCK_RUNTIME_KEYS=1 MOCK_RUNTIME_COPY_FAIL=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/output" 2>&1; then
  echo 'runtime key backup failure ignored' >&2; exit 1
fi
! grep -q '^fetch$' "$MOCK_LOG"

# Release upgrades require publication, pin the commit and reject stale images.
cat >"$tmp/repo/deploy/verify-release.py" <<'VERIFY'
import os, sys
with open(os.environ['MOCK_LOG'], 'a') as f:
    f.write('verify-release\n')
if os.environ.get('MOCK_RELEASE_FAIL') == '1':
    sys.exit(41)
VERIFY
printf '0.1.0\n' >"$tmp/repo/VERSION"
"$REAL_GIT" -C "$tmp/repo" add VERSION deploy/verify-release.py
"$REAL_GIT" -C "$tmp/repo" -c user.name=Test -c user.email=test@example.invalid -c commit.gpgsign=false commit -qm release-fixture
"$REAL_GIT" -C "$tmp/repo" tag v0.1.0
: >"$MOCK_LOG"
MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force --release v0.1.0 >"$tmp/output" 2>&1 || { cat "$tmp/output" >&2; exit 1; }
grep -q '^verify-release$' "$MOCK_LOG"
grep -q '^build-blog$' "$MOCK_LOG"
grep -q '^build-community$' "$MOCK_LOG"
grep -q '^v0.1.0$' "$tmp/repo/.data/deployed-release.txt"
# A release rebuild replaces the blog dist directory inode. A plain reload
# cannot refresh Docker's bind mount, even when nginx.conf did not change.
grep -q 'up -d --force-recreate --no-deps gateway' "$MOCK_LOG"
cmp "$tmp/original.env" "$tmp/repo/.env"
# An explicit release is a rebuild even at HEAD, independently of --force.
printf 'unknown\n' >"$MOCK_REVISION_DIR/pulse-worker"
check_update ok --release v0.1.0
grep -qx verify-release "$MOCK_LOG"
check_full_rollout
for failure in MOCK_RELEASE_FAIL MOCK_WRONG_REVISION; do
  : >"$MOCK_LOG"
  if env "$failure=1" MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force --release v0.1.0 >"$tmp/output" 2>&1; then
    echo "release validation ignored: $failure" >&2; exit 1
  fi
  if [[ "$failure" == MOCK_RELEASE_FAIL ]]; then ! grep -q ' stop -t 15 pulse-api' "$MOCK_LOG"; fi
done
printf '0.1.1\n' >"$tmp/repo/VERSION"
"$REAL_GIT" -C "$tmp/repo" add VERSION
"$REAL_GIT" -C "$tmp/repo" -c user.name=Test -c user.email=test@example.invalid -c commit.gpgsign=false commit -qm next-fixture
before="$("$REAL_GIT" -C "$tmp/repo" rev-parse HEAD)"
if MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force --release v0.1.0 >"$tmp/output" 2>&1; then
  echo 'release silently accepted a newer checkout' >&2; exit 1
fi
grep -q '当前代码超前或分叉' "$tmp/output"
[[ "$("$REAL_GIT" -C "$tmp/repo" rev-parse HEAD)" == "$before" ]]
printf '更新配置只读、锁、备份、网关和指定发布版本回归通过\n'

# Seed an eligible old backup, then verify every failure preserves it.
old_name="20000101T000000Z-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-1"
old_backup="$tmp/repo/.data/deploy-backups/$old_name"
mkdir -p "$old_backup"
python3 - "$old_backup" "$old_name" <<'STATE'
import json, pathlib, sys
p = pathlib.Path(sys.argv[1])
(p / '.update-state.json').write_text(json.dumps({'schema': 1, 'name': sys.argv[2], 'status': 'success'}))
(p / 'pulse.sql').write_text('rollback fixture')
STATE
for stage in 'mysqldump' ' build ' 'migrate-up' 'apply-checkin-reward-policy' health 'nginx -t'; do
  # Match actual Docker argv without relying on a mock timeout.
  case "$stage" in
    ' build ') stage='build pulse-api' ;;
    ' exec -T pulse-api ') stage='exec -T pulse-api' ;;
  esac
  if MOCK_DOCKER_FAIL="$stage" MOCK_GATEWAY=1 MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force --backup-keep 1 >"$tmp/output" 2>&1; then
    echo "rollout failure ignored: $stage" >&2; cat "$tmp/output"; exit 1
  fi
  [[ -f "$old_backup/pulse.sql" ]]
  ! grep -q '^REMOVED ' "$tmp/output"
done
# Retired acceptance fails before starting deployment or deleting backups.
: >"$MOCK_LOG"
if bash "$tmp/repo/deploy/update.sh" --force --accept-ingest >"$tmp/output" 2>&1; then
  echo 'retired ingestion acceptance accepted' >&2; exit 1
fi
grep -q 'API 消费摄入已退役' "$tmp/output"
! grep -Eq '^(docker|fetch)' "$MOCK_LOG"
[[ -f "$old_backup/pulse.sql" ]]
# TERM is classified as failed, and never triggers retention.
if MOCK_TERMINATE=1 bash "$tmp/repo/deploy/update.sh" --force --backup-keep 1 >"$tmp/output" 2>&1; then
  echo 'TERM ignored' >&2; exit 1
fi
[[ -f "$old_backup/pulse.sql" ]]
# Preview bypasses config/Docker/Git fetch and changes no backup files.
mv "$tmp/repo/.env" "$tmp/preview.env"
: >"$MOCK_LOG"
bash "$tmp/repo/deploy/update.sh" --force --backup-preview --backup-keep 1 >"$tmp/output" 2>&1
[[ -f "$old_backup/pulse.sql" ]]
grep -q "^DELETE $old_name$" "$tmp/output"
! grep -Eq '^(docker|fetch)' "$MOCK_LOG"
mv "$tmp/preview.env" "$tmp/repo/.env"
# Real flock ownership spans the whole update; both update and preview are blocked.
MOCK_FETCH_WAIT=1 bash "$tmp/repo/deploy/update.sh" --force >"$tmp/holding-output" 2>&1 &
holder=$!
for ((attempt=0; attempt<200; attempt++)); do
  [[ ! -e "$tmp/repo/fetch-waiting" ]] || break
  sleep 0.05
done
[[ -e "$tmp/repo/fetch-waiting" ]]
for option in --backup-preview --no-build; do
  if bash "$tmp/repo/deploy/update.sh" --force "$option" >"$tmp/output" 2>&1; then
    touch "$tmp/repo/fetch-release"; wait "$holder" || true
    echo 'concurrent updater accepted' >&2; exit 1
  fi
  grep -q '已有另一个' "$tmp/output"
done
touch "$tmp/repo/fetch-release"
wait "$holder" && exit 1
[[ -f "$old_backup/pulse.sql" ]]
# A successful acceptance can finally remove eligible old successes, not failures.
MOCK_FETCH_SUCCEED=1 bash "$tmp/repo/deploy/update.sh" --force --backup-keep 1 >"$tmp/output" 2>&1 || { cat "$tmp/output"; exit 1; }
[[ ! -e "$old_backup" ]]
python3 - "$tmp/repo/.data/deploy-backups" <<'CHECK'
import json, pathlib, sys
states = [json.loads(p.read_text())['status'] for p in pathlib.Path(sys.argv[1]).glob('*/.update-state.json')]
assert states.count('success') == 1, states
assert states.count('failed') == 0, states
assert 'running' not in states, states
CHECK
printf '备份保留、预览、更新/验收失败、TERM 与真实并发互斥回归通过\n'
