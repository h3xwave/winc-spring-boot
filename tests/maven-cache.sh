#!/bin/sh
set -eu
script=$(cd "$(dirname "$0")/../scripts" && pwd)/spring-boot.sh
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export XDG_STATE_HOME="$root/state" SB_JAVA_HOME="$root/jdk" SB_APP='maven|.|Main'
mkdir -p "$root/jdk/bin"
cd "$root"
printf '<scope>system</scope>\n' >pom.xml
printf '#!/bin/sh\nexit 0\n' >jdk/bin/java
cat >mvnw <<'EOF'
#!/bin/sh
set -eu
mkdir -p target/classes
for arg do
  case $arg in
    -Dmdep.outputFile=*) printf '%s' "$SB_BUILD_PROFILES" >"${arg#*=}"; echo "$arg" >>exports ;;
  esac
done
[ "$SB_BUILD_PROFILES" != broken ]
EOF
chmod +x mvnw jdk/bin/java
export SB_BUILD_PROFILES=dev
sh "$script" run "$root"
sh "$script" run "$root"
sh "$script" reuse "$root"
[ "$(wc -l <exports)" -eq 2 ]
export SB_BUILD_PROFILES=prod
if sh "$script" reuse "$root"; then exit 1; fi
sh "$script" run "$root"
[ "$(wc -l <exports)" -eq 4 ]
for cp in target/*cp.txt; do [ "$(cat "$cp")" = prod ]; done
if SB_USE_WRAPPER=false sh "$script" reuse "$root"; then exit 1; fi
if SB_MAVEN_CMD=mvnd sh "$script" reuse "$root"; then exit 1; fi
if SB_BUILD_PROFILES=broken sh "$script" run "$root"; then exit 1; fi
if sh "$script" reuse "$root"; then exit 1; fi

# Removing the last system dependency must also remove it from the JVM classpath.
printf '<project/>\n' >pom.xml
printf 'obsolete.jar' >target/winc-spring-boot-sys-cp.txt
printf '#!/bin/sh\ncase $CLASSPATH in *obsolete.jar*) exit 1;; esac\n' >jdk/bin/java
sh "$script" run "$root"
sh "$script" reuse "$root"
