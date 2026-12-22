//go:build integration

package tests

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Exercise the manifest and real launcher/JVMs, not Winc's GUI or Gradle itself.
func TestSessionPicker(t *testing.T) {
	checkSessionPicker(t, nil)
}

// An optional host starts A in its own Winc-style task group and ends the
// group instead of issuing the plugin Stop action. B always uses plugin Stop.
type hostTask struct {
	prepare func(*exec.Cmd)
	end     func(*exec.Cmd) error
}

func checkSessionPicker(t *testing.T, host *hostTask) {
	type action struct {
		ID, Command, Cwd, In string
		Shell                *bool
		Args                 []string
	}
	var manifest struct {
		Contributes struct {
			Commands []action
			Inputs   []struct {
				Key      string
				Discover struct{ Command action }
			}
		}
	}
	data, err := os.ReadFile("../plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	commands := make(map[string]action)
	for _, c := range manifest.Contributes.Commands {
		commands[c.ID] = c
	}
	for _, input := range manifest.Contributes.Inputs {
		if input.Key == "session" {
			commands["picker"] = input.Discover.Command
		}
	}
	launch := commands["run-selected"]
	if launch.In != "background" || !slices.Contains(launch.Args, "--managed") ||
		!slices.Equal(commands["picker"].Args, []string{"sessions", "--root", "${project:root}"}) ||
		!slices.Contains(commands["stop-selected"].Args, "--session=${input:session}") {
		t.Fatal("expected independent background launches and token-based stop")
	}
	base := t.TempDir()
	root := filepath.Join(base, "two apps")
	binary := os.Getenv("WINC_TEST_BINARY")
	if binary == "" {
		binary = filepath.Join(base, "bin", "winc-spring-boot-go")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		run(t, "..", "go", "build", "-o", binary, "./cmd/winc-spring-boot-go")
	} else if !filepath.IsAbs(binary) {
		binary, err = filepath.Abs(filepath.Join("..", binary))
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"HOME", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		t.Setenv(key, base)
	}
	args := func(name, id, token string) []string {
		t.Helper()
		c := commands[name]
		if c.Command != "winc-spring-boot-go" || c.Cwd != "${project:root}" || c.Shell == nil || *c.Shell {
			t.Fatalf("invalid manifest action %q: %+v", name, c)
		}
		r := strings.NewReplacer("${project:root}", root, "${input:configuration}", "app:"+id, "${input:session}", token, "${input:jvmArgs}", "")
		argv := slices.Clone(c.Args)
		for i := range argv {
			argv[i] = r.Replace(argv[i])
		}
		return argv
	}
	write(t, root, "settings.gradle", "")
	write(t, root, "gradlew", "#!/bin/sh\nexec java -cp . Probe\n")
	write(t, root, "gradlew.bat", "@java -cp . Probe\r\n")
	write(t, root, "Probe.java", `import java.net.*;
public class Probe {
    public static void main(String[] args) throws Exception {
        String request = System.getenv("WINC_GRADLE_JSON");
        int id = request.contains("\"id\":\"A\"") ? 'A' : request.contains("\"id\":\"B\"") ? 'B' : '?';
        try (ServerSocket server = new ServerSocket(0, 1, InetAddress.getByAddress(new byte[]{127,0,0,1}))) {
            server.setSoTimeout(15000);
            System.out.println("READY=" + server.getLocalPort());
            try (Socket client = server.accept()) {
                client.setSoTimeout(30000);
                while (client.getInputStream().read() != -1) client.getOutputStream().write(id);
            }
        }
    }
}`)
	run(t, root, "javac", "Probe.java")
	const config = ".winc/spring-boot-go.json"
	const appB = `{"id":"B","mainClass":"Probe"}`
	write(t, root, config, `{"version":1,"apps":[{"id":"A","mainClass":"Probe"},`+appB+`]}`)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	var taskA *exec.Cmd
	var hostPipes []io.Closer
	hostEnded := false
	start := func(id string) net.Conn {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, args("run-selected", id, "")...)
		cmd.Dir, cmd.Stderr = root, os.Stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if id == "A" && host != nil {
			host.prepare(cmd)
			taskA = cmd
			cmd.Stderr = nil
			stderr, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			hostPipes = []io.Closer{out, stderr}
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := cmd.Wait(); err != nil && !(cmd == taskA && hostEnded) {
				t.Errorf("%s launcher: %v", id, err)
			}
		})
		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			if port, ok := strings.CutPrefix(scanner.Text(), "READY="); ok {
				conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", port), 5*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() }) // EOF also releases the JVM on test failure.
				return conn
			}
		}
		t.Fatalf("%s never ready: %v", id, scanner.Err())
		return nil
	}
	ping := func(conn net.Conn, id byte) {
		t.Helper()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write([]byte{'?'}); err != nil {
			t.Fatal(err)
		}
		var reply [1]byte
		if _, err := io.ReadFull(conn, reply[:]); err != nil || reply[0] != id {
			t.Fatalf("ping %c: %q %v", id, reply, err)
		}
	}
	a, b := start("A"), start("B")
	if a.RemoteAddr().String() == b.RemoteAddr().String() {
		t.Fatal("both JVMs reported the same endpoint")
	}
	ping(a, 'A')
	ping(b, 'B')
	write(t, root, config, `{"version":1,"apps":[`+appB+`]}`)
	picker := func() string { return run(t, root, binary, args("picker", "", "")...) }
	rows := picker()
	tokens := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(rows), "\n") {
		token, id, ok := strings.Cut(line, "\t")
		if !ok || token == "" || tokens[id] != "" {
			t.Fatalf("bad session row: %q", line)
		}
		tokens[id] = token
	}
	if len(tokens) != 2 || tokens["A"] == "" || tokens["B"] == "" || tokens["A"] == tokens["B"] {
		t.Fatalf("wrong sessions: %q", rows)
	}
	stop := func(id string, conn net.Conn) {
		t.Helper()
		if host != nil && id == "A" {
			// The host also drops the capture pipes when cancelling. Do
			// not keep them open on behalf of the owner being tested.
			for _, pipe := range hostPipes {
				pipe.Close()
			}
			if err := host.end(taskA); err != nil {
				t.Fatal(err)
			}
			hostEnded = true
		} else {
			run(t, root, binary, args("stop-selected", "", tokens[id])...)
		}
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
			t.Fatalf("%s still serving: %v", id, err)
		}
	}
	stop("A", a)
	if host != nil {
		// An orphan must not keep A's port or lock. Kernel teardown and
		// releasing the session lock are asynchronous on this host path.
		until := time.Now().Add(5 * time.Second)
		for {
			listener, err := net.Listen("tcp4", a.RemoteAddr().String())
			if err == nil {
				listener.Close()
				if strings.TrimSpace(picker()) == tokens["B"]+"\tB" {
					break
				}
			}
			if time.Now().After(until) {
				t.Fatalf("A's port or session still held: %v", err)
			}
			time.Sleep(30 * time.Millisecond)
		}
	}
	ping(b, 'B')
	stop("B", b)
	if got := strings.TrimSpace(picker()); got != "" {
		t.Fatalf("stale sessions: %s", got)
	}

	// Normal owner exit, including a nonzero build result, must reach the proxy.
	write(t, root, "gradlew", "#!/bin/sh\nexit 37\n")
	write(t, root, "gradlew.bat", "@exit /b 37\r\n")
	cmd := exec.CommandContext(ctx, binary, args("run-selected", "B", "")...)
	cmd.Dir = root
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 37 {
		t.Fatalf("lost build exit code 37: %v", err)
	}
}
