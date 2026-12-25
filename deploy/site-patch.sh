#!/bin/sh
# Optional, digest-pinned build input. Never print the patch, its paths or markers.
set -eu
export LC_ALL=C
fail() { echo "Site patch: $1" >&2; exit 1; }
check_marker() {
    case "$2" in ''|*[!a-zA-Z0-9_.-]*) fail 'invalid check' ;; esac
    # BusyBox grep treats NUL as a terminator; make binary strings searchable.
    tr '\000' '\n' < "$1" | grep -Fq -e "$2" || fail 'incomplete executable'
}
# Built-in integrations must also be present in builds without a site patch.
if [ "$1" = require ]; then
    [ -s "$2" ] || fail 'missing executable'
    check_marker "$2" "$3"
    exit 0
fi
file=${3:-/run/secrets/site_patch}
if [ -z "${SITE_PATCH_SHA256:-}" ]; then
    [ ! -e "$file" ] || fail 'missing digest'
    exit 0
fi
[ -s "$file" ] || fail 'missing input'
sum=$(sha256sum < "$file")
[ "${sum%% *}" = "$SITE_PATCH_SHA256" ] || fail 'digest mismatch'
case "$1" in
    apply)
        # Git requires matching context; do not use fuzz, partial or three-way merges.
        git -c core.autocrlf=false apply --no-index --whitespace=nowarn "$file" >/dev/null 2>&1 || fail 'incompatible source'
        ;;
    verify)
        [ -s "$2" ] || fail 'missing executable'
        checked=0
        while IFS= read -r line; do
            case "$line" in
                'Verify: '*) marker=${line#Verify: } ;;
                *) break ;;
            esac
            check_marker "$2" "$marker"
            checked=1
        done < "$file"
        [ "$checked" = 1 ] || fail 'missing checks'
        ;;
    *) fail 'unknown operation' ;;
esac
