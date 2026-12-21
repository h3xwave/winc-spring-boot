# Spring Boot (Go preview)

[简体中文](README.zh-CN.md)

This is a separate, opt-in Winc plugin (`h3xwave.spring-boot-go`). It leaves the original script plugin and its saved settings untouched.

1. Install Winc 0.3.978 or newer on Windows or Linux. Install JDK 17 or newer and a Maven 3.x distribution. Put Java and Maven on `PATH`, or point `JAVA_HOME` and `MAVEN_HOME` to their installations (for Maven, the directory containing `bin` and `boot`).
2. Put the separately built `winc-spring-boot-go.exe` (Windows) or `winc-spring-boot-go` (Linux) on `PATH` before opening Winc. The manifest does not contain or install the executable. Once the executable is built, Go is not needed to run it.
3. In **Settings → Plugins → Add Plugin → Load Development Plugin**, choose this `plugins/spring-boot-go` folder. Enable it and approve the named launcher. Only run projects you trust: Maven may execute code from the project.
4. Open the Maven reactor root in Winc and create `.winc/spring-boot-go.json`. Example (replace the module, class, paths and arguments for your project):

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

Click **Spring Boot (Go): Run** for the active file's configured module or configured default. Use **Choose application** to launch a particular configured entry if there is no unambiguous target. The choices are read from this file; the launcher does not scan source files for applications in this preview.

Only Maven compile and direct application launch are included. The launcher uses the installed Maven 3.x Java bootstrap, not `mvnw`, `mvn.cmd`, `mvnd`, or a shell. Gradle, debugging, fast rerun, importing legacy settings, and other platforms are outside this preview.

The preview builds the standard Maven compile/runtime classpath. It does not include Maven `system`-scope JARs; if your application requires them, keep using the legacy launcher. It does not add `provided` or test dependencies to the runtime classpath. It still invokes Maven to compile, export the classpath and query the build output directory; it does not replace an IDE’s incremental project model.
