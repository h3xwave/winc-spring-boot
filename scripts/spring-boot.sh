#!/bin/sh
set -eu

ACTION="${1:-}"
PROJECT_ROOT="${2:-}"
FROM_DIALOG=0
if [ "${3:-}" = "--from-dialog" ]; then
  FROM_DIALOG=1
fi

fail() {
  printf '[Spring Boot] %s\n' "$1" >&2
  exit "${2:-1}"
}

[ -n "$ACTION" ] || fail "Missing action." 2
[ -n "$PROJECT_ROOT" ] && [ -d "$PROJECT_ROOT" ] || fail "Invalid project root: $PROJECT_ROOT" 2
PROJECT_ROOT=$(cd "$PROJECT_ROOT" && pwd -P)

STORE_DIR="${XDG_STATE_HOME:-$HOME/.local/state}/winc-plugins"
STORE_FILE="$STORE_DIR/spring-boot-projects.tsv"
TAB=$(printf '\t')

load_saved_default_app() {
  SAVED_DEFAULT_APP=""
  [ -f "$STORE_FILE" ] || return 0
  while IFS="$TAB" read -r root key val _; do
    if [ "$root" = "$PROJECT_ROOT" ] && [ "$key" = "__default_app__" ]; then
      SAVED_DEFAULT_APP="$val"
    fi
  done < "$STORE_FILE"
}

load_saved_app() {
  _target_key="$1"
  SAVED_PROFILES=""
  SAVED_BUILD_PROFILES=""
  SAVED_JVM_ARGS=""
  SAVED_APP_ARGS=""
  SAVED_WORK_DIR=""
  [ -f "$STORE_FILE" ] || return 0
  _found=0
  while IFS="$TAB" read -r root key profiles build_profiles jvm_args app_args work_dir; do
    if [ "$root" = "$PROJECT_ROOT" ] && [ "$key" = "$_target_key" ]; then
      SAVED_PROFILES="$profiles"
      SAVED_BUILD_PROFILES="$build_profiles"
      SAVED_JVM_ARGS="$jvm_args"
      SAVED_APP_ARGS="$app_args"
      SAVED_WORK_DIR="$work_dir"
      _found=1
    fi
  done < "$STORE_FILE"
  if [ "$_found" = "0" ] && [ "$_target_key" != "_default" ]; then
    while IFS="$TAB" read -r root key profiles build_profiles jvm_args app_args work_dir; do
      if [ "$root" = "$PROJECT_ROOT" ] && [ "$key" = "_default" ]; then
        SAVED_PROFILES="$profiles"
        SAVED_BUILD_PROFILES="$build_profiles"
        SAVED_JVM_ARGS="$jvm_args"
        SAVED_APP_ARGS="$app_args"
        SAVED_WORK_DIR="$work_dir"
      fi
    done < "$STORE_FILE"
  fi
}

save_cfg() {
  _app="${1:-}"
  _profiles="${2:-}"
  _build_profiles="${3:-}"
  _jvm_args="${4:-}"
  _app_args="${5:-}"
  _work_dir="${6:-}"
  _app_key="${_app:-_default}"
  mkdir -p "$STORE_DIR"
  TMP="$STORE_FILE.tmp.$$"
  : > "$TMP"
  if [ -f "$STORE_FILE" ]; then
    while IFS= read -r raw_line; do
      _r=$(printf '%s' "$raw_line" | cut -f1)
      _k=$(printf '%s' "$raw_line" | cut -f2)
      if [ "$_r" = "$PROJECT_ROOT" ]; then
        if [ -n "$_app" ] && [ "$_k" = "__default_app__" ]; then continue; fi
        if [ "$_k" = "$_app_key" ]; then continue; fi
      fi
      printf '%s\n' "$raw_line" >> "$TMP"
    done < "$STORE_FILE"
  fi
  if [ -n "$_app" ]; then
    printf '%s\t__default_app__\t%s\n' "$PROJECT_ROOT" "$_app" >> "$TMP"
  fi
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
    "$PROJECT_ROOT" "$_app_key" "$_profiles" "$_build_profiles" "$_jvm_args" "$_app_args" "$_work_dir" >> "$TMP"
  mv "$TMP" "$STORE_FILE"
}

