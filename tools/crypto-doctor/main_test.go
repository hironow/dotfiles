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
