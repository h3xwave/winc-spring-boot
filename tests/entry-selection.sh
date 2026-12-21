#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d "$PWD/entry-check.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state" SB_USE_WRAPPER=true
unset SB_APP SB_WORK_DIR SB_PROFILES SB_BUILD_PROFILES SB_JVM_ARGS SB_APP_ARGS

launch() {
  if [ "$platform" = windows ]; then
    LOCALAPPDATA=$(cygpath -w "$tmp/state") SB_FILE="${file:+$(cygpath -w "$root/$file")}" \
      powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/spring-boot.ps1 -Action "$1" -ProjectRoot "$(cygpath -w "$root")"
  else
    SB_FILE="${file:+$root/$file}" sh scripts/spring-boot.sh "$1" "$root"
  fi
}

check() {
  file=$1
  status=0
  log=$(launch compile-reload 2>&1) || status=$?
  if [ "$2" = ambiguous ]; then
    [ "$status" = 2 ] || { echo "Expected ambiguity: $log" >&2; exit 1; }
  else
    module=$(dirname "$file")
    [ "$status" = 0 ] && printf '%s\n' "$log" | grep -Fq "| module: $module | main: $2" || { echo "Expected $module $2: $log" >&2; exit 1; }
  fi
}

for platform in sh windows; do
  if [ "$platform" = windows ]; then command -v powershell.exe >/dev/null || continue; fi
  root="$tmp/$platform"
  mkdir -p "$root/app/nested"
  printf '#!/bin/sh\nexit 0\n' > "$root/gradlew"
  chmod +x "$root/gradlew"
  printf '@exit /b 0\r\n' > "$root/gradlew.bat"
  for dir in . app app/nested; do
    : > "$root/$dir/build.gradle"
    : > "$root/$dir/config.yml"
    printf '@SpringBootApplication class Alpha { public static void main(String[] args) {} }\n' > "$root/$dir/Alpha.java"
    printf '@SpringBootApplication class Beta\nfun main() {}\n' > "$root/$dir/Beta.kt"
  done
  check app/config.yml ambiguous
  check app/Beta.kt BetaKt
  check config.yml ambiguous
  SB_APP='gradle|app|BetaKt' launch save-config
  check app/config.yml BetaKt
  check app/Alpha.java Alpha
  check app/nested/config.yml ambiguous
  check app/nested/Beta.kt BetaKt
  check config.yml ambiguous
  SB_APP='gradle|.|BetaKt' launch save-config
  check config.yml BetaKt
  check app/config.yml ambiguous
  echo "$platform: entry selection OK"
done
