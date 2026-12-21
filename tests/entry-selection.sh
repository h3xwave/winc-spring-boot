#!/bin/sh
. "$(dirname "$0")/entry-fixture.sh"

for platform in sh windows; do
  if [ "$platform" = windows ]; then command -v powershell.exe >/dev/null || continue; fi
  fixture
  mkdir -p "$root/app/nested"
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
