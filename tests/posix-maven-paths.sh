#!/bin/sh
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
root="$tmp/project with spaces"
mkdir -p "$root/app module/target/classes" "$tmp/bin tools" "$tmp/jdk/bin"
export XDG_STATE_HOME="$tmp/state" SB_APP='maven|app module|Demo' SB_USE_WRAPPER=true
export SB_JAVA_HOME="$tmp/jdk" SB_LAUNCH_MODE=direct
: > "$root/app module/target/classes/Demo.class"
: > "$root/app module/pom.xml"
printf '%s\n' '#!/bin/sh' 'echo java-ok' > "$tmp/jdk/bin/java"
chmod +x "$tmp/jdk/bin/java"
printf '%s\n' 'printf "<%s>\n" "$@"' > "$root/mvnw"
chmod -x "$root/mvnw"
sh scripts/spring-boot.sh compile-reload "$root" > "$tmp/out"
grep -Fx '<app module>' "$tmp/out"
SB_LAUNCH_MODE=buildTool sh scripts/spring-boot.sh run "$root" > "$tmp/out"
grep -Fx '<spring-boot:run>' "$tmp/out"

printf '%s\n' '#!/bin/sh' ': > "app module/target/winc-spring-boot-cp.txt"' > "$root/mvnw"
chmod +x "$root/mvnw"
sh scripts/spring-boot.sh run "$root" > "$tmp/out"
grep -Fx 'java-ok' "$tmp/out"

export PATH="$tmp/bin tools:$PATH" SB_USE_WRAPPER=false
for cmd in mvn mvnd; do
  printf '%s\n' '#!/bin/sh' 'echo "$0"' > "$tmp/bin tools/$cmd"
  chmod +x "$tmp/bin tools/$cmd"
  SB_MAVEN_CMD=$cmd sh scripts/spring-boot.sh compile-reload "$root" > "$tmp/out"
  grep -Fx "$tmp/bin tools/$cmd" "$tmp/out"
done
