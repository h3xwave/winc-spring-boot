# Spring Boot Plugin for Winc

[中文说明](README.zh-CN.md) · English

A universal declarative Winc v1 plugin (`h3xwave.spring-boot`) for discovering and running Spring Boot applications in Maven and Gradle (including multi-module) projects.

## Features

- **Multi-app auto-discovery**: Scans `@SpringBootApplication` classes with `main` methods, `spring-boot-maven-plugin` `<mainClass>` / `<start-class>` declarations in `pom.xml`, and `springBoot.mainClass` in `build.gradle(.kts)`.
- **Module-aware launch & per-app config**: Clicking toolbar `Run` / `Debug` automatically picks the app for the active file's module; the **Spring Boot Config** dialog lets you switch apps and remembers profiles, JVM args, program args, and optional working directory independently per app.
- **Direct launch mode (default for Maven)**: Runs `compile` with `-pl <module> -am`, exports the runtime (and `system`, when present) classpath only when `pom.xml` changes, and launches `java` directly (using `@argfile` automatically when the Windows classpath is long).
- **Build tool mode**: Optional `mvn spring-boot:run` mode for Maven; Gradle always uses `bootRun` with a temporary init script for JVM/JDWP args and optional working directory.
- **JDWP debug launch**: Starts with `-agentlib:jdwp=transport=dt_socket,server=y,suspend=n|y,address=127.0.0.1:<port>` for attaching IDEA / VS Code Remote JVM Debug or `jdb`.
- **Fast restart & DevTools reload**: Includes a no-build quick restart command and a background incremental compile command.
- **Context actions & shortcuts**: Toolbar buttons (`Run`, `Debug`, `Fast Restart`, `Incremental Compile`, `Spring Boot Config`), status bar configuration dialog, right-click actions on `.java`/`.kt` main classes, and `ctrl+alt+r` / `ctrl+alt+d` shortcuts.

## Switching apps

Winc v1 does not refill the form when you switch apps. Run and Debug in the dialog use the selected app’s saved options, falling back to project options if no app configuration exists. Unsaved inputs are ignored.

- To edit, select an app, fill in all Spring profiles, Maven profiles, JVM arguments, program arguments and working directory, then click **Save Form Options**. This sets the default app and clears any fields left blank. Saving without selecting an app sets project fallback options.
- To review saved values, look up the project path and app in `%LOCALAPPDATA%\winc-plugins\spring-boot-projects.json` on Windows or `${XDG_STATE_HOME:-$HOME/.local/state}/winc-plugins/spring-boot-projects.tsv` on POSIX (project and app, then the five fields in the order above). Do not share sensitive values.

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
