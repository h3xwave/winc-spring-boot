#!/usr/bin/env python3
"""Test the built Go launcher with real Maven/JDK/Spring Boot, without a GUI."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile


def write(path, contents):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(contents, encoding="utf-8")


def run(command, env, cwd):
    result = subprocess.run(
        command, cwd=cwd, env=env, stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT, encoding="utf-8", errors="replace",
        timeout=240, check=False,
    )
    if result.returncode:
        raise RuntimeError(f"{command[0]} exited {result.returncode}\n{result.stdout}")
    return result.stdout


def require(test, message, output=""):
    if not test:
        raise AssertionError(f"{message}\n{output}")


def maven_home():
    for name in ("MAVEN_HOME", "M2_HOME"):
        if os.environ.get(name):
            return Path(os.environ[name]).resolve()
    found = shutil.which("mvn.cmd" if os.name == "nt" else "mvn")
    if found:
        return Path(found).resolve().parent.parent
    raise RuntimeError("Set MAVEN_HOME to an installed Maven 3.x distribution")


def seed_maven(home, root, repository, offline):
    java = "java.exe" if os.name == "nt" else "java"
    java_home = os.environ.get("JAVA_HOME")
    executable = str(Path(java_home) / "bin" / java) if java_home else java
    classworlds = sorted((home / "boot").glob("plexus-classworlds-*.jar"))
    require(len(classworlds) == 1, f"Expected one Maven classworlds JAR under {home}")
    cmd = [
        executable, "-classpath", str(classworlds[0]),
        f"-Dclassworlds.conf={home / 'bin' / 'm2.conf'}",
        f"-Dmaven.home={home}", f"-Dmaven.multiModuleProjectDirectory={root}",
        f"-Dmaven.repo.local={repository}",
        "org.codehaus.plexus.classworlds.launcher.Launcher",
        "--batch-mode", "--no-transfer-progress",
    ]
    if offline:
        cmd.append("--offline")
    run(cmd + ["-pl", "lib", "-am", "install", "-DskipTests"], os.environ.copy(), root)


PROJECT = '<project xmlns="http://maven.apache.org/POM/4.0.0"><modelVersion>4.0.0</modelVersion>'
PARENT = ('<parent><groupId>org.wincfixture</groupId><artifactId>parent</artifactId>'
          '<version>1.0.0</version><relativePath>../pom.xml</relativePath></parent>')
MARKER = 'package samplelib; public class Marker { public static String value() { return "%s"; } }\n'
APP = """package demo;

import java.nio.file.Path;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import samplelib.Marker;

