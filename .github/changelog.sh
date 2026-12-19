#!/bin/sh
# changelog.sh <version> : prints what dogear/CHANGELOG.md says about it
awk -v heading="## $1" '
  $0 == heading { on = found = 1; next }
  /^## / { on = 0 }
  on && (started || NF) { started = 1; print }
  END { exit !found }
' "$(dirname "$0")/../dogear/CHANGELOG.md" || { echo "no entry for $1 in the changelog" >&2; exit 1; }
