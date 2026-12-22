package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestClasspathWindowsCodePages(t *testing.T) {
	b, err := codePageBytes("中文", 936)
	if err != nil || !bytes.Equal(b, []byte{0xd6, 0xd0, 0xce, 0xc4}) {
		t.Fatalf("CP936 = %x, %v", b, err)
	}
	b, err = codePageBytes("中文", 65001)
	if err != nil || string(b) != "中文" {
		t.Fatalf("UTF-8 = %x, %v", b, err)
	}
	if _, err = codePageBytes("中😀", 936); err == nil {
		t.Fatal("lossy conversion silently accepted")
	}
}

// This runs on the actual Windows locale. It exercises CP936 end-to-end only
// when the runner actually has ACP 936; the separate byte test always covers 936.
func TestWindowsNativeClasspathJVM(t *testing.T) {
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("JDK not installed")
	}
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("JDK compiler not installed")
	}
	acp, _, _ := getACP.Call()
	leaf := "中文_乗" // Last character has a backslash trail byte in CP936.
	if _, err := codePageBytes(leaf, acp); err != nil {
		leaf = "café"
	}
	if _, err := codePageBytes(leaf, acp); err != nil {
		leaf = "classes"
	}
	root := t.TempDir()
	classes := filepath.Join(root, leaf)
	if err := os.Mkdir(classes, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "Probe.java")
	if err := os.WriteFile(file, []byte(`public class Probe { public static void main(String[] args) { System.out.println("classpath-ok"); } }`), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(javac, "-d", classes, file).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v, %s", err, out)
	}
	var out bytes.Buffer
	if err := runJava(context.Background(), tools{java: java}, app{ID: "native", MainClass: "Probe"}, root, root, classes, &out, &out); err != nil || !strings.Contains(out.String(), "classpath-ok") {
		t.Fatalf("ACP %d: %v, %s", acp, err, out.String())
	}
}
