# Spring Boot Plugin for Winc

[中文说明](README.zh-CN.md) · English

A universal declarative Winc v1 plugin (`h3xwave.spring-boot`) for discovering and running Spring Boot applications in Maven and Gradle (including multi-module) projects.

## Features

- **Multi-app auto-discovery**: Scans `@SpringBootApplication` classes with `main` methods, `spring-boot-maven-plugin` `<mainClass>` / `<start-class>` declarations in `pom.xml`, and `springBoot.mainClass` in `build.gradle(.kts)`.
- **Module-aware launch & per-app config**: Clicking toolbar `Run` / `Debug` automatically picks the app for the active file's module; the **Spring Boot Config** dialog lets you switch apps and remembers profiles, JVM args, program args, and optional working directory independently per app.
- **Direct launch mode (default for Maven)**: Runs `compile` with `-pl <module> -am`, exports the runtime (and `system`, when present) classpath only when `pom.xml` changes, and launches `java` directly (using `@argfile` automatically when the Windows classpath is long).
- **Build tool mode**: Optional `mvn spring-boot:run` mode for Maven; Gradle uses `bootRun` with a bundled init script that reads JVM/JDWP args and the optional working directory from the environment.
- **JDWP debug launch**: Starts with `-agentlib:jdwp=transport=dt_socket,server=y,suspend=n|y,address=127.0.0.1:<port>` for attaching IDEA / VS Code Remote JVM Debug or `jdb`.
- **Fast restart & DevTools reload**: Maven direct mode and Gradle can reuse existing outputs. Background incremental compilation is also available. Gradle restart runs only the selected `bootRun` task in the main build, skipping compilation, resources, dependency jars and custom prerequisite/finalizer tasks. Run normally first and after changes. Gradle still configures the build and resolves dependencies; build logic, included builds and actions inside `bootRun` can still run. Configuration cache is disabled for this restart only.
- **Context actions & shortcuts**: Toolbar buttons (`Run`, `Debug`, `Fast Restart`, `Incremental Compile`, `Spring Boot Config`), status bar configuration dialog, right-click actions on `.java`/`.kt` main classes, and `ctrl+alt+r` / `ctrl+alt+d` shortcuts.

## Requirements

- Winc `>=0.3.798`
- JDK (`java` on `PATH`, or configure `JAVA_HOME` in plugin settings)
- Maven (`mvnw` / `mvnd` / `mvn`) for Maven projects, or Gradle (`gradlew` / `gradle`) for Gradle projects
- Windows PowerShell (`powershell`) on Windows, or POSIX `sh` on macOS/Linux/WSL/SSH

## Installation

1. Open **Settings > Plugins > Add Plugin** in Winc.
2. Select **Install from ZIP** and choose `h3xwave.spring-boot-0.0.1.zip`, install from Git URL `https://github.com/h3xwave/winc-spring-boot.git`, or **Load Development Plugin** and choose this plugin directory.
3. Enable **Spring Boot** and approve the script execution permission.

## License

MIT
