#!/bin/sh
set -eu

repo_dir=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
config="$repo_dir/deploy/nginx/meta-pulse.conf"
compose="$repo_dir/docker-compose.yml"

die() {
  echo "gateway check failed: $*" >&2
  exit 1
}

grep -q 'server_name metarhub.com;' "$config" || die 'apex community domain is missing'
grep -q 'server_name www.metarhub.com;' "$config" || die 'www canonical redirect is missing'
grep -q 'server_name metarhub.com www.metarhub.com;' "$config" || die 'HTTP ACME/canonical domain block is missing'
grep -q 'location ^~ /.well-known/acme-challenge/' "$config" || die 'ACME webroot route is missing'
grep -q 'return 308 https://metarhub.com$request_uri;' "$config" || die 'canonical HTTPS redirect is missing'
grep -A2 'location = /blog {' "$config" | grep -q 'return 308 /blog/;' || die 'slashless blog URL is not canonicalized'
grep -q 'location = /api/user-center/login/callback' "$config" || die 'fixed new-api callback route is missing'
grep -q 'limit_req_zone $binary_remote_addr zone=community_connector:10m rate=10r/m;' "$config" || die 'connector start rate-limit zone is missing'
grep -q 'log_format community_no_query' "$config" || die 'query-free community access log format is missing'
[ "$(grep -c 'access_log /dev/stdout community_no_query;' "$config")" -eq 2 ] || die 'HTTP and apex HTTPS servers must use query-free stdout logs'
if grep -q 'community.access.log combined' "$config"; then
  die 'default combined access log exposes sensitive query strings and referrers'
