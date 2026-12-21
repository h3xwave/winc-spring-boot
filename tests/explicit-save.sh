#!/bin/sh
set -eu
launcher=$(dirname "$0")/../scripts/spring-boot.sh
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export XDG_STATE_HOME="$root" SB_APP='maven|.|Main' SB_LAUNCH_MODE=buildTool SB_USE_WRAPPER=true
printf '%s\n' '<project><properties><start-class>Main</start-class></properties></project>' > "$root/pom.xml"
printf '%s\n' '#!/bin/sh' 'exit 0' > "$root/mvnw"
chmod +x "$root/mvnw"
SB_APP_ARGS=--saved sh "$launcher" save-config "$root"
store="$root/winc-plugins/spring-boot-projects.tsv"
cp "$store" "$root/before"
for action in run debug; do
  SB_APP_ARGS=--unsaved sh "$launcher" "$action" "$root" --from-dialog
  cmp "$root/before" "$store"
done