format_label() {
  _rel="$1"
  _fqcn="$2"
  case "$_fqcn" in
    *.*) _pkg="${_fqcn%.*}"; _cls="${_fqcn##*.}" ;;
    *) _pkg=""; _cls="$_fqcn" ;;
  esac
  if [ "$_rel" = "." ]; then
    if [ -n "$_pkg" ]; then printf '%s (%s)' "$_cls" "$_pkg"; else printf '%s' "$_cls"; fi
  else
    if [ -n "$_pkg" ]; then printf '%s — %s (%s)' "$_rel" "$_cls" "$_pkg"; else printf '%s — %s' "$_rel" "$_cls"; fi
  fi
}

find_module_info() {
  _file="$1"
  _dir=$(dirname "$_file")
  _tool=""
  _mod=""
  while :; do
    if [ -f "$_dir/pom.xml" ]; then
      _tool="maven"
      _mod="$_dir"
      break
    elif [ -f "$_dir/build.gradle" ] || [ -f "$_dir/build.gradle.kts" ]; then
      _tool="gradle"
      _mod="$_dir"
      break
    fi
    [ "$_dir" = "$PROJECT_ROOT" ] && break
    _parent=$(dirname "$_dir")
    [ "$_parent" = "$_dir" ] && break
    _dir="$_parent"
  done
  if [ -z "$_tool" ]; then
    if [ -f "$PROJECT_ROOT/pom.xml" ]; then
      _tool="maven"; _mod="$PROJECT_ROOT"
    elif [ -f "$PROJECT_ROOT/build.gradle" ] || [ -f "$PROJECT_ROOT/build.gradle.kts" ] || [ -f "$PROJECT_ROOT/settings.gradle" ] || [ -f "$PROJECT_ROOT/settings.gradle.kts" ]; then
      _tool="gradle"; _mod="$PROJECT_ROOT"
    else
      return 1
    fi
  fi
  if [ "$_mod" = "$PROJECT_ROOT" ]; then
    _rel="."
  else
    _rel="${_mod#"$PROJECT_ROOT"/}"
  fi
  printf '%s|%s\n' "$_tool" "$_rel"
}

parse_entry() {
  _file="$1"
  _req_spring="$2"
  [ -f "$_file" ] || return 1
  if [ "$_req_spring" = "1" ]; then
    grep -q '@SpringBootApplication' "$_file" || return 1
  fi
  case "$_file" in
    *.java) grep -Eq 'static[[:space:]]+void[[:space:]]+main[[:space:]]*\(' "$_file" || return 1 ;;
    *.kt) grep -Eq 'fun[[:space:]]+main[[:space:]]*\(' "$_file" || return 1 ;;
    *) return 1 ;;
  esac
  _mod_info=$(find_module_info "$_file") || return 1
  _pkg=$(sed -n 's/^[[:space:]]*package[[:space:]]\{1,\}\([A-Za-z_][A-Za-z0-9_.]*\).*/\1/p' "$_file" | head -n 1)
  _base=$(basename "$_file")
  _stem="${_base%.*}"
  case "$_file" in
    *.kt)
      if grep -q 'companion[[:space:]]*object' "$_file"; then
        _cls="$_stem"
      else
        _cls="${_stem}Kt"
      fi
      ;;
    *)
      _cls="$_stem"
      ;;
  esac
  _fqcn="$_cls"
  [ -n "$_pkg" ] && _fqcn="${_pkg}.${_cls}"
  _rel="${_mod_info#*|}"
  _label=$(format_label "$_rel" "$_fqcn")
  printf '%s|%s\t%s\n' "$_mod_info" "$_fqcn" "$_label"
}

