#!/bin/sh
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state" SB_APP='maven|.|Demo' SB_LAUNCH_MODE=direct SB_USE_WRAPPER=true
export SB_JAVA_HOME="$tmp/jdk"
module="$tmp/team's module"
mkdir -p "$tmp/target/classes" "$SB_JAVA_HOME/bin" "$module"
: > "$tmp/target/classes/Demo.class"
: > "$tmp/pom.xml"
printf '%s\n' '<scope>system</scope>' > "$tmp/target/pom.xml"
printf '%s\n' '#!/bin/sh' 'echo "$CLASSPATH"' > "$SB_JAVA_HOME/bin/java"
cat > "$tmp/mvnw" <<'WRAPPER'
#!/bin/sh
case " $* " in
  *' -DincludeScope=system '*) echo system.jar > target/winc-spring-boot-sys-cp.txt ;;
  *) echo runtime.jar > target/winc-spring-boot-cp.txt ;;
esac
WRAPPER
chmod +x "$tmp/mvnw" "$SB_JAVA_HOME/bin/java"
sh scripts/spring-boot.sh run "$tmp" > "$tmp/out"
grep 'runtime.jar$' "$tmp/out"
printf '%s\n' '<scope> system </scope>' > "$module/pom.xml"
sh scripts/spring-boot.sh run "$tmp" > "$tmp/out"
grep -F 'runtime.jar:system.jar' "$tmp/out"
