#!/bin/sh
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state" SB_APP='maven|.|Demo' SB_LAUNCH_MODE=buildTool SB_USE_WRAPPER=true
unset SB_PROFILES SB_BUILD_PROFILES SB_JVM_ARGS SB_APP_ARGS SB_WORK_DIR
mkdir -p "$tmp/project" "$XDG_STATE_HOME/winc-plugins"
root=$(cd "$tmp/project" && pwd -P)
store=$XDG_STATE_HOME/winc-plugins/spring-boot-projects.tsv
printf '%s\n' '#!/bin/sh' 'printf "<%s>\n" "$@"' > "$root/mvnw"
chmod +x "$root/mvnw"
sb() { sh scripts/spring-boot.sh "$1" "$root"; }

# Old fallback row, with both profile fields empty.
printf '%s\t_default\t\t\t-Xmx64m\t--old=1\t\n' "$root" > "$store"
output=$(sb run)
printf '%s\n' "$output" | grep -Fx '<-Dspring-boot.run.jvmArguments=-Xmx64m>'
printf '%s\n' "$output" | grep -Fx '<-Dspring-boot.run.arguments=--old=1>'
SB_APP_ARGS='--config=dir\file' sb save-config
output=$(sb run)
printf '%s\n' "$output" | grep -Fx '<-Dspring-boot.run.arguments=--config=dir\file>'
case "$output" in *--old*|*profile:*|*Xmx*) exit 1 ;; esac
cp "$store" "$tmp/before"
if SB_APP_ARGS="$(printf 'a\tb')" sb save-config; then exit 1; fi
if SB_APP_ARGS="$(printf 'a\nb')" sb save-config; then exit 1; fi
cmp "$tmp/before" "$store"