fi
grep -q 'location = /answer/api/v1/user-center/agent' "$config" || die 'UserCenter agent normalization route is missing'
grep -A35 'location = /answer/api/v1/user-center/agent' "$config" | grep -qF 'proxy_set_header Accept-Encoding "";' || die 'compressed UserCenter agent response cannot be normalized'
grep -A40 'location = /answer/api/v1/user-center/agent' "$config" | grep -qF '"login_redirect_url":"/answer/api/v1/connector/login/pulse_user_center"' || die 'UserCenter agent login URL bypasses Connector'
grep -A40 'location = /answer/api/v1/user-center/agent' "$config" | grep -qF '"sign_up_redirect_url":"/users/register"' || die 'UserCenter agent sign-up URL hijacks local registration'
grep -A8 'location = /answer/api/v1/user-center/login/redirect' "$config" | grep -q 'return 302 /answer/api/v1/connector/login/pulse_user_center;' || die 'UserCenter login does not enter Connector flow'
grep -A8 'location = /answer/api/v1/user-center/login/ {' "$config" | grep -q 'return 302 /answer/api/v1/connector/login/pulse_user_center;' || die 'legacy empty UserCenter login redirect is not repaired'
grep -A8 'location = /answer/api/v1/user-center/sign-up/redirect' "$config" | grep -q 'return 302 /users/register;' || die 'UserCenter sign-up does not preserve local registration'
grep -A8 'location = /answer/api/v1/user-center/sign-up/ {' "$config" | grep -q 'return 302 /users/register;' || die 'legacy empty UserCenter sign-up redirect is not repaired'
grep -A4 'location = /answer/api/v1/connector/login/pulse_user_center' "$config" | grep -q 'limit_req zone=community_connector' || die 'connector start endpoint is not rate limited'
grep -qF 'location ~ ^/users/(?:auth-landing|confirm-email)$' "$config" || die 'sensitive Answer landing routes are missing'
grep -F -A4 'location ~ ^/users/(?:auth-landing|confirm-email)$' "$config" | grep -q 'access_log off;' || die 'Answer token/binding-key landing URLs are logged'
grep -q 'proxy_pass http://forum/answer/api/v1/connector/redirect/pulse_user_center;' "$config" || die 'callback does not target the Answer Connector receiver'
grep -q 'proxy_set_header Cookie "meta_pulse_forum_flow=\$cookie_meta_pulse_forum_flow";' "$config" || die 'callback browser-flow cookie allowlist is missing'
grep -A24 'location = /api/user-center/login/callback' "$config" | grep -q 'proxy_set_header Authorization "";' || die 'callback Authorization stripping is missing'
grep -q 'access_log off;' "$config" || die 'callback query logging is not disabled'
grep -q 'add_header Referrer-Policy "no-referrer" always;' "$config" || die 'callback referrer protection is missing'
grep -q 'proxy_set_header Cookie \$forum_cookie;' "$config" || die 'forum Cookie allowlist is missing'
grep -A18 'location \^~ /metar/api/intel/' "$config" | grep -q 'proxy_set_header Authorization "";' || die 'public Intel proxy Authorization stripping is missing'
[ "$(grep -c 'proxy_set_header Authorization "";' "$config")" -eq 2 ] || die 'only callback and public Intel proxy may strip Authorization; Answer API auth must remain usable'
[ "$(grep -c 'proxy_set_header X-Pulse-Signature "";' "$config")" -eq 14 ] || die 'all forum routes must strip browser Pulse signatures'
[ "$(grep -c 'proxy_set_header New-Api-User "";' "$config")" -eq 14 ] || die 'all forum routes must strip new-api identity headers'
grep -A12 'location /blog/' "$config" | grep -q 'Strict-Transport-Security' || die 'blog location lost inherited security headers'
grep -q 'location = / {' "$config" || die 'METAR exact homepage route is missing'
grep -A14 'location = / {' "$config" | grep -qF 'try_files /blog/metar/index.html =404;' || die 'community homepage must serve the built shell and fail closed'
grep -A14 'location = / {' "$config" | grep -q 'Content-Security-Policy' || die 'METAR homepage CSP is missing'
[ "$(grep -Fc "connect-src 'self' https://claude.com/cdn-cgi/trace https://claude.ai/cdn-cgi/trace https://*.dnsprobe.metarhub.com;" "$config")" -eq 2 ] || die 'both shell entry CSPs must permit only Claude trace endpoints and the DNS probe zone'

grep -A14 'location = / {' "$config" | grep -q "style-src 'self';" || die 'METAR homepage CSP must allow only self-hosted styles'
if grep -A14 'location = / {' "$config" | grep -q 'unsafe-inline'; then
  die 'METAR homepage CSP must not allow inline scripts or styles'
fi
for operation in settings secret periods winners settlement-health; do
  grep -A3 "location = /metar/api/admin/pulse/$operation {" "$config" | grep -q "proxy_pass http://forum/answer/admin/api/metar/pulse/$operation;" || die 'admin settings alias must use the authenticated Answer admin router'
  grep -A25 "location = /metar/api/admin/pulse/$operation {" "$config" | grep -q 'client_max_body_size 64k;' || die 'admin settings body limit is missing'
  grep -A25 "location = /metar/api/admin/pulse/$operation {" "$config" | grep -q 'Cache-Control "no-store"' || die 'admin settings must not be cached'
done
grep -q 'try_files $metar_document =404;' "$config" || die 'shell pages must fail closed on missing production build'

grep -q 'location = /metar-runtime-config.js' "$config" || die 'METAR runtime configuration route is missing'
grep -q 'location ^~ /metar-assets/' "$config" || die 'METAR asset route is missing'
grep -A10 'location \^~ /metar-assets/' "$config" | grep -q 'Cache-Control "no-cache"' || die 'METAR stable asset names must revalidate after deploy'
grep -A12 'location = /api/user-center/login/callback' "$config" | grep -q 'Strict-Transport-Security' || die 'callback location lost HSTS'
if grep -q 'proxy_set_header Cookie \$http_cookie' "$config"; then
  die 'raw browser cookies must not be forwarded to Answer'
fi
if grep -Eq 'upstream[[:space:]]+(pulse|new_api)|proxy_pass[[:space:]]+http://(pulse|new_api)' "$config"; then
  die 'community gateway must not proxy Pulse or new-api'
fi
grep -q 'PULSE_FORUM_SSO_CALLBACK_URL=https://metarhub.com' "$repo_dir/deploy/nginx/README.md" || die 'fixed HTTPS callback is undocumented'

for service in mysql redis pulse-api pulse-worker forum-mysql forum; do
  if awk -v target="$service" '
    $0 ~ "^  " target ":" { inside=1; next }
    inside && /^  [[:alnum:]_-]+:/ { inside=0 }
    inside && /^[[:space:]]+ports:/ { found=1 }
    END { exit found ? 0 : 1 }
  ' "$compose"; then
    die "$service must not publish host ports"
  fi
done

grep -q 'FORUM_BINDING_GUARD_DSN:' "$compose" || die 'forum binding guard DSN is missing'
awk '/^  forum-mysql:/{inside=1; next} inside && /^  [[:alnum:]_-]+:/{inside=0} inside{print}' "$compose" | grep -q -- '--log-bin-trust-function-creators=1' || die 'forum MySQL cannot install binding guard triggers with binary logging enabled'

# Public, member and administrative discovery must reach the same guarded
# transport without exposing the forum's internal role projection.
python3 - "$config" <<'PY'
import re, sys
from pathlib import Path
conf = Path(sys.argv[1]).read_text(encoding='utf-8')
expr, = [line.strip().split()[2] for line in conf.splitlines() if 'location ~ ^/(?:mcp' in line]
for path in ('/mcp', '/mcp/member', '/mcp/admin', '/mcp/library/creator/alice', '/mcp/library/column/42',
             '/connect/oauth/admin/authorize', '/connect/oauth/admin/token', '/connect/api/admin/dashboard',
             '/.well-known/oauth-protected-resource/mcp/admin', '/.well-known/oauth-authorization-server/connect/oauth/admin',
             '/.well-known/oauth-protected-resource/mcp/member', '/.well-known/oauth-authorization-server'):
    if not re.fullmatch(expr, path):
        sys.exit('missing Connect transport route: ' + path)
for path in ('/mcp/admin/other', '/mcp/administer', '/answer/api/v1/metar/connect/read', '/connect', '/.well-known/oauth-authorization-server/other'):
    if re.fullmatch(expr, path):
        sys.exit('unexpected Connect transport route')
block = conf.split('location ~ ' + expr + ' {', 1)[1].split('\n    }', 1)[0]
for header in ('proxy_hide_header Referrer-Policy;', 'add_header Referrer-Policy no-referrer always;',
               'add_header Strict-Transport-Security ', 'add_header X-Content-Type-Options nosniff always;',
               'add_header X-Robots-Tag "noindex, nofollow" always;', 'add_header X-Frame-Options SAMEORIGIN always;'):
    if header not in block:
        sys.exit('Connect response security headers are incomplete')
for key in ('register', 'authorize'):
    if '/connect/oauth/admin/' + key + ' $binary_remote_addr;' not in conf:
        sys.exit('admin connection setup must be rate limited')
PY

command -v docker >/dev/null 2>&1 || die 'docker is required'
command -v openssl >/dev/null 2>&1 || die 'openssl is required'

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT INT TERM
mkdir -p "$tmp_dir/letsencrypt/live/metarhub.com" "$tmp_dir/blog"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
  -subj '/CN=metarhub.com' \
  -keyout "$tmp_dir/letsencrypt/live/metarhub.com/privkey.pem" \
  -out "$tmp_dir/letsencrypt/live/metarhub.com/fullchain.pem" >/dev/null 2>&1

docker run --rm \
  --add-host forum:127.0.0.1 \
  -v "$config:/etc/nginx/conf.d/default.conf:ro" \
  -v "$tmp_dir/letsencrypt:/etc/letsencrypt:ro" \
  -v "$tmp_dir/blog:/var/www/blog:ro" \
  -v "$tmp_dir/blog:/var/www/certbot:ro" \
  nginx:1.27-alpine nginx -t

echo 'gateway config tests passed'

[ "$(grep -c 'proxy_set_header Cookie $analytics_cookie;' "$config")" -eq 1 ] || die 'analytics cookie must stay on its own endpoint'
grep -A20 'location \^~ /answer/api/v1/metar/analytics/' "$config" | grep -q 'limit_req zone=community_analytics' || die 'analytics must be rate limited'

grep -A3 'location = /answer/api/v1/file {' "$config" | grep -q 'client_max_body_size 11m;' || die 'native upload limit is missing'
