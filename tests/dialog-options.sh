#!/bin/sh
set -eu
launcher=$(dirname "$0")/../scripts/spring-boot.sh
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export XDG_STATE_HOME="$root" SB_LAUNCH_MODE=buildTool SB_USE_WRAPPER=true
printf '%s\n' '<project/>' > "$root/pom.xml"
printf '%s\n' '#!/bin/sh' 'printf "%s\n" "$PWD" "$@"' > "$root/mvnw"
chmod +x "$root/mvnw"
for app in Alpha Beta; do
  mkdir "$root/cwd$app"
  printf '@SpringBootApplication class %s { public static void main(String[] a) {} }\n' "$app" > "$root/$app.java"
  export SB_APP="maven|.|$app" SB_PROFILES="spring$app" SB_BUILD_PROFILES="build$app"
  export SB_JVM_ARGS="-Dtest=$app" SB_APP_ARGS="--config=$app" SB_WORK_DIR="cwd$app"
  sh "$launcher" save-config "$root"
done
export SB_APP='maven|.|Alpha'
for action in run debug; do
  result=$(sh "$launcher" "$action" "$root" --from-dialog)
  for value in springAlpha buildAlpha -Dtest=Alpha --config=Alpha cwdAlpha; do
    case "$result" in *Beta*) exit 1 ;; *"$value"*) ;; *) echo "Missing $value"; exit 1 ;; esac
  done
done
result=$(sh "$launcher" run "$root")
case "$result" in *--config=Beta*) ;; *) exit 1 ;; esac
