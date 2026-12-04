package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-json"
	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestRunCLIOnAnEmptyHome(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--home", t.TempDir()}, &out); code != 0 {
		t.Fatalf("exit %d on an empty home:\n%s", code, out.String())
	}
	if !strings.HasPrefix(out.String(), "INFO crypto-premise - ") {
		t.Errorf("output does not start with the premise:\n%s", out.String())
	}
}

func TestRunCLIJSONAndExitCode(t *testing.T) {
	home := t.TempDir()
	ssh := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(ssh, 0o700); err != nil {
		t.Fatal(err)
	}
	// A synthetic PEM header and non-key canary: own RSA key, so WARN and exit 1.
	fixture := fmt.Sprintf("-----BEGIN %s-----\nSECRET-CANARY\n", "RSA PRIVATE KEY")
	if err := os.WriteFile(filepath.Join(ssh, "legacy"), []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := RunCLI(context.Background(), []string{"--home", home, "--json"}, &out)
	if code != 1 {
		t.Fatalf("exit %d, want 1 for an own RSA key", code)
	}
	var fs []struct{ Level, Name, Detail string }
	if err := json.Unmarshal(out.Bytes(), &fs); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "SECRET-CANARY") {
		t.Errorf("a private key body reached the output")
	}
	var warn bool
	for _, f := range fs {
		warn = warn || (f.Level == "WARN" && strings.Contains(f.Detail, "~/.ssh/legacy"))
	}
	if !warn {
		t.Errorf("no WARN for ~/.ssh/legacy: %s", out.String())
	}
}

func TestRunCLIRejectsArguments(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"extra"}, &out); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestRunCLIHelpExplainsTheToolAndWritesNothing(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--help"}, &out); code != 0 {
		t.Fatalf("--help exit %d", code)
	}
	for _, want := range []string{"never writes", "WARN", "INFO", "--json", "harvest now, decrypt later", "ML-KEM"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("--help lacks %q:\n%s", want, out.String())
		}
	}
}

func TestRunCLIWarnsOnAStaleSource(t *testing.T) {
	src := t.TempDir()
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--home", t.TempDir(), "--source", src}, &out); code != 1 || !strings.HasPrefix(out.String(), "WARN crypto-build - ") {
		t.Fatalf("a source that does not match the binary: exit %d\n%s", code, out.String())
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Errorf("a stale build reported findings anyway:\n%s", out.String())
	}
}

func TestRunCLIAcceptsTheMatchingSource(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--home", t.TempDir(), "--source", "."}, &out); code != 0 || strings.Contains(out.String(), "crypto-build") {
		t.Fatalf("the source this binary was built from was not accepted: exit %d\n%s", code, out.String())
	}
}

func TestRunCLISummary(t *testing.T) {
	var full, summary bytes.Buffer
	RunCLI(context.Background(), []string{"--home", t.TempDir()}, &full)
	RunCLI(context.Background(), []string{"--home", t.TempDir(), "--summary"}, &summary)
	if strings.Count(summary.String(), "\n") >= strings.Count(full.String(), "\n") {
		t.Errorf("--summary did not shorten the output:\n%s", summary.String())
	}
	if !strings.HasPrefix(summary.String(), "INFO crypto-premise - ") {
		t.Errorf("--summary does not start with the premise:\n%s", summary.String())
	}
}

func TestProbeHostChecksOnlyTheNamedHostsAndNotTheMachine(t *testing.T) {
	p := &fake.Prober{Results: map[string]host.TLSResult{
		"a.example":      {Version: "TLS 1.3", Group: "X25519", LeafKey: "ECDSA P-256", CAs: []host.ChainCA{{Name: "Some CA", Key: "ECDSA P-256"}, {Name: "Some Root", Key: "ECDSA P-384"}}},
		"b.example:8443": {Version: "TLS 1.3", Group: "X25519MLKEM768", LeafKey: "RSA 2048", CAs: []host.ChainCA{{Name: "Other CA", Key: "RSA 2048"}}},
	}}
	var out bytes.Buffer
	code := runCLI(context.Background(), []string{"--probe-host", "A.example", "--probe-host", "b.example:8443", "--probe-host", "a.example:443"}, &out, p)
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out.String())
	}
	if got := strings.Join(p.Asked, ","); got != "a.example,b.example:8443" {
		t.Errorf("asked %s, want each named host once", got)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.HasPrefix(lines[0], "INFO crypto-premise - ") || !strings.HasPrefix(lines[len(lines)-1], "INFO crypto-coverage - ") {
		t.Errorf("not premise first and coverage last:\n%s", out.String())
	}
	if !strings.Contains(lines[len(lines)-1], "--probe-host") || !strings.Contains(lines[len(lines)-1], "not scanned") {
		t.Errorf("the coverage line does not say the machine was not scanned: %s", lines[len(lines)-1])
	}
	for _, l := range lines {
		if strings.Contains(l, "crypto-ssh") || strings.Contains(l, "crypto-gpg") || strings.Contains(l, "crypto-anchor") {
			t.Errorf("the machine was scanned: %s", l)
		}
	}
	text := out.String()
	for _, want := range []string{"a.example (ECDSA P-256", "Some CA (ECDSA P-256)", "2027-03-15", "b.example:8443", "Whoever runs"} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"Not ours to change", "A vendor or OS key"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("a named host is said to be someone else's (%q):\n%s", unwanted, text)
		}
	}
}

