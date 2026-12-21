#!/bin/sh
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state" SB_APP='maven|.|Demo' SB_LAUNCH_MODE=direct SB_USE_WRAPPER=true
export SB_JAVA_HOME="$tmp/jdk"
mkdir -p "$tmp/target/classes" "$SB_JAVA_HOME/bin"
: > "$tmp/target/classes/Demo.class"
: > "$tmp/pom.xml"
printf '%s\n' '#!/bin/sh' ': > target/winc-spring-boot-cp.txt' > "$tmp/mvnw"
printf '%s\n' '#!/bin/sh' 'printf "<%s>\n" "$@"' > "$SB_JAVA_HOME/bin/java"
chmod +x "$tmp/mvnw" "$SB_JAVA_HOME/bin/java"
export SB_JVM_ARGS='-Dtitle="two words" -Dliteral="a\"b" -Xmx64m'
export SB_APP_ARGS="--config 'dir a/file'"' --empty "" one\ two * $HOME "$(touch injected)"'
sh scripts/spring-boot.sh run "$tmp" > "$tmp/log"
sed -n '/^</p' "$tmp/log" > "$tmp/actual"
diff -u - "$tmp/actual" <<'EXPECTED'
<-Dtitle=two words>
<-Dliteral=a"b>
<-Xmx64m>
<Demo>
<--config>
<dir a/file>
<--empty>
<>
<one two>
<*>
<$HOME>
<$(touch injected)>
EXPECTED
[ ! -f "$tmp/injected" ]
if SB_APP_ARGS='"unfinished' sh scripts/spring-boot.sh run "$tmp" > "$tmp/log" 2>&1; then exit 1; fi
grep -F 'Unclosed quote' "$tmp/log"
