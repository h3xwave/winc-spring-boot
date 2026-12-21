//go:build integration

package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// This uses the real Kotlin Maven plugin, not a pre-generated stub class.
func TestMixedMavenMain(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "mixed sources")
	for _, key := range []string{"LOCALAPPDATA", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(key, base)
	}
	t.Setenv("MAVEN_OPTS", `-Dmaven.repo.local="`+filepath.Join(base, "repository")+`"`)
	t.Setenv("MAVEN_ARGS", "")
	entryFile(t, root, "pom.xml", `<project><modelVersion>4.0.0</modelVersion>
  <groupId>test</groupId><artifactId>mixed</artifactId><version>1</version>
  <properties><maven.compiler.release>17</maven.compiler.release></properties>
  <dependencies><dependency><groupId>org.jetbrains.kotlin</groupId><artifactId>kotlin-stdlib</artifactId><version>2.0.20</version></dependency></dependencies>
  <build><plugins>
    <plugin><groupId>org.jetbrains.kotlin</groupId><artifactId>kotlin-maven-plugin</artifactId><version>2.0.20</version>
      <executions><execution><phase>process-sources</phase><goals><goal>compile</goal></goals></execution></executions>
      <configuration><sourceDirs><sourceDir>${project.basedir}/src/main/java</sourceDir></sourceDirs></configuration>
    </plugin>
    <plugin><artifactId>maven-compiler-plugin</artifactId><version>3.13.0</version></plugin>
  </plugins></build></project>`)
	entryFile(t, root, configFile, `{"version":1,"defaultApp":"java","apps":[
    {"id":"java","module":".","mainClass":"demo.JavaApp"},
    {"id":"child","module":".","mainClass":"demo.Child"},
    {"id":"named","module":".","mainClass":"demo.Named","mainSource":"src/main/java/demo/named.kt"},
    {"id":"kt","module":".","mainClass":"demo.EntryKt"}]}`)
	entryFile(t, root, "src/main/java/demo/JavaApp.java", `package demo; public class JavaApp {
    public static <T> void main(String[] args) { System.out.println("GENERIC_JAVA=" + System.getProperty("sun.java.command")); }
}`)
	entryFile(t, root, "src/main/java/demo/Child.java", `package demo; public class Child extends JavaApp {}`)
	entryFile(t, root, "src/main/java/demo/named.kt", `/* /* example */ @file:JvmName("JavaApp") */
@file:JvmName("Named")
package demo
fun main(args: Array<String>) { println("NAMED_KOTLIN") }`)
	entryFile(t, root, "src/main/java/demo/entry.kt", "package demo\nfun main() = println(\"MIXED_KOTLIN\")\n")
	for _, tc := range []struct{ file, marker string }{
		{"entry.kt", "MIXED_KOTLIN"}, {"named.kt", "NAMED_KOTLIN"},
		{"JavaApp.java", "GENERIC_JAVA=demo.JavaApp"}, {"Child.java", "GENERIC_JAVA=demo.Child"},
	} {
		var out bytes.Buffer
		args := []string{"run", "--root", root, "--file", filepath.Join(root, "src/main/java/demo", tc.file)}
		if err := runCLI(context.Background(), args, &out, &out); err != nil || !strings.Contains(out.String(), tc.marker) {
			t.Fatalf("%s: %v\n%s", tc.file, err, out.String())
		}
	}
}
