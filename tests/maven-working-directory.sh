#!/bin/sh
set -eu
root=$(mktemp -d "$(pwd -P)/maven-cwd-XXXXXX")
trap 'rm -rf "$root"' EXIT
mkdir "$root/app" "$root/run here"
touch "$root/app/pom.xml"
cat >"$root/mvnw" <<'EOF'
#!/bin/sh
set -eu
[ "$(pwd -P)" = "$ROOT/app" ]
[ "$1" = spring-boot:run ]
for arg do
  case $arg in
    -Dspring-boot.run.workingDirectory=*)
      [ -n "$SB_WORK_DIR" ] && [ "$arg" = "-Dspring-boot.run.workingDirectory=$ROOT/run here" ] || exit 1
      exit 0 ;;
  esac
done
[ -z "$SB_WORK_DIR" ]
EOF
chmod +x "$root/mvnw"
export ROOT="$root" XDG_STATE_HOME="$root/state" SB_APP='maven|app|Main' SB_LAUNCH_MODE=buildTool SB_USE_WRAPPER=true
for dir in 'run here' ''; do
  SB_WORK_DIR="$dir" sh "$(dirname "$0")/../scripts/spring-boot.sh" run "$root"
  SB_WORK_DIR="$dir" sh "$(dirname "$0")/../scripts/spring-boot.sh" reuse "$root"
done
