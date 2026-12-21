package main

import (
	"path/filepath"
	"testing"
)

func TestActiveMainBeforeModuleDefault(t *testing.T) {
	root := workspace(t, twoApps)
	p := project{Root: root, DefaultApp: "default", Apps: []app{
		{ID: "default", Module: "lib", MainClass: "one.Server"},
		{ID: "java", Module: "lib", MainClass: "two.Server"},
		{ID: "kotlin", Module: "lib", MainClass: "two.EntryKt"},
	}}
	for _, c := range []struct{ id, file, want string }{
		{"", "lib/src/main/java/two/Server.java", "java"},
		{"", filepath.Join(root, "lib/src/main/kotlin/two/Entry.kt"), "kotlin"},
		{"java", "lib/src/main/kotlin/two/Entry.kt", "java"},
		{"", "lib/src/test/java/two/Server.java", "default"},
		{"", "lib/src/main/java/other/Server.java", "default"},
	} {
		got, err := p.selectApp(c.id, c.file)
		if err != nil || got.ID != c.want {
			t.Errorf("selectApp(%q, %q) = %q, %v; want %q", c.id, c.file, got.ID, err, c.want)
		}
	}
	p.Apps = append(p.Apps, app{ID: "second", Module: "lib", MainClass: "two.Server"})
	if _, err := p.selectApp("", "lib/src/main/java/two/Server.java"); err == nil {
		t.Error("duplicate profiles silently fell back to a different main class")
	}
}