discover_pom_apps() {
  _pom="$1"
  _dir=$(dirname "$_pom")
  if [ "$_dir" = "$PROJECT_ROOT" ]; then _rel="."; else _rel="${_dir#"$PROJECT_ROOT"/}"; fi
  awk '
    BEGIN { in_plugin=0; is_sb=0; comment=0 }
    {
      line = $0
      while (1) {
        if (comment) {
          i = index(line, "-->")
          if (i == 0) { line = ""; break }
          line = substr(line, i + 3); comment = 0
        } else {
          i = index(line, "<!--")
          if (i == 0) break
          j = index(substr(line, i + 4), "-->")
          if (j > 0) {
            line = substr(line, 1, i - 1) substr(line, i + 3 + j + 3)
          } else {
            line = substr(line, 1, i - 1); comment = 1; break
          }
        }
      }
      if (line ~ /<plugin([[:space:]>])/) { in_plugin=1; is_sb=0 }
      if (in_plugin && line ~ /<artifactId>[[:space:]]*spring-boot-maven-plugin[[:space:]]*<\/artifactId>/) { is_sb=1 }
      if (in_plugin && is_sb && match(line, /<mainClass>[[:space:]]*[A-Za-z_][A-Za-z0-9_.]*[[:space:]]*<\/mainClass>/)) {
        v = substr(line, RSTART, RLENGTH)
        gsub(/<\/?mainClass>/, "", v)
        gsub(/[[:space:]]/, "", v)
        print v
      }
      if (match(line, /<start-class>[[:space:]]*[A-Za-z_][A-Za-z0-9_.]*[[:space:]]*<\/start-class>/)) {
        v = substr(line, RSTART, RLENGTH)
        gsub(/<\/?start-class>/, "", v)
        gsub(/[[:space:]]/, "", v)
        print v
      }
      if (line ~ /<\/plugin>/) { in_plugin=0; is_sb=0 }
    }
  ' "$_pom" | while IFS= read -r cls; do
    [ -n "$cls" ] || continue
    _label=$(format_label "$_rel" "$cls")
    printf 'maven|%s|%s\t%s\n' "$_rel" "$cls" "$_label"
  done
}

