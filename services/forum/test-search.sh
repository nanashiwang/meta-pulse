#!/usr/bin/env bash
# The CI service supplies its own empty search_ci schema; never read site config.
set -euo pipefail
: "${METAR_SEARCH_TEST_DB:?dedicated search_ci database required}"
root="$(cd "$(dirname "$0")/../.." && pwd)"
source_dir="$(go env GOMODCACHE)/github.com/apache/answer@v1.7.1"
if [[ ! -d "$source_dir" ]]; then go mod download github.com/apache/answer@v1.7.1; fi
sandbox="$(mktemp -d)"
trap 'rm -rf -- "$sandbox"' EXIT
cp -R "$source_dir/." "$sandbox/"
chmod -R u+w "$sandbox"
cd "$sandbox"
patch -p1 --fuzz=0 < "$root/services/forum/answer-search-filters.patch"
python=python3
if ! "$python" -V >/dev/null 2>&1; then python=python; fi
GOWORK=off "$python" "$root/services/forum/require_go_tests.py" search \
  ./internal/repo/search_common ./internal/service/content -run '^TestMetarSearch' -count=1 -timeout=90s
