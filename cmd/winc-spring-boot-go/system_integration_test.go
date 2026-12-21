//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemScope(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "reactor root")
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	local := filepath.Join(base, "local repo")
	if seed := os.Getenv("WINC_TEST_SEED_REPO"); seed != "" {
		if !filepath.IsAbs(seed) {
			seed = filepath.Join("..", "..", seed)
		}
		if err := os.CopyFS(local, struct{ fs.FS }{os.DirFS(seed)}); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("LOCALAPPDATA", base)
	t.Setenv("XDG_CACHE_HOME", base)
	t.Setenv("HOME", base)
	t.Setenv("MAVEN_OPTS", `-Dmaven.repo.local="`+local+`"`)
	t.Setenv("MAVEN_ARGS", "")
	if os.Getenv("WINC_TEST_OFFLINE") == "1" {
		write(".mvn/maven.config", "--offline\n")
	}
	write("drivers/JdbcDriver.java", `public class JdbcDriver {}`)
	for _, cmd := range []*exec.Cmd{
		exec.Command("javac", "JdbcDriver.java"),
		exec.Command("jar", "cf", "jdbc driver.jar", "JdbcDriver.class"),
	} {
		cmd.Dir = filepath.Join(root, "drivers")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
	}
	const project = `<project><modelVersion>4.0.0</modelVersion>`
	const parent = `<groupId>demo</groupId><artifactId>parent</artifactId><version>1</version>`
	const child = project + `<parent>` + parent + `</parent>`
	write("pom.xml", project+parent+`<packaging>pom</packaging>
		<modules><module>empty</module><module>runtime</module><module>provided</module>
		<module>test</module><module>app space</module></modules>
		<properties><maven.compiler.source>17</maven.compiler.source><maven.compiler.target>17</maven.compiler.target>
		<driver>${maven.multiModuleProjectDirectory}/drivers/jdbc driver.jar</driver></properties>
		<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId><version>3.13.0</version></plugin></plugins></build>
		</project>`)
	write("empty/pom.xml", child+`<artifactId>empty</artifactId></project>`)
	var deps string
	for _, scope := range []string{"runtime", "provided", "test"} {
		write(scope+"/pom.xml", child+`<artifactId>`+scope+`</artifactId></project>`)
		write(scope+"/src/main/java/Only.java", "class Only"+scope+" {}")
		deps += fmt.Sprintf(`<dependency><groupId>demo</groupId><artifactId>%s</artifactId><version>1</version><scope>%s</scope></dependency>`, scope, scope)
	}
	write("app space/pom.xml", child+`<artifactId>app</artifactId>
		<build><outputDirectory>${project.build.directory}/app classes</outputDirectory></build>
		<dependencies>`+deps+`<dependency><groupId>demo</groupId><artifactId>empty</artifactId><version>1</version></dependency></dependencies>
		<profiles><profile><id>jdbc</id><dependencies><dependency><groupId>demo</groupId><artifactId>driver</artifactId>
		<version>1</version><scope>system</scope><systemPath>${driver}</systemPath></dependency></dependencies></profile></profiles>
		</project>`)
	write("app space/src/main/java/App.java", `public class App {
		static boolean has(String name) {
			try { Class.forName(name); return true; } catch (ClassNotFoundException e) { return false; }
		}
		public static void main(String[] args) {
			if (!has("Onlyruntime") || has("Onlyprovided") || has("Onlytest")) throw new AssertionError();
			System.out.println("JDBC=" + has("JdbcDriver"));
		}
	}`)
	for _, profiles := range [][]string{{"jdbc"}, nil} {
		var out, stderr bytes.Buffer
		a := app{ID: "app", Module: "app space", MainClass: "App", MavenProfiles: profiles}
		err := launch(context.Background(), root, a, "run", &out, &stderr)
		if err != nil || !strings.Contains(out.String(), fmt.Sprintf("JDBC=%t", len(profiles) != 0)) {
			t.Fatalf("profiles %v: %v\n%s\n%s", profiles, err, &out, &stderr)
		}
	}
}