discover_gradle_apps() {
  _gf="$1"
  _dir=$(dirname "$_gf")
  if [ "$_dir" = "$PROJECT_ROOT" ]; then _rel="."; else _rel="${_dir#"$PROJECT_ROOT"/}"; fi
  awk '
    BEGIN { in_sb=0; depth=0 }
    /^[[:space:]]*\/\// { next }
    {
      if (!in_sb && $0 ~ /springBoot[[:space:]]*\{/) { in_sb=1; depth=0 }
      if (in_sb) {
        if (match($0, /mainClass(\.set)?[[:space:]]*[=(][[:space:]]*["'\''][A-Za-z_][A-Za-z0-9_.]*["'\'']/)) {
          s = substr($0, RSTART, RLENGTH)
          sub(/^[^"'\'']*["'\'']/, "", s)
          sub(/["'\''].*$/, "", s)
          print s
        }
        tmp = $0; n_open = gsub(/\{/, "{", tmp)
        tmp = $0; n_close = gsub(/\}/, "}", tmp)
        depth += n_open - n_close
        if (depth <= 0) in_sb=0
      }
    }
  ' "$_gf" | while IFS= read -r cls; do
    [ -n "$cls" ] || continue
    _label=$(format_label "$_rel" "$cls")
    printf 'gradle|%s|%s\t%s\n' "$_rel" "$cls" "$_label"
  done
}

discover_apps() {
  {
    find "$PROJECT_ROOT" \
      \( -name .git -o -name .idea -o -name .vscode -o -name .winc -o -name .gradle -o -name .mvn -o -name target -o -name build -o -name out -o -name dist -o -name node_modules \) -prune \
      -o -type f \( -name '*.java' -o -name '*.kt' -o -name 'pom.xml' -o -name 'build.gradle' -o -name 'build.gradle.kts' \) -print | while IFS= read -r f; do
        case "$f" in
          */src/test/*) continue ;;
          */pom.xml) discover_pom_apps "$f" || true ;;
          */build.gradle|*/build.gradle.kts) discover_gradle_apps "$f" || true ;;
          *.java|*.kt) parse_entry "$f" 1 || true ;;
        esac
      done
  } | awk -F '\t' '!seen[$1]++' | sort
}

resolve_java() {
  if [ -n "${SB_JAVA_HOME:-}" ]; then
    [ -x "$SB_JAVA_HOME/bin/java" ] && { printf '%s\n' "$SB_JAVA_HOME/bin/java"; return 0; }
    fail "JAVA_HOME invalid: $SB_JAVA_HOME/bin/java" 2
  elif [ -n "${JAVA_HOME:-}" ] && [ -x "$JAVA_HOME/bin/java" ]; then
    printf '%s\n' "$JAVA_HOME/bin/java"; return 0
  fi
  command -v java || fail "java not found in PATH." 2
}

resolve_maven() {
  if [ "${SB_USE_WRAPPER:-true}" = "true" ] && [ -f "$PROJECT_ROOT/mvnw" ]; then
    if [ -x "$PROJECT_ROOT/mvnw" ]; then printf '%s\n' "$PROJECT_ROOT/mvnw"; else printf 'sh %s\n' "$PROJECT_ROOT/mvnw"; fi
    return 0
  fi
  _pref="${SB_MAVEN_CMD:-auto}"
  if [ "$_pref" = "mvnd" ] || [ "$_pref" = "auto" ]; then
    if command -v mvnd >/dev/null 2>&1; then command -v mvnd; return 0; fi
    [ "$_pref" = "mvnd" ] && fail "mvnd not found in PATH." 2
  fi
  command -v mvn || fail "mvn not found in PATH." 2
}

resolve_gradle() {
  if [ "${SB_USE_WRAPPER:-true}" = "true" ] && [ -f "$PROJECT_ROOT/gradlew" ]; then
    printf '%s\n' "$PROJECT_ROOT/gradlew"; return 0
  fi
  command -v gradle || fail "gradle not found in PATH." 2
}

find_app_for_file() {
  _apps="$1"
  _file="$2"
  [ -n "$_file" ] || return 1
  _best=""
  _best_len=-1
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    _spec=$(printf '%s' "$line" | cut -f1)
    _rel=$(printf '%s' "$_spec" | cut -d'|' -f2)
    [ "$_rel" = "." ] && continue
    _prefix="$PROJECT_ROOT/$_rel/"
    case "$_file" in
      "$_prefix"*)
        _len=${#_prefix}
        if [ "$_len" -gt "$_best_len" ]; then
          _best="$_spec"
          _best_len="$_len"
        fi
        ;;
    esac
  done <<EOF
$_apps
EOF
  [ -n "$_best" ] && printf '%s\n' "$_best" && return 0
  return 1
}

if [ "$ACTION" = "discover" ]; then
  discover_apps
  exit 0
fi

if [ "$ACTION" = "save-config" ]; then
  save_cfg "${SB_APP:-}" "${SB_PROFILES:-}" "${SB_BUILD_PROFILES:-}" "${SB_JVM_ARGS:-}" "${SB_APP_ARGS:-}" "${SB_WORK_DIR:-}"
  printf 'Saved Spring Boot config: %s\n' "${SB_APP:-auto}"
  exit 0
fi

TARGET_SPEC=""
if [ "$ACTION" = "run-file" ] || [ "$ACTION" = "debug-file" ]; then
  [ -n "${SB_FILE:-}" ] || fail "SB_FILE is empty." 2
  LINE=$(parse_entry "$SB_FILE" 0) || fail "Not a runnable Java/Kotlin main class: $SB_FILE" 2
  TARGET_SPEC=$(printf '%s\n' "$LINE" | cut -f1)
elif [ "$FROM_DIALOG" = "1" ] || [ -n "${SB_APP:-}" ]; then
  TARGET_SPEC="${SB_APP:-}"
  if [ -z "$TARGET_SPEC" ]; then
    APPS=$(discover_apps)
    COUNT=$(printf '%s\n' "$APPS" | sed '/^$/d' | wc -l | tr -d ' ')
    if [ "$COUNT" -eq 0 ]; then
      fail "No Spring Boot entry point found in $PROJECT_ROOT." 2
    elif [ "$COUNT" -eq 1 ]; then
      TARGET_SPEC=$(printf '%s\n' "$APPS" | cut -f1)
    else
      TARGET_SPEC=$(find_app_for_file "$APPS" "${SB_FILE:-}" || true)
      [ -n "$TARGET_SPEC" ] || fail "Multiple Spring Boot entry points found. Choose one in Spring Boot Config." 2
    fi
  fi
else
  APPS=$(discover_apps)
  TARGET_SPEC=$(find_app_for_file "$APPS" "${SB_FILE:-}" || true)
  if [ -z "$TARGET_SPEC" ]; then
    load_saved_default_app
    TARGET_SPEC="$SAVED_DEFAULT_APP"
  fi
  if [ -z "$TARGET_SPEC" ]; then
    COUNT=$(printf '%s\n' "$APPS" | sed '/^$/d' | wc -l | tr -d ' ')
    if [ "$COUNT" -eq 0 ]; then
      fail "No Spring Boot entry point found in $PROJECT_ROOT." 2
    elif [ "$COUNT" -eq 1 ]; then
      TARGET_SPEC=$(printf '%s\n' "$APPS" | cut -f1)
    else
      fail "Multiple Spring Boot entry points found. Open a file inside the target module or choose one in Spring Boot Config." 2
    fi
  fi
fi

if [ "$FROM_DIALOG" = "1" ]; then
  save_cfg "${SB_APP:-$TARGET_SPEC}" "${SB_PROFILES:-}" "${SB_BUILD_PROFILES:-}" "${SB_JVM_ARGS:-}" "${SB_APP_ARGS:-}" "${SB_WORK_DIR:-}"
  PROFILES="${SB_PROFILES:-}"
  BUILD_PROFILES="${SB_BUILD_PROFILES:-}"
  JVM_ARGS="${SB_JVM_ARGS:-}"
  APP_ARGS="${SB_APP_ARGS:-}"
  WORK_DIR_CFG="${SB_WORK_DIR:-}"
else
  load_saved_app "$TARGET_SPEC"
  PROFILES="${SB_PROFILES:-$SAVED_PROFILES}"
  BUILD_PROFILES="${SB_BUILD_PROFILES:-$SAVED_BUILD_PROFILES}"
  JVM_ARGS="${SB_JVM_ARGS:-$SAVED_JVM_ARGS}"
  APP_ARGS="${SB_APP_ARGS:-$SAVED_APP_ARGS}"
  WORK_DIR_CFG="${SB_WORK_DIR:-$SAVED_WORK_DIR}"
fi

OLD_IFS=$IFS
IFS='|'
set -- $TARGET_SPEC
IFS=$OLD_IFS
[ "$#" -eq 3 ] || fail "Invalid app descriptor: $TARGET_SPEC" 2
BUILD_TOOL="$1"
MODULE_REL="$2"
FQCN="$3"

if [ "$MODULE_REL" = "." ]; then
  MODULE_DIR="$PROJECT_ROOT"
else
  MODULE_DIR="$PROJECT_ROOT/$MODULE_REL"
fi
[ -d "$MODULE_DIR" ] || fail "Module directory not found: $MODULE_DIR" 2

if [ -n "$WORK_DIR_CFG" ]; then
  case "$WORK_DIR_CFG" in
    /*) RUN_WORK_DIR="$WORK_DIR_CFG" ;;
    *) RUN_WORK_DIR="$PROJECT_ROOT/$WORK_DIR_CFG" ;;
  esac
else
  RUN_WORK_DIR="$MODULE_DIR"
fi
[ -d "$RUN_WORK_DIR" ] || fail "Working directory not found: $RUN_WORK_DIR" 2

IS_DEBUG=0
if [ "$ACTION" = "debug" ] || [ "$ACTION" = "debug-file" ]; then
  IS_DEBUG=1
fi
DEBUG_PORT="${SB_DEBUG_PORT:-5005}"
SUSPEND="n"
[ "${SB_DEBUG_SUSPEND:-false}" = "true" ] && SUSPEND="y"
JDWP_ARG="-agentlib:jdwp=transport=dt_socket,server=y,suspend=$SUSPEND,address=127.0.0.1:$DEBUG_PORT"

printf '[Spring Boot] %s | module: %s | main: %s' "$BUILD_TOOL" "$MODULE_REL" "$FQCN"
[ -n "$PROFILES" ] && printf ' | profile: %s' "$PROFILES"
[ "$IS_DEBUG" = "1" ] && printf ' | debug: 127.0.0.1:%s (suspend=%s)' "$DEBUG_PORT" "$SUSPEND"
printf '\n'

if [ "$ACTION" = "compile-reload" ]; then
  cd "$PROJECT_ROOT"
  if [ "$BUILD_TOOL" = "maven" ]; then
    MVN=$(resolve_maven)
    set --
    [ "$MODULE_REL" != "." ] && set -- -pl "$MODULE_REL" -am
    set -- "$@" compile -DskipTests
    [ -n "$BUILD_PROFILES" ] && set -- "$@" "-P$BUILD_PROFILES"
    $MVN "$@"
    printf 'Incremental compile finished: %s\n' "$MODULE_REL"
  else
    GRADLE=$(resolve_gradle)
    if [ "$MODULE_REL" = "." ]; then
      TASK="classes"
    else
      TASK=":$(printf '%s' "$MODULE_REL" | tr '/' ':'):classes"
    fi
    "$GRADLE" "$TASK"
    printf 'Gradle compile finished: %s\n' "$TASK"
  fi
  exit 0
fi

if [ "$BUILD_TOOL" = "maven" ]; then
  if [ "${SB_LAUNCH_MODE:-direct}" = "buildTool" ] && [ "$ACTION" != "reuse" ]; then
    MVN=$(resolve_maven)
    cd "$RUN_WORK_DIR"
    set -- spring-boot:run -DskipTests "-Dspring-boot.run.main-class=$FQCN"
    [ -n "$PROFILES" ] && set -- "$@" "-Dspring-boot.run.profiles=$PROFILES"
    ALL_JVM=""
    [ "$IS_DEBUG" = "1" ] && ALL_JVM="$JDWP_ARG"
    [ -n "$JVM_ARGS" ] && ALL_JVM="${ALL_JVM:+$ALL_JVM }$JVM_ARGS"
    [ -n "$ALL_JVM" ] && set -- "$@" "-Dspring-boot.run.jvmArguments=$ALL_JVM"
    [ -n "$APP_ARGS" ] && set -- "$@" "-Dspring-boot.run.arguments=$APP_ARGS"
    [ -n "$BUILD_PROFILES" ] && set -- "$@" "-P$BUILD_PROFILES"
    exec $MVN "$@"
  fi

  JAVA=$(resolve_java)
  CP_FILE="$MODULE_DIR/target/winc-spring-boot-cp.txt"
  SYS_CP_FILE="$MODULE_DIR/target/winc-spring-boot-sys-cp.txt"
  CLASSES_DIR="$MODULE_DIR/target/classes"
  HAS_SYSTEM_SCOPE=0
  if find "$PROJECT_ROOT" \( -name .git -o -name target -o -name build -o -name node_modules -o -name .idea -o -name .vscode -o -name .winc -o -name out -o -name dist \) -prune -o -name pom.xml -type f -print | xargs grep -Eq '<scope>[[:space:]]*system[[:space:]]*</scope>' 2>/dev/null; then
    HAS_SYSTEM_SCOPE=1
  fi
  if [ "$ACTION" != "reuse" ]; then
    MVN=$(resolve_maven)
    NEED_CP=0
    if [ ! -f "$CP_FILE" ] || find "$PROJECT_ROOT" \( -name .git -o -name target -o -name build -o -name node_modules -o -name .idea -o -name .vscode -o -name .winc -o -name out -o -name dist \) -prune -o -name pom.xml -newer "$CP_FILE" -print | grep -q .; then
      NEED_CP=1
    fi
    NEED_SYS_CP=0
    if [ "$HAS_SYSTEM_SCOPE" = "1" ]; then
      if [ ! -f "$SYS_CP_FILE" ] || find "$PROJECT_ROOT" \( -name .git -o -name target -o -name build -o -name node_modules -o -name .idea -o -name .vscode -o -name .winc -o -name out -o -name dist \) -prune -o -name pom.xml -newer "$SYS_CP_FILE" -print | grep -q .; then
        NEED_SYS_CP=1
      fi
    fi
    cd "$PROJECT_ROOT"
    set --
    [ "$MODULE_REL" != "." ] && set -- -pl "$MODULE_REL" -am
    set -- "$@" compile
    if [ "$NEED_CP" = "1" ]; then
      set -- "$@" \
        org.apache.maven.plugins:maven-dependency-plugin:build-classpath \
        -DincludeScope=runtime \
        -Dmdep.outputFile=target/winc-spring-boot-cp.txt \
        -Dmdep.regenerateFile=true \
        -DoutputEncoding=UTF-8
    fi
    [ -n "$BUILD_PROFILES" ] && set -- "$@" "-P$BUILD_PROFILES"
    $MVN "$@"
    if [ "$NEED_SYS_CP" = "1" ]; then
      set --
      [ "$MODULE_REL" != "." ] && set -- -pl "$MODULE_REL" -am
      set -- "$@" compile \
        org.apache.maven.plugins:maven-dependency-plugin:build-classpath \
        -DincludeScope=system \
        -Dmdep.outputFile=target/winc-spring-boot-sys-cp.txt \
        -Dmdep.regenerateFile=true \
        -DoutputEncoding=UTF-8
      [ -n "$BUILD_PROFILES" ] && set -- "$@" "-P$BUILD_PROFILES"
      $MVN "$@"
    fi
  fi

  [ -f "$CP_FILE" ] || fail "Classpath file not found: $CP_FILE. Run without Fast Restart first." 2
  if [ "$HAS_SYSTEM_SCOPE" = "1" ] && [ "$ACTION" = "reuse" ] && [ ! -f "$SYS_CP_FILE" ]; then
    fail "System-scope dependency classpath file not found: $SYS_CP_FILE. Run without Fast Restart first." 2
  fi
  DEPS=$(tr -d '\r\n' < "$CP_FILE")
  SYS_DEPS=""
  [ -f "$SYS_CP_FILE" ] && SYS_DEPS=$(tr -d '\r\n' < "$SYS_CP_FILE")
  CLASSPATH="$CLASSES_DIR"
  [ -n "$DEPS" ] && CLASSPATH="$CLASSPATH:$DEPS"
  [ -n "$SYS_DEPS" ] && CLASSPATH="$CLASSPATH:$SYS_DEPS"
  export CLASSPATH
  [ -n "$PROFILES" ] && export SPRING_PROFILES_ACTIVE="$PROFILES"
  cd "$RUN_WORK_DIR"
  set --
  [ "$IS_DEBUG" = "1" ] && set -- "$@" "$JDWP_ARG"
  # Build argv in this shell: quoted text is data, never shell code or a glob.
  for kind in JVM application; do
    if [ "$kind" = JVM ]; then
      text=$JVM_ARGS
    else
      set -- "$@" "$FQCN"
      text=$APP_ARGS
    fi
    word='' quote='' started=0
    while [ -n "$text" ]; do
      rest=${text#?}
      ch=${text%"$rest"}
      text=$rest
      if [ "$ch" = '\' ] && [ "$quote" != "'" ]; then
        case "$text" in
          '\'*|'"'*) ch=${text%"${text#?}"}; text=${text#?} ;;
          "'"*|[[:space:]]*)
            if [ -z "$quote" ]; then ch=${text%"${text#?}"}; text=${text#?}; fi ;;
        esac
      elif [ -n "$quote" ]; then
        if [ "$ch" = "$quote" ]; then quote=''; continue; fi
      else
        case "$ch" in
          "'"|'"') quote=$ch; started=1; continue ;;
          [[:space:]])
            if [ "$started" = 1 ]; then set -- "$@" "$word"; word=''; started=0; fi
            continue ;;
        esac
      fi
      word=$word$ch
      started=1
    done
    [ -z "$quote" ] || fail "Unclosed quote in $kind arguments." 2
    [ "$started" = 0 ] || set -- "$@" "$word"
  done
  exec "$JAVA" "$@"
else
  GRADLE=$(resolve_gradle)
  cd "$PROJECT_ROOT"
  if [ "$MODULE_REL" = "." ]; then
    TASK="bootRun"
  else
    TASK=":$(printf '%s' "$MODULE_REL" | tr '/' ':'):bootRun"
  fi
  [ -n "$PROFILES" ] && export SPRING_PROFILES_ACTIVE="$PROFILES"
  set -- "$TASK"
  [ -n "$APP_ARGS" ] && set -- "$@" "--args=$APP_ARGS"
  if [ "$IS_DEBUG" = "1" ] || [ -n "$JVM_ARGS" ] || [ -n "$WORK_DIR_CFG" ]; then
    INIT_SCRIPT=$(mktemp "${TMPDIR:-/tmp}/winc-sb-XXXXXX.gradle")
    trap 'rm -f "$INIT_SCRIPT"' EXIT INT TERM
    {
      printf "allprojects { tasks.matching { it.name == 'bootRun' }.configureEach {\n"
      if [ "$IS_DEBUG" = "1" ] || [ -n "$JVM_ARGS" ]; then
        printf "  jvmArgs("
        FIRST=1
        if [ "$IS_DEBUG" = "1" ]; then
          printf "'%s'" "$JDWP_ARG"
          FIRST=0
        fi
        if [ -n "$JVM_ARGS" ]; then
          set -f
          for a in $JVM_ARGS; do
            [ "$FIRST" = "0" ] && printf ', '
            printf "'%s'" "$a"
            FIRST=0
          done
          set +f
        fi
        printf ")\n"
      fi
      if [ -n "$WORK_DIR_CFG" ]; then
        printf "  workingDir = file('%s')\n" "$RUN_WORK_DIR"
      fi
      printf "} }\n"
    } > "$INIT_SCRIPT"
    set -- "$@" --init-script "$INIT_SCRIPT"
  fi
  "$GRADLE" "$@"
fi
