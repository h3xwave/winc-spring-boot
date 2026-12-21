package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMavenClasspath(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "driver a", "jdbc.jar")
	second := filepath.Join(root, "driver b", "jdbc.jar")
	dep := func(path string) string {
		return `<dependency><scope>system</scope><systemPath>` + path + `</systemPath></dependency>`
	}
	const prefix = `<project><build><outputDirectory>classes</outputDirectory></build>`
	const ignored = `<dependencies><dependency><scope>system</scope><systemPath>inactive</systemPath></dependency></dependencies>`
	for _, tt := range []struct{ model, runtime, want string }{
		{"", "", ""},
		{`<dependencyManagement>` + ignored + `</dependencyManagement><profiles><profile>` + ignored + `</profile></profiles>`, "runtime\r\n", "runtime"},
		{`<dependencies>` + dep(first) + `</dependencies>`, "", first},
		{`<dependencies>` + dep(first) + dep(second) + `</dependencies>`, "runtime", strings.Join([]string{"runtime", first, second}, string(os.PathListSeparator))},
	} {
		var model effectiveProject
		if err := xml.Unmarshal([]byte(prefix+tt.model+`</project>`), &model); err != nil {
			t.Fatal(err)
		}
		classes, cp, err := model.classpath([]byte(tt.runtime))
		if err != nil || classes != "classes" || cp != tt.want {
			t.Errorf("classes=%q, deps=%q, err=%v; want classes and %q", classes, cp, err, tt.want)
		}
	}
	for _, invalid := range []string{`<project>`, `<project>` + ignored + `</project>`} {
		var model effectiveProject
		if err := xml.Unmarshal([]byte(invalid), &model); err != nil {
			continue
		}
		if _, _, err := model.classpath(nil); err == nil {
			t.Errorf("accepted invalid model %q", invalid)
		}
	}
}
