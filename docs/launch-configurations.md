# Named launch configurations / 命名启动方案

An `app` identifies a module and main class. Several named configurations may
refer to it, without repeating the Java entry point. The existing
`.winc/spring-boot-go.json` is the source of truth and is still format version 1.
Projects without named configurations keep the original app choices, source
selection, and command-line `--app` behavior.

## Winc usage / Winc 用法

- **Configure / 配置**: pick a saved configuration or an original application,
  then **Run / 启动** or **Debug / 调试**. Added JVM options apply to this launch
  only. **More options / 更多选项** summarizes the selection without displaying
  JVM arguments, program arguments, or environment values. If the chooser
  is blank, it labels a configured default or the only app. In a multi-app
  project without a default, it shows separate app summaries instead of
  guessing. More options reads the saved configuration and does not save
  open files. Run and Debug still require a selection in the chooser.
- **Edit configuration / 编辑配置** opens the existing project file in Winc.
  If it doesn't exist, it discovers the apps and creates a scaffold whose
  `jvmArgs`, `profiles` (Spring Active Profiles), and `args` are visible as
  `null`. Existing files aren't automatically migrated.
- **Complete configuration fields / 补齐配置字段**: with the original
  `.winc/spring-boot-go.json` open, reopen Configure and click this action.
  It adds only missing `null` keys to saved app entries; existing values and
  named configurations stay unchanged. If the editor buffer differs from disk,
  it asks you to save or reload first. If Winc still shows the old contents after
  a successful completion, reload the file before editing. `null` leaves the
  option unset, while an existing empty array stays an empty array.
- **Spring Boot: Manage launch configurations / Spring Boot：管理启动方案**
  is in the command palette and project context menu. Select a source entry:
  **New** starts from the app's defaults; **Duplicate** copies a named
  configuration and its explicit overrides. Type a name for either operation.
  **Set default** uses the selected named configuration for direct Run/Debug
  when no other app is inferred (or when the inferred app matches).
  The Configure picker remembers its last choice in Winc; picking a source in
  Manage does not change it. A saved default
  never silently replaces an explicit selection or launches a different module
  when the current source points to another one.
- Toolbar **Stop** lists live instances, even after a configuration is renamed
  or removed, and stops only the selected instance. Same-command concurrency
  uses the Configure dialog; direct toolbar startup still uses the existing
  integrated-terminal behavior.

## Example / 示例

Merge the two new keys into the existing configuration; do not overwrite other
applications or the Maven settings section.

```json
{
  "version": 1,
  "defaultApp": "admin",
  "defaultLaunch": "admin-local",
  "apps": [
    {
      "id": "admin",
      "label": "Admin",
      "module": "admin-service",
      "mainClass": "example.admin.AdminApplication",
      "args": []
    }
  ],
  "launchConfigurations": [
    {
      "id": "admin-local",
      "name": "Admin · 本地开发",
      "app": "admin",
      "javaHome": "../jdks/jdk-21",
      "workingDirectory": "admin-service",
      "jvmArgs": ["-Xmx1g", "-Dlabel=local development"],
      "args": ["--server.port=8081"],
      "springProfiles": ["local"],
      "envFile": ".env.local",
      "debugPort": 5005,
      "debugSuspend": false,
      "beforeLaunch": "build",
      "instancePolicy": "restart"
    },
    {
      "id": "admin-replay",
      "name": "Admin · 回放",
      "app": "admin",
      "jvmArgs": ["-Xmx2g"],
      "args": ["--server.port=8082"],
      "springProfiles": ["replay"],
      "debugPort": 5006,
      "debugSuspend": true,
      "instancePolicy": "single"
    }
  ]
}
```

- VM options (`jvmArgs`) are passed to Java before the entry point. Program
  arguments (`args`) go after the entry point. Use one JSON array item per
  argument, including arguments containing spaces.
- `springProfiles` configures Spring at runtime (replaces app `profiles`);
  `mavenProfiles` selects Maven build profiles, not Spring profiles.
  `envFile` and `env` configure the app process, not the build. Keep sensitive
  values in a local ignored file. An omitted value inherits the app default;
  explicit empty arrays or an empty object clear the corresponding app
  defaults. An explicit empty JAVA_HOME override allows system Java resolution.
- A named `debugPort` and `debugSuspend` override the app/Winc fallback; explicit
  CLI `--port` and `--suspend` take precedence. Normal Run does not add JDWP.
  Debug launches a VM for an external debugger via loopback JDWP; it is not
  Winc source-level Java debugging.
- `beforeLaunch: "build"` (default) uses the normal build. For Maven,
  `"reuse"` only starts with an existing validated build and never silently
  rebuilds or uses stale output. Temporarily choose `"build"` to refresh it.
  There is no arbitrary pre-launch shell action.
- `instancePolicy: "restart"` (default) replaces the prior managed instance of
  the same configuration; `"single"` refuses a second start and keeps the
  first; `"parallel"` creates independently stoppable instances. These rules
  apply to **Configure → Run / Debug** or separate CLI processes with
  `--managed`. Direct toolbar commands may first replace their existing Winc
  terminal before the launcher sees the new request; use Configure for
  `single` or `parallel`. Configure distinct runtime/Debug ports. Build outputs
  are shared: do not simultaneously build divergent JDK/Maven profiles into the
  same output folders. The usual Winc background time limit still applies.

CLI equivalents: `configurations --root .`, `run --root . --configuration
launch:admin-local`, `debug --root . --configuration launch:admin-replay`.
The chooser also returns `app:<id>` for the unmodified app entry. Names are
display labels; stable IDs are used for defaults, selection and running sessions.
