#!/usr/bin/env bash
# Exercise the pinned Answer source, not a standalone copy of the intent logic.
# Optional: METAR_INTENTS_TEST_DSN for a fresh loopback metar_intents_test_* schema.
# METAR_INTENTS_BROWSER=1 uses Playwright, esbuild, React/React-Bootstrap, lodash,
# classnames and CodeMirror state/view/lang-markdown via NODE_PATH (no downloads).
set -euo pipefail
cd "$(dirname "$0")/../.."
export GOWORK=off
python=python3
if ! "$python" -V >/dev/null 2>&1; then python=python; fi
"$python" services/forum/test-intents.py
node --test services/forum-plugin/user-center-pulse/{intent-native,topic-polls}.test.js \
  metar-frontend/production/tests/intents.test.js
