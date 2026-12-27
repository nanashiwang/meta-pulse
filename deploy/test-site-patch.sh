#!/usr/bin/env bash
# The caller owns the temporary test root. No Docker, network or host credentials.
set -euo pipefail
hook="$(cd "$(dirname "$0")" && pwd)/site-patch.sh"
work="${1:?temporary test root required}/site-patch"
mkdir -p "$work" && cd "$work"
unset SITE_PATCH_SHA256
reject() { if sh "$hook" "$@" 2>err; then echo 'unexpected site patch success' >&2; exit 1; fi; ! grep -q ExampleFeature err; }
sh "$hook" apply - absent
sh "$hook" verify absent absent
reject require absent ExampleFeature
printf 'ELF\0ExampleFeature\0' >bin
sh "$hook" require bin ExampleFeature
reject require bin MissingFeature
cat >input <<'PATCH'
Verify: ExampleFeature
Verify: RequiredPart

diff --git a/sample.go b/sample.go
--- a/sample.go
+++ b/sample.go
@@ -2,3 +2,3 @@
 package example
-var enabled = false
+var enabled = true
 // end
PATCH
reject apply - input
export SITE_PATCH_SHA256=bad
reject apply - input
pin() { SITE_PATCH_SHA256=$(sha256sum < "$1"); SITE_PATCH_SHA256=${SITE_PATCH_SHA256%% *}; }
pin input
reject apply - absent
printf 'package example\nvar custom = false\n// end\n' >sample.go
reject apply - input
grep -q custom sample.go
printf '// future update\n// unchanged\npackage example\nvar enabled = false\n// end\n' >sample.go
sh "$hook" apply - input
grep -q 'enabled = true' sample.go
grep -q 'future update' sample.go
reject verify absent input
printf 'ELF\0ExampleFeature\0' >bin
reject verify bin input
printf 'RequiredPart\0' >>bin
sh "$hook" verify bin input
reject require bin MissingFeature
sed '/^Verify:/d' input >no-checks
pin no-checks
reject verify bin no-checks
# A synthetic site built against the existing public route groups must still
# apply to the real plugin. Never load or copy an actual site's extension in CI.
file=user-center-pulse/pulse_user_center.go
mkdir -p user-center-pulse
sed 's/\r$//' "$(dirname "$hook")/../services/forum-plugin/$file" >"$file"
tab=$'\t'
cat >route-input <<PATCH
Verify: FixtureOnly

diff --git a/user-center-pulse/pulse_user_center.go b/user-center-pulse/pulse_user_center.go
--- a/user-center-pulse/pulse_user_center.go
+++ b/user-center-pulse/pulse_user_center.go
@@ -361,4 +361,5 @@
 ${tab}uc.registerPublicExperience(r)
 ${tab}uc.registerAwards(r, nil, false, plugin.SiteURL)
 ${tab}uc.registerPolls(r, nil, plugin.SiteURL)
+${tab}// FixtureOnly: public
 ${tab}uc.registerMarketplacePublic(r)
@@ -377,5 +378,6 @@
 ${tab}uc.registerAwards(r, answerSessionUserID, false, plugin.SiteURL)
 ${tab}uc.registerEvents(r, answerSessionUserID, false, plugin.SiteURL)
 ${tab}uc.registerImageImport(r, answerSessionUserID, plugin.SiteURL)
+${tab}// FixtureOnly: member
 ${tab}uc.registerMarketplaceUser(r, answerSessionUserID, plugin.SiteURL)
 }
PATCH
pin route-input
sh "$hook" apply - route-input
[[ "$(grep -c 'FixtureOnly:' "$file")" == 2 ]]
for feature in Creators Spotlight; do
  grep -Fq "uc.register$feature(r, nil, plugin.SiteURL)" "$file"
  grep -Fq "uc.register$feature(r, answerSessionUserID, plugin.SiteURL)" "$file"
done
printf 'Site patch checks passed\n'
