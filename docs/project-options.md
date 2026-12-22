# Project setup and launch options

Run from the workspace root:

    winc-spring-boot-go doctor --root .
    winc-spring-boot-go init --root .

`doctor` reports the running executable, the launcher found on PATH, project configuration, selected tool paths, JDK compiler and invalid env files. It does not run a build, download tools, execute a wrapper, or print application environment values. Pass `--app ID` for a single app. `init` discovers Maven/Gradle mains and creates `.winc/spring-boot-go.json` only when absent. An ambiguous project gets no automatic default.

Example configuration (paths relative to the workspace or an absolute JDK installation):

```json
{
  "version": 1,
  "defaultApp": "admin",
  "javaHome": "../jdks/jdk-17",
  "maven": {
    "offline": true,
    "dependencyPluginVersion": "3.7.0",
    "helpPluginVersion": "3.4.1"
  },
  "apps": [
    {
      "id": "admin", "module": "ruoyi-admin", "mainClass": "example.Admin",
      "javaHome": "../jdks/jdk-21", "debugPort": 5105,
      "envFile": ".env.local", "env": {"APP_MODE": "development"}
    }
  ]
}
```

- App JDK overrides project JDK, then inherited JAVA_HOME/PATH. The selected Java runs the Maven bootstrap/application; wrappers and Gradle receive JAVA_HOME. An explicit Maven compiler toolchain or Gradle daemon/toolchain setting in the build can select another compiler. The launcher targets JDK 17+; this option does not certify JDK 8 compatibility.
- Runtime environment: inherited environment, then workspace-relative envFile, then app env. A nonempty `profiles` setting explicitly supplies SPRING_PROFILES_ACTIVE. Use `NAME=value`, full-line comments and optional matching single/double quotes. Values are literal; no expansion, command execution or multiline values. Add `.env.local` to your project's .gitignore; don't put secrets in committed JSON. These variables are applied only to the application, not as Maven/Gradle build environment. For Gradle they are passed privately to its JavaExec task; only run trusted builds.
- Debug chooses explicit CLI `--port`, then app `debugPort`, then the Winc port setting (or 5005). The availability check binds only to 127.0.0.1, does not kill any process and is not a reservation. HTTP application ports are not inferred.
- Maven overrides pin the **plugin** versions that resolve the effective model and runtime classpath. Offline mode also requires all artifacts in the local repository. No silent fallback or downloading in offline mode. A Maven Wrapper bootstrap may still require its distribution to be available locally.
- The configuration accepts a UTF-8 BOM. Windows Java classpath argument files use the system ANSI code page; paths not representable there produce a diagnostic rather than a substituted filename.
