package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitIncludesEmptySlotsForEveryDiscoveredApp(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "pom.xml", "<project><modules><module>admin</module><module>replay/agent</module></modules></project>")
	for _, item := range []struct{ module, class string }{{"admin", "Admin"}, {"replay/agent", "Agent"}} {
		entryFile(t, root, item.module+"/pom.xml", "<project/>")
		entryFile(t, root, item.module+"/src/main/java/demo/"+item.class+".java",
			strings.ReplaceAll(bootJava, "class App", "class "+item.class))
	}
	if err := runCLI(context.Background(), []string{"edit-config", "--root", root}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(root, configFile))
	if err != nil {
		t.Fatal(err)
	}
	var scaffold struct{ Apps []map[string]json.RawMessage }
	if err := json.Unmarshal(config, &scaffold); err != nil || len(scaffold.Apps) != 2 {
		t.Fatalf("expected two applications: %v", err)
	}
	for _, a := range scaffold.Apps {
		for _, key := range []string{"jvmArgs", "profiles", "args"} {
			if string(a[key]) != "null" {
				t.Errorf("generated %s must be visible as null", key)
			}
		}
	}
	p, err := readProject(root)
	if err != nil || p.DefaultApp != "" || p.DefaultLaunch != "" || len(p.Launches) != 0 {
		t.Fatalf("generation should not introduce defaults or schemes: %+v %v", p, err)
	}
}

const savedCompletionFixture = `{
	"version": 1,
	"defaultApp": "admin",
	"maven": {"offline": true},
	"apps": [
		{
			"id":"admin", "module":"admin", "mainClass":"demo.Admin",
			"jvmArgs": [], "profiles": ["dev"], "args": ["one value"],
			"env": {"EXAMPLE": "keep this private"}, "debugPort": 5060
		},
		{
			"id":"agent", "module":"replay/agent", "mainClass":"demo.Agent",
			"args": null
		}
	],
	"launchConfigurations": [{"id":"svc", "name":"Service","app":"admin","jvmArgs":["-Xmx1g"]}]
}` + "\n"

func TestCompleteConfigPreservesValuesAndRejectsDirtyEditor(t *testing.T) {
	root := t.TempDir()
	sessionCache(t)
	entryFile(t, root, "pom.xml", "<project/>")
	path := filepath.Join(root, configFile)
	// Windows Winc may give LF text without the on-disk BOM on stdin.
	saved := "\ufeff" + strings.ReplaceAll(savedCompletionFixture, "\n", "\r\n")
	entryFile(t, root, configFile, saved)
	var status bytes.Buffer
	run := func(file, text string) error {
		return completeProjectOptions(root, file, strings.NewReader(text), &status)
	}
	read := func() []byte {
		t.Helper()
		v, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	plainEdit := func() error {
		return runCLI(context.Background(), []string{"edit-config", "--root", root}, io.Discard, io.Discard)
	}
	if err := plainEdit(); err != nil || string(read()) != saved {
		t.Fatalf("plain Edit changed a file without asking: %v", err)
	}
	if err := run(path, strings.ReplaceAll(savedCompletionFixture, "5060", "5090")); err == nil || !strings.Contains(err.Error(), "save or reload") {
		t.Fatalf("unsaved edit should be rejected: %v", err)
	}
	if string(read()) != saved {
		t.Fatal("dirty editor check overwrote the project file")
	}
	entryFile(t, root, "other/spring-boot-go.json", savedCompletionFixture)
	if err := run(filepath.Join(root, "other/spring-boot-go.json"), savedCompletionFixture); err == nil {
		t.Fatal("an unrelated document with the same name must not complete the workspace config")
	}
	if err := run(path, savedCompletionFixture); err != nil {
		t.Fatal(err)
	}
	after := read()
	want := strings.Replace(saved, `"args": null`, "\"args\": null,\r\n\t\t\t\"jvmArgs\": null,\r\n\t\t\t\"profiles\": null", 1)
	if string(after) != want {
		t.Fatal("completing fields changed more than the two missing keys")
	}
	if strings.Contains(status.String(), "keep this private") {
		t.Fatal("completion echoed the configuration into the plugin log")
	}
	p, err := readProject(root)
	if err != nil || p.Apps[0].JVMArgs == nil || len(p.Apps[0].JVMArgs) != 0 ||
		p.Apps[0].Profiles[0] != "dev" || p.Apps[0].Args[0] != "one value" ||
		p.Apps[1].JVMArgs != nil || p.Apps[1].Profiles != nil || p.Apps[1].Args != nil ||
		p.DefaultApp != "admin" || !p.Maven.Offline || len(p.Launches) != 1 {
		t.Fatalf("null/inheritance or explicit values changed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(path, string(after)); err != nil {
		t.Fatal(err)
	}
	now, err := os.Stat(path)
	if err != nil || !os.SameFile(info, now) || !bytes.Equal(after, read()) {
		t.Fatal("a second completion rewrote a complete file")
	}
}

func TestCompleteOptionsPreservesCaseInsensitivelyDecodedValues(t *testing.T) {
	raw := strings.NewReplacer(`"apps"`, `"Apps"`, `"jvmArgs"`, `"JVMArgs"`,
		`"profiles"`, `"Profiles"`, `"args"`, `"Args"`).Replace(savedCompletionFixture)
	after, changed, err := addAppOptionFields([]byte(raw))
	if err != nil || !changed {
		t.Fatalf("existing Apps key should be accepted: %v", err)
	}
	want := strings.Replace(raw, `"Args": null`, "\"Args\": null,\n\t\t\t\"jvmArgs\": null,\n\t\t\t\"profiles\": null", 1)
	if string(after) != want {
		t.Fatal("completion overwrote a runtime-recognized case variant")
	}
	var p project
	if err := json.Unmarshal(after, &p); err != nil || p.Apps[0].JVMArgs == nil ||
		p.Apps[0].Profiles[0] != "dev" || p.Apps[0].Args[0] != "one value" {
		t.Fatalf("runtime no longer reads the original values: %v", err)
	}
}

func TestCompleteOptionsRejectsDuplicateAppsKeys(t *testing.T) {
	// A JSON decoder may reuse slice storage across duplicate fields, so do
	// not assume inserting into one of two competing arrays is neutral.
	raw := []byte(`{"apps":[{"id":"a","jvmArgs":["-Xmx1g"]}],"Apps":[{"id":"b"}]}`)
	_, changed, err := addAppOptionFields(raw)
	if err == nil || changed {
		t.Fatal("ambiguous apps arrays should not be rewritten")
	}
}

func TestCompletionInvalidDocumentLeavesOriginal(t *testing.T) {
	root := t.TempDir()
	sessionCache(t)
	entryFile(t, root, "pom.xml", "<project/>")
	entryFile(t, root, configFile, "{}")
	path := filepath.Join(root, configFile)
	err := completeProjectOptions(root, path, strings.NewReader("{}"), io.Discard)
	if err == nil {
		t.Fatal("invalid saved JSON accepted for completion")
	}
	raw, readErr := os.ReadFile(path)
	if readErr != nil || string(raw) != "{}" {
		t.Fatal("invalid input changed")
	}
}
