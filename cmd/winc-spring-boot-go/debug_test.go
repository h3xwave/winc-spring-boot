package main

import (
	"net"
	"os/exec"
	"strings"
	"testing"
)

func TestDebugOptions(t *testing.T) {
	for _, port := range []int{-1, 0, 1023, 65536} {
		if err := (&app{}).enableDebug(port, false); err == nil {
			t.Errorf("accepted port %d", port)
		}
	}
	a := app{JVMArgs: []string{"-Xmx64m"}}
	if err := a.enableDebug(5005, true); err != nil || len(a.JVMArgs) != 2 || !strings.HasSuffix(a.JVMArgs[1], "suspend=y,address=127.0.0.1:5005") {
		t.Fatalf("unexpected debug args: %v %v", a.JVMArgs, err)
	}
	if err := a.enableDebug(5006, false); err == nil {
		t.Fatal("accepted duplicate JDWP agents")
	}
}

func TestJDWPListener(t *testing.T) {
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("JDK not installed")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	var a app
	if err := a.enableDebug(port, false); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(java, a.JVMArgs[0], "-version").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Listening for transport dt_socket") {
		t.Fatalf("JDWP: %v %s", err, out)
	}
}
