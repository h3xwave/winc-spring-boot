package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func workspace(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(configFile, config)
	for _, file := range []string{"pom.xml", "module one/pom.xml", "lib/pom.xml"} {
		write(file, "<project/>")
	}
	return root
}

const twoApps = `{
	"version": 1,
	"defaultApp": "child",
	"apps": [
		{"id":"root","label":"Root service","module":".","mainClass":"demo.Root"},
		{"id":"child","label":"Child service","module":"module one","mainClass":"demo.Child"}
	]
}`

func TestDiscover(t *testing.T) {
	root := workspace(t, twoApps)
	var out bytes.Buffer
	if err := runCLI(context.Background(), []string{"discover", "--root", root}, &out, &out); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "root\tRoot service\nchild\tChild service\n"; got != want {
		t.Fatalf("discover output %q; want %q", got, want)
	}
}

func TestNearestModuleAndDefault(t *testing.T) {
	root := workspace(t, twoApps)
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ id, file, want string }{
		{"", "lib/config.yml", "child"},
		{"", "module one/src/main/java/App.java", "child"},
		{"", "src/main/java/App.java", "root"},
		{"root", "lib/config.yml", "root"},
	}
	for _, c := range cases {
		got, err := p.selectApp(c.id, filepath.Join(root, filepath.FromSlash(c.file)))
		if err != nil || got.ID != c.want {
			t.Errorf("selectApp(%q, %q) = %q, %v; want %q", c.id, c.file, got.ID, err, c.want)
		}
	}
	if _, err := p.selectApp("missing", ""); err == nil {
		t.Error("unknown explicit app silently fell back")
	}
}

func TestAmbiguousModuleDoesNotUseOtherModuleDefault(t *testing.T) {
	root := workspace(t, strings.Replace(twoApps,
		`"id":"root","label":"Root service","module":"."`,
		`"id":"root","label":"Root service","module":"lib"`, 1))
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	p.Apps = append(p.Apps, app{ID: "second", Module: "lib"})
	if _, err := p.selectApp("", filepath.Join(root, "lib", "config.yml")); err == nil {
		t.Fatal("ambiguous lib silently selected the default from another module")
	}
}

func TestMalformedConfiguration(t *testing.T) {
	cases := []string{
		strings.Replace(twoApps, `"version": 1`, `"version": 4`, 1),
		strings.Replace(twoApps, `"module one"`, `"../other"`, 1),
		strings.Replace(twoApps, `"Root service"`, `"Root\tservice"`, 1),
		twoApps + "{}",
	}
	for _, body := range cases {
		if _, err := readProject(workspace(t, body)); err == nil {
			t.Errorf("expected invalid configuration: %s", body)
		}
	}
}

func TestMavenOptionWords(t *testing.T) {
	got, err := optionWords(`-Xmx256m "-Ddirectory=C:\tmp\Maven fixture" '-Dtag=two words'`)
	want := []string{"-Xmx256m", `-Ddirectory=C:\tmp\Maven fixture`, "-Dtag=two words"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("optionWords = %q, %v; want %q", got, err, want)
	}
	if _, err := optionWords(`"-Ddirectory=not closed`); err == nil {
		t.Fatal("expected unclosed-quote error")
	}
}
