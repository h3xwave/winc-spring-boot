# Spring Boot (Go) 0.1.0

[简体中文](README.zh-CN.md)

Winc plugin `h3xwave.spring-boot-go` discovers and runs Spring Boot applications. Open a Maven or Gradle root and choose **Run**. No configuration is required for conventional Java and Kotlin projects.

## Installation

1. Install Winc 0.3.978+ and JDK 17+ on Windows, Linux or macOS. Use a trusted project Wrapper or install Maven 3.x or Gradle (tested with 8.13). Set `JAVA_HOME` and `MAVEN_HOME` or use `PATH`. Wrapper errors do not fall back to system tools; Windows batch files require a local path without command metacharacters.
2. Download the ZIP for your OS and CPU from [Releases](https://github.com/h3xwave/winc-spring-boot/releases) and extract it. Choose the named package, not **Source code**. Before a release, [main builds](https://github.com/h3xwave/winc-spring-boot/actions/workflows/go-launcher.yml?query=branch%3Amain) provide temporary, signed-in downloads. To build from source, use Go 1.23+ in the repository root: `go build -o ./dist/ ./cmd/winc-spring-boot-go`.
3. Add the absolute `dist` directory to the `PATH` visible to Winc. On Linux and macOS, use `chmod +x dist/winc-spring-boot-go` if needed. Verify that `winc-spring-boot-go --version` reports `0.1.0`. The binary does not require Go at runtime.
4. Enable **Plugins** under **Settings → Modules** if needed. In **Settings → Plugins → Add Plugin → Load Development Plugin**, choose the root folder containing `plugin.json`. Enable the plugin and approve the launcher. Only run trusted projects: build tools and Wrappers can execute project code.

On macOS choose `ARM64` for Apple Silicon or `X64` for Intel. Builds are not Apple-notarized. Check the release checksum and follow macOS security prompts. GUI apps may not inherit your terminal's `PATH`. Homebrew Maven is supported; if necessary point `MAVEN_HOME` at `$(brew --prefix maven)/libexec`.

Installing by Git URL alone does **not** build or install the launcher. Install the matching binary as in steps 2–3, and restart Winc when changing `PATH`. Keep the extracted directory in place.

With `mvnw` or `mvnw.cmd` at the workspace root, no system Maven is required. The first build may download Maven. Windows supports spaces and apostrophes in module paths. Some Wrappers (including Apache `only-script` 3.3.4) embed their own path in single-quoted PowerShell code; use a root path without apostrophes with those scripts.

Maintainers: `main` pushes produce test artifacts. Push a `v` tag matching the manifest version on the approved commit to publish tested ZIPs and `SHA256SUMS` to Releases.

## Upgrading

- From the Go preview: remove the development plugin pointing at `plugins/spring-boot-go/`, load the repository root, replace the launcher on `PATH` and restart Winc. Keep your existing version 1 project JSON.
- The [original script plugin](https://github.com/h3xwave/winc-spring-boot/archive/refs/tags/v0.0.1.zip) has a different ID (`h3xwave.spring-boot`). To use it, extract the archive and load the folder containing its manifest. To switch to Go, disable that plugin and copy your main class, profiles, working directory and individual arguments into the example below. Settings and shortcuts are not imported.

## Configure an application

For custom settings, create `.winc/spring-boot-go.json` in the workspace root. This file replaces discovery. Its `version` field identifies the configuration format. Replace the module, class, paths and arguments for your project:

```json
{
  "version": 1,
  "defaultApp": "admin",
  "apps": [
    {
      "id": "admin",
      "label": "Admin server",
      "module": "admin",
      "mainClass": "example.AdminApplication",
      "workingDirectory": "admin",
      "profiles": [],
      "mavenProfiles": [],
      "jvmArgs": ["-Xmx1g"],
      "args": ["--spring.main.banner-mode=off"]
    }
  ]
}
```

Use `"module": "."` for an application in the root module. Paths in the example are relative to the workspace root. Use one JSON array element per JVM or application argument. Save edits before invoking a build.

**Run** prefers the active main source, then its module and a matching default. Use **Choose application** to select explicitly. Without a configuration file, the launcher follows Maven modules, looks for Boot plugin `mainClass` or `start-class`, then scans `src/main/java` and `src/main/kotlin` for Spring Boot mains. Use explicit configuration for profile-only modules or nonstandard source layouts.

Open **Configure** for the application picker, debug settings and DevTools compilation. The picker remembers the last choice per project. Launch inside the dialog to use that choice; direct toolbar actions still use the active file and project default. Fast restart is CLI-only.

**Additional JVM options** apply only to Run or Debug from this dialog. Separate options with spaces and use ASCII single quotes around values containing spaces, e.g. `-Xmx1g -Dlabel='two words'`. Windows Cmd validation may reject double quotes, `%` and `!`; put those options in the app's `jvmArgs` array instead. Dialog options are appended to that array for one launch, not saved. Reopening the dialog starts with a blank field. Avoid passwords in command-line arguments.

**Multiple applications and restart:** Use **Configure → Run / Debug** for each app, with distinct service and debug ports. Each invocation runs independently in the background; see the plugin output for logs. Selecting the same app again stops it and rebuilds normally. Direct toolbar launches use integrated terminals, which Winc reuses by command even across apps. Do not use those for concurrent launches. Winc 0.3.1030 limits background commands to one hour; use separate terminals for long-running services.

**Stop:** Open **Stop** on the toolbar, select a running app in this workspace and confirm. The list is independent of the project configuration, so renamed or removed entries remain stoppable under their original IDs. Stale selections cannot stop a replacement instance; reopen Stop to refresh.

Update both the plugin and executable and grant permission to list and stop sessions. Stop older or unmanaged processes in their original terminals. CLI users can opt in with `run --managed` or `debug --managed`, list instances with `sessions --root .` and stop them with `stop --root . [--app ID]`. Stop is forcible and does not guarantee JVM shutdown hooks. Managed Gradle commands use `--no-daemon`. On Linux and macOS, cancelling a Winc background task or reaching its one-hour limit also stops the managed children. Commands that deliberately detach into their own session are outside this guarantee.

Use `Ctrl+Alt+R` to run or `Ctrl+Alt+D` to debug, or right-click a Java/Kotlin file. **Debug** enables JDWP on loopback only (port `5005` by default). Set the port and whether to wait for attachment in the chooser, then attach a remote JVM debugger to `localhost`. For a remote host, use port forwarding.

**Fast restart** (`reuse`) skips Maven after a successful run. It checks the selected module's effective source and resource directories, standard sources of workspace dependencies, build settings, profiles and outputs. Unverifiable layouts disable reuse, not normal launches. External JARs and Java executables are checked by path, size and modification time. Use **Run** after external changes (such as a parent POM outside the workspace or a same-size replacement with a preserved timestamp). Runtime arguments can change without rebuilding. Local POM and settings profile property activations fingerprint only the referenced environment variables. Literal, in-module POM file probes track existence; interpolated, external, or settings file probes disable reuse. Profiles defined only in external parent POMs are outside this tracking scope.

Ordinary Run checks for orphaned **unfiltered resources** after Maven resolves the current classpath and before Java starts. It respects the effective resource includes and excludes. If a previously recorded resource loses its only matching source and the recorded bytes remain on the active classpath with no observed replacement source, run Maven clean separately for the affected profile and then Run again. The launcher never cleans the project itself. Choosing another profile with a different output, deleting an excluded file that was never copied, or moving a same-content file between unfiltered resource roots does not require clean. This is not a general stale-class check: initial/pre-existing artifacts, filtered/generated resources, custom plugin scanner rules and dependency layouts, and external source roots are outside the check. An unreadable private receipt disables fast restart without blocking ordinary Run; its warning identifies the affected record.

**Compile for DevTools** (`compile-reload`) saves and compiles the selected module and required Maven modules. It does not launch another application. Add `spring-boot-devtools` to the running app and enable restart for automatic reloading of class directory changes.

Maven compiles the reactor and exports the runtime classpath. Only `system` dependencies in the launch module's effective POM (including inherited dependencies and active profiles) are added. A local JDBC driver declared only by a sibling module is not transitive: declare it in the launch module or its parent. `provided` and test dependencies stay out.

The launcher checks the selected source and the existence of its compiled class. Existence alone does not guarantee that Maven recompiled it in this run. Set `mainSource` to a module-relative Java or Kotlin file for nonstandard source paths.

### Diagnostics, one test class and build timings

In a Maven workspace, right-click a saved Java test (file tree, tab or editor) and select **Maven: Run current test class**. The CLI equivalent is `winc-spring-boot-go test-class --root . --file path/to/Test.java`. It uses the declared package plus the source filename, not the currently selected Spring application. Maven builds the test module and its required modules in the root reactor, with a fully qualified Surefire filter; it never issues `install` or starts Spring. Standard `src/test/java` is supported. If the same fully qualified name is found in another conventional test source tree or leftover `target/test-classes` bytecode, Maven's effective POM confirms whether that directory actually participates in the selected reactor. An active collision is refused before Surefire runs; unrelated examples do not block tests. Generated or nonstandard test directories are not covered by this check. The launcher checks for a fresh standard Surefire XML report under the selected module's `target/surefire-reports`; nonstandard or disabled XML reporting cannot be confirmed by this action. A similarly named test with a different package does not match. The test uses project Maven/JDK settings and the matching module app’s build profile/JDK if unambiguous (or the default app for that module). Application secrets and debug settings are not sent to Maven.

Maven and javac file/line diagnostics from these commands can be opened through Winc's terminal links or Problems view. Bare JVM frames such as `App.java:12` do not identify a module; the plugin does not guess their source across modules.

Normal Run collects the selected **effective project** and compiles its dependencies from the same reactor root with the same profiles. The model is not just the output directory: it also controls resource filters, source roots and system dependencies. To measure the stages, set `WINC_MAVEN_TIMINGS=1` in Winc's environment; normal Run/Debug prints the model lookup and compile/classpath times separately. Per-run module classpath exports are removed before the application starts, including cleanup after failed compilation.

The default is Maven Wrapper first, then the installed Maven. To opt in to an installed native Apache Maven Daemon client, put `mvnd` (Windows: `mvnd.exe`) on PATH and set `WINC_MAVEN_RUNNER=mvnd` before starting Winc. This explicitly overrides the Wrapper for Maven commands; a missing client is an error, not a silent fallback. The Maven daemon is a build service shared by its own clients, not an application listed by the plugin's Stop picker. Warm and cold timings differ; benchmark your own reactor rather than assuming a fixed speedup.

## Gradle

With no root POM, Gradle builds use `gradlew` or `gradle` and the selected module's `bootRun` (`JavaExec`) or `classes`. Use the module directory, not its task path. Leave `workingDirectory` unset to keep the task's own working directory.

Discovery scans standard sources without evaluating Gradle settings or `springBoot.mainClass`. It may list examples outside the build; Gradle validates project membership at launch. For a file in a library or an uncertain nested directory, set `defaultApp` or choose the app explicitly. For unusual layouts, set `mainSource` explicitly. A task can also launch directly from a JAR without local sources.

Run and Debug use the task's classpath. Fast restart skips other main-build tasks (including prerequisites and finalizers) and looks for the main class in classpath directories and JARs, not for dependency freshness. Run normally after changes. Build logic and included builds can still execute. A broken Wrapper is an error, not a fallback to system Gradle. On Windows use local workspace, Gradle and temporary paths without batch metacharacters such as `%`, `!` or `&`.

[Project setup: doctor, init, per-app JDK, environment, debug port and offline Maven](docs/project-options.md).