func TestProbeHostRefusesWhatIsNotAHostName(t *testing.T) {
	many := []string{}
	for i := range 17 {
		many = append(many, "--probe-host", fmt.Sprintf("h%d.example", i))
	}
	cases := map[string][]string{
		"a URL":                 {"--probe-host", "https://a.example"},
		"a path":                {"--probe-host", "a.example/x"},
		"a space":               {"--probe-host", "a example"},
		"a user":                {"--probe-host", "u@a.example"},
		"an IPv6 address":       {"--probe-host", "[::1]:443"},
		"an empty name":         {"--probe-host", ""},
		"a port of 0":           {"--probe-host", "a.example:0"},
		"a port out of range":   {"--probe-host", "a.example:65536"},
		"a port that is a word": {"--probe-host", "a.example:https"},
		"an empty label":        {"--probe-host", "a..example"},
		"a label ending in -":   {"--probe-host", "a-.example"},
		"a name too long":       {"--probe-host", strings.Repeat("a.", 127) + "aa"},
		"seventeen hosts":       many,
		"with --probe":          {"--probe", "--probe-host", "a.example"},
		"with --home":           {"--home", t.TempDir(), "--probe-host", "a.example"},
		"with --summary":        {"--summary", "--probe-host", "a.example"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			p := &fake.Prober{}
			var out bytes.Buffer
			if code := runCLI(context.Background(), args, &out, p); code != 2 || !strings.HasPrefix(out.String(), "ERR  crypto-arguments - ") {
				t.Errorf("exit %d, want 2 with crypto-arguments:\n%s", code, out.String())
			}
			if len(p.Asked) != 0 {
				t.Errorf("a refused argument still probed %v", p.Asked)
			}
		})
	}
}

func TestARefusedHostSaysWhy(t *testing.T) {
	var out bytes.Buffer
	runCLI(context.Background(), []string{"--probe-host", "https://a.example"}, &out, &fake.Prober{})
	if !strings.Contains(out.String(), `not a host`) || !strings.Contains(out.String(), "https://a.example") {
		t.Errorf("the refusal does not name the value and the reason:\n%s", out.String())
	}
}

func TestProbeHostAcceptsSixteenHostsAndAnIPv4Address(t *testing.T) {
	args := []string{"--probe-host", "192.0.2.1"}
	for i := range 15 {
		args = append(args, "--probe-host", fmt.Sprintf("h%d.example", i))
	}
	p := &fake.Prober{}
	var out bytes.Buffer
	if code := runCLI(context.Background(), args, &out, p); code != 0 || len(p.Asked) != 16 {
		t.Errorf("exit %d, asked %d hosts, want 0 and 16:\n%s", code, len(p.Asked), out.String())
	}
}

func TestRunCLIWarnsWhenOneSourceFileChanged(t *testing.T) {
	dir := t.TempDir()
	for _, pattern := range sourcePatterns {
		names, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if filepath.ToSlash(name) == "internal/doctor/baseline.json" {
				data = bytes.Replace(data, []byte("2027-02-28"), []byte("2027-02-27"), 1)
			}
			dst := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--home", t.TempDir(), "--source", dir}, &out); code != 1 || !strings.HasPrefix(out.String(), "WARN crypto-build - ") {
		t.Fatalf("a source with one changed byte was accepted: exit %d\n%s", code, out.String())
	}
}