@SpringBootApplication(proxyBeanMethods = false)
public class App {
    public static void main(String[] args) throws Exception {
        SpringApplication app = new SpringApplication(App.class);
        app.setWebApplicationType(WebApplicationType.NONE);
        try (ConfigurableApplicationContext ctx = app.run(args)) {
            System.out.println("WINC_TEST_VERSION=" + Marker.value());
            System.out.println("WINC_TEST_CWD=" + Path.of("").toRealPath());
            System.out.println("WINC_TEST_PROFILES=" + String.join(",", ctx.getEnvironment().getActiveProfiles()));
            System.out.println("WINC_TEST_JVM=" + System.getProperty("winc.test.jvm"));
            System.out.println("WINC_TEST_ARGS=" + String.join("|", args));
        }
    }
}
"""


def create_project(root):
    write(root / "pom.xml", PROJECT + """
      <groupId>org.wincfixture</groupId><artifactId>parent</artifactId><version>1.0.0</version>
      <packaging>pom</packaging>
      <modules><module>lib</module><module>empty</module><module>app space</module></modules>
      <properties>
        <project.build.sourceEncoding>UTF-8</project.build.sourceEncoding>
        <maven.compiler.source>17</maven.compiler.source>
        <maven.compiler.target>17</maven.compiler.target>
      </properties>
      <build><plugins><plugin><groupId>org.apache.maven.plugins</groupId>
      <artifactId>maven-compiler-plugin</artifactId><version>3.13.0</version>
      </plugin></plugins></build></project>
    """)
    for module in ("lib", "empty"):
        write(root / module / "pom.xml", PROJECT + PARENT +
              f"<artifactId>{module}</artifactId></project>")
    write(root / "app space" / "pom.xml", PROJECT + PARENT + """
      <artifactId>app</artifactId>
      <build><outputDirectory>${project.build.directory}/custom classes</outputDirectory></build>
      <dependencies>
        <dependency><groupId>org.springframework.boot</groupId>
           <artifactId>spring-boot-starter</artifactId><version>3.5.16</version></dependency>
        <dependency><groupId>org.wincfixture</groupId><artifactId>lib</artifactId><version>1.0.0</version></dependency>
        <dependency><groupId>org.wincfixture</groupId><artifactId>empty</artifactId><version>1.0.0</version></dependency>
      </dependencies></project>
    """)
    source = root / "lib/src/main/java/samplelib/Marker.java"
    app_source = root / "app space/src/main/java/demo/App.java"
    write(source, MARKER % "OLD")
    write(app_source, APP)
    (root / "run here").mkdir()
    write(root / ".winc/spring-boot-go.json", json.dumps({
        "version": 1,
        "defaultApp": "app",
        "apps": [{
            "id": "app", "label": "Fixture App", "module": "app space",
            "mainClass": "demo.App", "workingDirectory": "run here",
            "profiles": ["fixture"], "mavenProfiles": [],
            "jvmArgs": ["-Dwinc.test.jvm=one property value"],
            "args": ["first", "one value", ""],
        }],
    }))
    return source, app_source


def installed_marker(jar):
    with zipfile.ZipFile(jar) as archive:
        return archive.read("samplelib/Marker.class")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--seed-repo", type=Path, help="Copy a Maven cache without modifying it")
    parser.add_argument("--offline", action="store_true")
    opts = parser.parse_args()
    binary = opts.binary.resolve(strict=True)
    manifest = json.loads((Path(__file__).resolve().parents[1] / "plugin.json").read_text(encoding="utf-8"))
    version = run([str(binary), "--version"], os.environ.copy(), binary.parent).strip()
    require(version == f"winc-spring-boot-go {manifest['version']}", "Plugin / launcher version mismatch", version)
    home = maven_home()
    with tempfile.TemporaryDirectory(prefix="winc go integration ") as tmp:
        base = Path(tmp).resolve()
        root, local = base / "reactor root", base / "Maven local"
        source, app_source = create_project(root)
        if opts.seed_repo:
            shutil.copytree(opts.seed_repo, local)
        if opts.offline:
            write(root / ".mvn/maven.config", "--offline\n")
        seed_maven(home, root, local, opts.offline)
        installed = local / "org/wincfixture/lib/1.0.0/lib-1.0.0.jar"
        old_class = installed_marker(installed)
        require(b"OLD" in old_class and b"NEW" not in old_class, "Local dependency is not OLD")
        shutil.rmtree(root / "lib/target")
        write(source, MARKER % "NEW")
        env = os.environ.copy()
        env.update(MAVEN_HOME=str(home), MAVEN_OPTS=f'-Dmaven.repo.local="{local}"')
        discovered = run([str(binary), "discover", "--root", str(root)], env, root)
        require("app\tFixture App" in discovered.splitlines(), "Missing configured app", discovered)
        output = run([str(binary), "run", "--root", str(root), "--file", str(app_source)], env, root)
        for wanted in (
            "WINC_TEST_VERSION=NEW", "WINC_TEST_PROFILES=fixture",
            "WINC_TEST_JVM=one property value", "WINC_TEST_ARGS=first|one value|",
        ):
            require(wanted in output.splitlines(), f"Missing marker {wanted}", output)
        prefix = "WINC_TEST_CWD="
        paths = [line[len(prefix):] for line in output.splitlines() if line.startswith(prefix)]
        require(len(paths) == 1 and Path(paths[0]).samefile(root / "run here"),
                "Wrong application working directory", output)
        require((root / "app space/target/custom classes/demo/App.class").is_file(),
                "Fixture did not compile into its configured Maven output", output)
        require(not (root / "empty/target/classes").exists(),
                "Fixture is not an empty dependency without classes", output)
        require(installed_marker(installed) == old_class, "Launch overwrote the installed OLD JAR")
        print("PASS: discover, reactor NEW over installed OLD, empty dependency, custom cwd/output, JVM and application arguments")


if __name__ == "__main__":
    main()
