# Spring Boot (Go)

[简体中文](README.zh-CN.md)

Winc plugin `h3xwave.spring-boot-go` discovers and runs Spring Boot applications. Open a Maven or Gradle root and choose **Run**. No configuration is required for conventional Java and Kotlin projects.

## Installation

1. Install Winc 0.3.978+ and JDK 17+ on Windows, Linux or macOS. Use a trusted project Wrapper or install Maven 3.x or Gradle (tested with 8.13). Set `JAVA_HOME` and `MAVEN_HOME` or use `PATH`. Wrapper errors do not fall back to system tools; Windows batch files require a local path without command metacharacters.
2. Download the ZIP for your OS and architecture from [Releases](https://github.com/h3xwave/winc-spring-boot/releases), not **Source code**. Match its SHA-256 to `SHA256SUMS` (Windows: `Get-FileHash .\package.zip -Algorithm SHA256`; Linux: `sha256sum`; macOS: `shasum -a 256`). Before the first release, the [main workflow](https://github.com/h3xwave/winc-spring-boot/actions/workflows/go-launcher.yml?query=branch%3Amain) provides temporary downloads when signed in: extract the named ZIP inside the Actions artifact.
3. Extract the ZIP to a permanent folder. Open **Settings → Modules** to enable Plugins if needed; then **Settings → Plugins → Add Plugin → Load Development Plugin** and choose the folder containing `plugin.json`. Enable it and approve its scoped permissions. The packaged manifest resolves its own `dist/` launcher. **No launcher PATH change or Go installation is needed for local workspaces.** Build tools and Wrappers still need a working JDK; open only trusted projects.
4. Verify the package with `.\dist\winc-spring-boot-go.exe --version` (Windows) or `./dist/winc-spring-boot-go --version` (Unix). Compare with the extracted manifest version. If your Unix extractor lost executable permissions, use `chmod +x dist/winc-spring-boot-go`.

Choose `darwin-arm64` for Apple Silicon, `darwin-amd64` for Intel. macOS builds are not notarized; follow the system security prompts. If Homebrew Maven is not detected, set `MAVEN_HOME` to `$(brew --prefix maven)/libexec`. Windows/Linux ARM64 ZIPs are cross-compiled; check the release notes for native test coverage.

A Git/source checkout is **not** a ready-to-install binary package. To create the same local bundle from source (Go 1.23+, Python 3), run e.g. `python scripts/package.py windows-amd64` and extract the resulting ZIP. The source manifest still supports an independently installed launcher on PATH; its plain `go build` reports `dev`. Bundled manifests use a local plugin path and do not transfer a binary to a remote workspace.

With `mvnw` or `mvnw.cmd` at the workspace root, no system Maven is required. The first build may download Maven. Windows supports spaces and apostrophes in module paths. Some Wrappers (including Apache `only-script` 3.3.4) embed their own path in single-quoted PowerShell code; use a root path without apostrophes with those scripts.

Maintainers: read the [Windows release acceptance checklist](docs/windows-acceptance.md). The CI builds six ZIPs, verifies four native launchers, and publishes exactly those archives and SHA256SUMS **only** for a tag matching the source manifest version on the approved commit. A green build without a tag is not a release.

## Upgrading

- From the Go preview: remove the development plugin pointing at `plugins/spring-boot-go/`, load the extracted package directory instead, and reload Winc. Keep your existing version 1 project JSON.
- The [original script plugin](https://github.com/h3xwave/winc-spring-boot/archive/refs/tags/v0.0.1.zip) has a different ID (`h3xwave.spring-boot`, or `local.spring-boot` for some local copies). To use it, extract the archive and load the folder containing its manifest. To switch to Go, disable that plugin and copy your main class, profiles, working directory and individual arguments into the example below. Settings and shortcuts are not imported.

## Configure an application

For saved runs of the same main class, see [Named launch configurations](docs/launch-configurations.md).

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

**Run** prefers the active main source, then its module and a matching default. Open **Configure** to choose a named configuration or application explicitly. Without a configuration file, the launcher follows Maven modules, looks for Boot plugin `mainClass` or `start-class`, then scans `src/main/java` and `src/main/kotlin` for Spring Boot mains. Use explicit configuration for profile-only modules or nonstandard source layouts.

The four plugin toolbar buttons appear left to right as **Run, Debug, Stop, Configure** when all fit. Winc owns the **More** (…) overflow menu and its position; it is not a fifth plugin button.

Open **Configure** for the chooser, one-time JVM options, and DevTools compilation. The picker remembers the last choice per project. Launch inside the dialog to use it; direct toolbar actions still prefer the active file and project default. A Maven configuration can opt into validated fast restart with `beforeLaunch: "reuse"`. Global JDWP settings are fallbacks to saved per-configuration values.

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

Normal Run/Debug always compiles and resolves the classpath in the reactor. With an installed Maven 3.9 and a previous verifiable input-root receipt, the launcher also obtains the selected module's effective model from that same invocation. It observes Maven's resolved project at startup, so profiles, source roots, resource rules and system dependencies come from this build; no cached model or previous JAR substitutes for it. A first or unverifiable build, Maven Wrapper, `mvnd`, an explicitly different Help Plugin, or Maven core extensions retain separate model and build calls. An unexpected effective input root never makes an old quick-run receipt valid. Set `WINC_MAVEN_TIMINGS=1` in Winc's environment to print the invocation count and either total or split Maven timing. Temporary classpath files are removed before the JVM starts, even when the build fails.

The default is Maven Wrapper first, then the installed Maven. To opt in to an installed native Apache Maven Daemon client, put `mvnd` (Windows: `mvnd.exe`) on PATH and set `WINC_MAVEN_RUNNER=mvnd` before starting Winc. This explicitly overrides the Wrapper for Maven commands; a missing client is an error, not a silent fallback. The Maven daemon is a build service shared by its own clients, not an application listed by the plugin's Stop picker. Warm and cold timings differ; benchmark your own reactor rather than assuming a fixed speedup.

## Gradle

With no root POM, Gradle builds use `gradlew` or `gradle` and the selected module's `bootRun` (`JavaExec`) or `classes`. Use the module directory, not its task path. Leave `workingDirectory` unset to keep the task's own working directory.

Discovery scans standard sources without evaluating Gradle settings or `springBoot.mainClass`. It may list examples outside the build; Gradle validates project membership at launch. For a file in a library or an uncertain nested directory, set `defaultApp` or choose the app explicitly. For unusual layouts, set `mainSource` explicitly. A task can also launch directly from a JAR without local sources.

Run and Debug use the task's classpath. Fast restart skips other main-build tasks (including prerequisites and finalizers) and looks for the main class in classpath directories and JARs, not for dependency freshness. Run normally after changes. Build logic and included builds can still execute. A broken Wrapper is an error, not a fallback to system Gradle. On Windows use local workspace, Gradle and temporary paths without batch metacharacters such as `%`, `!` or `&`.

[Project setup: doctor, init, per-app JDK, environment, debug port and offline Maven](docs/project-options.md).
