#!/bin/sh
. "$(dirname "$0")/entry-fixture.sh"

for platform in sh windows; do
  if [ "$platform" = windows ]; then command -v powershell.exe >/dev/null || continue; fi
  fixture
  printf 'springBoot { mainClass = "Old" }\n' > "$root/build.gradle"
  printf '@SpringBootApplication class New { public static void main(String[] args) {} }\n' > "$root/New.java"
  SB_APP='gradle|.|Old' launch save-config
  check '' Old
  : > "$root/build.gradle"
  check '' New
  printf 'springBoot { mainClass = "Another" }\n' > "$root/build.gradle"
  check '' ambiguous
  : > "$root/build.gradle"
  : > "$root/New.java"
  check '' missing
  echo "$platform: stale default OK"
done
