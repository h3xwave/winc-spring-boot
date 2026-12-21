# Spring Boot (Go) 0.0.2

[简体中文](README.zh-CN.md)

Winc plugin `h3xwave.spring-boot-go` runs Maven Spring Boot applications configured in the workspace.

## Installation

1. Install Winc 0.3.978 or newer on Windows or Linux. Install JDK 17 or newer and a Maven 3.x distribution. Put Java and Maven on `PATH`, or point `JAVA_HOME` and `MAVEN_HOME` to their installations (for Maven, the directory containing `bin` and `boot`).
2. Extract the **Go launcher** Actions artifact for your system, or build from the repository root with Go 1.23+ using `go build -o ./dist/ ./cmd/winc-spring-boot-go`.
3. Add the absolute `dist` directory to `PATH` before opening Winc. On Linux, grant `dist/winc-spring-boot-go` execute permission if needed. Verify that `winc-spring-boot-go --version` reports `0.0.2`. The binary does not require Go at runtime.
4. In **Settings → Plugins → Add Plugin → Load Development Plugin**, choose the root folder containing `plugin.json`. Enable the plugin and approve the launcher. Only run trusted projects: Maven can execute project code.

## Configure an application

Open the Maven reactor root in Winc and create `.winc/spring-boot-go.json`. The `version` field identifies the project configuration format. Replace the module, class, paths and arguments for your project:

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

Click **Spring Boot (Go): Run** for the active file's configured module or configured default. Use **Choose application** if there is no unambiguous target. Choices come from the configuration file, not a source scan.

Each launch uses the installed Maven 3.x Java bootstrap to compile the reactor, export the runtime classpath and query the output directory before launching Java directly. The runtime classpath includes standard compile/runtime dependencies, not `system`, `provided` or test dependencies.
