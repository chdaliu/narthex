package procman

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"narthex/internal/store"
)

func TestDeepseekBindHost(t *testing.T) {
	cases := []struct {
		name       string
		configured string
		internal   string
		proxied    bool
		want       string
	}{
		{"explicit host wins", "10.0.0.5", "127.0.0.1:9090", false, "10.0.0.5"},
		{"internal address with port", "0.0.0.0", "127.0.0.1:9090", false, "127.0.0.1"},
		{"internal bare address", "", "127.0.0.1", false, "127.0.0.1"},
		{"internal full URL", "", "http://127.0.0.1:9090/panel", false, "127.0.0.1"},
		{"gateway fronts dsh", "10.0.0.5", "100.79.22.75:9090", true, "127.0.0.1"},
	}
	for _, c := range cases {
		if got := DeepseekBindHost(c.configured, c.internal, c.proxied); got != c.want {
			t.Errorf("%s: DeepseekBindHost(%q, %q, proxied=%v) = %q, want %q", c.name, c.configured, c.internal, c.proxied, got, c.want)
		}
	}

	// An internal address that is a hostname or that no interface owns cannot
	// be bound. dsh still advertises it, but listens on loopback, where a
	// userspace tunnel forwards inbound tailnet traffic.
	for _, internal := range []string{"203.0.113.9:9090", "dsh.example.com:443"} {
		if got := DeepseekBindHost("0.0.0.0", internal, false); got != "127.0.0.1" {
			t.Fatalf("bind host for unbindable internal address %q = %q, want loopback", internal, got)
		}
	}
}

func TestManagerInternalAddress(t *testing.T) {
	m := &Manager{}
	m.SetInternalAddress("127.0.0.1:9090")
	if got := m.internalAddressValue(); got != "127.0.0.1:9090" {
		t.Fatalf("internalAddressValue = %q", got)
	}
	// The deepseek health probe must dial the interface dsh actually binds.
	if got := m.healthHost(store.KindDeepseek); got != "127.0.0.1" {
		t.Fatalf("healthHost = %q, want the internal address host", got)
	}
	// An explicit bind still wins over the internal address.
	m.DeepseekHostname = "10.0.0.5"
	if got := m.healthHost(store.KindDeepseek); got != "10.0.0.5" {
		t.Fatalf("healthHost with explicit host = %q", got)
	}
}

func TestDeepseekArgs(t *testing.T) {
	got := deepseekArgs(4931, "/tmp/dsh.patch.yml", "127.0.0.1")
	want := []string{"--profile", "web", "--patch", "/tmp/dsh.patch.yml", "--host", "127.0.0.1", "--port", "4931", "--no-open"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deepseekArgs = %v, want %v", got, want)
	}
}

func TestWriteDeepseekPatch(t *testing.T) {
	dir := t.TempDir()
	path, err := writeDeepseekPatch(dir)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "dsh-web.patch.yml") {
		t.Fatalf("patch path = %q", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"@deepseek-ai/dsh-host-directory-picker-browse",
		"@deepseek-ai/dsh-client-ui-directory-picker-browse",
		"id: directory-picker",
	} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("patch missing %q:\n%s", want, b)
		}
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("patch should be 0600, got %v err=%v", fi.Mode().Perm(), err)
	}
}

func TestDetectDeepseek(t *testing.T) {
	withoutBrewFallback(t)
	t.Setenv("NARTHEX_DEEPSEEK_BIN", "/opt/fake/bin/dsh")
	t.Setenv("NARTHEX_DEEPSEEK_APP_DIR", "")
	if got := DetectDeepseek(); got != "/opt/fake/bin/dsh" {
		t.Fatalf("DetectDeepseek with override = %q", got)
	}

	// Without the binary override, the executable on PATH is found.
	t.Setenv("NARTHEX_DEEPSEEK_BIN", "")
	dir := t.TempDir()
	bin := filepath.Join(dir, "dsh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got := DetectDeepseek(); got != bin {
		t.Fatalf("DetectDeepseek from PATH = %q, want %q", got, bin)
	}

	// Without a PATH CLI, the CLI bundled inside the cask's app is used.
	t.Setenv("PATH", t.TempDir())
	bundle := filepath.Join(t.TempDir(), "DeepSeek Harness.app")
	cli := filepath.Join(bundle, "Contents", "Resources", "runtime", "cli", "bin", "dsh")
	if err := os.MkdirAll(filepath.Dir(cli), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NARTHEX_DEEPSEEK_APP_DIR", bundle)
	if got := DetectDeepseek(); got != cli {
		t.Fatalf("DetectDeepseek from app bundle = %q, want %q", got, cli)
	}
}

func TestDeepseekToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dsh.log")
	oldToken := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	newToken := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if len(oldToken) != 43 || len(newToken) != 43 {
		t.Fatal("test tokens must be 43 characters")
	}
	old := "noise\ndsh web: http://127.0.0.1:4900/?token=" + oldToken + "\n"
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DeepseekToken(path, 0); got != oldToken {
		t.Fatalf("DeepseekToken = %q, want %q", got, oldToken)
	}
	// A restart appends the new URL; the offset must hide the old token.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("dsh web: http://127.0.0.1:4901/?token=" + newToken + "\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if got := DeepseekToken(path, int64(len(old))); got != newToken {
		t.Fatalf("DeepseekToken after offset = %q, want %q", got, newToken)
	}
	if got := DeepseekToken(filepath.Join(t.TempDir(), "missing.log"), 0); got != "" {
		t.Fatalf("missing log token = %q, want empty", got)
	}
}

func TestDeepseekLifecycle(t *testing.T) {
	withoutBrewFallback(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "dsh")
	shim := `#!/bin/sh
port=4900
prev=
for a in "$@"; do
  if [ "$prev" = "--port" ]; then port=$a; fi
  prev=$a
done
echo "dsh web: http://127.0.0.1:$port/?token=ccccccccccccccccccccccccccccccccccccccccccc"
exec python3 -m http.server "$port" --bind 127.0.0.1
`
	if err := os.WriteFile(bin, []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NARTHEX_DEEPSEEK_BIN", bin)
	m := &Manager{LogDir: t.TempDir(), DeepseekPortRange: [2]int{4900, 5099}}
	id := "deepseek-card"
	pid, port, err := startForTest(m, "deepseek", t.TempDir(), id, nil, false)
	if err != nil {
		t.Fatalf("start deepseek: %v", err)
	}
	defer Stop(pid)
	if port < 4900 || port > 5099 {
		t.Fatalf("port = %d, want in [4900, 5099]", port)
	}
	if _, err := os.Stat(filepath.Join(m.LogDir, "dsh-web.patch.yml")); err != nil {
		t.Fatalf("browse-picker patch not written: %v", err)
	}
	logPath := filepath.Join(m.LogDir, id+".log")
	var token string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if token = DeepseekToken(logPath, 0); token != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.HasPrefix(token, "cccc") {
		t.Fatalf("token = %q, want the shim token", token)
	}
}

func TestDeepseekStartError(t *testing.T) {
	withoutBrewFallback(t)
	t.Setenv("NARTHEX_DEEPSEEK_BIN", "")
	t.Setenv("NARTHEX_DEEPSEEK_APP_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	m := &Manager{LogDir: t.TempDir(), DeepseekPortRange: [2]int{4900, 5099}}
	if _, _, err := startForTest(m, "deepseek", t.TempDir(), "x", nil, false); err == nil {
		t.Fatal("start deepseek without a binary should error")
	}
}
